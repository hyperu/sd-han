// Package types provides core data structures for SDHAN.
//
// This package defines the fundamental types used throughout the SDHAN system,
// including connection states, NAT types, peer information, and message formats
// for coordinator communication.
package types

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"time"
)

// =============================================
// Connection Status
// =============================================

// ConnectionStatus represents the connection state to a peer.
type ConnectionStatus string

const (
	// StatusP2P indicates direct peer-to-peer connection.
	StatusP2P ConnectionStatus = "p2p"
	// StatusRelay indicates connection via relay node.
	StatusRelay ConnectionStatus = "relay"
	// StatusCloud indicates connection via cloud relay.
	StatusCloud ConnectionStatus = "cloud"
	// StatusFailed indicates connection attempt failed.
	StatusFailed ConnectionStatus = "failed"
	// StatusPending indicates connection pending.
	StatusPending ConnectionStatus = "pending"
)

// String returns the string representation of the status.
func (s ConnectionStatus) String() string {
	return string(s)
}

// IsConnected returns true if the status indicates an active connection.
func (s ConnectionStatus) IsConnected() bool {
	return s == StatusP2P || s == StatusRelay || s == StatusCloud
}

// =============================================
// NAT Type
// =============================================

// NATType represents the type of NAT the node is behind.
type NATType string

const (
	// NATFullCone indicates full cone NAT (easiest to traverse).
	NATFullCone NATType = "full_cone"
	// NATPortRestricted indicates port-restricted cone NAT.
	NATPortRestricted NATType = "port_restricted"
	// NATSymmetric indicates symmetric NAT (hardest to traverse).
	NATSymmetric NATType = "symmetric"
	// NATPublic indicates public IP (no NAT).
	NATPublic NATType = "public"
	// NATPortForward indicates port forwarding is configured.
	NATPortForward NATType = "port_forward"
	// NATUnknown indicates NAT type is unknown.
	NATUnknown NATType = "unknown"
)

// String returns the string representation of the NAT type.
func (n NATType) String() string {
	return string(n)
}

// CanPunch returns true if UDP hole punching can succeed with this NAT type.
func (n NATType) CanPunch() bool {
	return n == NATFullCone || n == NATPortRestricted || n == NATPublic || n == NATPortForward
}

// =============================================
// Peer State
// =============================================

// PeerState represents the state of a peer node.
type PeerState struct {
	// NodeID is the unique identifier for the node.
	NodeID string `json:"node_id"`
	// AliasIP is the node's virtual LAN IP address.
	AliasIP string `json:"alias_ip"`
	// PublicKey is the WireGuard public key (truncated for display).
	PublicKey string `json:"public_key"`
	// NATType is the detected NAT type.
	NATType NATType `json:"nat_type"`
	// Status is the current connection status.
	Status ConnectionStatus `json:"status"`
	// LastSeen is the timestamp of the last heartbeat.
	LastSeen float64 `json:"last_seen"`
	// Latency is the measured latency in milliseconds.
	Latency int `json:"latency"`
	// Reachable indicates if the peer is currently reachable.
	Reachable bool `json:"reachable"`
	// Endpoint is the public IP:port for direct connection.
	Endpoint string `json:"endpoint,omitempty"`
	// Region is the geographic region of the node.
	Region string `json:"region,omitempty"`
	// BytesSent is the total bytes sent to this peer.
	BytesSent uint64 `json:"bytes_sent,omitempty"`
	// BytesReceived is the total bytes received from this peer.
	BytesReceived uint64 `json:"bytes_received,omitempty"`
}

