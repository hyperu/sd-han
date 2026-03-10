// Package socket provides UNIX domain socket communication for SD-HAN.
//
// This package implements IPC (Inter-Process Communication) between the CLI tool
// and the daemon using UNIX domain sockets.
package socket

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DefaultSocketPath is the default path for the SD-HAN control socket.
const DefaultSocketPath = "/var/run/sdhan/sdhan.sock"

// Socket timeout and limits
const (
	ReadTimeout  = 30 * time.Second
	MaxPayloadSize = 1 << 20 // 1MB
)

// MessageType represents the type of socket message.
type MessageType string

const (
	// MsgTypeRequest is a request message from client to server.
	MsgTypeRequest MessageType = "request"
	// MsgTypeResponse is a response message from server to client.
	MsgTypeResponse MessageType = "response"
	// MsgTypeEvent is an event notification from server to client.
	MsgTypeEvent MessageType = "event"
	// MsgTypeError is an error response.
	MsgTypeError MessageType = "error"
)

// Request represents a client request.
type Request struct {
	Type      MessageType     `json:"type"`
	Command   string          `json:"command"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	RequestID string          `json:"request_id"`
	Timestamp time.Time       `json:"timestamp"`
}

// Response represents a server response.
type Response struct {
	Type      MessageType     `json:"type"`
	Command   string          `json:"command,omitempty"`
	Success   bool            `json:"success"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	Error     string          `json:"error,omitempty"`
	RequestID string          `json:"request_id"`
	Timestamp time.Time       `json:"timestamp"`
}

// Event represents an event notification from the server.
type Event struct {
	Type      MessageType     `json:"type"`
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	Timestamp time.Time       `json:"timestamp"`
}

// RequestHandler is a function that handles a request and returns a response.
type RequestHandler func(req *Request) (*Response, error)

// Server represents a UNIX socket server.
type Server struct {
	socketPath string
	listener   net.Listener
	handlers   map[string]RequestHandler
	mu         sync.RWMutex
	running    bool
	done       chan struct{}
}

// NewServer creates a new UNIX socket server.
func NewServer(socketPath string) *Server {
	if socketPath == "" {
		socketPath = DefaultSocketPath
	}
	return &Server{
		socketPath: socketPath,
		handlers:   make(map[string]RequestHandler),
		done:       make(chan struct{}),
	}
}

// RegisterHandler registers a handler for a specific command.
func (s *Server) RegisterHandler(command string, handler RequestHandler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[command] = handler
}

// Start begins listening for connections on the UNIX socket.
func (s *Server) Start() error {
	// Ensure the socket directory exists
	socketDir := filepath.Dir(s.socketPath)
	if err := os.MkdirAll(socketDir, 0755); err != nil {
		return fmt.Errorf("failed to create socket directory: %w", err)
	}

	// Remove existing socket file
	if err := os.Remove(s.socketPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove existing socket: %w", err)
	}

	// Create listener
	listener, err := net.Listen("unix", s.socketPath)
	if err != nil {
		return fmt.Errorf("failed to listen on socket: %w", err)
	}
	s.listener = listener

	// Set socket permissions to 0660 (owner and group only)
	if err := os.Chmod(s.socketPath, 0660); err != nil {
		listener.Close()
		return fmt.Errorf("failed to set socket permissions: %w", err)
	}

	s.running = true

	// Accept connections in a goroutine
	go s.acceptConnections()

	return nil
}

// acceptConnections handles incoming socket connections.
func (s *Server) acceptConnections() {
	for {
		select {
		case <-s.done:
			return
		default:
		}

		conn, err := s.listener.Accept()
		if err != nil {
			if s.running {
				continue
			}
			break
		}

		go s.handleConnection(conn)
	}
}

// handleConnection processes messages on a connection.
func (s *Server) handleConnection(conn net.Conn) {
	defer conn.Close()

	// Set read timeout
	conn.SetReadDeadline(time.Now().Add(ReadTimeout))

	decoder := json.NewDecoder(conn)
	encoder := json.NewEncoder(conn)

	for {
		// Set deadline for each read
		conn.SetReadDeadline(time.Now().Add(ReadTimeout))

		var req Request
		if err := decoder.Decode(&req); err != nil {
			if err == io.EOF {
				return
			}
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				return
			}
			return
		}

		resp := s.processRequest(&req)
		if err := encoder.Encode(resp); err != nil {
			return
		}
	}
}

// processRequest handles a single request.
func (s *Server) processRequest(req *Request) *Response {
	s.mu.RLock()
	handler, exists := s.handlers[req.Command]
	s.mu.RUnlock()

	if !exists {
		return &Response{
			Type:      MsgTypeError,
			Command:   req.Command,
			Success:   false,
			Error:     fmt.Sprintf("unknown command: %s", req.Command),
			RequestID: req.RequestID,
			Timestamp: time.Now(),
		}
	}

	resp, err := handler(req)
	if err != nil {
		return &Response{
			Type:      MsgTypeError,
			Command:   req.Command,
			Success:   false,
			Error:     err.Error(),
			RequestID: req.RequestID,
			Timestamp: time.Now(),
		}
	}

	resp.RequestID = req.RequestID
	return resp
}

// Stop gracefully stops the server.
func (s *Server) Stop() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	s.running = false
	s.mu.Unlock()

	close(s.done)

	if s.listener != nil {
		s.listener.Close()
	}

	// Clean up socket file
	if s.socketPath != "" {
		os.Remove(s.socketPath)
	}

	return nil
}

