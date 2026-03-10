// sdhan-daemon is the SDHAN service daemon.
//
// This daemon manages the WireGuard tunnel, coordinates with the SDHAN
// coordinator, handles NAT traversal, and exposes a UNIX socket API
// for the CLI tool.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"sd-han/internal/config"
	"sd-han/internal/daemon"
	"sd-han/internal/mtu"
	"sd-han/internal/nat"
	"sd-han/internal/platform"
	"sd-han/internal/route"
	"sd-han/internal/wireguard"
	"sd-han/pkg/logger"
	"sd-han/pkg/socket"
	"sd-han/pkg/types"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

// Daemon holds all the daemon components.
type Daemon struct {
	cfg         *types.Config
	platform    platform.Platform
	wgTunnel    *wireguard.Tunnel
	coordinator *daemon.CoordinatorClient
	peerManager *daemon.PeerManager
	puncher     *nat.Puncher
	mtuManager  *mtu.Manager
	routeMgr    *route.Manager
	socketSrv   *socket.Server
	log         *logger.Logger
	ctx         context.Context
	cancel      context.CancelFunc
	startTime   time.Time
	natType     types.NATType
}

func main() {
	// Command line flags
	configPath := flag.String("config", "", "Path to configuration file")
	socketPath := flag.String("socket", "", "Path to UNIX control socket")
	dryRun := flag.Bool("dry-run", false, "Preview changes without applying")
	versionFlag := flag.Bool("version", false, "Show version information")
	flag.Parse()

	if *versionFlag {
		fmt.Printf("SDHAN Daemon v%s (%s, %s)\n", version, commit, date)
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

	// Create daemon
	d, err := NewDaemon(cfg, *socketPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create daemon: %v\n", err)
		os.Exit(1)
	}

	// Start daemon
	if err := d.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to start daemon: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("SDHAN Daemon v%s started\n", version)
	fmt.Printf("Node ID: %s, Alias IP: %s\n", cfg.NodeID, cfg.AliasIP)
	fmt.Printf("Coordinator: %s\n", cfg.Coordinator.URL)

	// Wait for shutdown
	d.WaitForShutdown()

	fmt.Println("Daemon stopped")
}

// NewDaemon creates a new daemon instance.
func NewDaemon(cfg *types.Config, socketPath string) (*Daemon, error) {
	ctx, cancel := context.WithCancel(context.Background())

	// Get default logger
	log := logger.Default()
	log.SetLevel(logger.LevelInfo)

	// Create platform interface
	p := platform.NewPlatform(cfg.WireGuard.Interface)

	// Initialize platform (configure interface)
	if err := p.ConfigureWireGuard(); err != nil {
		log.Warn("Failed to configure WireGuard: %v", err)
	}

	// Create WireGuard tunnel config
	wgConfig := wireguard.TunnelConfig{
		InterfaceName: cfg.WireGuard.Interface,
		Address:       cfg.AliasIP,
		ListenPort:    cfg.WireGuard.ListenPort,
		MTU:           cfg.MTU.ManualMTU,
	}

	// Generate WireGuard keys
	privateKey, publicKey, err := wireguard.GenerateKeyPair()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to generate WireGuard keys: %w", err)
	}
	wgConfig.PrivateKey = privateKey.String()

	// Create WireGuard tunnel
	wgTunnel := wireguard.NewTunnel(wgConfig)

	// Create MTU manager
	mtuConfig := mtu.FromConfig(cfg.MTU)
	mtuManager := mtu.NewManager(cfg.WireGuard.Interface, mtuConfig)

	// Create route manager
	routeMgr := route.NewManager(cfg.WireGuard.Interface)

	// Create NAT puncher (listen on port 0 = any available port)
	puncher, err := nat.NewPuncher(0)
	if err != nil {
		log.Warn("Failed to create NAT puncher: %v", err)
		puncher = nil
	}

	// Create peer manager
	pmConfig := daemon.PeerManagerConfig{
		MaxRetries:        3,
		RetryBaseDelay:    1 * time.Second,
		MaxRetryDelay:     30 * time.Second,
		ConnectionTimeout: 10 * time.Second,
		KeepaliveInterval: time.Duration(cfg.NAT.KeepaliveInterval) * time.Second,
		AutoReconnect:     true,
		PreferP2P:         cfg.NAT.Enabled,
	}
	peerManager := daemon.NewPeerManager(wgTunnel, puncher, pmConfig)

	// Create coordinator client
	coordClient := daemon.NewCoordinatorClient(
		cfg.Coordinator.URL,
		cfg.NodeID,
		publicKey.String(),
		cfg.AliasIP,
		cfg.WireGuard.ListenPort,
	)

	// Get public IP and port - use config if specified (for port forwarding), otherwise detect via STUN
	if cfg.PublicIP != "" {
		log.Info("Using configured public IP: %s (port forwarding mode)", cfg.PublicIP)
		coordClient.SetPublicIP(cfg.PublicIP)
	} else {
		// Get public IP from STUN and set on coordinator
		stunServer, err := nat.NewSTUNServer("stun.l.google.com:19302")
		if err == nil {
			if publicIP, err := stunServer.GetPublicIP(); err == nil {
				coordClient.SetPublicIP(publicIP)
			}
			stunServer.Close()
		}
	}

	// Set public port if configured (for port forwarding)
	if cfg.PublicPort > 0 {
		log.Info("Using configured public port: %d (port forwarding mode)", cfg.PublicPort)
		coordClient.SetPublicPort(cfg.PublicPort)
	} else {
		// Use listen port as public port if not specified
		coordClient.SetPublicPort(cfg.WireGuard.ListenPort)
	}

	// Create socket server
	if socketPath == "" {
		socketPath = "/var/run/sdhand/sdhan.sock"
	}
	srv := socket.NewServer(socketPath)

	d := &Daemon{
		cfg:         cfg,
		platform:    p,
		wgTunnel:    wgTunnel,
		coordinator: coordClient,
		peerManager: peerManager,
		puncher:     puncher,
		mtuManager:  mtuManager,
		routeMgr:    routeMgr,
		socketSrv:   srv,
		log:         log,
		ctx:         ctx,
		cancel:      cancel,
		startTime:   time.Now(),
	}

	// Register socket handlers
	d.registerSocketHandlers()

	return d, nil
}

