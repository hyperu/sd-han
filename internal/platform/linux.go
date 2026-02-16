//go:build linux
// +build linux

// Package platform provides platform-specific implementations for SD-HAN.
//
// This package abstracts platform-specific operations like network configuration,
// firewall management, and system interaction. Currently, Linux is the
// primary supported platform.
package platform

import (
	"bytes"
	"fmt"
	"net/netip"
	"os/exec"
	"regexp"
	"strings"
)

// LinuxPlatform provides Linux-specific platform operations.
type LinuxPlatform struct {
	// wgInterface is the WireGuard interface name.
	wgInterface string
}

// NewLinuxPlatform creates a new Linux platform implementation.
func NewLinuxPlatform(wgInterface string) *LinuxPlatform {
	if wgInterface == "" {
		wgInterface = "wg0"
	}
	return &LinuxPlatform{wgInterface: wgInterface}
}

// =============================================
// IP Configuration
// =============================================

// ConfigureAliasIP adds an alias IP to the specified interface.
func (p *LinuxPlatform) ConfigureAliasIP(interfaceName, ip string, prefixLen int) error {
	addr := fmt.Sprintf("%s/%d", ip, prefixLen)

	cmd := exec.Command("ip", "addr", "add", addr, "dev", interfaceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to add IP address: %w: %s", err, output)
	}

	return nil
}

// RemoveAliasIP removes an alias IP from the specified interface.
func (p *LinuxPlatform) RemoveAliasIP(interfaceName, ip string, prefixLen int) error {
	addr := fmt.Sprintf("%s/%d", ip, prefixLen)

	cmd := exec.Command("ip", "addr", "del", addr, "dev", interfaceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to remove IP address: %w: %s", err, output)
	}

	return nil
}

// GetInterfaceIP returns the IP address of the specified interface.
func (p *LinuxPlatform) GetInterfaceIP(interfaceName string) (string, error) {
	cmd := exec.Command("ip", "addr", "show", interfaceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get interface info: %w", err)
	}

	// Parse IP from output
	// Example: inet 192.168.1.100/24 brd 192.168.1.255 scope global eth0
	re := regexp.MustCompile(`inet (\d+\.\d+\.\d+\.\d+)`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) < 2 {
		return "", fmt.Errorf("no IP address found for interface %s", interfaceName)
	}

	return matches[1], nil
}

// =============================================
// Firewall Configuration
// =============================================

// FirewallAction represents a firewall rule action.
type FirewallAction string

const (
	FirewallAllow FirewallAction = "ACCEPT"
	FirewallDrop FirewallAction = "DROP"
)

// ConfigureFirewall adds a firewall rule for the specified port.
func (p *LinuxPlatform) ConfigureFirewall(action FirewallAction, port int, protocol string) error {
	cmd := exec.Command(
		"iptables",
		"-A", "INPUT",
		"-p", protocol,
		"--dport", fmt.Sprintf("%d", port),
		"-j", string(action),
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to configure firewall: %w: %s", err, output)
	}

	return nil
}

// RemoveFirewallRule removes a firewall rule.
func (p *LinuxPlatform) RemoveFirewallRule(action FirewallAction, port int, protocol string) error {
	cmd := exec.Command(
		"iptables",
		"-D", "INPUT",
		"-p", protocol,
		"--dport", fmt.Sprintf("%d", port),
		"-j", string(action),
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to remove firewall rule: %w: %s", err, output)
	}

	return nil
}

// EnableIPForwarding enables IP forwarding.
func (p *LinuxPlatform) EnableIPForwarding() error {
	// Try to write to /proc/sys directly first (doesn't require root if sysctl is configured)
	cmd := exec.Command("sysctl", "-w", "net.ipv4.ip_forward=1")
	output, err := cmd.CombinedOutput()
	if err != nil {
		// If sysctl fails, try echo
		cmd := exec.Command("sh", "-c", "echo 1 > /proc/sys/net/ipv4/ip_forward")
		output, err = cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("failed to enable IP forwarding: %w: %s", err, output)
		}
	}

	return nil
}

// =============================================
// Routing
// =============================================

// AddRoute adds a route to the specified destination.
func (p *LinuxPlatform) AddRoute(cidr, via string) error {
	args := []string{"route", "add"}
	if via != "" {
		args = append(args, "via", via)
	}
	args = append(args, "dev", p.wgInterface)

	cmd := exec.Command("ip", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to add route: %w: %s", err, output)
	}

	return nil
}

