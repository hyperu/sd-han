// Package nat provides NAT traversal functionality for SD-LAN.
//
// This package handles:
// - NAT type detection using STUN
// - NAT feature classification (EasyNAT vs HardNAT)
// - UDP hole punching for peer-to-peer connections
// - Keepalive packet handling
package nat

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand"
	"net"
	"strings"
	"time"

	"sd-lan/pkg/logger"
	"sd-lan/pkg/types"
)

const (
	// STUN port for NAT type detection.
	stunPort = 3478

	// Magic cookie for STUN messages.
	stunMagicCookie = 0x2112A442

	// STUN attribute types.
	attrMappedAddress    = 0x0001
	attrResponseAddress  = 0x0002
	attrChangeRequest    = 0x0003
	attrSourceAddress    = 0x0004
	attrChangedAddress   = 0x0005
	attrXorMappedAddress = 0x0020

	// STUN message types.
	stunBindingRequest     = 0x0001
	stunBindingResponse    = 0x0101
	stunBindingError       = 0x0111

	// Handshake message constants.
	handshakeMagic   = "SD-LAN-HANDSHAKE"
	keepaliveMagic  = "SD-LAN-KEEPALIVE"
	handshakePort   = 51822
	keepalivePeriod = 20 * time.Second

	// NAT Detection Modes (inspired by frp)
	// Mode 0: Simple detect mode - EasyNAT or HardNAT & EasyNAT(Public Network)
	// Mode 1: HardNAT & EasyNAT, regular port changes
	// Mode 2: HardNAT & EasyNAT, irregular port changes
	// Mode 3: HardNAT & HardNAT, both regular
	// Mode 4: HardNAT & HardNAT, one regular
	DetectMode0 = 0
	DetectMode1 = 1
	DetectMode2 = 2
	DetectMode3 = 3
	DetectMode4 = 4

	DetectRoleSender   = "sender"
	DetectRoleReceiver = "receiver"
)

// STUNServer represents a STUN server for NAT detection.
type STUNServer struct {
	addr   *net.UDPAddr
	client *net.UDPConn
}

// NewSTUNServer creates a new STUN server connection.
func NewSTUNServer(stunAddr string) (*STUNServer, error) {
	addr, err := net.ResolveUDPAddr("udp", stunAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve STUN address: %w", err)
	}

	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		return nil, fmt.Errorf("failed to listen on UDP: %w", err)
	}

	return &STUNServer{
		addr:   addr,
		client: conn,
	}, nil
}

// Close closes the STUN connection.
func (s *STUNServer) Close() error {
	if s.client != nil {
		return s.client.Close()
	}
	return nil
}

// DetectNATType detects the NAT type by performing STUN queries.
func (s *STUNServer) DetectNATType() (types.NATType, error) {
	// Get initial mapped address
	mapped1, err := s.sendBindingRequest()
	if err != nil {
		return types.NATUnknown, fmt.Errorf("first binding request failed: %w", err)
	}

	// Try with different source port to detect symmetric NAT
	mapped2, err := s.sendBindingRequestFromNewPort()
	if err != nil {
		return types.NATUnknown, fmt.Errorf("second binding request failed: %w", err)
	}

	// Analyze results
	if mapped1.IP.Equal(mapped2.IP) && mapped1.Port == mapped2.Port {
		// Same IP and port - could be public, full cone, or restricted
		return types.NATFullCone, nil
	}

	if mapped1.IP.Equal(mapped2.IP) {
		// Same IP, different port - port restricted
		return types.NATPortRestricted, nil
	}

	// Different IP - symmetric NAT
	return types.NATSymmetric, nil
}

// sendBindingRequest sends a STUN binding request.
func (s *STUNServer) sendBindingRequest() (*net.UDPAddr, error) {
	req := s.buildBindingRequest()

	resp := make([]byte, 1024)
	s.client.SetWriteDeadline(time.Now().Add(5 * time.Second))
	s.client.SetReadDeadline(time.Now().Add(5 * time.Second))

	_, err := s.client.WriteToUDP(req, s.addr)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	n, addr, err := s.client.ReadFromUDP(resp)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	return s.parseBindingResponse(resp[:n], addr)
}

// sendBindingRequestFromNewPort sends a binding request from a different port.
func (s *STUNServer) sendBindingRequestFromNewPort() (*net.UDPAddr, error) {
	// Close current connection and open new one
	s.client.Close()

	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		return nil, err
	}
	s.client = conn

	return s.sendBindingRequest()
}

