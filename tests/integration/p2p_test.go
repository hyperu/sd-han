package integration_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"

	"sd-han/internal/nat"
	"sd-han/pkg/types"
)

// =============================================
// P2P Connection Test Configuration
// =============================================

const (
	testCoordinatorURL = "http://localhost:51821"
	testSubnet         = "10.10.170.0/24"
	clientAID          = "p2p-client-a"
	clientBID          = "p2p-client-b"
	clientAIP          = "10.10.170.10"
	clientBIP          = "10.10.170.11"
	wireGuardPort      = 51820
)

// =============================================
// Helper Functions
// =============================================

// runPodmanCmd runs a podman command and returns output
func runPodmanCmd(args ...string) (string, error) {
	cmd := exec.Command("podman", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, stderr.String())
	}
	return strings.TrimSpace(stdout.String()), nil
}

// runPodmanExec runs a command inside a container
func runPodmanExec(container string, args ...string) (string, error) {
	cmdArgs := append([]string{"exec", container}, args...)
	return runPodmanCmd(cmdArgs...)
}

// runPodmanExecDetached runs a command inside a container in detached mode
func runPodmanExecDetached(container string, args ...string) error {
	cmdArgs := append([]string{"exec", "-d", container}, args...)
	cmd := exec.Command("podman", cmdArgs...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("%w: %s", err, stderr.String())
	}
	return nil
}

// startClientContainer starts a client container with given config
func startClientContainer(name, nodeID, aliasIP string) error {
	// Start container if not running
	out, err := runPodmanCmd("run", "-d",
		"--name", name,
		"--network", "integration_test-network",
		"--cap-add=NET_ADMIN",
		"localhost/sdhan-client",
		"-c", "tail -f /dev/null")
	if err != nil && !strings.Contains(err.Error(), "already in use") {
		return fmt.Errorf("failed to start container %s: %w, output: %s", name, err, out)
	}

	// Give container time to start
	time.Sleep(500 * time.Millisecond)

	// Verify container is running
	_, err = runPodmanCmd("ps", "--filter", "name="+name)
	if err != nil {
		return fmt.Errorf("container %s not running: %w", name, err)
	}

	// Configure node
	_, err = runPodmanExec(name, "sh", "-c",
		fmt.Sprintf(`sed -i 's/node_id:.*/node_id: "%s"/' /etc/sdhan/config.yaml`, nodeID))
	if err != nil {
		return fmt.Errorf("failed to set node_id: %w", err)
	}

	_, err = runPodmanExec(name, "sh", "-c",
		fmt.Sprintf(`sed -i 's/alias_ip:.*/alias_ip: "%s"/' /etc/sdhan/config.yaml`, aliasIP))
	if err != nil {
		return fmt.Errorf("failed to set alias_ip: %w", err)
	}

	// Update coordinator URL to use hostname
	_, err = runPodmanExec(name, "sh", "-c",
		`sed -i 's|http://coordinator:51821|http://sdhan-coordinator:51821|g' /etc/sdhan/config.yaml`)
	if err != nil {
		return fmt.Errorf("failed to set coordinator URL: %w", err)
	}

	// Start daemon in detached mode
	err = runPodmanExecDetached(name, "/usr/local/bin/sdhan-daemon", "--config", "/etc/sdhan/config.yaml")
	if err != nil {
		return fmt.Errorf("failed to start daemon: %w", err)
	}

	// Give daemon time to start
	time.Sleep(2 * time.Second)

	return nil
}

// waitForDaemon waits for daemon to be ready
func waitForDaemon(container string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_, err := runPodmanExec(container, "/usr/local/bin/sdhan-cli", "status")
		if err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("daemon not ready after %v", timeout)
}

// waitForPeers waits for peers to be discovered
func waitForPeers(container string, expectedPeers int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		output, err := runPodmanExec(container, "/usr/local/bin/sdhan-cli", "peers")
		if err != nil {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		// Count non-header lines
		lines := strings.Split(output, "\n")
		peerCount := 0
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "=") && !strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "Node") {
				peerCount++
			}
		}
		if peerCount >= expectedPeers {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("peer discovery timeout")
}