// IsRunning returns whether the server is running.
func (s *Server) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

// SuccessResponse creates a success response with payload.
func (s *Server) SuccessResponse(command string, payload interface{}) (*Response, error) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal payload: %w", err)
	}

	return &Response{
		Type:      MsgTypeResponse,
		Command:   command,
		Success:   true,
		Payload:   payloadBytes,
		Timestamp: time.Now(),
	}, nil
}

// ErrorResponse creates an error response.
func (s *Server) ErrorResponse(command string, err error) (*Response, error) {
	return &Response{
		Type:      MsgTypeError,
		Command:   command,
		Success:   false,
		Error:     err.Error(),
		Timestamp: time.Now(),
	}, nil
}

// Client represents a UNIX socket client.
type Client struct {
	socketPath string
	conn      net.Conn
}

// NewClient creates a new UNIX socket client.
func NewClient(socketPath string) (*Client, error) {
	if socketPath == "" {
		socketPath = DefaultSocketPath
	}

	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to socket: %w", err)
	}

	return &Client{
		socketPath: socketPath,
		conn:       conn,
	}, nil
}

// SendRequest sends a request and waits for a response.
func (c *Client) SendRequest(command string, payload interface{}) (*Response, error) {
	// Marshal payload
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal payload: %w", err)
	}

	req := &Request{
		Type:      MsgTypeRequest,
		Command:   command,
		Payload:   payloadBytes,
		RequestID: fmt.Sprintf("%d", time.Now().UnixNano()),
		Timestamp: time.Now(),
	}

	// Send request
	encoder := json.NewEncoder(c.conn)
	if err := encoder.Encode(req); err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	// Receive response
	decoder := json.NewDecoder(c.conn)
	var resp Response
	if err := decoder.Decode(&resp); err != nil {
		return nil, fmt.Errorf("failed to receive response: %w", err)
	}

	return &resp, nil
}

// Close closes the client connection.
func (c *Client) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

// Common commands
const (
	CmdGetStatus     = "get_status"
	CmdGetPeers      = "get_peers"
	CmdConnectPeer   = "connect_peer"
	CmdDisconnectPeer = "disconnect_peer"
	CmdAddPeer       = "add_peer"
	CmdRemovePeer    = "remove_peer"
	CmdGetConfig     = "get_config"
	CmdSetLogLevel   = "set_log_level"
	CmdDetectNAT     = "detect_nat"
	CmdGetStats      = "get_stats"
)

// ConnectPeerRequest is a request to connect to a peer.
type ConnectPeerRequest struct {
	NodeID string `json:"node_id"`
}

// DisconnectPeerRequest is a request to disconnect from a peer.
type DisconnectPeerRequest struct {
	NodeID string `json:"node_id"`
}

// AddPeerRequest is a request to add a peer.
type AddPeerRequest struct {
	PublicKey  string   `json:"public_key"`
	Endpoint   string   `json:"endpoint,omitempty"`
	AllowedIPs []string `json:"allowed_ips,omitempty"`
}

// RemovePeerRequest is a request to remove a peer.
type RemovePeerRequest struct {
	PublicKey string `json:"public_key"`
}

// NATDetectionResult is the result of NAT detection.
type NATDetectionResult struct {
	NATType    string `json:"nat_type"`
	MappedIP   string `json:"mapped_ip"`
	MappedPort int    `json:"mapped_port"`
	CanPunch  bool   `json:"can_punch"`
}

// ConfigPayload represents the daemon configuration.
type ConfigPayload struct {
	NodeID      string `json:"node_id"`
	AliasIP     string `json:"alias_ip"`
	Subnet      string `json:"subnet"`
	Coordinator string `json:"coordinator_url"`
	ListenPort  int    `json:"listen_port"`
	Interface   string `json:"interface"`
	NATEnabled  bool   `json:"nat_enabled"`
	MTUMode    string `json:"mtu_mode"`
	MTU        int    `json:"mtu"`
}

// StatsPayload represents daemon statistics.
type StatsPayload struct {
	Uptime     int64              `json:"uptime_seconds"`
	TotalPeers int                `json:"total_peers"`
	Connected  int                `json:"connected_peers"`
	Pending    int                `json:"pending_peers"`
	Failed     int                `json:"failed_peers"`
	WGTransfer map[string]uint64   `json:"wg_transfer,omitempty"`
}

// StatusPayload represents the daemon status.
type StatusPayload struct {
	Running     bool   `json:"running"`
	Connected   bool   `json:"connected"`
	Peers       int    `json:"peers"`
	Uptime      int64  `json:"uptime_seconds"`
	PublicIP    string `json:"public_ip,omitempty"`
	Version     string `json:"version,omitempty"`
	NodeID      string `json:"node_id,omitempty"`
	AliasIP     string `json:"alias_ip,omitempty"`
	Subnet      string `json:"subnet,omitempty"`
	Coordinator string `json:"coordinator_url,omitempty"`
}

// PeersPayload represents the list of peers.
type PeersPayload struct {
	Peers []PeerStatus `json:"peers"`
}

// PeerStatus represents the status of a single peer.
type PeerStatus struct {
	NodeID    string `json:"node_id"`
	AliasIP   string `json:"alias_ip"`
	PublicKey string `json:"public_key,omitempty"`
	Status    string `json:"status"`
	Endpoint  string `json:"endpoint,omitempty"`
	Latency   int    `json:"latency_ms"`
}