// ValidateAliasIP validates that an IP is within the allowed subnet.
func ValidateAliasIP(ip string, subnet string) (bool, error) {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false, fmt.Errorf("invalid IP address: %w", err)
	}

	prefix, err := netip.ParsePrefix(subnet)
	if err != nil {
		return false, fmt.Errorf("invalid subnet: %w", err)
	}

	if !prefix.Contains(addr) {
		return false, fmt.Errorf("IP %s is not in subnet %s", ip, subnet)
	}

	// Check for network address
	networkAddr := prefix.Addr().String()
	if ip == networkAddr {
		return false, fmt.Errorf("IP %s is a reserved network address", ip)
	}

	return true, nil
}

// =============================================
// Coordinator Message Types
// =============================================

// MessageType represents the type of coordinator message.
type MessageType string

const (
	// MsgTypeRegister is sent by a node to register with the coordinator.
	MsgTypeRegister MessageType = "register"
	// MsgTypePeerList is sent by coordinator containing peer information.
	MsgTypePeerList MessageType = "peer_list"
	// MsgTypeHeartbeat is sent periodically to maintain registration.
	MsgTypeHeartbeat MessageType = "heartbeat"
	// MsgTypeTraversalRequest is sent to request NAT traversal assistance.
	MsgTypeTraversalRequest MessageType = "traversal_request"
	// MsgTypeTraversalResponse is sent in response to a traversal request.
	MsgTypeTraversalResponse MessageType = "traversal_response"
	// MsgTypeNodeJoined is broadcast when a new node joins.
	MsgTypeNodeJoined MessageType = "node_joined"
	// MsgTypeNodeLeft is broadcast when a node leaves.
	MsgTypeNodeLeft MessageType = "node_left"
	// MsgTypeError is sent when an error occurs.
	MsgTypeError MessageType = "error"
)

// CoordinatorMessage represents a message from/to the coordinator.
type CoordinatorMessage struct {
	Type        MessageType `json:"type"`
	NodeID      string     `json:"node_id,omitempty"`
	TargetNodeID string    `json:"target_node_id,omitempty"` // For traversal requests
	PublicKey   string     `json:"public_key,omitempty"`
	ListenPort  int        `json:"listen_port,omitempty"`
	AliasIP     string     `json:"alias_ip,omitempty"`
	Region      string     `json:"region,omitempty"`
	NATType     NATType    `json:"nat_type,omitempty"`
	Peers       []PeerInfo `json:"peers,omitempty"`
	Error       string     `json:"error,omitempty"`
}

// PeerInfo represents peer information sent by the coordinator.
type PeerInfo struct {
	NodeID     string  `json:"node_id"`
	PublicKey  string  `json:"public_key"`
	PublicIP   string  `json:"public_ip,omitempty"` // Public IP for P2P connections
	PublicPort int     `json:"public_port,omitempty"` // Public port for port forwarding
	AliasIP    string  `json:"alias_ip"`
	ListenPort int     `json:"listen_port"`
	Region     string  `json:"region,omitempty"`
	NATType    NATType `json:"nat_type"`
	Reachable  bool    `json:"reachable"`
	LastSeen   float64 `json:"last_seen"`
}

// PeerListResponse is the response containing a list of peers.
type PeerListResponse struct {
	Type  string    `json:"type"`
	Peers []PeerInfo `json:"peers"`
}

// MarshalJSON implements json.Marshaler for CoordinatorMessage.
func (m CoordinatorMessage) MarshalJSON() ([]byte, error) {
	type Alias CoordinatorMessage
	return json.Marshal(&struct {
		*Alias
	}{
		Alias: (*Alias)(&m),
	})
}

// =============================================
// Registration
// =============================================

// RegisterRequest is sent by a node to register with the coordinator.
type RegisterRequest struct {
	NodeID     string  `json:"node_id"`
	PublicKey  string  `json:"public_key"`
	AliasIP    string  `json:"alias_ip"`
	Port       int     `json:"listen_port"`
	Region     string  `json:"region,omitempty"`
	NATType    NATType `json:"nat_type,omitempty"`
	PublicIP   string  `json:"public_ip,omitempty"`
	PublicPort int     `json:"public_port,omitempty"`  // External port for port forwarding
}

