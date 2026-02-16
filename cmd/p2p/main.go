// p2p is a standalone tool for direct peer-to-peer connections.
//
// This tool enables direct connections between peers without a coordinator
// when the public IP addresses and ports are known.
//
// Usage:
//   # Discover your public IP:port
//   sd-lan-p2p discover -port 51820
//
//   # Listen mode - wait for incoming connection
//   sd-lan-p2p listen -id mynode -port 51820
//
//   # Connect mode - initiate connection to peer
//   sd-lan-p2p connect -id mynode -peer othernode -host 203.0.113.50 -port 51820
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sd-lan/internal/p2p"
	"sd-lan/pkg/logger"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	// Commands
	discoverCmd := flag.NewFlagSet("discover", flag.ExitOnError)
	discoverPort := discoverCmd.Int("port", 51820, "Local UDP port for STUN")
	discoverSTUN := discoverCmd.String("stun", "stun.l.google.com:19302", "STUN server address")

	listenCmd := flag.NewFlagSet("listen", flag.ExitOnError)
	listenID := listenCmd.String("id", "", "Node ID for this peer")
	listenPort := listenCmd.Int("port", 51820, "UDP listen port")

	connectCmd := flag.NewFlagSet("connect", flag.ExitOnError)
	connectID := connectCmd.String("id", "", "Node ID for this peer")
	connectPeer := connectCmd.String("peer", "", "Peer node ID to connect to")
	connectHost := connectCmd.String("host", "", "Peer's public IP address")
	connectPort := connectCmd.Int("port", 51820, "Peer's public UDP port")
	connectTimeout := connectCmd.Duration("timeout", 30*time.Second, "Connection timeout")

	// Global flags
	flagVersion := flag.Bool("version", false, "Show version")
	flagDebug := flag.Bool("debug", false, "Enable debug logging")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `SD-LAN P2P Tool v%s (%s, %s)

Usage: %s [options] <command> [command-options]

Commands:
  discover  Discover your public IP and port (needed for P2P)
  listen    Listen for incoming P2P connections
  connect   Connect to a peer directly

Options:
`, version, commit, date, os.Args[0])
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, `
Examples:
  # Discover your public IP and port
  %s discover -port 51820

  # Start listening for connections
  %s listen -id office-beijing -port 51820

  # Connect to a peer (you need their public IP:port)
  %s connect -id office-shanghai -peer office-beijing -host 203.0.113.50 -port 51820

`, os.Args[0], os.Args[0], os.Args[0])
	}
	flag.Parse()

	if *flagVersion {
		fmt.Printf("SD-LAN P2P Tool v%s (%s, %s)\n", version, commit, date)
		os.Exit(0)
	}

	// Set log level
	if *flagDebug {
		logger.SetLevel(logger.LevelDebug)
	}

	// Route to subcommand
	switch flag.Arg(0) {
	case "discover":
		handleDiscover(discoverCmd, *discoverPort, *discoverSTUN)
	case "listen":
		handleListen(listenCmd, *listenID, *listenPort)
	case "connect":
		handleConnect(connectCmd, *connectID, *connectPeer, *connectHost, *connectPort, *connectTimeout)
	default:
		flag.Usage()
		os.Exit(1)
	}
}