// RemoveRoute removes a route to the specified destination.
func (p *LinuxPlatform) RemoveRoute(cidr string) error {
	cmd := exec.Command("ip", "route", "del", cidr)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to remove route: %w: %s", err, output)
	}

	return nil
}

// GetDefaultGateway returns the default gateway IP.
func (p *LinuxPlatform) GetDefaultGateway() (string, error) {
	cmd := exec.Command("ip", "route", "show", "default")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get default gateway: %w", err)
	}

	// Parse gateway from output
	// Example: default via 192.168.1.1 dev eth0 proto dhcp src 192.168.1.100
	re := regexp.MustCompile(`default via (\d+\.\d+\.\d+\.\d+)`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) < 2 {
		return "", fmt.Errorf("no default gateway found")
	}

	return matches[1], nil
}

// =============================================
// WireGuard Interface
// =============================================

// GetWireGuardInterface returns the WireGuard interface name.
func (p *LinuxPlatform) GetWireGuardInterface() string {
	return p.wgInterface
}

// GetWireGuardPeers returns the list of peer public keys.
func (p *LinuxPlatform) GetWireGuardPeers() ([]string, error) {
	cmd := exec.Command("wg", "show", p.wgInterface, "peers")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to get WireGuard peers: %w", err)
	}

	// Parse peer public keys
	lines := strings.Split(string(output), "\n")
	peers := make([]string, 0)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "peer:") {
			// Public key is the first field
			parts := strings.Fields(line)
			if len(parts) > 0 {
				peers = append(peers, parts[0])
			}
		}
	}

	return peers, nil
}

// =============================================
// Network Information
// =============================================

// GetPublicIP returns the public IP address of the host.
func (p *LinuxPlatform) GetPublicIP() (string, error) {
	// Use external service
	cmd := exec.Command("curl", "-s", "https://api.ipify.org")
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Fallback to other services
		cmd := exec.Command("curl", "-s", "https://ifconfig.me")
		output, err = cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("failed to get public IP: %w", err)
		}
	}

	ip := strings.TrimSpace(string(output))
	if _, err := netip.ParseAddr(ip); err != nil {
		return "", fmt.Errorf("invalid public IP: %s", ip)
	}

	return ip, nil
}

// GetMTU returns the MTU of the specified interface.
func (p *LinuxPlatform) GetMTU(interfaceName string) (int, error) {
	cmd := exec.Command("ip", "link", "show", interfaceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("failed to get MTU: %w", err)
	}

	// Parse MTU from output
	// Example: 3: eth0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500
	re := regexp.MustCompile(`mtu (\d+)`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) < 2 {
		return 0, fmt.Errorf("no MTU found for interface %s", interfaceName)
	}

	var mtu int
	fmt.Sscanf(matches[1], "%d", &mtu)
	return mtu, nil
}

// SetMTU sets the MTU of the specified interface.
func (p *LinuxPlatform) SetMTU(interfaceName string, mtu int) error {
	cmd := exec.Command("ip", "link", "set", interfaceName, "mtu", fmt.Sprintf("%d", mtu))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to set MTU: %w: %s", err, output)
	}

	return nil
}

// =============================================
// Process Management
// =============================================

// IsProcessRunning checks if a process with the given name is running.
func (p *LinuxPlatform) IsProcessRunning(name string) (bool, error) {
	cmd := exec.Command("pgrep", "-x", name)
	output, err := cmd.CombinedOutput()
	if err != nil {
		if strings.Contains(string(output), "no process found") {
			return false, nil
		}
		return false, err
	}

	return len(bytes.TrimSpace(output)) > 0, nil
}

// =============================================
// System Information
// =============================================

// GetHostname returns the system hostname.
func (p *LinuxPlatform) GetHostname() (string, error) {
	hostname, err := exec.Command("hostname").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get hostname: %w", err)
	}

	return strings.TrimSpace(string(hostname)), nil
}

// =============================================
// Logging
// =============================================

// Log writes a message to the system log.
func (p *LinuxPlatform) Log(level, message string) {
	// Use logger command to write to syslog
	cmd := exec.Command("logger", "-t", "sd-han", "-p", fmt.Sprintf("daemon.%s", level))
	cmd.Stdin = strings.NewReader(message)
	cmd.Run()
}

// PlatformType returns the platform type identifier.
func (p *LinuxPlatform) PlatformType() string {
	return "linux"
}