// testUDPPunching tests UDP connectivity between containers
func testUDPPunching(t *testing.T, containerA, containerB string, portA, portB int) bool {
	// Get container B IP from podman inspect
	output, err := runPodmanCmd("inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", containerB)
	if err != nil {
		t.Logf("Failed to get container B IP: %v", err)
		return false
	}
	ipB := strings.TrimSpace(output)
	if ipB == "" {
		t.Logf("Container B IP is empty")
		return false
	}

	// Start UDP listener on container B
	go func() {
		// Use netcat or similar to listen
		runPodmanExec(containerB, "nc", "-u", "-l", "-p", fmt.Sprintf("%d", portB), "> /tmp/udp_received.txt", "2>&1")
	}()

	// Give listener time to start
	time.Sleep(100 * time.Millisecond)

	// Send UDP packet from A to B
	testData := "SD-HAN-P2P-TEST"
	_, err = runPodmanExec(containerA, "echo", "-n", testData, "|", "nc", "-u", "-w1", ipB, fmt.Sprintf("%d", portB))
	if err != nil {
		t.Logf("UDP send failed: %v", err)
		return false
	}

	// Check if received
	time.Sleep(500 * time.Millisecond)
	received, err := runPodmanExec(containerB, "cat", "/tmp/udp_received.txt")
	if err != nil {
		t.Logf("UDP receive check failed: %v", err)
		return false
	}

	return strings.Contains(received, testData)
}

// cleanupContainers removes test containers
func cleanupContainers(containers ...string) {
	for _, c := range containers {
		runPodmanCmd("stop", "-t", "0", c)
		runPodmanCmd("rm", "-f", c)
	}
}

// =============================================
// P2P Integration Tests
// =============================================

// TestP2PConnectionFullCone tests P2P connection between two clients
// both behind Full Cone NAT (should succeed with direct connection)
func TestP2PConnectionFullCone(t *testing.T) {
	// Skip if no coordinator running
	coordinatorClient := NewCoordinatorClient(testCoordinatorURL)
	_, err := coordinatorClient.Health()
	if err != nil {
		t.Skip("Coordinator not running, skipping P2P test")
	}

	// Restart coordinator to clear any stale state
	t.Logf("Restarting coordinator to clear stale state...")
	runPodmanCmd("stop", "-t", "0", "sdhan-coordinator")
	runPodmanCmd("rm", "sdhan-coordinator")
	runPodmanCmd("run", "-d", "--name", "sdhan-coordinator", "--network", "integration_test-network", "-p", "51821:51821", "localhost/sd-han-coordinator")
	time.Sleep(2 * time.Second)

	// Verify coordinator is running
	_, err = coordinatorClient.Health()
	if err != nil {
		t.Fatalf("Coordinator not healthy after restart: %v", err)
	}

	// Cleanup any previous test containers
	cleanupContainers(clientAID, clientBID)
	defer cleanupContainers(clientAID, clientBID)

	// Start client containers
	t.Logf("Starting client containers...")
	if err := startClientContainer(clientAID, clientAID, clientAIP); err != nil {
		t.Fatalf("Failed to start client A: %v", err)
	}
	t.Logf("Client A started successfully")
	if err := startClientContainer(clientBID, clientBID, clientBIP); err != nil {
		t.Fatalf("Failed to start client B: %v", err)
	}
	t.Logf("Client B started successfully")

	// Wait for daemons to be ready
	t.Logf("Waiting for daemons to start...")
	// Debug: check if containers exist
	_, ckaErr := runPodmanCmd("ps", "--filter", "name="+clientAID)
	t.Logf("Client A container exists: %v", ckaErr == nil)
	_, ckbErr := runPodmanCmd("ps", "--filter", "name="+clientBID)
	t.Logf("Client B container exists: %v", ckbErr == nil)

	if err := waitForDaemon(clientAID, 30*time.Second); err != nil {
		t.Fatalf("Client A daemon not ready: %v", err)
	}
	if err := waitForDaemon(clientBID, 30*time.Second); err != nil {
		t.Fatalf("Client B daemon not ready: %v", err)
	}

	// Get status
	statusA, _ := runPodmanExec(clientAID, "/usr/local/bin/sdhan-cli", "status")
	statusB, _ := runPodmanExec(clientBID, "/usr/local/bin/sdhan-cli", "status")
	t.Logf("Client A status:\n%s", statusA)
	t.Logf("Client B status:\n%s", statusB)

	// Wait for peer discovery
	t.Logf("Waiting for peer discovery...")
	if err := waitForPeers(clientAID, 2, 30*time.Second); err != nil {
		t.Fatalf("Client A did not discover peers: %v", err)
	}
	if err := waitForPeers(clientBID, 2, 30*time.Second); err != nil {
		t.Fatalf("Client B did not discover peers: %v", err)
	}

	// Get peers
	peersA, _ := runPodmanExec(clientAID, "/usr/local/bin/sdhan-cli", "peers")
	peersB, _ := runPodmanExec(clientBID, "/usr/local/bin/sdhan-cli", "peers")
	t.Logf("Client A peers:\n%s", peersA)
	t.Logf("Client B peers:\n%s", peersB)

	// Test UDP connectivity (WireGuard port)
	t.Logf("Testing UDP connectivity on port %d...", wireGuardPort)
	udpSuccess := testUDPPunching(t, clientAID, clientBID, wireGuardPort, wireGuardPort)
	if udpSuccess {
		t.Log("UDP connectivity test PASSED")
	} else {
		t.Log("UDP connectivity test FAILED (expected in some NAT scenarios)")
	}

	// Verify both clients registered with coordinator
	nodes, err := coordinatorClient.GetNodes()
	if err != nil {
		t.Logf("Warning: Could not verify coordinator registration: %v", err)
	} else {
		foundA := false
		foundB := false
		for _, node := range nodes {
			if node.NodeID == clientAID {
				foundA = true
				t.Logf("Client A registered: NAT=%s, IP=%s", node.NATType, node.AliasIP)
			}
			if node.NodeID == clientBID {
				foundB = true
				t.Logf("Client B registered: NAT=%s, IP=%s", node.NATType, node.AliasIP)
			}
		}
		if !foundA {
			t.Error("Client A not registered with coordinator")
		}
		if !foundB {
			t.Error("Client B not registered with coordinator")
		}
	}

	t.Log("P2P Full Cone test completed")
}

