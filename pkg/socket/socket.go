// Package socket provides UNIX domain socket communication for SD-HAN.
//
// This package implements IPC (Inter-Process Communication) between the CLI tool
// and the daemon using UNIX domain sockets.
package socket

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sync"
	"time"
)

// DefaultSocketPath is the default path for the SD-HAN control socket.
const DefaultSocketPath = "/var/run/sd-han/sd-han.sock"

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
	Type      MessageType       `json:"type"`
	Command   string            `json:"command"`
	Payload   json.RawMessage   `json:"payload,omitempty"`
	RequestID string            `json:"request_id"`
	Timestamp time.Time         `json:"timestamp"`
}

// Response represents a server response.
type Response struct {
	Type      MessageType       `json:"type"`
	Command   string            `json:"command,omitempty"`
	Success   bool              `json:"success"`
	Payload   json.RawMessage   `json:"payload,omitempty"`
	Error     string            `json:"error,omitempty"`
	RequestID string            `json:"request_id"`
	Timestamp time.Time         `json:"timestamp"`
}

// Event represents an event notification from the server.
type Event struct {
	Type      MessageType       `json:"type"`
	EventType string            `json:"event_type"`
	Payload   json.RawMessage   `json:"payload,omitempty"`
	Timestamp time.Time         `json:"timestamp"`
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
	socketDir := s.socketPath[:len(s.socketPath)-len("/sd-han.sock")]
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

	// Set socket permissions
	if err := os.Chmod(s.socketPath, 0666); err != nil {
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

	decoder := json.NewDecoder(conn)
	encoder := json.NewEncoder(conn)

	for {
		var req Request
		if err := decoder.Decode(&req); err != nil {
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
	CmdGetStatus    = "get_status"
	CmdGetPeers     = "get_peers"
	CmdConnect      = "connect"
	CmdDisconnect   = "disconnect"
	CmdGetConfig    = "get_config"
	CmdSetLogLevel  = "set_log_level"
	CmdNATDetect    = "nat_detect"
	CmdGetStats     = "get_stats"
)

// ConnectPayload represents a connect request.
type ConnectPayload struct {
	NodeID string `json:"node_id"`
}

// StatsPayload represents daemon statistics.
type StatsPayload struct {
	TotalBytesSent     uint64 `json:"total_bytes_sent"`
	TotalBytesReceived uint64 `json:"total_bytes_received"`
	PeerCount          int    `json:"peer_count"`
	UptimeSeconds      int64  `json:"uptime_seconds"`
}

// StatusPayload represents the daemon status.
type StatusPayload struct {
	Running   bool   `json:"running"`
	Connected bool   `json:"connected"`
	Peers     int    `json:"peers"`
	Uptime    int64  `json:"uptime_seconds"`
	PublicIP  string `json:"public_ip,omitempty"`
}

// PeersPayload represents the list of peers.
type PeersPayload struct {
	Peers []PeerStatus `json:"peers"`
}

// PeerStatus represents the status of a single peer.
type PeerStatus struct {
	NodeID    string `json:"node_id"`
	AliasIP   string `json:"alias_ip"`
	Status    string `json:"status"`
	Latency   int    `json:"latency_ms"`
	BytesSent uint64 `json:"bytes_sent"`
	BytesRecv uint64 `json:"bytes_received"`
}
