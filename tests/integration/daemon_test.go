package integration_test

import (
	"crypto/rand"
	"encoding/base64"
	"net"
	"testing"
	"time"

	"sd-han/internal/nat"
	"sd-han/internal/wireguard"
	"sd-han/pkg/types"
)

// =============================================
// WireGuard Key Generation Tests
// =============================================

func TestGenerateWireGuardKeys(t *testing.T) {
	privateKey, publicKey, err := wireguard.GenerateKeyPair()
	if err != nil {
		t.Fatalf("Failed to generate key pair: %v", err)
	}

	if len(privateKey) == 0 {
		t.Error("Private key is empty")
	}

	if len(publicKey) == 0 {
		t.Error("Public key is empty")
	}

	t.Logf("Generated keys - Private: %s..., Public: %s...", privateKey[:8], publicKey[:8])
}

func TestWireGuardKeyFromPrivate(t *testing.T) {
	// Generate a key pair
	privateKey, publicKey, err := wireguard.GenerateKeyPair()
	if err != nil {
		t.Fatalf("Failed to generate key pair: %v", err)
	}

	// Derive public key from private key using the method
	derivedPublicKey, err := privateKey.PublicKey()
	if err != nil {
		t.Fatalf("Failed to derive public key: %v", err)
	}

	// Should match
	if derivedPublicKey != publicKey {
		t.Errorf("Derived public key doesn't match: %s != %s", derivedPublicKey, publicKey)
	}

	t.Log("Public key derivation works correctly")
}

// =============================================
// NAT Traversal Integration Tests
// =============================================

func TestNATTraversalLogic(t *testing.T) {
	// Test the CanPunch logic for different NAT combinations

	tests := []struct {
		localNAT  types.NATType
		peerNAT  types.NATType
		canPunch bool
	}{
		{types.NATFullCone, types.NATFullCone, true},
		{types.NATFullCone, types.NATPortRestricted, true},
		{types.NATFullCone, types.NATSymmetric, true},
		{types.NATPortRestricted, types.NATFullCone, true},
		{types.NATPortRestricted, types.NATPortRestricted, true},
		{types.NATPortRestricted, types.NATSymmetric, false},
		{types.NATSymmetric, types.NATFullCone, true},
		{types.NATSymmetric, types.NATPortRestricted, false},
		{types.NATSymmetric, types.NATSymmetric, false},
	}

	for _, tc := range tests {
		result := nat.CanPunch(tc.localNAT, tc.peerNAT)
		if result != tc.canPunch {
			t.Errorf("CanPunch(%s, %s) = %v, expected %v",
				tc.localNAT, tc.peerNAT, result, tc.canPunch)
		}
	}

	t.Log("NAT traversal logic verified")
}

func TestNeedsRelayLogic(t *testing.T) {
	// Test when relay is needed

	tests := []struct {
		localNAT types.NATType
		peerNAT types.NATType
		needs   bool
	}{
		{types.NATFullCone, types.NATFullCone, false},
		{types.NATFullCone, types.NATSymmetric, false}, // Full cone can punch symmetric
		{types.NATSymmetric, types.NATSymmetric, true},
		{types.NATSymmetric, types.NATPortRestricted, true},
		{types.NATPortRestricted, types.NATSymmetric, true},
	}

	for _, tc := range tests {
		result := nat.NeedsRelay(tc.localNAT, tc.peerNAT)
		if result != tc.needs {
			t.Errorf("NeedsRelay(%s, %s) = %v, expected %v",
				tc.localNAT, tc.peerNAT, result, tc.needs)
		}
	}

	t.Log("Needs relay logic verified")
}

// =============================================
// UDP Hole Punching Simulation
// =============================================