// RegisterResponse is the response to a registration request.
type RegisterResponse struct {
	Status  string    `json:"status"`
	NodeID  string    `json:"node_id"`
	AliasIP string    `json:"alias_ip"`
	Peers  []PeerInfo `json:"peers"`
}

// =============================================
// Connection Cache
// =============================================

// ConnectionCacheEntry represents a cached connection state.
type ConnectionCacheEntry struct {
	// TargetIP is the peer's alias IP.
	TargetIP string `json:"target_ip"`
	// Status is the connection status.
	Status ConnectionStatus `json:"status"`
	// LastSuccess is the timestamp of the last successful connection.
	LastSuccess time.Time `json:"last_success"`
	// LastAttempt is the timestamp of the last connection attempt.
	LastAttempt time.Time `json:"last_attempt"`
	// RetryCount is the number of consecutive failures.
	RetryCount int `json:"retry_count"`
	// TTL is the time-to-live for this cache entry.
	TTL time.Duration `json:"ttl"`
}

// IsValid returns true if the cache entry is still valid.
func (c *ConnectionCacheEntry) IsValid() bool {
	if c.Status.IsConnected() {
		// Connected entries are valid for their TTL after last success
		return time.Since(c.LastSuccess) < c.TTL
	}
	// Failed entries are valid for 1 minute after last attempt
	return time.Since(c.LastAttempt) < time.Minute
}

// =============================================
// Configuration Types
// =============================================

// Config represents the main configuration structure.
type Config struct {
	NodeID      string         `yaml:"node_id"`
	AliasIP     string         `yaml:"alias_ip"`
	Subnet      string         `yaml:"subnet"`
	PublicIP    string         `yaml:"public_ip,omitempty"`  // External IP for port forwarding
	PublicPort  int            `yaml:"public_port,omitempty"` // External port for port forwarding
	Coordinator CoordinatorCfg `yaml:"coordinator"`
	WireGuard   WireGuardCfg   `yaml:"wireguard"`
	NAT         NATCfg         `yaml:"nat_traversal"`
	STUN        STUNCfg        `yaml:"stun"`
	MTU         MTUCfg        `yaml:"mtu"`
	Logging     LoggingCfg    `yaml:"logging"`
	Safety      SafetyCfg     `yaml:"safety"`
}

// CoordinatorCfg represents coordinator configuration.
type CoordinatorCfg struct {
	URL              string `yaml:"url"`
	HeartbeatInterval int   `yaml:"heartbeat_interval"`
}

// WireGuardCfg represents WireGuard configuration.
type WireGuardCfg struct {
	ListenPort int    `yaml:"listen_port"`
	Interface  string `yaml:"interface"`
}

// NATCfg represents NAT traversal configuration.
type NATCfg struct {
	Enabled           bool `yaml:"enabled"`
	PunchInterval     int  `yaml:"punch_interval"`
	PunchCount       int  `yaml:"punch_count"`
	KeepaliveInterval int  `yaml:"keepalive_interval"`
	AutoTraverseThresh int  `yaml:"auto_traverse_threshold"`
}

// STUNCfg represents STUN server configuration.
type STUNCfg struct {
	Servers []string `yaml:"servers"` // List of STUN servers
	Timeout int      `yaml:"timeout"` // Timeout in seconds
}

// GetServers returns the list of STUN servers, using defaults if empty.
func (s *STUNCfg) GetServers() []string {
	if len(s.Servers) == 0 {
		return []string{
			"stun.l.google.com:19302",
			"stun1.l.google.com:19302",
		}
	}
	return s.Servers
}

// GetTimeout returns the timeout in seconds, using default if not set.
func (s *STUNCfg) GetTimeout() int {
	if s.Timeout <= 0 {
		return 5
	}
	return s.Timeout
}

