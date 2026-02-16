// Package p2p provides peer-to-peer connection functionality.
//
// This package enables direct connections between peers without a coordinator
// when the public IP addresses and ports are known. It uses UDP hole punching
// to establish connections through NATs.
package p2p

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"sd-han/pkg/logger"
	"sd-han/pkg/types"
)

// P2PManager handles peer-to-peer connections.
type P2PManager struct {
	mu         sync.RWMutex
	peers      map[string]*P2PSession
	tun        interface{} // Optional WireGuard tunnel
	listenPort int
	running    bool
	done       chan struct{}
}

// P2PSession represents an active P2P connection to a peer.
type P2PSession struct {
	PeerID       string
	PeerIP       string
	PeerPort     int
	LocalIP      string
	LocalPort    int
	PublicIP     string
	PublicPort   int
	NATType      types.NATType
	Status       P2PStatus
	ConnectedAt  time.Time
	lastActivity time.Time
}

// P2PStatus represents the status of a P2P connection.
type P2PStatus string

const (
	P2PStatusListening   P2PStatus = "listening"
	P2PStatusPunching    P2PStatus = "punching"
	P2PStatusConnected   P2PStatus = "connected"
	P2PStatusFailed      P2PStatus = "failed"
)

// PunchMessage is the UDP message used for hole punching.
type PunchMessage struct {
	Magic      [8]byte  // "SD-HAN-P2P"
	Version    uint8     // Protocol version
	Action     uint8     // 1=connect, 2=punch, 3=ack, 4=heartbeat
	PeerIDLen  uint8     // Length of peer ID
	PeerID     [32]byte // Peer identifier
	LocalPort  uint16    // Local UDP port
	Reserved   [8]byte  // Reserved for future use
}

// P2PConfig holds configuration for P2P connections.
type P2PConfig struct {
	ListenPort     int
	PeerID         string
	PunchInterval  time.Duration
	PunchCount     int
	PunchTimeout   time.Duration
	KeepaliveTime  time.Duration
}

// DefaultP2PConfig returns default P2P configuration.
func DefaultP2PConfig(peerID string, listenPort int) P2PConfig {
	return P2PConfig{
		ListenPort:    listenPort,
		PeerID:        peerID,
		PunchInterval: 100 * time.Millisecond,
		PunchCount:    30,
		PunchTimeout:  10 * time.Second,
		KeepaliveTime: 20 * time.Second,
	}
}

// NewP2PManager creates a new P2P manager.
func NewP2PManager(listenPort int) *P2PManager {
	return &P2PManager{
		peers:      make(map[string]*P2PSession),
		listenPort: listenPort,
		done:       make(chan struct{}),
	}
}

// Start begins listening for incoming P2P connections.
func (m *P2PManager) Start() error {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return fmt.Errorf("P2P manager already running")
	}
	m.running = true
	m.mu.Unlock()

	logger.Default().Info("[P2P] Starting P2P manager on port %d", m.listenPort)
	return nil
}

// Stop shuts down the P2P manager.
func (m *P2PManager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running {
		return
	}

	m.running = false
	close(m.done)

	logger.Default().Info("[P2P] P2P manager stopped")
}

// ListenPeer prepares to receive connections from a peer with known public IP.
func (m *P2PManager) ListenPeer(peerID, peerPublicIP string, peerPublicPort int) (*P2PSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running {
		return nil, fmt.Errorf("P2P manager not running")
	}

	// Create or get existing session
	session, exists := m.peers[peerID]
	if exists {
		return session, nil
	}

	session = &P2PSession{
		PeerID:     peerID,
		PeerIP:     peerPublicIP,
		PeerPort:   peerPublicPort,
		PublicPort: m.listenPort,
		Status:     P2PStatusListening,
	}

	m.peers[peerID] = session
	logger.Default().Info("[P2P] Listening for peer %s at %s:%d", peerID, peerPublicIP, peerPublicPort)

	return session, nil
}

