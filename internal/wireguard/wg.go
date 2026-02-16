// Package wireguard provides WireGuard tunnel management.
//
// This package manages the WireGuard interface using the userspace
// implementation (wireguard-go) for cross-platform compatibility.
package wireguard

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// Device represents a WireGuard device state.
type Device struct {
	Name      string
	Interface InterfaceConfig
	Peers     []PeerConfig
}

// InterfaceConfig represents the WireGuard interface configuration.
type InterfaceConfig struct {
	PrivateKey string
	Address    string
	ListenPort int
	MTU        int
}

// PeerConfig represents a WireGuard peer configuration.
type PeerConfig struct {
	PublicKey          string
	Endpoint           string
	AllowedIPs         []string
	PersistentKeepalive int
}

// TunnelConfig contains the configuration for creating a WireGuard tunnel.
type TunnelConfig struct {
	InterfaceName string
	PrivateKey    string
	Address       string
	ListenPort    int
	MTU           int
	Peers         []PeerConfig
}

// Tunnel represents a WireGuard tunnel instance.
type Tunnel struct {
	config    TunnelConfig
	device    *Device
	conn      net.PacketConn
	closed    bool
	mu        sync.RWMutex
}

// NewTunnel creates a new WireGuard tunnel instance.
func NewTunnel(config TunnelConfig) *Tunnel {
	return &Tunnel{
		config: config,
		device: &Device{
			Name:      config.InterfaceName,
			Interface: InterfaceConfig{
				PrivateKey: config.PrivateKey,
				Address:    config.Address,
				ListenPort: config.ListenPort,
				MTU:        config.MTU,
			},
			Peers: config.Peers,
		},
	}
}

// Start starts the WireGuard tunnel.
// For userspace mode, this would use wireguard-go.
// For kernel mode, this uses wg-quick or wg commands.
func (t *Tunnel) Start() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.closed {
		return fmt.Errorf("tunnel is closed")
	}

	// Check if we're using userspace or kernel mode
	if t.isUserspaceMode() {
		return t.startUserspace()
	}

	return t.startKernel()
}

// isUserspaceMode checks if we should use userspace WireGuard.
func (t *Tunnel) isUserspaceMode() bool {
	// Check for wireguard-go binary
	_, err := exec.LookPath("wireguard-go")
	return err == nil
}

// startKernel starts the tunnel using kernel WireGuard.
func (t *Tunnel) startKernel() error {
	// Create wg0.conf
	confPath := fmt.Sprintf("/etc/wireguard/%s.conf", t.config.InterfaceName)
	if err := t.writeConfigFile(confPath); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	// Bring up the interface
	cmd := exec.Command("wg-quick", "up", t.config.InterfaceName)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to bring up interface: %w: %s", err, output)
	}

	return nil
}

// startUserspace starts the tunnel using wireguard-go.
func (t *Tunnel) startUserspace() error {
	// Start wireguard-go as a subprocess
	cmd := exec.Command("wireguard-go", t.config.InterfaceName)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to start wireguard-go: %w: %s", err, output)
	}

	// Give wireguard-go time to create the interface
	time.Sleep(2 * time.Second)

	// Configure the interface using wg command
	if err := t.configureInterface(); err != nil {
		return fmt.Errorf("failed to configure interface: %w", err)
	}

	return nil
}

// writeConfigFile writes the WireGuard configuration to a file.
func (t *Tunnel) writeConfigFile(path string) error {
	conf := t.generateConfig()
	data, err := json.MarshalIndent(conf, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	return os.WriteFile(path, data, 0600)
}

// generateConfig generates the WireGuard configuration.
func (t *Tunnel) generateConfig() map[string]interface{} {
	conf := map[string]interface{}{
		"Interface": map[string]interface{}{
			"PrivateKey": t.config.PrivateKey,
			"Address":    t.config.Address,
			"ListenPort": t.config.ListenPort,
			"MTU":        t.config.MTU,
		},
		"Peer": []map[string]interface{}{},
	}

	peers := make([]map[string]interface{}, len(t.config.Peers))
	for i, peer := range t.config.Peers {
		peers[i] = map[string]interface{}{
			"PublicKey":           peer.PublicKey,
			"Endpoint":            peer.Endpoint,
			"AllowedIPs":          peer.AllowedIPs,
			"PersistentKeepalive": peer.PersistentKeepalive,
		}
	}
	conf["Peer"] = peers

	return conf
}

// configureInterface configures the WireGuard interface using wg command.
func (t *Tunnel) configureInterface() error {
	// Set interface private key
	cmd := exec.Command("wg", "set", t.config.InterfaceName,
		"private-key", t.config.PrivateKey,
		"listen-port", fmt.Sprintf("%d", t.config.ListenPort))
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to set private key: %w: %s", err, output)
	}

	// Set interface address
	cmd = exec.Command("ip", "address", "add", t.config.Address, "dev", t.config.InterfaceName)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to set address: %w: %s", err, output)
	}

	// Set MTU
	if t.config.MTU > 0 {
		cmd = exec.Command("ip", "link", "set", "mtu", fmt.Sprintf("%d", t.config.MTU), "dev", t.config.InterfaceName)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("failed to set MTU: %w: %s", err, output)
		}
	}

	// Bring up the interface
	cmd = exec.Command("ip", "link", "set", "up", "dev", t.config.InterfaceName)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to bring up interface: %w: %s", err, output)
	}

	// Add peers
	for _, peer := range t.config.Peers {
		if err := t.addPeer(peer); err != nil {
			return err
		}
	}

	return nil
}