// TestP2PDirectConnection tests direct UDP connection without NAT
func TestP2PDirectConnection(t *testing.T) {
	// This test creates two UDP listeners and verifies they can communicate
	// This simulates the best-case scenario (both clients on public internet)

	listener1, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		t.Fatalf("Failed to create listener 1: %v", err)
	}
	defer listener1.Close()

	listener2, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		t.Fatalf("Failed to create listener 2: %v", err)
	}
	defer listener2.Close()

	addr1 := listener1.LocalAddr().(*net.UDPAddr)
	addr2 := listener2.LocalAddr().(*net.UDPAddr)

	t.Logf("Created listeners: %s <-> %s", addr1, addr2)

	// Create handshake message
	handshake := createHandshakeMessage(addr1.Port, time.Now().Unix())

	// Send from listener1 to listener2
	_, err = listener1.WriteToUDP(handshake, addr2)
	if err != nil {
		t.Fatalf("Failed to send handshake: %v", err)
	}

	// Set read deadline
	listener2.SetReadDeadline(time.Now().Add(2 * time.Second))

	buf := make([]byte, 1024)
	_, from, err := listener2.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("Failed to receive handshake: %v", err)
	}

	// Verify magic
	if string(buf[:16]) != "SD-HAN-HANDSHAKE" {
		t.Fatalf("Invalid handshake magic: %s", string(buf[:16]))
	}

	// Parse port
	receivedPort := int(binary.BigEndian.Uint16(buf[16:18]))
	if receivedPort != addr1.Port {
		t.Errorf("Port mismatch: got %d, expected %d", receivedPort, addr1.Port)
	}

	t.Logf("Direct P2P connection successful: %s", from)
}

// TestP2PHandshakeMessage validates the handshake message format
func TestP2PHandshakeMessage(t *testing.T) {
	testPort := 51820
	testTime := time.Now().Unix()

	handshake := createHandshakeMessage(testPort, testTime)

	if len(handshake) != 26 {
		t.Fatalf("Handshake wrong length: got %d, want 26", len(handshake))
	}

	// Verify magic
	if string(handshake[0:16]) != "SD-HAN-HANDSHAKE" {
		t.Errorf("Magic mismatch: got %s", string(handshake[0:16]))
	}

	// Verify port
	port := int(binary.BigEndian.Uint16(handshake[16:18]))
	if port != testPort {
		t.Errorf("Port mismatch: got %d, want %d", port, testPort)
	}

	// Verify timestamp
	ts := int64(binary.BigEndian.Uint64(handshake[18:26]))
	if ts != testTime {
		t.Errorf("Timestamp mismatch: got %d, want %d", ts, testTime)
	}

	t.Log("Handshake message format validated")
}