// ConnectPeer initiates a P2P connection to a peer.
func (m *P2PManager) ConnectPeer(peerID, peerPublicIP string, peerPublicPort int, timeout time.Duration) (*P2PSession, error) {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return nil, fmt.Errorf("P2P manager not running")
	}
	m.mu.Unlock()

	// Create session
	session := &P2PSession{
		PeerID:     peerID,
		PeerIP:     peerPublicIP,
		PeerPort:   peerPublicPort,
		LocalPort:  m.listenPort,
		Status:     P2PStatusPunching,
	}

	m.mu.Lock()
	m.peers[peerID] = session
	m.mu.Unlock()

	logger.Default().Info("[P2P] Connecting to peer %s at %s:%d (timeout: %v)", peerID, peerPublicIP, peerPublicPort, timeout)

	// Perform simultaneous punch
	err := m.simultaneousPunch(session, timeout)
	if err != nil {
		session.Status = P2PStatusFailed
		return nil, fmt.Errorf("P2P connection failed: %w", err)
	}

	session.Status = P2PStatusConnected
	session.ConnectedAt = time.Now()

	logger.Default().Info("[P2P] Connected to peer %s", peerID)
	return session, nil
}

// simultaneousPunch performs UDP hole punching with a peer.
func (m *P2PManager) simultaneousPunch(session *P2PSession, timeout time.Duration) error {
	peerAddr := net.UDPAddr{
		IP:   net.ParseIP(session.PeerIP),
		Port: session.PeerPort,
	}

	// Create UDP connection for punching
	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: m.listenPort})
	if err != nil {
		return fmt.Errorf("failed to create UDP socket: %w", err)
	}
	defer conn.Close()

	session.LocalPort = conn.LocalAddr().(*net.UDPAddr).Port

	// Build punch message
	msg := m.buildPunchMessage(session.PeerID, session.LocalPort)
	msg.Action = 2 // Punch action

	// Send punch packets
	deadline := time.Now().Add(timeout)
	conn.SetWriteDeadline(deadline)

	logger.Default().Debug("[P2P] Sending punch packets to %s:%d", session.PeerIP, session.PeerPort)

	for i := 0; i < 30; i++ {
		select {
		case <-m.done:
			return fmt.Errorf("P2P manager stopped")
		default:
		}

		// Send punch packet
		data, _ := encodePunchMessage(msg)
		_, err := conn.WriteToUDP(data, &peerAddr)
		if err != nil {
			logger.Default().Warn("[P2P] Punch send failed: %v", err)
		}

		// Listen for response with short timeout
		conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		buf := make([]byte, 1024)

		for {
			n, addr, err := conn.ReadFromUDP(buf)
			if err != nil {
				break // Timeout, send next punch
			}

			// Verify it's from our peer
			if addr.IP.String() != session.PeerIP {
				continue
			}

			// Decode and verify message
			respMsg, err := decodePunchMessage(buf[:n])
			if err != nil {
				continue
			}

			if !bytes.Equal(respMsg.Magic[:], punchMagic) || respMsg.Action != 3 { // Not an ACK
				continue
			}

			logger.Default().Info("[P2P] Received ACK from %s:%d", addr.IP.String(), addr.Port)

			// Update session with peer's public info
			session.PublicIP = addr.IP.String()
			session.PublicPort = addr.Port

			// Send our ACK back
			ackMsg := m.buildPunchMessage(session.PeerID, session.LocalPort)
			ackMsg.Action = 3 // ACK
			ackData, _ := encodePunchMessage(ackMsg)
			conn.WriteToUDP(ackData, addr)

			return nil
		}

		time.Sleep(100 * time.Millisecond)
	}

	return fmt.Errorf("timeout waiting for peer response")
}

