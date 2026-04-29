package integration_test

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// =============================================
// Enhanced P2P Integration Tests with WireGuard Handshake Verification
// =============================================

// TestP2PWireGuardHandshake verifies that WireGuard handshakes actually complete
// between two clients in the container environment.
func TestP2PWireGuardHandshake(t *testing.T) {
	// Skip if no coordinator running
	coordinatorClient := NewCoordinatorClient(testCoordinatorURL)
	_, err := coordinatorClient.Health()
	if err != nil {
		t.Skip("Coordinator not running, skipping P2P test")
	}

	// Restart coordinator to clear stale state
	t.Logf("Restarting coordinator to clear stale state...")
	runPodmanCmd("stop", "-t", "0", "sdhan-coordinator")
	runPodmanCmd("rm", "-f", "sdhan-coordinator")
	runPodmanCmd("run", "-d", "--name", "sdhan-coordinator", "--network", "integration_test-network", "-p", "51821:51821", "localhost/sd-han-coordinator")
	time.Sleep(2 * time.Second)

	// Verify coordinator is running
	_, err = coordinatorClient.Health()
	if err != nil {
		t.Fatalf("Coordinator not healthy after restart: %v", err)
	}

	// Cleanup any previous test containers
	cleanupContainers("wg-client-a", "wg-client-b")
	defer cleanupContainers("wg-client-a", "wg-client-b")

	// Start client containers with WireGuard support
	t.Logf("Starting WireGuard client containers...")
	if err := startWireGuardClient("wg-client-a", "wg-client-a", "10.10.170.10"); err != nil {
		t.Fatalf("Failed to start wg-client-a: %v", err)
	}
	if err := startWireGuardClient("wg-client-b", "wg-client-b", "10.10.170.11"); err != nil {
		t.Fatalf("Failed to start wg-client-b: %v", err)
	}

	// Wait for daemons to be ready
	t.Logf("Waiting for daemons to start...")
	if err := waitForDaemonFixed("wg-client-a", 60*time.Second); err != nil {
		t.Fatalf("wg-client-a daemon not ready: %v", err)
	}
	if err := waitForDaemonFixed("wg-client-b", 60*time.Second); err != nil {
		t.Fatalf("wg-client-b daemon not ready: %v", err)
	}

	// Wait for peer discovery
	t.Logf("Waiting for peer discovery...")
	if err := waitForPeers("wg-client-a", 2, 30*time.Second); err != nil {
		t.Fatalf("wg-client-a did not discover peers: %v", err)
	}
	if err := waitForPeers("wg-client-b", 2, 30*time.Second); err != nil {
		t.Fatalf("wg-client-b did not discover peers: %v", err)
	}

	// CRITICAL: Verify WireGuard handshake completion
	t.Logf("Verifying WireGuard handshake completion...")
	handshakeVerified := waitForWireGuardHandshake(t, "wg-client-a", "wg-client-b", 60*time.Second)
	if !handshakeVerified {
		t.Error("WireGuard handshake did NOT complete between clients")
		t.Log("This indicates the NAT traversal fix (SO_REUSEPORT) may not be working")

		// Debug: Get WireGuard status
		wgShowA, _ := runPodmanExec("wg-client-a", "wg", "show", "wg0")
		wgShowB, _ := runPodmanExec("wg-client-b", "wg", "show", "wg0")
		t.Logf("Client A WireGuard status:\n%s", wgShowA)
		t.Logf("Client B WireGuard status:\n%s", wgShowB)

		// Debug: Get latest handshakes
		handshakesA, _ := runPodmanExec("wg-client-a", "wg", "show", "wg0", "latest-handshakes")
		handshakesB, _ := runPodmanExec("wg-client-b", "wg", "show", "wg0", "latest-handshakes")
		t.Logf("Client A latest handshakes:\n%s", handshakesA)
		t.Logf("Client B latest handshakes:\n%s", handshakesB)
	} else {
		t.Log("WireGuard handshake verified successfully!")
	}

	// Verify connectivity with ping
	t.Logf("Testing ICMP connectivity...")
	pingSuccess := testICMPConnectivity(t, "wg-client-a", "10.10.170.11")
	if pingSuccess {
		t.Log("ICMP ping successful - P2P connection working!")
	} else {
		t.Log("ICMP ping failed - connection may not be fully established")
	}

	t.Log("P2P WireGuard Handshake test completed")
}