// buildBindingRequest builds a STUN binding request.
func (s *STUNServer) buildBindingRequest() []byte {
	// Build STUN message
	buf := new(bytes.Buffer)

	// Message type (Binding Request)
	binary.Write(buf, binary.BigEndian, uint16(stunBindingRequest))

	// Message length (0 for no attributes)
	binary.Write(buf, binary.BigEndian, uint16(0))

	// Magic cookie
	binary.Write(buf, binary.BigEndian, uint32(stunMagicCookie))

	// Transaction ID (96 bits = 12 bytes)
	transactionID := make([]byte, 12)
	rand.Read(transactionID)
	buf.Write(transactionID)

	return buf.Bytes()
}

// parseBindingResponse parses a STUN binding response.
func (s *STUNServer) parseBindingResponse(data []byte, srcAddr *net.UDPAddr) (*net.UDPAddr, error) {
	if len(data) < 20 {
		return nil, fmt.Errorf("response too short")
	}

	// Check magic cookie
	magic := binary.BigEndian.Uint32(data[4:8])
	if magic != stunMagicCookie {
		return nil, fmt.Errorf("invalid magic cookie")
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

		if attrType == attrXorMappedAddress && attrLen >= 8 {
			// XOR-MAPPED-ADDRESS
			port := binary.BigEndian.Uint16(data[pos:pos+2]) ^ 0x2112
			ipBytes := data[pos+2 : pos+6]
			ipBytes[0] ^= 0x21
			ipBytes[1] ^= 0x12
			ipBytes[2] ^= 0xA4
			ipBytes[3] ^= 0x42

			ip := net.IP(ipBytes)
			return &net.UDPAddr{IP: ip, Port: int(port)}, nil
		}

		if attrType == attrMappedAddress && attrLen >= 8 {
			// MAPPED-ADDRESS (IPv4)
			family := data[pos]
			if family == 1 { // IPv4
				port := binary.BigEndian.Uint16(data[pos+2 : pos+4])
				ip := net.IP(data[pos+4 : pos+8])
				return &net.UDPAddr{IP: ip, Port: int(port)}, nil
			}
		}

		pos += int(attrLen)
		// Align to 4 bytes
		if pos%4 != 0 {
			pos += 4 - pos%4
		}
	}

	// Fallback to source address if no mapped address found
	return srcAddr, nil
}

// =============================================
// UDP Hole Punching
// =============================================

// Puncher handles UDP hole punching for NAT traversal.
type Puncher struct {
	localPort int
	conn      *net.UDPConn
}

// NewPuncher creates a new UDP hole puncher.
func NewPuncher(port int) (*Puncher, error) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: port})
	if err != nil {
		return nil, fmt.Errorf("failed to listen on UDP: %w", err)
	}

	return &Puncher{
		localPort: port,
		conn:      conn,
	}, nil
}

// Close closes the puncher connection.
func (p *Puncher) Close() error {
	if p.conn != nil {
		return p.conn.Close()
	}
	return nil
}

// Punch sends UDP packets to punch holes in NAT.
func (p *Puncher) Punch(targetAddr *net.UDPAddr, count int) error {
	p.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))

	for i := 0; i < count; i++ {
		msg := buildHandshakeMessage(targetAddr.Port)
		_, err := p.conn.WriteToUDP(msg, targetAddr)
		if err != nil {
			return fmt.Errorf("failed to send punch packet: %w", err)
		}
		time.Sleep(100 * time.Millisecond)
	}

	return nil
}

// ListenForPeer listens for incoming peer connections.
func (p *Puncher) ListenForPeer(timeout time.Duration) (*net.UDPAddr, []byte, error) {
	p.conn.SetReadDeadline(time.Now().Add(timeout))

	buf := make([]byte, 1024)
	n, addr, err := p.conn.ReadFromUDP(buf)
	if err != nil {
		return nil, nil, err
	}

	return addr, buf[:n], nil
}

// SendTo sends a message to a peer.
func (p *Puncher) SendTo(addr *net.UDPAddr, data []byte) error {
	p.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := p.conn.WriteToUDP(data, addr)
	return err
}

// LocalAddr returns the local address.
func (p *Puncher) LocalAddr() *net.UDPAddr {
	return p.conn.LocalAddr().(*net.UDPAddr)
}