// detectNATType detects the NAT type for this node.
func (d *Daemon) detectNATType() types.NATType {
	d.log.Debug("Starting NAT type detection...")
	stunServer, err := nat.NewSTUNServer("stun.l.google.com:19302")
	if err != nil {
		d.log.Warn("Failed to create STUN server: %v", err)
		return types.NATUnknown
	}
	defer stunServer.Close()

	natType, err := stunServer.DetectNATType()
	if err != nil {
		d.log.Warn("Failed to detect NAT type: %v", err)
		return types.NATUnknown
	}

	d.log.Info("Detected NAT type: %s", natType)
	return natType
}

// Start starts the daemon.
func (d *Daemon) Start() error {
	// Configure platform (IP forwarding, firewall)
	if err := d.configurePlatform(); err != nil {
		return fmt.Errorf("failed to configure platform: %w", err)
	}

	// Start WireGuard tunnel
	if err := d.wgTunnel.Start(); err != nil {
		return fmt.Errorf("failed to start WireGuard tunnel: %w", err)
	}

	// Configure routes
	wgRoute := route.Route{
		Destination: d.cfg.Subnet,
		Interface:   d.cfg.WireGuard.Interface,
	}
	if _, err := d.routeMgr.AddRoute(wgRoute); err != nil {
		d.log.Warn("Failed to add route: %v", err)
	}

	// Configure MTU
	mtuVal, err := d.mtuManager.CalculateMTU()
	if err != nil {
		d.log.Warn("Failed to calculate MTU: %v", err)
	} else {
		if err := d.mtuManager.SetMTU(mtuVal); err != nil {
			d.log.Warn("Failed to set MTU: %v", err)
		}
	}

	// Register with coordinator with retry
	ctx := context.Background()
	d.log.Info("SDHAN Daemon v%s starting", version)
	d.natType = d.detectNATType()

	// Retry registration up to 5 times with exponential backoff
	var coordErr error
	for attempt := 1; attempt <= 5; attempt++ {
		_, coordErr = d.coordinator.Register(ctx, d.natType)
		if coordErr == nil {
			d.log.Info("Registered with coordinator")
			break
		}
		d.log.Warn("Registration attempt %d/5 failed: %v", attempt, coordErr)
		if attempt < 5 {
			backoff := time.Duration(attempt*5) * time.Second
			d.log.Info("Retrying in %v...", backoff)
			time.Sleep(backoff)
		}
	}
	if coordErr != nil {
		d.log.Error("Failed to register with coordinator after 5 attempts: %v", coordErr)
		d.log.Warn("Daemon will continue running but cannot sync peers")
	}

	// Start background tasks
	go d.heartbeatLoop()
	go d.peerSyncLoop()
	go d.punchKeepaliveLoop()

	// Start socket server
	if err := d.socketSrv.Start(); err != nil {
		return fmt.Errorf("failed to start socket server: %w", err)
	}

	return nil
}