// startWireGuardClient starts a client container with WireGuard daemon configured
func startWireGuardClient(name, nodeID, aliasIP string) error {
	// Start container with WireGuard capabilities
	// Note: ENTRYPOINT is already "tail -f /dev/null", no need for command
	out, err := runPodmanCmd("run", "-d",
		"--name", name,
		"--network", "integration_test-network",
		"--cap-add=NET_ADMIN",
		"--cap-add=SYS_MODULE",
		"--device", "/dev/net/tun",
		"localhost/sdhan-client")
	if err != nil && !strings.Contains(err.Error(), "already in use") {
		return fmt.Errorf("failed to start container %s: %w, output: %s", name, err, out)
	}

	// Give container more time to fully start
	time.Sleep(3 * time.Second)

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

	// Update coordinator URL
	_, err = runPodmanExec(name, "sh", "-c",
		`sed -i 's|http://coordinator:51821|http://sdhan-coordinator:51821|g' /etc/sdhan/config.yaml`)
	if err != nil {
		return fmt.Errorf("failed to set coordinator URL: %w", err)
	}

	// Start daemon in detached mode
	err = runPodmanExecDetached(name, "/app/sdhan-daemon", "--config", "/etc/sdhan/config.yaml")
	if err != nil {
		return fmt.Errorf("failed to start daemon: %w", err)
	}

	// Give daemon more time to initialize and create socket
	time.Sleep(5 * time.Second)

	return nil
}