// buildHandshakeMessage builds a handshake message.
func buildHandshakeMessage(peerPort int) []byte {
	buf := new(bytes.Buffer)

	// Magic header
	buf.WriteString(handshakeMagic)

	// Peer port (big endian)
	binary.Write(buf, binary.BigEndian, uint16(peerPort))

	// Timestamp
	binary.Write(buf, binary.BigEndian, uint64(time.Now().UnixNano()))

	return buf.Bytes()
}

// ParseHandshakeMessage parses a handshake message.
func ParseHandshakeMessage(data []byte) (peerPort int, timestamp int64, ok bool) {
	if len(data) < len(handshakeMagic)+2+8 {
		return 0, 0, false
	}

	if string(data[:len(handshakeMagic)]) != handshakeMagic {
		return 0, 0, false
	}

	peerPort = int(binary.BigEndian.Uint16(data[len(handshakeMagic):]))
	timestamp = int64(binary.BigEndian.Uint64(data[len(handshakeMagic)+2:]))

	return peerPort, timestamp, true
}

// =============================================
// Keepalive
// =============================================

// KeepaliveSender handles sending keepalive packets.
type KeepaliveSender struct {
	conn   *net.UDPConn
	addr   *net.UDPAddr
	period time.Duration
	done   chan struct{}
}

// NewKeepaliveSender creates a new keepalive sender.
func NewKeepaliveSender(addr *net.UDPAddr, period time.Duration) (*KeepaliveSender, error) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		return nil, fmt.Errorf("failed to listen: %w", err)
	}

	return &KeepaliveSender{
		conn:   conn,
		addr:   addr,
		period: period,
		done:   make(chan struct{}),
	}, nil
}

// Start begins sending keepalive packets.
func (k *KeepaliveSender) Start() {
	go func() {
		ticker := time.NewTicker(k.period)
		defer ticker.Stop()

		for {
			select {
			case <-k.done:
				return
			case <-ticker.C:
				k.sendKeepalive()
			}
		}
	}()
}

// Stop stops the keepalive sender.
func (k *KeepaliveSender) Stop() {
	close(k.done)
	if k.conn != nil {
		k.conn.Close()
	}
}

func (k *KeepaliveSender) sendKeepalive() {
	msg := []byte(keepaliveMagic)
	k.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	k.conn.WriteToUDP(msg, k.addr)
}

// =============================================
// NAT Traversal
// =============================================

// CanPunch returns true if hole punching can succeed between two NAT types.
func CanPunch(local, remote types.NATType) bool {
	// Full cone NAT can punch with anything
	if local == types.NATFullCone || remote == types.NATFullCone {
		return true
	}

	// Port restricted can punch with full cone or port restricted
	if local == types.NATPortRestricted || remote == types.NATPortRestricted {
		return local != types.NATSymmetric && remote != types.NATSymmetric
	}

	// Symmetric NAT typically can't punch through
	return false
}

// NeedsRelay returns true if a relay is needed.
func NeedsRelay(local, remote types.NATType) bool {
	return !CanPunch(local, remote)
}

// GetTraversalTimeout returns the appropriate timeout for a NAT type.
func GetTraversalTimeout(natType types.NATType) time.Duration {
	switch natType {
	case types.NATFullCone:
		return 10 * time.Second
	case types.NATPortRestricted:
		return 20 * time.Second
	case types.NATSymmetric:
		return 30 * time.Second
	default:
		return 15 * time.Second
	}
}

// =============================================
// NAT Feature Classification (frp-style)
// =============================================

// NATFeature represents the NAT classification used for traversal mode selection.
type NATFeature struct {
	NatType   string // "EasyNAT", "HardNAT", "Public"
	Behavior  string // "PortPreserving", "PortDependent", "AddressDependent"
	Detected  bool
	LocalIP   string
	MappedIP  string
	MappedPort int
}