// configurePlatform configures platform-specific settings.
func (d *Daemon) configurePlatform() error {
	// Enable IP forwarding
	if err := d.platform.EnableIPForwarding(); err != nil {
		d.log.Warn("Failed to enable IP forwarding: %v", err)
	}

	// Configure NAT
	if err := d.platform.ConfigureNAT(); err != nil {
		d.log.Warn("Failed to configure NAT: %v", err)
	}

	// Setup firewall
	if err := d.platform.SetupFirewall(); err != nil {
		d.log.Warn("Failed to setup firewall: %v", err)
	}

	return nil
}

// heartbeatLoop sends periodic heartbeats to the coordinator.
func (d *Daemon) heartbeatLoop() {
	interval := time.Duration(d.cfg.Coordinator.HeartbeatInterval) * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			if err := d.coordinator.Heartbeat(ctx); err != nil {
				d.log.Warn("Heartbeat failed: %v", err)
			}
			cancel()
		case <-d.ctx.Done():
			return
		}
	}
}

// peerSyncLoop periodically syncs peer list from coordinator.
func (d *Daemon) peerSyncLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			peers, err := d.coordinator.GetPeers(ctx)
			if err != nil {
				d.log.Warn("Failed to sync peers: %v", err)
				cancel()
				continue
			}
			cancel()

			// Update peer manager
			d.peerManager.UpdatePeers(peers)

			d.log.Info("Syncing %d peers to WireGuard", len(peers))

			for _, peer := range peers {
				// Skip self
				if peer.NodeID == d.cfg.NodeID {
					continue
				}

				// Try direct UDP connection
				endpoint := ""
				if peer.PublicIP != "" && peer.ListenPort > 0 {
					endpoint = fmt.Sprintf("%s:%d", peer.PublicIP, peer.ListenPort)
					d.log.Info("Trying direct UDP to peer %s at %s", peer.NodeID, endpoint)
				}

				d.log.Info("Adding peer %s with endpoint %s", peer.NodeID, endpoint)

				// AllowedIPs must be in CIDR format (e.g., 10.10.170.4/32)
				allowedIP := peer.AliasIP
				if !strings.Contains(allowedIP, "/") {
					allowedIP = allowedIP + "/32"
				}

				wgPeer := wireguard.PeerConfig{
					PublicKey:           peer.PublicKey,
					Endpoint:            endpoint,
					AllowedIPs:          []string{allowedIP},
					PersistentKeepalive: 25,
				}

				if err := d.wgTunnel.AddPeer(wgPeer); err != nil {
					d.log.Warn("Failed to add peer %s: %v", peer.NodeID, err)
				} else {
					d.log.Info("Successfully added peer %s", peer.NodeID)

					// Send punch packet to open NAT mapping for direct UDP
					if d.puncher != nil && endpoint != "" {
						d.puncher.SendKeepalive(endpoint)
						d.log.Info("Sent punch packet to %s for NAT traversal", endpoint)
					}
				}
			}

			d.log.Debug("Synced %d peers", len(peers))
		case <-d.ctx.Done():
			return
		}
	}
}

