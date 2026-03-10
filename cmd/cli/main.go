// sdhan-cli is the command-line interface for SDHAN.
//
// This tool provides commands to interact with the SDHAN daemon,
// including status monitoring, peer management, and configuration.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"sd-han/pkg/socket"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	// Global flags
	socketPath := flag.String("socket", "", "Path to UNIX control socket")
	jsonOutput := flag.Bool("json", false, "Output in JSON format")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "SDHAN CLI v%s (%s, %s)\n\n", version, commit, date)
		fmt.Fprintf(os.Stderr, "Usage: %s [options] <command> [arguments]\n\n", os.Args[0])
		fmt.Fprintln(os.Stderr, "Commands:")
		fmt.Fprintln(os.Stderr, "  status      Show daemon status")
		fmt.Fprintln(os.Stderr, "  peers       List connected peers")
		fmt.Fprintln(os.Stderr, "  connect     Connect to a peer")
		fmt.Fprintln(os.Stderr, "  disconnect  Disconnect from a peer")
		fmt.Fprintln(os.Stderr, "  config      Show daemon configuration")
		fmt.Fprintln(os.Stderr, "  stats       Show traffic statistics")
		fmt.Fprintln(os.Stderr, "  nat         Show NAT type detection result")
		fmt.Fprintln(os.Stderr, "  detect-nat  Run NAT type detection")
		fmt.Fprintln(os.Stderr, "  version     Show version information")
		fmt.Fprintln(os.Stderr, "  help        Show this help message")
		fmt.Fprintln(os.Stderr, "\nOptions:")
		flag.PrintDefaults()
		fmt.Fprintln(os.Stderr, "\nExamples:")
		fmt.Fprintf(os.Stderr, "  %s status\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s peers\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s -json status\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s connect peer-node\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s nat\n", os.Args[0])
	}
	flag.Parse()

	// Get command
	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(1)
	}
	command := flag.Arg(0)

	// Create client
	client, err := socket.NewClient(*socketPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to connect to daemon: %v\n", err)
		os.Exit(1)
	}
	defer client.Close()

	// Execute command
	switch command {
	case "status":
		handleStatus(client, *jsonOutput)
	case "peers":
		handlePeers(client, *jsonOutput)
	case "config":
		handleConfig(client, *jsonOutput)
	case "stats":
		handleStats(client, *jsonOutput)
	case "nat":
		handleNAT(client, *jsonOutput)
	case "detect-nat":
		handleDetectNAT(client, *jsonOutput)
	case "version":
		handleVersion()
	case "help":
		flag.Usage()
	case "connect":
		handleConnect(client, flag.Args()[1:], *jsonOutput)
	case "disconnect":
		handleDisconnect(client, flag.Args()[1:], *jsonOutput)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", command)
		flag.Usage()
		os.Exit(1)
	}
}

// handleVersion shows version information.
func handleVersion() {
	fmt.Printf("SDHAN CLI v%s (%s, %s)\n", version, commit, date)
}

// handleStatus shows the daemon status.
func handleStatus(client *socket.Client, jsonOutput bool) {
	resp, err := client.SendRequest(socket.CmdGetStatus, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Request failed: %v\n", err)
		os.Exit(1)
	}

	if !resp.Success {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp.Error)
		os.Exit(1)
	}

	var payload socket.StatusPayload
	if err := json.Unmarshal(resp.Payload, &payload); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse response: %v\n", err)
		os.Exit(1)
	}

	if jsonOutput {
		printJSON(payload)
		return
	}

	fmt.Println("=== SDHAN Status ===")
	fmt.Printf("Version:    %s\n", payload.Version)
	fmt.Printf("Node ID:    %s\n", payload.NodeID)
	fmt.Printf("Alias IP:   %s\n", payload.AliasIP)
	fmt.Printf("Running:    %v\n", payload.Running)
	fmt.Printf("Connected:  %v\n", payload.Connected)
	fmt.Printf("Peers:      %d\n", payload.Peers)
	fmt.Printf("Uptime:     %s\n", formatDurationStr(payload.Uptime))
	if payload.PublicIP != "" {
		fmt.Printf("Public IP:  %s\n", payload.PublicIP)
	}
	if payload.Coordinator != "" {
		fmt.Printf("Coordinator: %s\n", payload.Coordinator)
	}
}

