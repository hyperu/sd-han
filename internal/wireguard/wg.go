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
	"strconv"
	"strings"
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
	config        TunnelConfig
	device        *Device
	conn          net.PacketConn
	wgProcess     *exec.Cmd // Track wireguard-go process for clean shutdown
	closed        bool
	userspaceMode bool // Determined at Start() and used consistently
	mu            sync.RWMutex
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

	// Determine mode once and store it
	t.userspaceMode = t.checkUserspaceMode()

	// Start in the determined mode
	if t.userspaceMode {
		return t.startUserspace()
	}

	return t.startKernel()
}

// checkUserspaceMode checks if wireguard-go binary is available.
func (t *Tunnel) checkUserspaceMode() bool {
	// Check for wireguard-go binary
	_, err := exec.LookPath("wireguard-go")
	return err == nil
}

// isUserspaceMode returns the cached userspace mode (determined at Start).
func (t *Tunnel) isUserspaceMode() bool {
	return t.userspaceMode
}

// startKernel starts the tunnel using kernel WireGuard.
func (t *Tunnel) startKernel() error {
	// Check if interface already exists
	exists, err := t.interfaceExists(t.config.InterfaceName)
	if err != nil {
		return fmt.Errorf("failed to check interface: %w", err)
	}

	if exists {
		// Interface already exists, just configure it
		return t.configureInterface()
	}

	// Create wg0.conf WITHOUT private key for security
	confPath := fmt.Sprintf("/etc/wireguard/%s.conf", t.config.InterfaceName)
	if err := t.writeConfigFileNoKey(confPath); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	// Bring up the interface using wg-quick
	cmd := exec.Command("wg-quick", "up", t.config.InterfaceName)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to bring up interface: %w: %s", err, output)
	}

	// Set the private key using wg command (not stored on disk)
	cmd = exec.Command("wg", "set", t.config.InterfaceName,
		"private-key", "/dev/stdin")
	cmd.Stdin = strings.NewReader(t.config.PrivateKey)
	if output, err := cmd.CombinedOutput(); err != nil {
		// If this fails, the interface still works but without the private key
		// This is a best-effort security measure
		return fmt.Errorf("failed to set private key: %w: %s", err, output)
	}

	return nil
}

// interfaceExists checks if a network interface exists.
func (t *Tunnel) interfaceExists(name string) (bool, error) {
	cmd := exec.Command("ip", "link", "show", name)
	err := cmd.Run()
	if err == nil {
		return true, nil
	}
	// Check if it's a "not found" error
	if exitErr, ok := err.(*exec.ExitError); ok {
		if exitErr.ExitCode() == 1 {
			return false, nil
		}
	}
	return false, err
}

// writeConfigFileNoKey writes the WireGuard configuration without the private key.
func (t *Tunnel) writeConfigFileNoKey(path string) error {
	conf := t.generateConfigNoKey()

	// Generate WireGuard INI format
	var lines []string
	lines = append(lines, "[Interface]")
	lines = append(lines, fmt.Sprintf("Address = %s", conf["Interface"].(map[string]interface{})["Address"]))
	if port, ok := conf["Interface"].(map[string]interface{})["ListenPort"].(int); ok && port > 0 {
		lines = append(lines, fmt.Sprintf("ListenPort = %d", port))
	}
	if mtu, ok := conf["Interface"].(map[string]interface{})["MTU"].(int); ok && mtu > 0 {
		lines = append(lines, fmt.Sprintf("MTU = %d", mtu))
	}

	peers := conf["Peer"].([]map[string]interface{})
	for _, peer := range peers {
		lines = append(lines, "")
		lines = append(lines, "[Peer]")
		lines = append(lines, fmt.Sprintf("PublicKey = %s", peer["PublicKey"]))
		if presharedKey, ok := peer["PresharedKey"].(string); ok && presharedKey != "" {
			lines = append(lines, fmt.Sprintf("PresharedKey = %s", presharedKey))
		}
		if allowedIPs, ok := peer["AllowedIPs"].(string); ok && allowedIPs != "" {
			lines = append(lines, fmt.Sprintf("AllowedIPs = %s", allowedIPs))
		}
		if endpoint, ok := peer["Endpoint"].(string); ok && endpoint != "" {
			lines = append(lines, fmt.Sprintf("Endpoint = %s", endpoint))
		}
		if persistentKeepalive, ok := peer["PersistentKeepalive"].(int); ok && persistentKeepalive > 0 {
			lines = append(lines, fmt.Sprintf("PersistentKeepalive = %d", persistentKeepalive))
		}
	}

	data := []byte(strings.Join(lines, "\n") + "\n")

	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	return os.WriteFile(path, data, 0600)
}