// punchKeepaliveLoop sends periodic keepalive packets for NAT traversal.
func (d *Daemon) punchKeepaliveLoop() {
	if !d.cfg.NAT.Enabled || d.puncher == nil {
		return
	}

	interval := time.Duration(d.cfg.NAT.KeepaliveInterval) * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			peers := d.peerManager.GetConnectedPeers()
			for _, peer := range peers {
				if peer.Status == types.StatusP2P && peer.Endpoint != "" {
					// Send keepalive to maintain NAT hole
					d.puncher.SendKeepalive(peer.Endpoint)
				}
			}
		case <-d.ctx.Done():
			return
		}
	}
}

// WaitForShutdown waits for a shutdown signal.
func (d *Daemon) WaitForShutdown() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-sigChan:
		d.Shutdown()
	case <-d.ctx.Done():
	}
}

// Shutdown gracefully shuts down the daemon.
func (d *Daemon) Shutdown() {
	d.cancel()

	// Stop socket server
	d.socketSrv.Stop()

	// Unregister from coordinator
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := d.coordinator.Unregister(ctx); err != nil {
		d.log.Warn("Failed to unregister from coordinator: %v", err)
	}
	cancel()

	// Close NAT puncher
	if d.puncher != nil {
		d.puncher.Close()
	}

	// Stop WireGuard tunnel
	d.wgTunnel.Stop()

	// Disable IP forwarding
	d.platform.DisableIPForwarding()

	// Reset firewall
	d.platform.ResetFirewall()

	// Reset NAT
	d.platform.DisableNAT()
}

// registerSocketHandlers registers all socket API handlers.
func (d *Daemon) registerSocketHandlers() {
	d.socketSrv.RegisterHandler(socket.CmdGetStatus, d.handleGetStatus)
	d.socketSrv.RegisterHandler(socket.CmdGetPeers, d.handleGetPeers)
	d.socketSrv.RegisterHandler(socket.CmdGetConfig, d.handleGetConfig)
	d.socketSrv.RegisterHandler(socket.CmdConnectPeer, d.handleConnectPeer)
	d.socketSrv.RegisterHandler(socket.CmdDisconnectPeer, d.handleDisconnectPeer)
	d.socketSrv.RegisterHandler(socket.CmdAddPeer, d.handleAddPeer)
	d.socketSrv.RegisterHandler(socket.CmdRemovePeer, d.handleRemovePeer)
	d.socketSrv.RegisterHandler("detect_nat", d.handleDetectNAT)
	d.socketSrv.RegisterHandler(socket.CmdGetStats, d.handleGetStats)
}

// handleGetStatus returns the current daemon status.
func (d *Daemon) handleGetStatus(req *socket.Request) (*socket.Response, error) {
	pmStats := d.peerManager.Stats()

	// Get public IP if available
	var publicIP string
	if ip, err := d.platform.GetPublicIP(); err == nil {
		publicIP = ip
	}

	// Get connection status
	connected := pmStats.Connected > 0

	payload := socket.StatusPayload{
		Running:     true,
		Connected:   connected,
		Peers:       pmStats.TotalPeers,
		Uptime:      int64(time.Since(d.startTime).Seconds()),
		PublicIP:    publicIP,
		Version:     version,
		NodeID:      d.cfg.NodeID,
		AliasIP:     d.cfg.AliasIP,
		Subnet:      d.cfg.Subnet,
		Coordinator: d.cfg.Coordinator.URL,
	}

	return d.socketSrv.SuccessResponse(req.Command, payload)
}

// handleGetPeers returns the list of peers.
func (d *Daemon) handleGetPeers(req *socket.Request) (*socket.Response, error) {
	peers := d.peerManager.GetAllPeers()

	peerPayloads := make([]socket.PeerStatus, 0, len(peers))
	for _, p := range peers {
		pubKey := p.Info.PublicKey
		if len(pubKey) > 16 {
			pubKey = pubKey[:16] + "..."
		}
		peerPayloads = append(peerPayloads, socket.PeerStatus{
			NodeID:    p.Info.NodeID,
			AliasIP:   p.Info.AliasIP,
			PublicKey: pubKey,
			Status:    string(p.Status),
			Endpoint:  p.Endpoint,
			Latency:   int(p.Latency.Milliseconds()),
		})
	}

	payload := socket.PeersPayload{
		Peers: peerPayloads,
	}

	return d.socketSrv.SuccessResponse(req.Command, payload)
}

