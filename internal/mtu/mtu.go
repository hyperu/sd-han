// Package mtu provides MTU configuration and path MTU discovery for SD-LAN.
//
// This package handles:
// - MTU mode configuration (auto, conservative, standard, manual)
// - Path MTU discovery (PMTUD)
// - ICMP-based MTU detection
package mtu

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"sd-lan/pkg/types"
)

const (
	// Standard Ethernet MTU.
	ethernetMTU = 1500

	// IPv6 minimum MTU.
	ipv6MinMTU = 1280

	// WireGuard overhead.
	wgOverhead = 60 // 20 IP + 8 UDP + 32 WireGuard

	// Typical ISP MTU values.
	pppoeMTU    = 1492
	vpnMTU      = 1400
	cellularMTU = 1400
)

// MTUConfig holds MTU configuration.
type MTUConfig struct {
	Mode        string // auto, conservative, standard, manual
	ManualMTU   int
	NetworkType string // vpn, ethernet, cellular
}

// Manager handles MTU configuration and discovery.
type Manager struct {
	config    MTUConfig
	interfaceName string
	currentMTU int
}

// NewManager creates a new MTU manager.
func NewManager(interfaceName string, config MTUConfig) *Manager {
	return &Manager{
		config:        config,
		interfaceName: interfaceName,
		currentMTU:    0,
	}
}

// CalculateMTU calculates the appropriate MTU based on mode and network type.
func (m *Manager) CalculateMTU() (int, error) {
	switch m.config.Mode {
	case "auto":
		return m.calculateAutoMTU()
	case "conservative":
		return m.calculateConservativeMTU()
	case "standard":
		return m.calculateStandardMTU()
	case "manual":
		return m.config.ManualMTU, nil
	default:
		return ethernetMTU - wgOverhead, nil
	}
}

// calculateAutoMTU automatically determines the best MTU.
func (m *Manager) calculateAutoMTU() (int, error) {
	// First, try to detect path MTU via PMTUD
	pmtu, err := m.detectPMTU()
	if err == nil && pmtu > 0 {
		return pmtu - wgOverhead, nil
	}

	// Fall back to standard MTU calculation
	return m.calculateStandardMTU()
}

// calculateConservativeMTU uses conservative MTU settings.
func (m *Manager) calculateConservativeMTU() (int, error) {
	// Use cellular MTU as conservative default
	switch m.config.NetworkType {
	case "cellular":
		return cellularMTU - wgOverhead, nil
	case "vpn":
		return vpnMTU - wgOverhead, nil
	default:
		// Use 1280 for maximum compatibility (IPv6 minimum)
		return ipv6MinMTU - wgOverhead, nil
	}
}

// calculateStandardMTU uses standard MTU settings.
func (m *Manager) calculateStandardMTU() (int, error) {
	switch m.config.NetworkType {
	case "cellular":
		return cellularMTU - wgOverhead, nil
	case "vpn":
		return vpnMTU - wgOverhead, nil
	default:
		// Standard Ethernet: 1500 - WireGuard overhead
		return ethernetMTU - wgOverhead, nil
	}
}

// detectPMTU performs path MTU discovery.
func (m *Manager) detectPMTU() (int, error) {
	// Try to ping with different sizes to find the path MTU
	// This is a simplified implementation
	testSizes := []int{1400, 1380, 1360, 1340, 1280}

	for _, size := range testSizes {
		ok, err := m.testPacketSize(size)
		if err != nil {
			continue
		}
		if ok {
			return size, nil
		}
	}

	return 0, fmt.Errorf("PMTUD failed")
}