// addPeer adds a peer to the WireGuard interface.
func (t *Tunnel) addPeer(peer PeerConfig) error {
	args := []string{"set", t.config.InterfaceName, "peer", peer.PublicKey}
	if peer.Endpoint != "" {
		args = append(args, "endpoint", peer.Endpoint)
	}
	if len(peer.AllowedIPs) > 0 {
		args = append(args, "allowedips", joinStrings(peer.AllowedIPs))
	}
	if peer.PersistentKeepalive > 0 {
		args = append(args, "persistent-keepalive", fmt.Sprintf("%d", peer.PersistentKeepalive))
	}

	cmd := exec.Command("wg", args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to add peer: %w: %s", err, output)
	}

	return nil
}

// Stop stops the WireGuard tunnel.
func (t *Tunnel) Stop() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.closed {
		return nil
	}

	// Close packet conn if open
	if t.conn != nil {
		t.conn.Close()
	}

	// Bring down the interface
	if t.isUserspaceMode() {
		cmd := exec.Command("ip", "link", "del", t.config.InterfaceName)
		cmd.Run()
	} else {
		cmd := exec.Command("wg-quick", "down", t.config.InterfaceName)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("failed to bring down interface: %w: %s", err, output)
		}
	}

	t.closed = true
	return nil
}

// AddPeer adds a new peer to the tunnel.
func (t *Tunnel) AddPeer(peer PeerConfig) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.closed {
		return fmt.Errorf("tunnel is closed")
	}

	t.config.Peers = append(t.config.Peers, peer)

	if !t.isUserspaceMode() {
		return t.addPeer(peer)
	}

	return nil
}

// RemovePeer removes a peer from the tunnel.
func (t *Tunnel) RemovePeer(publicKey string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Remove from config
	for i, p := range t.config.Peers {
		if p.PublicKey == publicKey {
			t.config.Peers = append(t.config.Peers[:i], t.config.Peers[i+1:]...)
			break
		}
	}

	// Remove from interface
	cmd := exec.Command("wg", "set", t.config.InterfaceName, "remove", publicKey)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to remove peer: %w: %s", err, output)
	}

	return nil
}

// GetPeers returns the list of peers.
func (t *Tunnel) GetPeers() []PeerConfig {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.config.Peers
}

// GetStats returns statistics about the tunnel.
func (t *Tunnel) GetStats() (map[string]uint64, error) {
	cmd := exec.Command("wg", "show", t.config.InterfaceName, "transfer")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to get stats: %w", err)
	}

	stats := parseTransferStats(string(output))
	return stats, nil
}

// parseTransferStats parses the wg show transfer output.
func parseTransferStats(output string) map[string]uint64 {
	stats := make(map[string]uint64)
	// Parse lines like: peer: transfer: 123.45 KiB received, 67.89 KiB sent
	// Implementation would parse this format
	return stats
}

// GetEndpoint returns the local endpoint (IP:port) for the tunnel.
func (t *Tunnel) GetEndpoint() (string, error) {
	cmd := exec.Command("wg", "show", t.config.InterfaceName, "endpoints")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get endpoint: %w", err)
	}

	// Parse endpoint from output
	// Format: peer: endpoint
	return parseEndpoint(string(output))
}

// parseEndpoint parses the endpoint from wg show output.
func parseEndpoint(output string) (string, error) {
	// Simplified parsing - real implementation would parse properly
	return "", nil
}

// GetDevice returns the current device configuration.
func (t *Tunnel) GetDevice() *Device {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.device
}

// IsRunning returns whether the tunnel is running.
func (t *Tunnel) IsRunning() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return !t.closed
}

func joinStrings(ss []string) string {
	result := ""
	for i, s := range ss {
		if i > 0 {
			result += ", "
		}
		result += s
	}
	return result
}