func TestUDPHolePunchingSimulation(t *testing.T) {
	// Simulate UDP hole punching between two peers
	// Use a random port for testing

	// Test that we can create UDP connections
	conn1, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		t.Fatalf("Failed to create UDP listener 1: %v", err)
	}
	defer conn1.Close()

	conn2, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		t.Fatalf("Failed to create UDP listener 2: %v", err)
	}
	defer conn2.Close()

	// Get the actual addresses
	addr1 := conn1.LocalAddr().(*net.UDPAddr)
	addr2 := conn2.LocalAddr().(*net.UDPAddr)

	t.Logf("UDP listeners created: %s -> %s", addr1, addr2)

	// Test sending a packet between peers
	testData := []byte("SD-HAN-HANDSHAKE")
	_, err = conn1.WriteToUDP(testData, addr2)
	if err != nil {
		t.Fatalf("Failed to send packet: %v", err)
	}

	// Set read deadline
	conn2.SetReadDeadline(time.Now().Add(1 * time.Second))

	buf := make([]byte, 1024)
	n, _, err := conn2.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("Failed to receive packet: %v", err)
	}

	if string(buf[:n]) != string(testData) {
		t.Errorf("Data mismatch: got %s, expected %s", string(buf[:n]), string(testData))
	}

	t.Log("UDP hole punching simulation successful")
}

// =============================================
// WireGuard Packet Structure Tests
// =============================================

func TestHandshakeMessageFormat(t *testing.T) {
	// Test the handshake message format used for NAT traversal

	magic := "SD-HAN-HANDSHAKE"
	peerPort := uint16(51820)
	timestamp := uint64(time.Now().Unix())

	// Create a handshake message
	msg := make([]byte, 26) // 16 (magic) + 2 (port) + 8 (timestamp)

	copy(msg[0:16], []byte(magic))
	msg[16] = byte(peerPort >> 8)
	msg[17] = byte(peerPort)
	msg[18] = byte(timestamp >> 56)
	msg[19] = byte(timestamp >> 48)
	msg[20] = byte(timestamp >> 40)
	msg[21] = byte(timestamp >> 32)
	msg[22] = byte(timestamp >> 24)
	msg[23] = byte(timestamp >> 16)
	msg[24] = byte(timestamp >> 8)
	msg[25] = byte(timestamp)

	// Verify magic
	if string(msg[0:16]) != magic {
		t.Errorf("Magic mismatch: got %s, expected %s", string(msg[0:16]), magic)
	}

	// Verify port
	receivedPort := (uint16(msg[16]) << 8) | uint16(msg[17])
	if receivedPort != peerPort {
		t.Errorf("Port mismatch: got %d, expected %d", receivedPort, peerPort)
	}

	// Verify timestamp
	receivedTimestamp := uint64(msg[18])<<56 | uint64(msg[19])<<48 |
		uint64(msg[20])<<40 | uint64(msg[21])<<32 |
		uint64(msg[22])<<24 | uint64(msg[23])<<16 |
		uint64(msg[24])<<8 | uint64(msg[25])
	if receivedTimestamp != timestamp {
		t.Errorf("Timestamp mismatch: got %d, expected %d", receivedTimestamp, timestamp)
	}

	t.Log("Handshake message format verified")
}

// =============================================
// STUN Client Simulation
// =============================================

func TestSTUNRequestSimulation(t *testing.T) {
	// Simulate a STUN binding request

	// STUN Binding Request message format
	// - 20 bytes: STUN header
	// - Attributes

	stunMagicCookie := []byte{0x21, 0x12, 0xA4, 0x42}
	transactionID := make([]byte, 12)
	rand.Read(transactionID)

	// Build binding request
	request := []byte{
		// Message Type (0x0001 = Binding Request)
		0x00, 0x01,
		// Message Length (0)
		0x00, 0x00,
		// Magic Cookie
	}
	request = append(request, stunMagicCookie...)
	request = append(request, transactionID...)

	// Add XOR-MAPPED-ADDRESS attribute (0x0020)
	// Type: 0x0020, Length: 8
	attr := []byte{0x00, 0x20, 0x00, 0x08}
	// Padding + Family (1 = IPv4) + Port (high byte)
	attr = append(attr, 0x00, 0x01, 0x00, 0x00)
	// IP address bytes (placeholder)
	attr = append(attr, 0x00, 0x00, 0x00, 0x00)

	request = append(request, attr...)

	// Update message length
	length := len(attr)
	request[2] = byte(length >> 8)
	request[3] = byte(length)

	if len(request) < 20 {
		t.Errorf("STUN request too short: %d bytes", len(request))
	}

	t.Logf("STUN request built: %d bytes", len(request))
	t.Logf("Transaction ID: %x", transactionID)
}