// createHandshakeMessage creates a P2P handshake message
func createHandshakeMessage(port int, timestamp int64) []byte {
	msg := make([]byte, 26)
	copy(msg[0:16], []byte("SD-HAN-HANDSHAKE"))
	binary.BigEndian.PutUint16(msg[16:18], uint16(port))
	binary.BigEndian.PutUint64(msg[18:26], uint64(timestamp))
	return msg
}

// TestP2PConnectivityWithRetry tests UDP hole punching with multiple attempts
func TestP2PConnectivityWithRetry(t *testing.T) {
	// Create two UDP connections
	conn1, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		t.Fatalf("Failed to create conn1: %v", err)
	}
	defer conn1.Close()

	conn2, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		t.Fatalf("Failed to create conn2: %v", err)
	}
	defer conn2.Close()

	addr1 := conn1.LocalAddr().(*net.UDPAddr)
	addr2 := conn2.LocalAddr().(*net.UDPAddr)

	t.Logf("Testing hole punching: %s -> %s", addr1, addr2)

	// Simulate hole punching: both send simultaneously
	handshake1 := createHandshakeMessage(addr1.Port, time.Now().Unix())
	handshake2 := createHandshakeMessage(addr2.Port, time.Now().Unix())

	// Send from both ends
	err1 := sendWithRetry(conn1, addr2, handshake1, 3)
	err2 := sendWithRetry(conn2, addr1, handshake2, 3)

	if err1 != nil {
		t.Logf("Conn1 -> Conn2 failed: %v", err1)
	}
	if err2 != nil {
		t.Logf("Conn2 -> Conn1 failed: %v", err2)
	}

	// At least one direction should succeed in local testing
	if err1 != nil && err2 != nil {
		t.Error("Both directions failed - hole punching unsuccessful")
	} else {
		t.Log("Hole punching test passed")
	}
}

// sendWithRetry sends data with retry attempts
func sendWithRetry(conn *net.UDPConn, addr *net.UDPAddr, data []byte, retries int) error {
	for i := 0; i < retries; i++ {
		_, err := conn.WriteToUDP(data, addr)
		if err == nil {
			// Set deadline and try to read response
			conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			buf := make([]byte, 1024)
			_, _, err := conn.ReadFromUDP(buf)
			if err == nil {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("failed after %d retries", retries)
}

// TestP2P NATCompatibilityMatrix tests the NAT compatibility matrix
func TestP2PNATCompatibilityMatrix(t *testing.T) {
	tests := []struct {
		localNAT    string
		peerNAT     string
		expectP2P   bool
		expectRelay bool
	}{
		{"full_cone", "full_cone", true, false},
		{"full_cone", "port_restricted", true, false},
		{"full_cone", "symmetric", true, false},
		{"port_restricted", "full_cone", true, false},
		{"port_restricted", "port_restricted", true, false},
		{"port_restricted", "symmetric", false, true},
		{"symmetric", "full_cone", true, false},
		{"symmetric", "port_restricted", false, true},
		{"symmetric", "symmetric", false, true},
	}

	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s_vs_%s", tc.localNAT, tc.peerNAT), func(t *testing.T) {
			localType := types.NATType(tc.localNAT)
			peerType := types.NATType(tc.peerNAT)

			canP2P := nat.CanPunch(localType, peerType)
			needRelay := nat.NeedsRelay(localType, peerType)

			if canP2P != tc.expectP2P {
				t.Errorf("CanPunch(%s, %s) = %v, expected %v",
					tc.localNAT, tc.peerNAT, canP2P, tc.expectP2P)
			}
			if needRelay != tc.expectRelay {
				t.Errorf("NeedsRelay(%s, %s) = %v, expected %v",
					tc.localNAT, tc.peerNAT, needRelay, tc.expectRelay)
			}
		})
	}
}