// ListenForPunch listens for incoming punch attempts and responds.
func (m *P2PManager) ListenForPunch(timeout time.Duration) (*P2PSession, error) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: m.listenPort})
	if err != nil {
		return nil, fmt.Errorf("failed to create UDP socket: %w", err)
	}
	defer conn.Close()

	deadline := time.Now().Add(timeout)
	conn.SetReadDeadline(deadline)

	buf := make([]byte, 1024)

	for {
		select {
		case <-m.done:
			return nil, fmt.Errorf("P2P manager stopped")
		default:
		}

		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			return nil, fmt.Errorf("timeout waiting for punch: %w", err)
		}

		msg, err := decodePunchMessage(buf[:n])
		if err != nil {
			continue
		}

		if !bytes.Equal(msg.Magic[:], punchMagic) {
			continue
		}

		peerID := strings.TrimRight(string(msg.PeerID[:]), "\x00")[:msg.PeerIDLen]
		logger.Default().Info("[P2P] Received punch from %s:%d (peer: %s)", addr.IP.String(), addr.Port, peerID)

		// Update or create session
		m.mu.Lock()
		session, exists := m.peers[peerID]
		if !exists {
			session = &P2PSession{
				PeerID:     peerID,
				PeerIP:     addr.IP.String(),
				PeerPort:   addr.Port,
				PublicIP:   addr.IP.String(),
				PublicPort: addr.Port,
				Status:     P2PStatusPunching,
			}
			m.peers[peerID] = session
		} else {
			session.PeerIP = addr.IP.String()
			session.PeerPort = addr.Port
			session.PublicIP = addr.IP.String()
			session.PublicPort = addr.Port
		}
		m.mu.Unlock()

		// Send ACK
		ackMsg := m.buildPunchMessage(string(msg.PeerID[:msg.PeerIDLen]), m.listenPort)
		ackMsg.Action = 3 // ACK
		ackData, _ := encodePunchMessage(ackMsg)
		conn.WriteToUDP(ackData, addr)

		logger.Default().Info("[P2P] Sent ACK to %s:%d", addr.IP.String(), addr.Port)
		session.Status = P2PStatusConnected
		session.ConnectedAt = time.Now()

		return session, nil
	}
}

// buildPunchMessage creates a punch message.
func (m *P2PManager) buildPunchMessage(peerID string, localPort int) PunchMessage {
	msg := PunchMessage{}
	copy(msg.Magic[:], punchMagicStr)
	msg.Version = 1
	msg.LocalPort = uint16(localPort)

	idBytes := []byte(peerID)
	copy(msg.PeerID[:], idBytes)
	if len(idBytes) > 32 {
		msg.PeerIDLen = 32
	} else {
		msg.PeerIDLen = uint8(len(idBytes))
	}

	return msg
}

// GetSession returns a P2P session for a peer.
func (m *P2PManager) GetSession(peerID string) (*P2PSession, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	session, exists := m.peers[peerID]
	if !exists {
		return nil, fmt.Errorf("no session for peer: %s", peerID)
	}

	return session, nil
}

// GetAllSessions returns all P2P sessions.
func (m *P2PManager) GetAllSessions() []*P2PSession {
	m.mu.RLock()
	defer m.mu.RUnlock()

	sessions := make([]*P2PSession, 0, len(m.peers))
	for _, s := range m.peers {
		sessions = append(sessions, s)
	}

	return sessions
}

// RemoveSession removes a P2P session.
func (m *P2PManager) RemoveSession(peerID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.peers, peerID)
	logger.Default().Info("[P2P] Removed session for peer %s", peerID)
}

// Constants for P2P protocol
const (
	punchMagicStr = "SD-HAN-P2P"
)

var (
	punchMagic = []byte(punchMagicStr)
)

// encodePunchMessage encodes a punch message to bytes.
func encodePunchMessage(msg PunchMessage) ([]byte, error) {
	buf := new(bytes.Buffer)
	err := binary.Write(buf, binary.BigEndian, &msg)
	return buf.Bytes(), err
}

