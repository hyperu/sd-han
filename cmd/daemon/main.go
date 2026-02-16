// sd-han-daemon is the SD-HAN service daemon.
//
// This daemon manages the WireGuard tunnel, coordinates with the SD-HAN
// coordinator, handles NAT traversal, and exposes a UNIX socket API
// for the CLI tool.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sd-han/internal/config"
	"sd-han/internal/platform"
	"sd-han/pkg/socket"
	"sd-han/pkg/types"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	// Command line flags
	configPath := flag.String("config", "", "Path to configuration file")
	socketPath := flag.String("socket", "", "Path to UNIX control socket")
	dryRun := flag.Bool("dry-run", false, "Preview changes without applying")
	versionFlag := flag.Bool("version", false, "Show version information")
	flag.Parse()

	if *versionFlag {
		fmt.Printf("SD-HAN Daemon v%s (%s, %s)\n", version, commit, date)
		os.Exit(0)
	}

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load configuration: %v\n", err)
		os.Exit(1)
	}

	// Apply safety settings
	if *dryRun {
		cfg.Safety.DryRun = true
	}

	// Create platform interface
	linuxPlatform := platform.NewLinuxPlatform(cfg.WireGuard.Interface)

	// Create socket server
	srv := socket.NewServer(*socketPath)

	// Register handlers
	srv.RegisterHandler(socket.CmdGetStatus, handleGetStatus(cfg, linuxPlatform))
	srv.RegisterHandler(socket.CmdGetPeers, handleGetPeers)
	srv.RegisterHandler(socket.CmdGetConfig, handleGetConfig(cfg))

	// Start socket server
	if err := srv.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to start socket server: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("SD-HAN Daemon v%s started\n", version)
	fmt.Printf("Config: node_id=%s, alias_ip=%s\n", cfg.NodeID, cfg.AliasIP)

	// Handle shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		fmt.Println("\nShutting down...")
		cancel()
		srv.Stop()
	}()

	// Main loop - daemon runs until context is cancelled
	<-ctx.Done()
	fmt.Println("Daemon stopped")
}

// handleGetStatus returns the current daemon status.
func handleGetStatus(cfg *types.Config, p *platform.LinuxPlatform) socket.RequestHandler {
	return func(req *socket.Request) (*socket.Response, error) {
		// Get public IP if available
		var publicIP string
		if ip, err := p.GetPublicIP(); err == nil {
			publicIP = ip
		}

		payload := socket.StatusPayload{
			Running:   true,
			Connected: false, // TODO: Check actual connection status
			Peers:     0,     // TODO: Get from peer manager
			Uptime:    int64(time.Since(startTime).Seconds()),
			PublicIP:  publicIP,
		}

		payloadBytes, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal payload: %w", err)
		}

		return &socket.Response{
			Type:      socket.MsgTypeResponse,
			Command:   socket.CmdGetStatus,
			Success:   true,
			Payload:   payloadBytes,
			Timestamp: time.Now(),
		}, nil
	}
}

// handleGetPeers returns the list of peers.
func handleGetPeers(req *socket.Request) (*socket.Response, error) {
	// TODO: Get actual peer list from peer manager
	payload := socket.PeersPayload{
		Peers: []socket.PeerStatus{},
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal payload: %w", err)
	}

	return &socket.Response{
		Type:      socket.MsgTypeResponse,
		Command:   socket.CmdGetPeers,
		Success:   true,
		Payload:   payloadBytes,
		Timestamp: time.Now(),
	}, nil
}

// handleGetConfig returns the daemon configuration.
func handleGetConfig(cfg *types.Config) socket.RequestHandler {
	return func(req *socket.Request) (*socket.Response, error) {
		// Return non-sensitive config
		type PublicConfig struct {
			NodeID      string `json:"node_id"`
			AliasIP     string `json:"alias_ip"`
			Subnet      string `json:"subnet"`
			Coordinator string `json:"coordinator_url"`
		}

		payload := PublicConfig{
			NodeID:      cfg.NodeID,
			AliasIP:     cfg.AliasIP,
			Subnet:      cfg.Subnet,
			Coordinator: cfg.Coordinator.URL,
		}

		payloadBytes, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal payload: %w", err)
		}

		return &socket.Response{
			Type:      socket.MsgTypeResponse,
			Command:   socket.CmdGetConfig,
			Success:   true,
			Payload:   payloadBytes,
			Timestamp: time.Now(),
		}, nil
	}
}

var startTime = time.Now()