// MTUCfg represents MTU configuration.
type MTUCfg struct {
	Mode        string `yaml:"mode"`
	ManualMTU   int    `yaml:"manual_mtu"`
	NetworkType string `yaml:"network_type"`
}

// LoggingCfg represents logging configuration.
type LoggingCfg struct {
	Level      string `yaml:"level"`
	File       string `yaml:"file"`
	MaxSize    string `yaml:"max_size"`
	BackupCount int   `yaml:"backup_count"`
}

// SafetyCfg represents safety settings.
type SafetyCfg struct {
	DryRun              bool `yaml:"dry_run"`
	RollbackEnabled    bool `yaml:"rollback_enabled"`
	ConfirmDestructive bool `yaml:"confirm_destructive"`
}

// =============================================
// WireGuard Key Types
// =============================================

// WGKey represents a WireGuard key.
type WGKey string

// IsValid returns true if the key appears to be a valid WireGuard key.
func (k WGKey) IsValid() bool {
	if len(k) != 44 { // Base64 encoded Curve25519 key
		return false
	}
	// Check for valid base64 characters
	for _, c := range string(k) {
		if !((c >= 'A' && c <= 'Z') ||
			(c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') ||
			c == '+' || c == '/' || c == '=') {
			return false
		}
	}
	return true
}

// =============================================
// TTL Constants
// =============================================

const (
	// TTLConnected is the TTL for successful P2P connections.
	TTLConnected = 30 * time.Minute
	// TTLRelay is the TTL for relay connections.
	TTLRelay = 10 * time.Minute
	// TTLFailed is the TTL for failed connections before retry.
	TTLFailed = 1 * time.Minute
	// TTLCloud is the TTL for cloud relay connections.
	TTLCloud = 2 * time.Minute
)

// GetTTLForStatus returns the appropriate TTL for a connection status.
func GetTTLForStatus(status ConnectionStatus) time.Duration {
	switch status {
	case StatusP2P:
		return TTLConnected
	case StatusRelay:
		return TTLRelay
	case StatusCloud:
		return TTLCloud
	case StatusFailed:
		return TTLFailed
	default:
		return TTLFailed
	}
}

// Validate checks that the configuration is valid.
func (c *Config) Validate() error {
	// Validate node ID
	if c.NodeID == "" {
		return fmt.Errorf("node_id is required")
	}

	// Validate alias IP
	if c.AliasIP == "" {
		return fmt.Errorf("alias_ip is required")
	}

	// Validate alias IP is in subnet
	valid, err := ValidateAliasIP(c.AliasIP, c.Subnet)
	if err != nil {
		return fmt.Errorf("alias_ip validation failed: %w", err)
	}
	if !valid {
		return fmt.Errorf("alias_ip %s is not in subnet %s", c.AliasIP, c.Subnet)
	}

	// Validate coordinator URL
	if c.Coordinator.URL == "" {
		return fmt.Errorf("coordinator.url is required")
	}

	// Validate WireGuard port
	if c.WireGuard.ListenPort < 1 || c.WireGuard.ListenPort > 65535 {
		return fmt.Errorf("wireguard.listen_port must be between 1 and 65535")
	}

	// Validate NAT configuration
	if c.NAT.PunchCount < 1 {
		return fmt.Errorf("nat_traversal.punch_count must be at least 1")
	}

	if c.NAT.KeepaliveInterval < 1 {
		return fmt.Errorf("nat_traversal.keepalive_interval must be at least 1")
	}

	// Validate MTU mode
	validModes := map[string]bool{
		"auto":        true,
		"conservative": true,
		"standard":    true,
		"manual":      true,
	}
	if !validModes[c.MTU.Mode] {
		return fmt.Errorf("mtu.mode must be one of: auto, conservative, standard, manual")
	}

	if c.MTU.Mode == "manual" && c.MTU.ManualMTU < 576 {
		return fmt.Errorf("mtu.manual_mtu must be at least 576")
	}

	return nil
}