// decodePunchMessage decodes a punch message from bytes.
func decodePunchMessage(data []byte) (*PunchMessage, error) {
	if len(data) < 32 {
		return nil, fmt.Errorf("message too short")
	}

	msg := &PunchMessage{}
	buf := bytes.NewReader(data)
	err := binary.Read(buf, binary.BigEndian, msg)
	return msg, err
}

// =============================================
// STUN Client for Public IP:Port Discovery
// =============================================

// STUNClient discovers public IP and port using a STUN server.
type STUNClient struct {
	stunServers []string
	localPort  int
}

// NewSTUNClient creates a new STUN client.
func NewSTUNClient(stunServers []string, localPort int) *STUNClient {
	if len(stunServers) == 0 {
		stunServers = []string{
			"stun.l.google.com:19302",
			"stun1.l.google.com:19302",
		}
	}
	return &STUNClient{
		stunServers: stunServers,
		localPort:  localPort,
	}
}

// DiscoverWithServers discovers public address using specified STUN servers.
func (c *STUNClient) DiscoverWithServers(servers []string, timeout int) (*PublicAddress, error) {
	if len(servers) == 0 {
		return c.Discover()
	}

	originalServers := c.stunServers
	c.stunServers = servers
	defer func() { c.stunServers = originalServers }()

	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: c.localPort})
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	for _, server := range servers {
		addr, err := net.ResolveUDPAddr("udp", server)
		if err != nil {
			continue
		}

		req := buildSTUNRequest()
		conn.SetWriteDeadline(time.Now().Add(time.Duration(timeout) * time.Second))
		conn.SetReadDeadline(time.Now().Add(time.Duration(timeout) * time.Second))

		_, err = conn.WriteToUDP(req, addr)
		if err != nil {
			continue
		}

		buf := make([]byte, 1024)
		n, respAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}

		mappedIP, mappedPort, err := parseSTUNResponse(buf[:n])
		if err != nil {
			continue
		}

		logger.Default().Info("[STUN] Discovered public address: %s:%d (via %s)", mappedIP, mappedPort, server)

		return &PublicAddress{
			IP:       mappedIP,
			Port:     mappedPort,
			NATType:  c.detectNATType(respAddr.IP.String(), mappedIP),
			SourceIP: respAddr.IP.String(),
		}, nil
	}

	return nil, fmt.Errorf("failed to contact any STUN server")
}

// PublicAddress represents the discovered public address.
type PublicAddress struct {
	IP       string
	Port     int
	NATType  string
	SourceIP string
}

// Discover queries the STUN server to discover public IP:port.
func (c *STUNClient) Discover() (*PublicAddress, error) {
	// Try each STUN server
	for _, server := range c.stunServers {
		addr, err := net.ResolveUDPAddr("udp", server)
		if err != nil {
			continue
		}

		conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: c.localPort})
		if err != nil {
			continue
		}
		defer conn.Close()

		// Send STUN binding request
		req := buildSTUNRequest()
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))

		_, err = conn.WriteToUDP(req, addr)
		if err != nil {
			continue
		}

		// Read response
		buf := make([]byte, 1024)
		n, respAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}

		// Parse response
		mappedIP, mappedPort, err := parseSTUNResponse(buf[:n])
		if err != nil {
			continue
		}

		logger.Default().Info("[STUN] Discovered public address: %s:%d (via %s)", mappedIP, mappedPort, server)

		return &PublicAddress{
			IP:       mappedIP,
			Port:     mappedPort,
			NATType:  c.detectNATType(respAddr.IP.String(), mappedIP),
			SourceIP: respAddr.IP.String(),
		}, nil
	}

	return nil, fmt.Errorf("failed to contact any STUN server")
}