// handlePeers lists connected peers.
func handlePeers(client *socket.Client, jsonOutput bool) {
	resp, err := client.SendRequest(socket.CmdGetPeers, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Request failed: %v\n", err)
		os.Exit(1)
	}

	if !resp.Success {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp.Error)
		os.Exit(1)
	}

	var payload socket.PeersPayload
	if err := json.Unmarshal(resp.Payload, &payload); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse response: %v\n", err)
		os.Exit(1)
	}

	if jsonOutput {
		printJSON(payload)
		return
	}

	fmt.Println("=== Connected Peers ===")
	if len(payload.Peers) == 0 {
		fmt.Println("No peers connected")
		return
	}

	// Sort peers by status (connected first)
	sort.Slice(payload.Peers, func(i, j int) bool {
		statusOrder := map[string]int{
			"p2p": 0, "relay": 1, "cloud": 2, "pending": 3, "failed": 4,
		}
		orderI := statusOrder[payload.Peers[i].Status]
		orderJ := statusOrder[payload.Peers[j].Status]
		return orderI < orderJ
	})

	fmt.Printf("%-15s %-15s %-12s %-10s\n", "Node ID", "Alias IP", "Status", "Latency")
	fmt.Println(strings.Repeat("-", 55))
	for _, peer := range payload.Peers {
		latency := fmt.Sprintf("%dms", peer.Latency)
		if peer.Latency <= 0 {
			latency = "N/A"
		}
		fmt.Printf("%-15s %-15s %-12s %-10s\n",
			peer.NodeID, peer.AliasIP, peer.Status, latency)
	}
}

// handleConfig shows daemon configuration.
func handleConfig(client *socket.Client, jsonOutput bool) {
	resp, err := client.SendRequest(socket.CmdGetConfig, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Request failed: %v\n", err)
		os.Exit(1)
	}

	if !resp.Success {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp.Error)
		os.Exit(1)
	}

	var payload socket.ConfigPayload
	if err := json.Unmarshal(resp.Payload, &payload); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse response: %v\n", err)
		os.Exit(1)
	}

	if jsonOutput {
		printJSON(payload)
		return
	}

	fmt.Println("=== Daemon Configuration ===")
	fmt.Printf("Node ID:      %s\n", payload.NodeID)
	fmt.Printf("Alias IP:     %s\n", payload.AliasIP)
	fmt.Printf("Subnet:       %s\n", payload.Subnet)
	fmt.Printf("Coordinator:   %s\n", payload.Coordinator)
	fmt.Printf("Interface:    %s\n", payload.Interface)
	fmt.Printf("Listen Port:  %d\n", payload.ListenPort)
	fmt.Printf("NAT Enabled:  %v\n", payload.NATEnabled)
	fmt.Printf("MTU Mode:     %s\n", payload.MTUMode)
	fmt.Printf("MTU Value:    %d\n", payload.MTU)
}

// handleStats shows traffic statistics.
func handleStats(client *socket.Client, jsonOutput bool) {
	resp, err := client.SendRequest(socket.CmdGetStats, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Request failed: %v\n", err)
		os.Exit(1)
	}

	if !resp.Success {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp.Error)
		os.Exit(1)
	}

	var payload socket.StatsPayload
	if err := json.Unmarshal(resp.Payload, &payload); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse response: %v\n", err)
		os.Exit(1)
	}

	if jsonOutput {
		printJSON(payload)
		return
	}

	fmt.Println("=== Traffic Statistics ===")
	fmt.Printf("Uptime:       %s\n", formatDurationStr(payload.Uptime))
	fmt.Printf("Total Peers:  %d\n", payload.TotalPeers)
	fmt.Printf("Connected:    %d\n", payload.Connected)
	fmt.Printf("Pending:      %d\n", payload.Pending)
	fmt.Printf("Failed:       %d\n", payload.Failed)

	// Show WireGuard transfer stats if available
	if payload.WGTransfer != nil {
		fmt.Println("\nWireGuard Transfer:")
		if sent, ok := payload.WGTransfer["bytes_sent"]; ok {
			fmt.Printf("  Sent:     %s\n", formatBytes(sent))
		}
		if recv, ok := payload.WGTransfer["bytes_received"]; ok {
			fmt.Printf("  Received: %s\n", formatBytes(recv))
		}
	}
}