// ClassifyNATFeature classifies the NAT based on STUN results.
// This is similar to frp's classification system.
func ClassifyNATFeature(stunAddrs []string, localIPs []string) (*NATFeature, error) {
	if len(stunAddrs) < 2 {
		return nil, fmt.Errorf("need at least 2 STUN addresses for classification")
	}

	feature := &NATFeature{
		Detected: true,
	}

	// Parse first STUN address (mapped address)
	parts := strings.Split(stunAddrs[0], ":")
	if len(parts) >= 2 {
		feature.MappedIP = parts[0]
		fmt.Sscanf(parts[1], "%d", &feature.MappedPort)
	}

	// Get local IP that matches the mapped IP subnet
	for _, localIP := range localIPs {
		feature.LocalIP = localIP
		break // Use first available
	}

	// Check if it's a public IP (no NAT)
	if feature.LocalIP == feature.MappedIP {
		feature.NatType = "Public"
		feature.Behavior = "None"
		return feature, nil
	}

	// Compare multiple STUN responses to determine NAT type
	if len(stunAddrs) >= 2 {
		parts2 := strings.Split(stunAddrs[1], ":")
		if len(parts2) >= 2 {
			mappedIP2 := parts[0]
			var mappedPort2 int
			fmt.Sscanf(parts2[1], "%d", &mappedPort2)

			if mappedIP2 == feature.MappedIP {
				if mappedPort2 == feature.MappedPort {
					// Same IP and port - likely EasyNAT (Full Cone or Address Restricted)
					feature.NatType = "EasyNAT"
					feature.Behavior = "PortPreserving"
				} else {
					// Same IP, different port - Port Restricted
					feature.NatType = "EasyNAT"
					feature.Behavior = "PortDependent"
				}
			} else {
				// Different IP - HardNAT (Symmetric)
				feature.NatType = "HardNAT"
				feature.Behavior = "AddressDependent"
			}
		}
	}

	if feature.NatType == "" {
		feature.NatType = "HardNAT"
		feature.Behavior = "AddressDependent"
	}

	logger.Default().Debug("NAT classification: type=%s behavior=%s local=%s mapped=%s:%d",
		feature.NatType, feature.Behavior, feature.LocalIP, feature.MappedIP, feature.MappedPort)

	return feature, nil
}

// GetRecommendedDetectMode returns the recommended detection mode based on local and peer NAT features.
func GetRecommendedDetectMode(localNAT, peerNAT *NATFeature) int {
	// Public or EasyNAT on both sides - simple mode works
	if (localNAT.NatType == "Public" || localNAT.NatType == "EasyNAT") &&
		(peerNAT.NatType == "Public" || peerNAT.NatType == "EasyNAT") {
		return DetectMode0
	}

	// HardNAT <-> EasyNAT combinations
	if localNAT.NatType == "HardNAT" && peerNAT.NatType == "EasyNAT" {
		// Check if peer has port-preserving behavior
		if peerNAT.Behavior == "PortPreserving" {
			return DetectMode1 // Regular port changes expected
		}
		return DetectMode2 // Irregular port changes
	}

	if localNAT.NatType == "EasyNAT" && peerNAT.NatType == "HardNAT" {
		if localNAT.Behavior == "PortPreserving" {
			return DetectMode1
		}
		return DetectMode2
	}

	// HardNAT <-> HardNAT
	if localNAT.NatType == "HardNAT" && peerNAT.NatType == "HardNAT" {
		if localNAT.Behavior == "PortPreserving" && peerNAT.Behavior == "PortPreserving" {
			return DetectMode3 // Both regular
		}
		// One regular, one not
		if localNAT.Behavior == "PortPreserving" || peerNAT.Behavior == "PortPreserving" {
			return DetectMode4
		}
		// Both address dependent - very difficult
		return DetectMode3 // Fall back to mode 3
	}

	// Default to mode 0 (simplest)
	return DetectMode0
}

// DetectModeName returns a human-readable name for the detection mode.
func DetectModeName(mode int) string {
	switch mode {
	case DetectMode0:
		return "Simple"
	case DetectMode1:
		return "HardNAT-EasyNAT-Regular"
	case DetectMode2:
		return "HardNAT-EasyNAT-Irregular"
	case DetectMode3:
		return "HardNAT-HardNAT-BothRegular"
	case DetectMode4:
		return "HardNAT-HardNAT-OneRegular"
	default:
		return "Unknown"
	}
}

// P2PCapable returns true if P2P is likely possible based on NAT features.
func P2PCapable(localNAT, peerNAT *NATFeature) bool {
	// Public IP always works
	if localNAT.NatType == "Public" || peerNAT.NatType == "Public" {
		return true
	}

	// EasyNAT (Full Cone or Address Restricted) can typically punch through
	if localNAT.NatType == "EasyNAT" || peerNAT.NatType == "EasyNAT" {
		return true
	}

	// HardNAT to HardNAT is very difficult
	return false
}
