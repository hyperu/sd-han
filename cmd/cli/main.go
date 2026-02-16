// sd-han-cli is the command-line interface for SD-HAN.
//
// This tool provides commands to interact with the SD-HAN daemon,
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
		fmt.Fprintf(os.Stderr, "SD-HAN CLI v%s (%s, %s)\n\n", version, commit, date)
		fmt.Fprintf(os.Stderr, "Usage: %s [options] <command> [arguments]\n\n", os.Args[0])
		fmt.Fprintln(os.Stderr, "Commands:")
		fmt.Fprintln(os.Stderr, "  status      Show daemon status")
		fmt.Fprintln(os.Stderr, "  peers       List connected peers")
		fmt.Fprintln(os.Stderr, "  connect     Connect to a peer")
		fmt.Fprintln(os.Stderr, "  disconnect  Disconnect from a peer")
		fmt.Fprintln(os.Stderr, "  config      Show daemon configuration")
		fmt.Fprintln(os.Stderr, "  stats       Show traffic statistics")
		fmt.Fprintln(os.Stderr, "  nat         Show NAT type detection result")
		fmt.Fprintln(os.Stderr, "  version     Show version information")
		fmt.Fprintln(os.Stderr, "  help        Show this help message")
		fmt.Fprintln(os.Stderr, "\nOptions:")
		flag.PrintDefaults()
		fmt.Fprintln(os.Stderr, "\nExamples:")
		fmt.Fprintf(os.Stderr, "  %s status\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s peers\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s -json status\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s connect peer-node\n", os.Args[0])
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
	fmt.Printf("SD-HAN CLI v%s (%s, %s)\n", version, commit, date)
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

	fmt.Println("=== SD-HAN Status ===")
	fmt.Printf("Running:   %v\n", payload.Running)
	fmt.Printf("Connected: %v\n", payload.Connected)
	fmt.Printf("Peers:     %d\n", payload.Peers)
	fmt.Printf("Uptime:    %s\n", time.Duration(payload.Uptime)*time.Second)
	if payload.PublicIP != "" {
		fmt.Printf("Public IP: %s\n", payload.PublicIP)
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

	fmt.Printf("%-12s %-15s %-10s %-10s %s\n", "Node ID", "Alias IP", "Status", "Latency", "Traffic")
	fmt.Println(strings.Repeat("-", 60))
	for _, peer := range payload.Peers {
		traffic := formatTraffic(peer.BytesSent, peer.BytesRecv)
		fmt.Printf("%-12s %-15s %-10s %-10d %s\n",
			peer.NodeID, peer.AliasIP, peer.Status, peer.Latency, traffic)
	}
}

// formatTraffic formats traffic as human-readable.
func formatTraffic(sent, received uint64) string {
	sentStr := formatBytes(sent)
	recvStr := formatBytes(received)
	return fmt.Sprintf("↑%s ↓%s", sentStr, recvStr)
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

	var payload map[string]interface{}
	if err := json.Unmarshal(resp.Payload, &payload); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse response: %v\n", err)
		os.Exit(1)
	}

	if jsonOutput {
		printJSON(payload)
		return
	}

	fmt.Println("=== Daemon Configuration ===")
	for key, value := range payload {
		fmt.Printf("%-15s: %v\n", key, value)
	}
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

	var payload map[string]interface{}
	if err := json.Unmarshal(resp.Payload, &payload); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse response: %v\n", err)
		os.Exit(1)
	}

	if jsonOutput {
		printJSON(payload)
		return
	}

	fmt.Println("=== Traffic Statistics ===")
	totalSent := payload["total_bytes_sent"].(uint64)
	totalRecv := payload["total_bytes_received"].(uint64)
	fmt.Printf("Total Sent:     %s\n", formatBytes(totalSent))
	fmt.Printf("Total Received: %s\n", formatBytes(totalRecv))
}

// handleNAT shows NAT type detection result.
func handleNAT(client *socket.Client, jsonOutput bool) {
	fmt.Println("NAT type detection requires daemon support")
	fmt.Println("This feature will show the detected NAT type and traversal capability")
}

// handleConnect connects to a peer.
func handleConnect(client *socket.Client, args []string, jsonOutput bool) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: %s connect <node-id>\n", os.Args[0])
		os.Exit(1)
	}

	nodeID := args[0]
	resp, err := client.SendRequest(socket.CmdConnect, map[string]string{"node_id": nodeID})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Request failed: %v\n", err)
		os.Exit(1)
	}

	if !resp.Success {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp.Error)
		os.Exit(1)
	}

	fmt.Printf("Connecting to %s...\n", nodeID)
}

// handleDisconnect disconnects from a peer.
func handleDisconnect(client *socket.Client, args []string, jsonOutput bool) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: %s disconnect <node-id>\n", os.Args[0])
		os.Exit(1)
	}

	nodeID := args[0]
	resp, err := client.SendRequest(socket.CmdDisconnect, map[string]string{"node_id": nodeID})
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