// buildSTUNRequest builds a STUN binding request.
func buildSTUNRequest() []byte {
	buf := new(bytes.Buffer)

	// Message type (Binding Request)
	binary.Write(buf, binary.BigEndian, uint16(0x0001))

	// Message length (0 for no attributes)
	binary.Write(buf, binary.BigEndian, uint16(0))

	// Magic cookie
	binary.Write(buf, binary.BigEndian, uint32(0x2112A442))

	// Transaction ID (96 bits = 12 bytes)
	transactionID := make([]byte, 12)
	for i := range transactionID {
		transactionID[i] = byte(i + 1)
	}
	buf.Write(transactionID)

	return buf.Bytes()
}

// parseSTUNResponse parses a STUN binding response.
func parseSTUNResponse(data []byte) (string, int, error) {
	if len(data) < 20 {
		return "", 0, fmt.Errorf("response too short")
	}

	// Check magic cookie
	magic := binary.BigEndian.Uint32(data[4:8])
	if magic != 0x2112A442 {
		return "", 0, fmt.Errorf("invalid magic cookie")
	}

	// Parse attributes to find MAPPED-ADDRESS or XOR-MAPPED-ADDRESS
	pos := 20
	for pos+4 < len(data) {
		attrType := binary.BigEndian.Uint16(data[pos : pos+2])
		attrLen := binary.BigEndian.Uint16(data[pos+2 : pos+4])
		pos += 4

		if pos+int(attrLen) > len(data) {
			break
		}

		if attrType == 0x0020 && attrLen >= 8 { // XOR-MAPPED-ADDRESS
			// XOR with magic cookie
			port := binary.BigEndian.Uint16(data[pos:pos+2]) ^ 0x2112
			ipBytes := data[pos+2 : pos+6]
			ipBytes[0] ^= 0x21
			ipBytes[1] ^= 0x12
			ipBytes[2] ^= 0xA4
			ipBytes[3] ^= 0x42

			ip := net.IP(ipBytes).String()
			return ip, int(port), nil
		}

		if attrType == 0x0001 && attrLen >= 8 { // MAPPED-ADDRESS
			family := data[pos]
			if family == 1 { // IPv4
				port := binary.BigEndian.Uint16(data[pos+2 : pos+4])
				ip := net.IP(data[pos+4 : pos+8]).String()
				return ip, int(port), nil
			}
		}

		pos += int(attrLen)
		if pos%4 != 0 {
			pos += 4 - pos%4
		}
	}

	return "", 0, fmt.Errorf("no mapped address found")
}

// detectNATType makes a basic NAT type detection.
func (c *STUNClient) detectNATType(sourceIP, mappedIP string) string {
	// Check if we're on a public IP
	conn, err := net.Dial("udp", "8.8.8.8:53")
	if err != nil {
		return "Unknown"
	}
	defer conn.Close()

	localIP := conn.LocalAddr().(*net.UDPAddr).IP.String()

	if localIP == mappedIP {
		return "Public" // No NAT
	}

	return "NAT" // NAT of some kind
}

// =============================================
// HTTP-based Public IP Discovery (Simpler Alternative)
// =============================================

// DiscoverPublicIP discovers public IP using HTTP service.
func DiscoverPublicIP() (string, error) {
	// Try multiple services
	services := []string{
		"https://api.ipify.org",
		"https://ifconfig.me",
		"https://icanhazip.com",
	}

	for _, service := range services {
		resp, err := httpGet(service)
		if err != nil {
			continue
		}

		ip := strings.TrimSpace(resp)
		if net.ParseIP(ip) != nil {
			logger.Default().Info("[P2P] Public IP discovered: %s", ip)
			return ip, nil
		}
	}

	return "", fmt.Errorf("failed to discover public IP")
}

// DiscoverPublicIPAndPort discovers both public IP and port.
// This requires a STUN server or external service.
func DiscoverPublicIPAndPort(stunServer string, localPort int) (*PublicAddress, error) {
	if stunServer == "" {
		stunServer = "stun.l.google.com:19302"
	}

	client := NewSTUNClient([]string{stunServer}, localPort)
	return client.Discover()
}

// httpGet performs a simple HTTP GET request.
func httpGet(url string) (string, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	return string(body), nil
}
