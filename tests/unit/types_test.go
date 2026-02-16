package types_test

import (
	"encoding/json"
	"testing"

	"sd-lan/pkg/types"
)

// =============================================
// Test Connection Status Enum
// =============================================

func TestConnectionStatus(t *testing.T) {
	testCases := []struct {
		status   types.ConnectionStatus
		expected string
	}{
		{types.StatusP2P, "p2p"},
		{types.StatusRelay, "relay"},
		{types.StatusCloud, "cloud"},
		{types.StatusFailed, "failed"},
		{types.StatusPending, "pending"},
	}

	for _, tc := range testCases {
		t.Run(tc.expected, func(t *testing.T) {
			if tc.status.String() != tc.expected {
				t.Errorf("Expected %s, got %s", tc.expected, tc.status.String())
			}
		})
	}
}

func TestConnectionStatusIsConnected(t *testing.T) {
	tests := []struct {
		status    types.ConnectionStatus
		connected bool
	}{
		{types.StatusP2P, true},
		{types.StatusRelay, true},
		{types.StatusCloud, true},
		{types.StatusFailed, false},
		{types.StatusPending, false},
	}

	for _, tc := range tests {
		t.Run(string(tc.status), func(t *testing.T) {
			if tc.status.IsConnected() != tc.connected {
				t.Errorf("Expected IsConnected() = %v for %s", tc.connected, tc.status)
			}
		})
	}
}

// =============================================
// Test NAT Type Enum
// =============================================

func TestNATType(t *testing.T) {
	testCases := []struct {
		natType types.NATType
		expected string
	}{
		{types.NATFullCone, "full_cone"},
		{types.NATPortRestricted, "port_restricted"},
		{types.NATSymmetric, "symmetric"},
		{types.NATPublic, "public"},
		{types.NATUnknown, "unknown"},
	}

	for _, tc := range testCases {
		t.Run(tc.expected, func(t *testing.T) {
			if tc.natType.String() != tc.expected {
				t.Errorf("Expected %s, got %s", tc.expected, tc.natType.String())
			}
		})
	}
}

func TestNATTypeCanPunch(t *testing.T) {
	tests := []struct {
		natType types.NATType
		canPunch bool
	}{
		{types.NATFullCone, true},
		{types.NATPortRestricted, true},
		{types.NATPublic, true},
		{types.NATSymmetric, false},
		{types.NATUnknown, false},
	}

	for _, tc := range tests {
		t.Run(string(tc.natType), func(t *testing.T) {
			if tc.natType.CanPunch() != tc.canPunch {
				t.Errorf("Expected CanPunch() = %v for %s", tc.canPunch, tc.natType)
			}
		})
	}
}

// =============================================
// Test Peer State Serialization
// =============================================

func TestPeerStateJSON(t *testing.T) {
	peer := types.PeerState{
		NodeID:       "test-node",
		AliasIP:      "10.10.170.1",
		PublicKey:    "abc123...",
		NATType:      types.NATFullCone,
		Status:       types.StatusP2P,
		LastSeen:     1234567890,
		Latency:      25,
		Reachable:    true,
	}

	// Serialize to JSON
	data, err := json.Marshal(peer)
	if err != nil {
		t.Fatalf("Failed to marshal peer: %v", err)
	}

	// Deserialize back
	var peer2 types.PeerState
	if err := json.Unmarshal(data, &peer2); err != nil {
		t.Fatalf("Failed to unmarshal peer: %v", err)
	}

	// Verify
	if peer2.NodeID != peer.NodeID {
		t.Errorf("NodeID mismatch: %s != %s", peer2.NodeID, peer.NodeID)
	}
	if peer2.AliasIP != peer.AliasIP {
		t.Errorf("AliasIP mismatch: %s != %s", peer2.AliasIP, peer.AliasIP)
	}
	if peer2.Status != peer.Status {
		t.Errorf("Status mismatch: %s != %s", peer2.Status, peer.Status)
	}
}

// =============================================
// Test Message Types
// =============================================

func TestCoordinatorMessages(t *testing.T) {
	// Test Register message
	registerMsg := types.CoordinatorMessage{
		Type:      types.MsgTypeRegister,
		NodeID:    "test-node",
		PublicKey: "publickey...",
		ListenPort: 51820,
		AliasIP:   "10.10.170.1",
	}

	data, err := json.Marshal(registerMsg)
	if err != nil {
		t.Fatalf("Failed to marshal register message: %v", err)
	}

	var msg types.CoordinatorMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("Failed to unmarshal: %v", err)
	}

	if msg.Type != types.MsgTypeRegister {
		t.Errorf("Expected type %s, got %s", types.MsgTypeRegister, msg.Type)
	}
	if msg.NodeID != "test-node" {
		t.Errorf("Expected node_id 'test-node', got '%s'", msg.NodeID)
	}
}

// =============================================
// Test Peer List Response
// =============================================