// handleGetConfig returns the daemon configuration.
func (d *Daemon) handleGetConfig(req *socket.Request) (*socket.Response, error) {
	// Return non-sensitive config
	payload := socket.ConfigPayload{
		NodeID:      d.cfg.NodeID,
		AliasIP:     d.cfg.AliasIP,
		Subnet:      d.cfg.Subnet,
		Coordinator: d.cfg.Coordinator.URL,
		ListenPort:  d.cfg.WireGuard.ListenPort,
		Interface:   d.cfg.WireGuard.Interface,
		NATEnabled:  d.cfg.NAT.Enabled,
		MTUMode:     d.cfg.MTU.Mode,
		MTU:         d.cfg.MTU.ManualMTU,
	}

	return d.socketSrv.SuccessResponse(req.Command, payload)
}

// handleConnectPeer initiates a connection to a peer.
func (d *Daemon) handleConnectPeer(req *socket.Request) (*socket.Response, error) {
	var reqPayload socket.ConnectPeerRequest
	if err := json.Unmarshal(req.Payload, &reqPayload); err != nil {
		return nil, err
	}

	// Validate input
	if err := validateNodeID(reqPayload.NodeID); err != nil {
		return d.socketSrv.ErrorResponse(req.Command, err)
	}

	ctx := context.Background()
	if err := d.peerManager.ConnectPeer(ctx, reqPayload.NodeID); err != nil {
		return d.socketSrv.ErrorResponse(req.Command, err)
	}

	return d.socketSrv.SuccessResponse(req.Command, map[string]string{
		"node_id": reqPayload.NodeID,
		"status":  "connecting",
	})
}

// handleDisconnectPeer disconnects from a peer.
func (d *Daemon) handleDisconnectPeer(req *socket.Request) (*socket.Response, error) {
	var reqPayload socket.DisconnectPeerRequest
	if err := json.Unmarshal(req.Payload, &reqPayload); err != nil {
		return nil, err
	}

	// Validate input
	if err := validateNodeID(reqPayload.NodeID); err != nil {
		return d.socketSrv.ErrorResponse(req.Command, err)
	}

	d.peerManager.DisconnectPeer(reqPayload.NodeID)

	return d.socketSrv.SuccessResponse(req.Command, map[string]string{
		"node_id": reqPayload.NodeID,
		"status":  "disconnected",
	})
}

// handleAddPeer adds a new peer.
func (d *Daemon) handleAddPeer(req *socket.Request) (*socket.Response, error) {
	var reqPayload socket.AddPeerRequest
	if err := json.Unmarshal(req.Payload, &reqPayload); err != nil {
		return nil, err
	}

	// Validate input
	if err := validateWireGuardKey(reqPayload.PublicKey); err != nil {
		return d.socketSrv.ErrorResponse(req.Command, err)
	}
	if err := validateEndpoint(reqPayload.Endpoint); err != nil {
		return d.socketSrv.ErrorResponse(req.Command, err)
	}
	if err := validateAllowedIPs(reqPayload.AllowedIPs); err != nil {
		return d.socketSrv.ErrorResponse(req.Command, err)
	}

	wgPeer := wireguard.PeerConfig{
		PublicKey:           reqPayload.PublicKey,
		Endpoint:            reqPayload.Endpoint,
		AllowedIPs:          reqPayload.AllowedIPs,
		PersistentKeepalive: 25,
	}

	if err := d.wgTunnel.AddPeer(wgPeer); err != nil {
		return d.socketSrv.ErrorResponse(req.Command, err)
	}

	return d.socketSrv.SuccessResponse(req.Command, map[string]string{
		"public_key": reqPayload.PublicKey,
		"status":     "added",
	})
}

// handleRemovePeer removes a peer.
func (d *Daemon) handleRemovePeer(req *socket.Request) (*socket.Response, error) {
	var reqPayload socket.RemovePeerRequest
	if err := json.Unmarshal(req.Payload, &reqPayload); err != nil {
		return nil, err
	}

	// Validate input
	if err := validateWireGuardKey(reqPayload.PublicKey); err != nil {
		return d.socketSrv.ErrorResponse(req.Command, err)
	}

	if err := d.wgTunnel.RemovePeer(reqPayload.PublicKey); err != nil {
		return d.socketSrv.ErrorResponse(req.Command, err)
	}

	return d.socketSrv.SuccessResponse(req.Command, map[string]string{
		"public_key": reqPayload.PublicKey,
		"status":     "removed",
	})
}