// generateConfigNoKey generates the WireGuard configuration without private key.
func (t *Tunnel) generateConfigNoKey() map[string]interface{} {
	conf := map[string]interface{}{
		"Interface": map[string]interface{}{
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

// startUserspace starts the tunnel using wireguard-go.
func (t *Tunnel) startUserspace() error {
	// Start wireguard-go as a subprocess
	cmd := exec.Command("wireguard-go", t.config.InterfaceName)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start wireguard-go: %w", err)
	}

	// Track the process for clean shutdown
	t.wgProcess = cmd

	// Give wireguard-go time to create the interface
	time.Sleep(2 * time.Second)

	// Configure the interface using wg command
	if err := t.configureInterface(); err != nil {
		// Cleanup: kill the wireguard-go process if configuration fails
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		t.wgProcess = nil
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
	// Set interface private key using stdin
	cmd := exec.Command("wg", "set", t.config.InterfaceName,
		"private-key", "/dev/stdin",
		"listen-port", fmt.Sprintf("%d", t.config.ListenPort))
	cmd.Stdin = strings.NewReader(t.config.PrivateKey)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to set private key: %w: %s", err, output)
	}

	// Set interface address (replace if already exists)
	// Skip if address already assigned - this is OK
	cmd = exec.Command("ip", "address", "replace", t.config.Address, "dev", t.config.InterfaceName)
	if output, err := cmd.CombinedOutput(); err != nil {
		// Check if it's "Address already assigned" - this is OK, skip it
		if !strings.Contains(string(output), "Address already assigned") {
			return fmt.Errorf("failed to set address: %w: %s", err, output)
		}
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
	// Create a temporary config file for wg addconf
	configContent := fmt.Sprintf(`[Peer]
PublicKey = %s
`, peer.PublicKey)

	if peer.Endpoint != "" {
		configContent += fmt.Sprintf("Endpoint = %s\n", peer.Endpoint)
	}
	if len(peer.AllowedIPs) > 0 {
		configContent += fmt.Sprintf("AllowedIPs = %s\n", joinStrings(peer.AllowedIPs))
	}
	if peer.PersistentKeepalive > 0 {
		configContent += fmt.Sprintf("PersistentKeepalive = %d\n", peer.PersistentKeepalive)
	}

	// Write to temp file
	tmpFile, err := os.CreateTemp("", "wg-peer-*.conf")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.WriteString(configContent); err != nil {
		tmpFile.Close()
		return fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()

	// Use wg addconf to add peer
	cmd := exec.Command("wg", "addconf", t.config.InterfaceName, tmpPath)
	if output, err := cmd.CombinedOutput(); err != nil {
		outputStr := string(output)
		// Check if peer already exists
		if strings.Contains(outputStr, "Key already exists") ||
		   strings.Contains(outputStr, "already exists") {
			return nil
		}
		return fmt.Errorf("failed to add peer: %w: %s", err, outputStr)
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
		// Gracefully stop the wireguard-go process
		if t.wgProcess != nil && t.wgProcess.Process != nil {
			// Send SIGTERM for graceful shutdown
			t.wgProcess.Process.Signal(os.Interrupt)
			// Wait for process to exit with timeout
			done := make(chan error, 1)
			go func() {
				done <- t.wgProcess.Wait()
			}()
			select {
			case <-time.After(5 * time.Second):
				// Process didn't exit gracefully, force kill
				t.wgProcess.Process.Kill()
				t.wgProcess.Wait()
			case <-done:
				// Process exited gracefully
			}
		}
		// Then delete the interface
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

// UpdatePeerEndpoint updates the endpoint for an existing peer.
func (t *Tunnel) UpdatePeerEndpoint(publicKey, endpoint string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Find and update peer in config
	for i, p := range t.config.Peers {
		if p.PublicKey == publicKey {
			t.config.Peers[i].Endpoint = endpoint
			break
		}
	}

	// Update via wg set
	cmd := exec.Command("wg", "set", t.config.InterfaceName, "peer", publicKey, "endpoint", endpoint)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to update endpoint: %w: %s", err, output)
	}

	return nil
}

// GetPeerHandshakeAge returns the age of the last handshake in seconds.
// Returns -1 if no handshake has occurred or peer doesn't exist.
func (t *Tunnel) GetPeerHandshakeAge(publicKey string) (int, error) {
	cmd := exec.Command("wg", "show", t.config.InterfaceName, "latest-handshakes")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return -1, fmt.Errorf("failed to get handshakes: %w", err)
	}

	// Parse output: format is "peer: age_in_seconds"
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == publicKey {
			age, err := strconv.Atoi(fields[1])
			if err != nil {
				return -1, err
			}
			return age, nil
		}
	}

	// No handshake found
	return -1, nil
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