// handleNAT shows NAT type from daemon cache.
func handleNAT(client *socket.Client, jsonOutput bool) {
	// Use detect-nat command to get current NAT type
	resp, err := client.SendRequest("detect_nat", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "NAT detection request failed: %v\n", err)
		fmt.Println("Note: NAT detection requires STUN server access")
		return
	}

	if !resp.Success {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp.Error)
		return
	}

	var result socket.NATDetectionResult
	if err := json.Unmarshal(resp.Payload, &result); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse response: %v\n", err)
		return
	}

	if jsonOutput {
		printJSON(result)
		return
	}

	fmt.Println("=== NAT Information ===")
	fmt.Printf("NAT Type:    %s\n", result.NATType)
	fmt.Printf("Mapped IP:   %s\n", result.MappedIP)
	fmt.Printf("Mapped Port: %d\n", result.MappedPort)
	fmt.Printf("Hole Punch:  %v\n", result.CanPunch)

	// Show NAT capability explanation
	switch result.NATType {
	case "full_cone", "public":
		fmt.Println("\nThis NAT type supports hole punching well.")
		fmt.Println("P2P connections should work reliably.")
	case "port_restricted":
		fmt.Println("\nThis NAT type may support hole punching.")
		fmt.Println("P2P connections may work with some peers.")
	case "symmetric":
		fmt.Println("\nThis NAT type does not support hole punching.")
		fmt.Println("Connections will use relay mode.")
	}
}

// handleDetectNAT runs NAT type detection.
func handleDetectNAT(client *socket.Client, jsonOutput bool) {
	fmt.Println("Detecting NAT type...")
	fmt.Println("(This may take a few seconds)")

	resp, err := client.SendRequest("detect_nat", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Detection failed: %v\n", err)
		os.Exit(1)
	}

	if !resp.Success {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp.Error)
		os.Exit(1)
	}

	var result socket.NATDetectionResult
	if err := json.Unmarshal(resp.Payload, &result); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse response: %v\n", err)
		os.Exit(1)
	}

	if jsonOutput {
		printJSON(result)
		return
	}

	fmt.Println("\n=== NAT Detection Result ===")
	fmt.Printf("NAT Type:     %s\n", result.NATType)
	fmt.Printf("Mapped IP:    %s\n", result.MappedIP)
	fmt.Printf("Mapped Port:  %d\n", result.MappedPort)
	fmt.Printf("Can Punch:    %v\n", result.CanPunch)

	// Interpretation
	fmt.Println("\nInterpretation:")
	if result.CanPunch {
		fmt.Println("Your NAT type allows P2P connections through UDP hole punching.")
		fmt.Println("You should be able to connect directly to peers.")
	} else {
		fmt.Println("Your NAT type does not support hole punching.")
		fmt.Println("Connections will require a relay server.")
	}
}

// handleConnect connects to a peer.
func handleConnect(client *socket.Client, args []string, jsonOutput bool) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: %s connect <node-id>\n", os.Args[0])
		os.Exit(1)
	}

	nodeID := args[0]
	resp, err := client.SendRequest(socket.CmdConnectPeer, map[string]string{"node_id": nodeID})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Request failed: %v\n", err)
		os.Exit(1)
	}

	if !resp.Success {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp.Error)
		os.Exit(1)
	}

	fmt.Printf("Connecting to %s...\n", nodeID)
	fmt.Println("Use 'peers' command to check connection status.")
}

// handleDisconnect disconnects from a peer.
func handleDisconnect(client *socket.Client, args []string, jsonOutput bool) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: %s disconnect <node-id>\n", os.Args[0])
		os.Exit(1)
	}

	nodeID := args[0]
	resp, err := client.SendRequest(socket.CmdDisconnectPeer, map[string]string{"node_id": nodeID})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Request failed: %v\n", err)
		os.Exit(1)
	}

	if !resp.Success {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp.Error)
		os.Exit(1)
	}

	fmt.Printf("Disconnecting from %s...\n", nodeID)
}

func printJSON(v interface{}) {
	data, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(data))
}

// formatBytes formats bytes as human-readable.
func formatBytes(n uint64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	if n < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
	}
	return fmt.Sprintf("%.2f GiB", float64(n)/(1024*1024*1024))
}

// formatDurationStr formats duration in seconds to human-readable string.
func formatDurationStr(seconds int64) string {
	d := time.Duration(seconds) * time.Second
	if d < time.Minute {
		return fmt.Sprintf("%d seconds", seconds)
	}
	if d < time.Hour {
		mins := int(d.Minutes())
		secs := int(d.Seconds()) % 60
		return fmt.Sprintf("%d minutes %d seconds", mins, secs)
	}
	hours := int(d.Hours())
	mins := int(d.Minutes()) % 60
	return fmt.Sprintf("%d hours %d minutes", hours, mins)
}