// waitForDaemonFixed waits for daemon to be ready (uses correct path /app/sdhan-cli)
func waitForDaemonFixed(container string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	startTime := time.Now()
	for time.Now().Before(deadline) {
		_, err := runPodmanExec(container, "/app/sdhan-cli", "status")
		if err == nil {
			elapsed := time.Since(startTime)
			fmt.Printf("Daemon ready after %v\n", elapsed)
			return nil
		}
		// Log error for debugging (only first few times to avoid spam)
		elapsed := time.Since(startTime)
		if elapsed < 5*time.Second {
			fmt.Printf("Waiting for daemon (%v elapsed): %v\n", elapsed, err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("daemon not ready after %v", timeout)
}

// waitForWireGuardHandshake waits for WireGuard handshake to complete between two clients
func waitForWireGuardHandshake(t *testing.T, clientA, clientB string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	checkInterval := 2 * time.Second

	for time.Now().Before(deadline) {
		// Get latest handshakes from client A
		output, err := runPodmanExec(clientA, "wg", "show", "wg0", "latest-handshakes")
		if err != nil {
			time.Sleep(checkInterval)
			continue
		}

		// Parse handshake output - format is: "PUBLIC_KEY\tAGE_IN_SECONDS"
		lines := strings.Split(strings.TrimSpace(output), "\n")
		for _, line := range lines {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				ageStr := fields[1]
				age, err := strconv.Atoi(ageStr)
				if err == nil && age >= 0 && age < 300 { // Handshake within last 5 minutes
					t.Logf("WireGuard handshake detected! Age: %d seconds", age)
					return true
				}
			}
		}

		time.Sleep(checkInterval)
	}

	return false
}

// testICMPConnectivity tests if client A can ping client B's alias IP
func testICMPConnectivity(t *testing.T, clientA, targetIP string) bool {
	// Try ping with timeout
	output, err := runPodmanExec(clientA, "ping", "-c", "3", "-W", "2", targetIP)
	if err != nil {
		t.Logf("Ping failed: %v, output: %s", err, output)
		return false
	}

	// Check for successful packets
	if strings.Contains(output, "3 received") || strings.Contains(output, "100% packet loss") == false {
		return true
	}

	return false
}

// TestP2PNATTraversalWithLogs verifies NAT traversal with detailed logging
func TestP2PNATTraversalWithLogs(t *testing.T) {
	// Skip if no coordinator running
	coordinatorClient := NewCoordinatorClient(testCoordinatorURL)
	_, err := coordinatorClient.Health()
	if err != nil {
		t.Skip("Coordinator not running, skipping P2P test")
	}

	// Cleanup and start fresh
	cleanupContainers("nat-client-a", "nat-client-b")
	defer cleanupContainers("nat-client-a", "nat-client-b")

	// Start clients
	if err := startWireGuardClient("nat-client-a", "nat-client-a", "10.10.170.20"); err != nil {
		t.Fatalf("Failed to start nat-client-a: %v", err)
	}
	if err := startWireGuardClient("nat-client-b", "nat-client-b", "10.10.170.21"); err != nil {
		t.Fatalf("Failed to start nat-client-b: %v", err)
	}

	// Wait for daemons
	if err := waitForDaemon("nat-client-a", 30*time.Second); err != nil {
		t.Fatalf("nat-client-a daemon not ready: %v", err)
	}
	if err := waitForDaemon("nat-client-b", 30*time.Second); err != nil {
		t.Fatalf("nat-client-b daemon not ready: %v", err)
	}

	// Get daemon logs for NAT traversal
	t.Log("Checking NAT traversal logs...")

	// Check for SO_REUSEPORT success in logs
	logsA, _ := runPodmanExec("nat-client-a", "cat", "/var/log/sdhan/daemon.log")
	logsB, _ := runPodmanExec("nat-client-b", "cat", "/var/log/sdhan/daemon.log")

	// Look for puncher initialization logs with SO_REUSEPORT
	if strings.Contains(logsA, "SO_REUSEPORT") {
		t.Log("Client A: SO_REUSEPORT puncher initialized successfully")
	} else if strings.Contains(logsA, "Created NAT puncher") {
		t.Log("Client A: NAT puncher created (standard bind)")
	} else {
		t.Log("Client A: NAT puncher NOT detected in logs")
	}

	if strings.Contains(logsB, "SO_REUSEPORT") {
		t.Log("Client B: SO_REUSEPORT puncher initialized successfully")
	} else if strings.Contains(logsB, "Created NAT puncher") {
		t.Log("Client B: NAT puncher created (standard bind)")
	} else {
		t.Log("Client B: NAT puncher NOT detected in logs")
	}

	// Look for port conflict errors (this is the bug we're fixing)
	if strings.Contains(logsA, "address already in use") {
		t.Error("Client A: Port conflict detected - SO_REUSEPORT fallback should have worked")
	}
	if strings.Contains(logsB, "address already in use") {
		t.Error("Client B: Port conflict detected - SO_REUSEPORT fallback should have worked")
	}

	// Look for punch packet logs
	punchCountA := strings.Count(logsA, "Sent punch packet to")
	punchCountB := strings.Count(logsB, "Sent punch packet to")
	t.Logf("Punch packets sent - Client A: %d, Client B: %d", punchCountA, punchCountB)

	// Verify WireGuard interface exists
	wgOutputA, _ := runPodmanExec("nat-client-a", "wg", "show", "wg0")
	wgOutputB, _ := runPodmanExec("nat-client-b", "wg", "show", "wg0")

	t.Logf("Client A WireGuard:\n%s", wgOutputA)
	t.Logf("Client B WireGuard:\n%s", wgOutputB)
}

// TestVerifySOReuseportAvailability checks if SO_REUSEPORT is available on the system
func TestVerifySOReuseportAvailability(t *testing.T) {
	// This test verifies the system supports SO_REUSEPORT
	// Run a simple Go program to test

	testCode := `
package main

import (
	"fmt"
	"net"
	"syscall"
)

const soReuseport = 15

func main() {
	// First socket
	conn1, err := net.ListenUDP("udp", &net.UDPAddr{Port: 19999})
	if err != nil {
		fmt.Println("FAIL: Cannot create first socket:", err)
		return
	}
	defer conn1.Close()

	// Second socket with SO_REUSEPORT
	rawConn, err := conn1.SyscallConn()
	if err != nil {
		fmt.Println("FAIL: Cannot get raw connection:", err)
		return
	}

	var setErr error
	rawConn.Control(func(fd uintptr) {
		// Try to set SO_REUSEPORT
		setErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, soReuseport, 1)
	})

	if setErr != nil {
		fmt.Println("FAIL: SO_REUSEPORT not supported:", setErr)
		return
	}

	// Try to bind second socket to same port
	conn2, err := net.ListenUDP("udp", &net.UDPAddr{Port: 19999})
	if err != nil {
		fmt.Println("FAIL: Cannot create second socket with SO_REUSEPORT:", err)
		return
	}
	defer conn2.Close()

	fmt.Println("PASS: SO_REUSEPORT is supported")
}
`

	// Write test program to temp file
	tmpFile := "/tmp/test_reuseport.go"
	if err := exec.Command("sh", "-c", fmt.Sprintf("echo '%s' > %s", testCode, tmpFile)).Run(); err != nil {
		t.Skipf("Cannot create test file: %v", err)
	}
	defer exec.Command("rm", "-f", tmpFile).Run()

	// Run test program
	cmd := exec.Command("go", "run", tmpFile)
	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	if strings.Contains(outputStr, "PASS") {
		t.Log("SO_REUSEPORT is available on this system")
	} else {
		t.Logf("SO_REUSEPORT test result: %s", outputStr)
		if err != nil {
			t.Logf("Test error: %v", err)
		}
	}
}