// handleDetectNAT performs NAT detection.
func (d *Daemon) handleDetectNAT(req *socket.Request) (*socket.Response, error) {
	stunServer, err := nat.NewSTUNServer("stun.l.google.com:19302")
	if err != nil {
		return d.socketSrv.ErrorResponse(req.Command, err)
	}
	defer stunServer.Close()

	natType, err := stunServer.DetectNATType()
	if err != nil {
		return d.socketSrv.ErrorResponse(req.Command, err)
	}

	// Get local address for mapped info
	mappedIP := ""
	mappedPort := 0
	if d.puncher != nil {
		addr := d.puncher.LocalAddr()
		if addr != nil {
			mappedIP = addr.IP.String()
			mappedPort = addr.Port
		}
	}

	return d.socketSrv.SuccessResponse(req.Command, socket.NATDetectionResult{
		NATType:    string(natType),
		MappedIP:   mappedIP,
		MappedPort: mappedPort,
		CanPunch:   natType.CanPunch(),
	})
}

// handleGetStats returns daemon statistics.
func (d *Daemon) handleGetStats(req *socket.Request) (*socket.Response, error) {
	pmStats := d.peerManager.Stats()

	// Get WireGuard stats
	wgStats, _ := d.wgTunnel.GetStats()

	payload := socket.StatsPayload{
		Uptime:     int64(time.Since(d.startTime).Seconds()),
		TotalPeers: pmStats.TotalPeers,
		Connected:  pmStats.Connected,
		Pending:    pmStats.Pending,
		Failed:     pmStats.Failed,
		WGTransfer: wgStats,
	}

	return d.socketSrv.SuccessResponse(req.Command, payload)
}

// =============================================
// Input Validation Helpers
// =============================================

// nodeIDRegex defines valid node ID format
var nodeIDRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// wireguardKeyRegex defines valid WireGuard key format (base64)
var wireguardKeyRegex = regexp.MustCompile(`^[A-Za-z0-9+/]{42}[A-Za-z0-9+/=]{2}$`)

// validateNodeID validates a node ID.
func validateNodeID(nodeID string) error {
	if nodeID == "" {
		return fmt.Errorf("node_id is required")
	}
	if !nodeIDRegex.MatchString(nodeID) {
		return fmt.Errorf("node_id must be alphanumeric with hyphens/underscores, max 64 chars")
	}
	return nil
}

// validateWireGuardKey validates a WireGuard public key.
func validateWireGuardKey(key string) error {
	if key == "" {
		return fmt.Errorf("public_key is required")
	}
	if !wireguardKeyRegex.MatchString(key) {
		return fmt.Errorf("invalid public_key format (must be WireGuard base64 key)")
	}
	return nil
}

// validateEndpoint validates an endpoint address (IP:port).
func validateEndpoint(endpoint string) error {
	if endpoint == "" {
		return nil // endpoint is optional
	}
	host, port, err := net.SplitHostPort(endpoint)
	if err != nil {
		return fmt.Errorf("invalid endpoint format (must be host:port)")
	}
	// Validate host is IP address
	if net.ParseIP(host) == nil {
		return fmt.Errorf("endpoint host must be a valid IP address")
	}
	// Validate port
	if portNum, err := strconv.Atoi(port); err != nil {
		return fmt.Errorf("endpoint port must be a number")
	} else if portNum < 1 || portNum > 65535 {
		return fmt.Errorf("endpoint port must be between 1 and 65535")
	}
	return nil
}

// validateAllowedIPs validates a list of CIDR addresses.
func validateAllowedIPs(allowedIPs []string) error {
	for _, ip := range allowedIPs {
		_, _, err := net.ParseCIDR(ip)
		if err != nil {
			return fmt.Errorf("invalid allowed_ip: %s", ip)
		}
	}
	return nil
}