func TestPeerListResponse(t *testing.T) {
	resp := types.PeerListResponse{
		Type: "peer_list",
		Peers: []types.PeerInfo{
			{
				NodeID:    "node-a",
				AliasIP:   "10.10.170.1",
				PublicKey: "key-a...",
				NATType:   types.NATFullCone,
				Reachable: true,
			},
			{
				NodeID:    "node-b",
				AliasIP:   "10.10.170.2",
				PublicKey: "key-b...",
				NATType:   types.NATPortRestricted,
				Reachable: false,
			},
		},
	}

	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("Failed to marshal peer list: %v", err)
	}

	var resp2 types.PeerListResponse
	if err := json.Unmarshal(data, &resp2); err != nil {
		t.Fatalf("Failed to unmarshal: %v", err)
	}

	if len(resp2.Peers) != 2 {
		t.Errorf("Expected 2 peers, got %d", len(resp2.Peers))
	}

	if resp2.Peers[0].NodeID != "node-a" {
		t.Errorf("Expected first peer 'node-a', got '%s'", resp2.Peers[0].NodeID)
	}
}

// =============================================
// Test IP Address Validation
// =============================================

func TestIPValidation(t *testing.T) {
	testCases := []struct {
		ip      string
		subnet  string
		valid   bool
	}{
		{"10.10.170.1", "10.10.170.0/24", true},
		{"10.10.170.254", "10.10.170.0/24", true},
		{"10.10.170.0", "10.10.170.0/24", false},   // Network address
		{"192.168.1.1", "10.10.170.0/24", false},   // Not in subnet
		{"invalid", "10.10.170.0/24", false},
		{"", "10.10.170.0/24", false},
	}

	for _, tc := range testCases {
		t.Run(tc.ip, func(t *testing.T) {
			valid, err := types.ValidateAliasIP(tc.ip, tc.subnet)
			if (err == nil) != tc.valid {
				t.Errorf("ValidateAliasIP(%s, %s) = %v, expected %v", tc.ip, tc.subnet, valid, tc.valid)
			}
		})
	}
}

// =============================================
// Test TTL and Timeout Calculations
// =============================================

func TestTTLCalculations(t *testing.T) {
	tests := []struct {
		status      types.ConnectionStatus
		description string
		minSeconds  int
		maxSeconds  int
	}{
		{types.StatusP2P, "P2P", 1500, 2400},
		{types.StatusRelay, "Relay", 400, 800},
		{types.StatusCloud, "Cloud", 80, 160},
		{types.StatusFailed, "Failed", 40, 80},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			ttl := types.GetTTLForStatus(tc.status)
			ttlSeconds := int(ttl.Seconds())
			if ttlSeconds < tc.minSeconds || ttlSeconds > tc.maxSeconds {
				t.Errorf("TTL for %s = %d seconds, expected %d-%d",
					tc.status, ttlSeconds, tc.minSeconds, tc.maxSeconds)
			}
		})
	}
}

// =============================================
// Test WireGuard Key Format
// =============================================

func TestWireGuardKeyFormat(t *testing.T) {
	// Test WGKey IsValid method
	testCases := []struct {
		key      string
		valid    bool
	}{
		{"YWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWE=", true},  // 44 chars exactly, all 'a'
		{"too short", false},
		{"", false},
		{"abcd+efghijklmnopqrstuvwxyz0123456789abCD+efghijk", false}, // Invalid length
	}

	for _, tc := range testCases {
		t.Run(tc.key, func(t *testing.T) {
			key := types.WGKey(tc.key)
			if key.IsValid() != tc.valid {
				t.Errorf("WGKey(%s).IsValid() = %v, expected %v", tc.key, key.IsValid(), tc.valid)
			}
		})
	}
}

// =============================================
// Test Config Validation
// =============================================

func TestConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *types.Config
		wantErr bool
	}{
		{
			name: "valid config",
			cfg: &types.Config{
				NodeID:  "test-node",
				AliasIP: "10.10.170.1",
				Subnet:  "10.10.170.0/24",
				Coordinator: types.CoordinatorCfg{
					URL: "http://localhost:51821",
				},
				WireGuard: types.WireGuardCfg{
					ListenPort: 51820,
				},
				NAT: types.NATCfg{
					PunchCount:        10,
					KeepaliveInterval: 20,
				},
				MTU: types.MTUCfg{
					Mode: "auto",
				},
			},
			wantErr: false,
		},
		{
			name: "missing node_id",
			cfg: &types.Config{
				NodeID:  "",
				AliasIP: "10.10.170.1",
				Subnet:  "10.10.170.0/24",
			},
			wantErr: true,
		},
		{
			name: "missing alias_ip",
			cfg: &types.Config{
				NodeID:  "test-node",
				AliasIP: "",
				Subnet:  "10.10.170.0/24",
			},
			wantErr: true,
		},
		{
			name: "invalid port",
			cfg: &types.Config{
				NodeID:  "test-node",
				AliasIP: "10.10.170.1",
				Subnet:  "10.10.170.0/24",
				WireGuard: types.WireGuardCfg{
					ListenPort: 70000, // Invalid
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Errorf("Config.Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