// testPacketSize tests if a packet of a certain size can be sent.
func (m *Manager) testPacketSize(size int) (bool, error) {
	// Use ping with don't fragment flag
	// Note: This requires root and may not work in all environments
	cmd := exec.Command("ping", "-c", "1", "-M", "do", "-s", strconv.Itoa(size-28),
		"8.8.8.8") // 28 = IP header + ICMP header
	output, err := cmd.CombinedOutput()

	if err != nil {
		// Check if it's a "packet needs to be fragmented" error
		if strings.Contains(string(output), "DF") ||
			strings.Contains(string(output), " fragmentation") {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

// SetMTU applies the MTU to the interface.
func (m *Manager) SetMTU(mtu int) error {
	// Don't set MTU lower than minimum
	if mtu < ipv6MinMTU {
		mtu = ipv6MinMTU
	}

	cmd := exec.Command("ip", "link", "set", m.interfaceName, "mtu", strconv.Itoa(mtu))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to set MTU: %w: %s", err, output)
	}

	m.currentMTU = mtu
	return nil
}

// GetMTU returns the current MTU.
func (m *Manager) GetMTU() (int, error) {
	if m.currentMTU > 0 {
		return m.currentMTU, nil
	}

	cmd := exec.Command("ip", "link", "show", m.interfaceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("failed to get MTU: %w", err)
	}

	// Parse MTU from output
	// Example: 3: eth0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		var mtu int
		if _, err := fmt.Sscanf(line, "mtu %d", &mtu); err == nil {
			m.currentMTU = mtu
			return mtu, nil
		}
	}

	return 0, fmt.Errorf("MTU not found")
}

// MonitorMTU monitors and adjusts MTU based on network changes.
func (m *Manager) MonitorMTU(interval time.Duration, callback func(int)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		// Periodically check if we need to adjust MTU
		pmtu, err := m.detectPMTU()
		if err == nil && pmtu > 0 {
			desiredMTU := pmtu - wgOverhead
			currentMTU, _ := m.GetMTU()

			// If PMTU is significantly different, update
			if desiredMTU != currentMTU && desiredMTU > 0 {
				if err := m.SetMTU(desiredMTU); err == nil {
					callback(desiredMTU)
				}
			}
		}
	}
}

// GetRecommendedMTU returns the recommended MTU for a given network type.
func GetRecommendedMTU(networkType string) int {
	switch networkType {
	case "cellular":
		return cellularMTU - wgOverhead
	case "vpn":
		return vpnMTU - wgOverhead
	default:
		return ethernetMTU - wgOverhead
	}
}

// CalculateWireGuardMTU calculates the WireGuard MTU based on underlying interface.
func CalculateWireGuardMTU(underlyingMTU int) int {
	return underlyingMTU - wgOverhead
}

// ValidateMTU validates that an MTU value is within acceptable range.
func ValidateMTU(mtu int) error {
	if mtu < ipv6MinMTU {
		return fmt.Errorf("MTU too low: %d (minimum: %d)", mtu, ipv6MinMTU)
	}
	if mtu > 65535 {
		return fmt.Errorf("MTU too high: %d (maximum: 65535)", mtu)
	}
	return nil
}

// DetectNetworkType attempts to detect the network type.
func DetectNetworkType() string {
	// Check default route interface
	cmd := exec.Command("ip", "route", "show", "default")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "ethernet"
	}

	// Parse output to find interface
	// Example: default via 192.168.1.1 dev eth0 proto dhcp
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		fields := strings.Fields(line)
		for i, field := range fields {
			if field == "dev" && i+1 < len(fields) {
				iface := fields[i+1]
				return detectInterfaceType(iface)
			}
		}
	}

	return "ethernet"
}

// detectInterfaceType detects the type of a network interface.
func detectInterfaceType(iface string) string {
	// Check for common interface patterns
	if strings.HasPrefix(iface, "wl") || strings.HasPrefix(iface, "wlan") {
		return "wifi"
	}
	if strings.HasPrefix(iface, "wwan") || strings.HasPrefix(iface, "rmnet") {
		return "cellular"
	}
	if strings.HasPrefix(iface, "ppp") {
		return "cellular"
	}
	if strings.HasPrefix(iface, "wg") || strings.HasPrefix(iface, "tun") || strings.HasPrefix(iface, "tap") {
		return "vpn"
	}

	return "ethernet"
}

// FromConfig creates an MTU config from types.MTUCfg.
func FromConfig(cfg types.MTUCfg) MTUConfig {
	return MTUConfig{
		Mode:        cfg.Mode,
		ManualMTU:   cfg.ManualMTU,
		NetworkType: cfg.NetworkType,
	}
}