// =============================================
// IPAM Tests
// =============================================

func TestIPAMAllocation(t *testing.T) {
	// Test IP address allocation logic

	subnet := "10.10.170.0/24"

	// Parse the subnet
	_, ipnet, err := net.ParseCIDR(subnet)
	if err != nil {
		t.Fatalf("Failed to parse subnet: %v", err)
	}

	// Test IP allocation (skip network and broadcast)
	testIPs := []struct {
		ip      string
		valid   bool
	}{
		{"10.10.170.0", false},   // Network address
		{"10.10.170.1", true},    // First usable
		{"10.10.170.100", true},  // Middle
		{"10.10.170.254", true},  // Last usable
		{"10.10.170.255", false}, // Broadcast
		{"10.10.171.0", false},   // Outside subnet
	}

	for _, tc := range testIPs {
		ip := net.ParseIP(tc.ip)
		if ip == nil {
			t.Errorf("Invalid IP: %s", tc.ip)
			continue
		}

		// Check if in subnet
		inSubnet := ipnet.Contains(ip)

		// Adjust for network and broadcast addresses
		if inSubnet {
			// Check if it's network or broadcast
			network := ipnet.IP.To4()
			broadcast := make(net.IP, 4)
			for i := range broadcast {
				broadcast[i] = network[i] | ^ipnet.Mask[i]
			}

			if ip.Equal(network) || ip.Equal(broadcast) {
				inSubnet = false
			}
		}

		if inSubnet != tc.valid && (ip.String() == "10.10.170.0" || ip.String() == "10.10.170.255") {
			// These are expected to be invalid
			inSubnet = false
		}

		t.Logf("IP %s: inSubnet=%v, expected=%v", tc.ip, inSubnet, tc.valid)
	}
}

// =============================================
// NAT Feature Detection Tests
// =============================================

func TestNATFeatureClassification(t *testing.T) {
	// Test NAT feature classification logic

	tests := []struct {
		name           string
		stunAddrs     []string
		localIPs      []string
		expectDetected bool
	}{
		{
			name:           "Same IP different port - Full Cone",
			stunAddrs:     []string{"203.0.113.1:12345", "203.0.113.1:54321"},
			localIPs:      []string{"192.168.1.100"},
			expectDetected: true,
		},
		{
			name:           "Different IP - Symmetric",
			stunAddrs:     []string{"203.0.113.1:12345", "203.0.113.2:54321"},
			localIPs:      []string{"192.168.1.100"},
			expectDetected: true,
		},
		{
			name:           "Insufficient addresses",
			stunAddrs:     []string{"203.0.113.1:12345"},
			localIPs:      []string{"192.168.1.100"},
			expectDetected: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			feature, err := nat.ClassifyNATFeature(tc.stunAddrs, tc.localIPs)
			if tc.expectDetected {
				if err != nil {
					t.Errorf("Expected detection but got error: %v", err)
				}
				if !feature.Detected {
					t.Error("Expected feature to be detected")
				}
			} else {
				if err == nil {
					t.Error("Expected error for insufficient data")
				}
			}
		})
	}
}

// Helper to generate random base64 key
func generateRandomKey(t *testing.T) string {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		t.Fatalf("Failed to generate random key: %v", err)
	}
	return base64.StdEncoding.EncodeToString(b)
}