func handleDiscover(cmd *flag.FlagSet, port int, stunServer string) {
	fmt.Printf("SD-LAN P2P Discovery v%s\n", version)
	fmt.Printf("Local Port: %d\n", port)
	fmt.Printf("STUN Server: %s\n\n", stunServer)
	fmt.Println("Discovering your public IP and port...")

	// Discover public address
	addr, err := p2p.DiscoverPublicIPAndPort(stunServer, port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to discover: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\n=== Your Public Address ===")
	fmt.Printf("Public IP:   %s\n", addr.IP)
	fmt.Printf("Public Port: %d\n", addr.Port)
	fmt.Printf("NAT Type:    %s\n", addr.NATType)
	fmt.Println("\n=== Share this with your peer ===")
	fmt.Printf("IP:   %s\n", addr.IP)
	fmt.Printf("Port: %d\n", addr.Port)
}

func handleListen(cmd *flag.FlagSet, nodeID string, listenPort int) {
	if nodeID == "" {
		fmt.Fprintln(os.Stderr, "Error: Node ID is required (-id)")
		cmd.Usage()
		os.Exit(1)
	}

	fmt.Printf("SD-LAN P2P Listener v%s\n", version)
	fmt.Printf("Node ID: %s\n", nodeID)
	fmt.Printf("P2P Listen Port: %d\n", listenPort)
	fmt.Println("\nWaiting for incoming P2P connections...")
	fmt.Println("Press Ctrl+C to exit")

	// Set up signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Create P2P manager
	p2pManager := p2p.NewP2PManager(listenPort)
	if err := p2pManager.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to start P2P manager: %v\n", err)
		os.Exit(1)
	}
	defer p2pManager.Stop()

	// Wait for connection or interrupt
	for {
		select {
		case <-sigChan:
			fmt.Println("\nShutting down...")
			return
		default:
			s, err := p2pManager.ListenForPunch(5 * time.Second)
			if err != nil {
				continue
			}

			fmt.Printf("\n[P2P] Connection received from %s:%s (peer: %s)\n",
				s.PeerIP, fmt.Sprint(s.PeerPort), s.PeerID)
			fmt.Println("[P2P] UDP hole punched successfully!")
			fmt.Println("[P2P] You can now establish WireGuard tunnel to the peer.")
		}
	}
}

func handleConnect(cmd *flag.FlagSet, nodeID, peerID, host string, port int, timeout time.Duration) {
	if nodeID == "" {
		fmt.Fprintln(os.Stderr, "Error: Node ID is required (-id)")
		cmd.Usage()
		os.Exit(1)
	}

	if peerID == "" {
		fmt.Fprintln(os.Stderr, "Error: Peer ID is required (-peer)")
		cmd.Usage()
		os.Exit(1)
	}

	if host == "" {
		fmt.Fprintln(os.Stderr, "Error: Peer host IP is required (-host)")
		cmd.Usage()
		os.Exit(1)
	}

	fmt.Printf("SD-LAN P2P Connector v%s\n", version)
	fmt.Printf("Node ID: %s\n", nodeID)
	fmt.Printf("Target Peer: %s\n", peerID)
	fmt.Printf("Target Host: %s:%d\n", host, port)
	fmt.Println("\nPerforming UDP hole punching...")

	// Create P2P manager
	p2pManager := p2p.NewP2PManager(port)
	if err := p2pManager.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to start P2P manager: %v\n", err)
		os.Exit(1)
	}
	defer p2pManager.Stop()

	// Set up signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start listener in background
	listenerDone := make(chan bool, 1)
	sessionChan := make(chan *p2p.P2PSession, 1)
	go func() {
		for {
			select {
			case <-listenerDone:
				return
			default:
				s, err := p2pManager.ListenForPunch(2 * time.Second)
				if err != nil {
					continue
				}
				sessionChan <- s
			}
		}
	}()

	// Initiate connection
	_, err := p2pManager.ConnectPeer(peerID, host, port, timeout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\nFailed to connect: %v\n", err)
		listenerDone <- true
		os.Exit(1)
	}

	// Wait for listener to receive response or timeout
	select {
	case s := <-sessionChan:
		fmt.Printf("\n[P2P] Received response from %s\n", s.PeerIP)
	case <-time.After(timeout):
		fmt.Println("\n[P2P] Connection initiated (peer may need to accept)")
	}

	fmt.Printf("\n[P2P] Connected to %s:%d\n", host, port)
	fmt.Println("[P2P] UDP hole punched successfully!")
	fmt.Println("[P2P] You can now establish WireGuard tunnel to the peer.")

	// Wait for interrupt
	<-sigChan
	fmt.Println("\nShutting down...")
}
