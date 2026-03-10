// SDHAN Coordinator Server
// A Go implementation of the coordinator for node registration, peer discovery, and NAT traversal

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	DefaultPort     = 8821
	DefaultSubnet   = "10.10.170.0/24"
	DBPathDefault   = "/var/lib/sdhan/coordinator.json"
	RelayPort       = 51823 // UDP port for relay
	// Rate limiting
	MaxRequestsPerMinute = 60
	MaxBurstSize         = 10
)

// RateLimiter implements a simple in-memory rate limiter
type RateLimiter struct {
	mu       sync.Mutex
	visitors map[string]*visitor
	rate     time.Duration
	burst    int
}

type visitor struct {
	lastVisit time.Time
	tokens     int
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(rate time.Duration, burst int) *RateLimiter {
	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		rate:     rate,
		burst:    burst,
	}
	// Cleanup old visitors periodically
	go rl.cleanup()
	return rl
}

// cleanup removes old visitor entries
func (rl *RateLimiter) cleanup() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		rl.mu.Lock()
		for ip, v := range rl.visitors {
			if time.Since(v.lastVisit) > 5*time.Minute {
				delete(rl.visitors, ip)
			}
		}
		rl.mu.Unlock()
	}
}

// Allow checks if a request from the given IP is allowed
func (rl *RateLimiter) Allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	v, exists := rl.visitors[ip]

	if !exists {
		rl.visitors[ip] = &visitor{
			lastVisit: now,
			tokens:     rl.burst - 1,
		}
		return true
	}

	// Add tokens based on elapsed time
	elapsed := now.Sub(v.lastVisit)
	tokensToAdd := int(elapsed / rl.rate)
	if tokensToAdd > 0 {
		v.tokens = min(rl.burst, v.tokens+tokensToAdd)
		v.lastVisit = now
	}

	if v.tokens > 0 {
		v.tokens--
		return true
	}

	return false
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var (
	port         int
	subnet       string
	dbPath       string
	listenHost   string
	logLevel     string
	version      = "dev"
)

// Node represents a registered node in the network
type Node struct {
	NodeID     string `json:"node_id"`
	PublicKey  string `json:"public_key"`
	AliasIP    string `json:"alias_ip"`
	ListenPort int    `json:"listen_port"`
	PublicPort int    `json:"public_port,omitempty"` // External port for port forwarding
	Region     string `json:"region"`
	PublicIP   string `json:"public_ip,omitempty"`
	NatType    string `json:"nat_type,omitempty"`
	LastSeen   int64  `json:"last_seen"`
	CreatedAt  int64  `json:"created_at"`
}

// NodeStore manages node registration and queries
type NodeStore struct {
	mu       sync.RWMutex
	nodes    map[string]*Node
	subnet   *net.IPNet
	nextIP   uint64
	dbPath   string
}

type NodeStoreData struct {
	Nodes   map[string]*Node `json:"nodes"`
	NextIP  uint64          `json:"next_ip"`
}

// NewNodeStore creates a new node store
func NewNodeStore(dbPath, subnetStr string) (*NodeStore, error) {
	_, ipNet, err := net.ParseCIDR(subnetStr)
	if err != nil {
		return nil, fmt.Errorf("invalid subnet: %w", err)
	}

	store := &NodeStore{
		nodes:  make(map[string]*Node),
		subnet: ipNet,
		nextIP: 2,
		dbPath: dbPath,
	}

	// Load from file if exists
	if data, err := os.ReadFile(dbPath); err == nil {
		var stored NodeStoreData
		if err := json.Unmarshal(data, &stored); err == nil {
			store.nodes = stored.Nodes
			store.nextIP = stored.NextIP
			if store.nodes == nil {
				store.nodes = make(map[string]*Node)
			}
		}
	}

	log.Printf("Node store initialized with %d nodes", len(store.nodes))
	return store, nil
}

func (s *NodeStore) save() error {
	dir := s.dbPath[:strings.LastIndex(s.dbPath, "/")]
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(NodeStoreData{
		Nodes:  s.nodes,
		NextIP: s.nextIP,
	}, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := s.dbPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.dbPath)
}

func ipToUint32(ip net.IP) uint32 {
	ip = ip.To4()
	return uint32(ip[0])<<24 | uint32(ip[1])<<16 | uint32(ip[2])<<8 | uint32(ip[3])
}

func uint32ToIP(i uint32) net.IP {
	return net.IP{byte(i >> 24), byte(i >> 16), byte(i >> 8), byte(i)}
}

// Register registers or updates a node
func (s *NodeStore) Register(n *Node) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().Unix()
	if existing, ok := s.nodes[n.NodeID]; ok {
		n.CreatedAt = existing.CreatedAt
	} else {
		n.CreatedAt = now
	}
	n.LastSeen = now

	s.nodes[n.NodeID] = n
	return s.save()
}

// Unregister removes a node
func (s *NodeStore) Unregister(nodeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.nodes, nodeID)
	return s.save()
}

// Get returns a node by ID
func (s *NodeStore) Get(nodeID string) (*Node, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n, ok := s.nodes[nodeID]
	return n, ok
}

// GetAll returns all nodes
func (s *NodeStore) GetAll() []*Node {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*Node, 0, len(s.nodes))
	for _, n := range s.nodes {
		result = append(result, n)
	}
	return result
}

// GetPeers returns all nodes except the specified one
func (s *NodeStore) GetPeers(excludeNodeID string) []*Node {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*Node, 0, len(s.nodes)-1)
	for _, n := range s.nodes {
		if n.NodeID != excludeNodeID {
			result = append(result, n)
		}
	}
	return result
}

// Heartbeat updates the last_seen timestamp
func (s *NodeStore) Heartbeat(nodeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if n, ok := s.nodes[nodeID]; ok {
		n.LastSeen = time.Now().Unix()
		return s.save()
	}
	return fmt.Errorf("node not found")
}

// AllocateIP allocates an IP address
func (s *NodeStore) AllocateIP(nodeID, preferredIP string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Check if preferred IP is available
	if preferredIP != "" {
		ip := net.ParseIP(preferredIP)
		if ip != nil && s.subnet.Contains(ip) {
			// Check if it's in use
			available := true
			for _, n := range s.nodes {
				if n.AliasIP == preferredIP {
					available = false
					break
				}
			}
			if available {
				return preferredIP, nil
			}
		}
	}

	// Allocate next available IP with wraparound
	startIP := s.nextIP
	for {
		if s.nextIP > 253 {
			s.nextIP = 1 // Wrap around to beginning
		}
		if s.nextIP == startIP {
			// We've checked all IPs and found none available
			return "", fmt.Errorf("no available IP addresses")
		}

		ip := uint32ToIP(ipToUint32(s.subnet.IP) + uint32(s.nextIP))
		available := true
		for _, n := range s.nodes {
			if n.AliasIP == ip.String() {
				available = false
				break
			}
		}
		if available {
			result := ip.String()
			s.nextIP++
			return result, nil
		}
		s.nextIP++
	}
}

// SubnetInfo returns subnet information
func (s *NodeStore) SubnetInfo() (total, available int) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	total = 253 // /24 - network - broadcast
	available = total - len(s.nodes)
	return
}

// ACLStore manages access control rules
type ACLStore struct {
	mu           sync.RWMutex
	defaultPolicy string
	rules        []ACLRule
	dbPath       string
}

type ACLRule struct {
	ID          int      `json:"id"`
	PeerID      string   `json:"peer_id"`
	Policy      string   `json:"policy"`
	AllowedIPs  []string `json:"allowed_ips"`
	CreatedAt   int64    `json:"created_at"`
}

type ACLStoreData struct {
	DefaultPolicy string    `json:"default_policy"`
	Rules        []ACLRule `json:"rules"`
	NextID       int       `json:"next_id"`
}

// NewACLStore creates a new ACL store
func NewACLStore(dbPath string) (*ACLStore, error) {
	store := &ACLStore{
		defaultPolicy: "allow",
		rules:        make([]ACLRule, 0),
		dbPath:       dbPath,
	}

	// Load from file if exists
	if data, err := os.ReadFile(dbPath); err == nil {
		var stored ACLStoreData
		if err := json.Unmarshal(data, &stored); err == nil {
			store.defaultPolicy = stored.DefaultPolicy
			store.rules = stored.Rules
			if store.rules == nil {
				store.rules = make([]ACLRule, 0)
			}
		}
	}

	log.Printf("ACL store initialized with %d rules, default policy: %s", len(store.rules), store.defaultPolicy)
	return store, nil
}

func (s *ACLStore) save() error {
	dir := s.dbPath[:strings.LastIndex(s.dbPath, "/")]
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(ACLStoreData{
		DefaultPolicy: s.defaultPolicy,
		Rules:        s.rules,
		NextID:       len(s.rules) + 1,
	}, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := s.dbPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.dbPath)
}

// GetDefaultPolicy returns the default ACL policy
func (s *ACLStore) GetDefaultPolicy() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.defaultPolicy
}

// SetDefaultPolicy sets the default ACL policy
func (s *ACLStore) SetDefaultPolicy(policy string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.defaultPolicy = policy
	return s.save()
}

// AddRule adds an ACL rule
func (s *ACLStore) AddRule(peerID, policy string, allowedIPs []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().Unix()
	// Generate unique ID by finding max existing ID + 1
	maxID := 0
	for _, rule := range s.rules {
		if rule.ID > maxID {
			maxID = rule.ID
		}
	}
	rule := ACLRule{
		ID:         maxID + 1,
		PeerID:     peerID,
		Policy:     policy,
		AllowedIPs: allowedIPs,
		CreatedAt:  now,
	}
	s.rules = append(s.rules, rule)
	return s.save()
}

// GetRules returns all ACL rules
func (s *ACLStore) GetRules() []ACLRule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.rules
}

// RelayServer is a simple UDP relay for forwarding traffic between clients
type RelayServer struct {
	conn      *net.UDPConn
	nodeStore *NodeStore
	clients   map[string]*net.UDPAddr // nodeID -> UDP address
	mu        sync.RWMutex
	stopCh    chan bool
	wg        sync.WaitGroup
}

func NewRelayServer(nodeStore *NodeStore) *RelayServer {
	return &RelayServer{
		nodeStore: nodeStore,
		clients:   make(map[string]*net.UDPAddr),
		stopCh:    make(chan bool),
	}
}

func (r *RelayServer) Start() error {
	addr := &net.UDPAddr{Port: RelayPort, IP: net.ParseIP("0.0.0.0")}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return fmt.Errorf("failed to start relay server: %w", err)
	}
	r.conn = conn
	log.Printf("Relay server listening on UDP port %d", RelayPort)

	r.wg.Add(1)
	go r.run()
	return nil
}

func (r *RelayServer) Stop() {
	close(r.stopCh)
	if r.conn != nil {
		r.conn.Close()
	}
	r.wg.Wait()
	log.Println("Relay server stopped")
}

func (r *RelayServer) run() {
	defer r.wg.Done()

	buf := make([]byte, 4096)
	for {
		select {
		case <-r.stopCh:
			return
		default:
		}

		r.conn.SetReadDeadline(time.Now().Add(1 * time.Second))
		n, clientAddr, err := r.conn.ReadFromUDP(buf)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			return
		}

		// First packet should be registration: "REGISTER:nodeID"
		if n > 9 && string(buf[:9]) == "REGISTER:" {
			nodeID := string(buf[9:n])
			r.mu.Lock()
			r.clients[nodeID] = clientAddr
			r.mu.Unlock()
			log.Printf("Relay: client %s registered from %v", nodeID, clientAddr)
			continue
		}

		// Packet format: "TO:nodeID\n" + payload
		if n > 3 && string(buf[:3]) == "TO:" {
			// Find the newline separator
			sepIdx := -1
			for i := 3; i < n; i++ {
				if buf[i] == '\n' {
					sepIdx = i
					break
				}
			}
			if sepIdx > 3 {
				destID := string(buf[3:sepIdx])
				payload := buf[sepIdx+1 : n]

				r.mu.RLock()
				destAddr, ok := r.clients[destID]
				r.mu.RUnlock()

				if ok && destAddr != nil {
					r.conn.WriteToUDP(payload, destAddr)
				}
			}
		}
	}
}

var relayMutex sync.RWMutex

// Server is the HTTP server
type Server struct {
	nodeStore  *NodeStore
	aclStore   *ACLStore
	relayServer *RelayServer
	mux        *http.ServeMux
	rateLimiter *RateLimiter
}

func NewServer(nodeStore *NodeStore, aclStore *ACLStore) *Server {
	s := &Server{
		nodeStore:  nodeStore,
		aclStore:   aclStore,
		relayServer: NewRelayServer(nodeStore),
		mux:        http.NewServeMux(),
		rateLimiter: NewRateLimiter(time.Second, MaxBurstSize), // 1 request/second, burst 10
	}

	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	// Health check
	s.mux.HandleFunc("/health", s.handleHealth)

	// Node management
	s.mux.HandleFunc("/api/v1/nodes/register", s.handleRegister)
	s.mux.HandleFunc("/api/v1/nodes", s.handleListNodes)
	s.mux.HandleFunc("/api/v1/nodes/", s.handleNodeOps)

	// IPAM
	s.mux.HandleFunc("/api/v1/ipam/subnet", s.handleSubnetInfo)

	// Relay
	s.mux.HandleFunc("/api/v1/relay/info", s.handleRelayInfo)
	s.mux.HandleFunc("/api/v1/ipam/allocate", s.handleAllocateIP)

	// Info
	s.mux.HandleFunc("/api/v1/info", s.handleInfo)

	// ACL
	s.mux.HandleFunc("/api/v1/acl/default", s.handleACLDefault)
	s.mux.HandleFunc("/api/v1/acl/rules", s.handleACLRules)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Rate limiting - skip for health endpoint
	if r.URL.Path != "/api/v1/health" {
		// Get client IP (handle X-Forwarded-For header)
		clientIP := r.RemoteAddr
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			clientIP = strings.Split(forwarded, ",")[0]
		}
		// Remove port from IP
		if host, _, err := net.SplitHostPort(clientIP); err == nil {
			clientIP = host
		}

		if !s.rateLimiter.Allow(clientIP) {
			JSONError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
	}

	s.mux.ServeHTTP(w, r)
}

// Response helpers
func JSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func JSONok(w http.ResponseWriter, data interface{}) {
	JSON(w, http.StatusOK, data)
}

func JSONError(w http.ResponseWriter, status int, err string) {
	JSON(w, status, map[string]string{"error": err})
}

// Handlers
var (
	nodeIDRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	publicKeyRegex = regexp.MustCompile(`^[A-Za-z0-9+/=]{44}$`)
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	JSONok(w, map[string]interface{}{
		"status":    "ok",
		"timestamp": time.Now().Unix(),
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		NodeID     string `json:"node_id"`
		PublicKey  string `json:"public_key"`
		AliasIP    string `json:"alias_ip"`
		ListenPort int    `json:"listen_port"`
		PublicPort int    `json:"public_port"`
		Region     string `json:"region"`
		PublicIP   string `json:"public_ip"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validation
	if req.NodeID == "" {
		JSONError(w, http.StatusBadRequest, "node_id is required")
		return
	}
	if !nodeIDRegex.MatchString(req.NodeID) {
		JSONError(w, http.StatusBadRequest, "node_id must be 1-64 characters, alphanumeric, underscore or hyphen only")
		return
	}
	if req.PublicKey == "" {
		JSONError(w, http.StatusBadRequest, "public_key is required")
		return
	}
	if !publicKeyRegex.MatchString(req.PublicKey) {
		JSONError(w, http.StatusBadRequest, "public_key must be a valid WireGuard base64 public key (44 characters)")
		return
	}
	if req.PublicIP != "" {
		if net.ParseIP(req.PublicIP) == nil {
			JSONError(w, http.StatusBadRequest, "public_ip is not a valid IP address")
			return
		}
	}
	if req.PublicPort < 0 || req.PublicPort > 65535 {
		JSONError(w, http.StatusBadRequest, "public_port must be between 0 and 65535")
		return
	}
	if req.AliasIP != "" {
		if net.ParseIP(req.AliasIP) == nil {
			JSONError(w, http.StatusBadRequest, "alias_ip is not a valid IP address")
			return
		}
	}
	if req.ListenPort == 0 {
		req.ListenPort = 51820
	}
	if req.ListenPort < 1 || req.ListenPort > 65535 {
		JSONError(w, http.StatusBadRequest, "listen_port must be between 1 and 65535")
		return
	}

	// Allocate IP if not provided
	if req.AliasIP == "" {
		ip, err := s.nodeStore.AllocateIP(req.NodeID, "")
		if err != nil {
			JSONError(w, http.StatusInternalServerError, "failed to allocate IP")
			return
		}
		req.AliasIP = ip
	}

	node := &Node{
		NodeID:     req.NodeID,
		PublicKey:  req.PublicKey,
		AliasIP:    req.AliasIP,
		ListenPort: req.ListenPort,
		PublicPort: req.PublicPort,
		Region:     req.Region,
		PublicIP:   req.PublicIP,
	}

	if err := s.nodeStore.Register(node); err != nil {
		JSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	JSONok(w, map[string]interface{}{
		"status":   "ok",
		"node_id":  node.NodeID,
		"alias_ip": node.AliasIP,
	})
}

func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	nodes := s.nodeStore.GetAll()
	JSONok(w, map[string]interface{}{
		"nodes": nodes,
		"peers": nodes,
		"count": len(nodes),
	})
}

func (s *Server) handleNodeOps(w http.ResponseWriter, r *http.Request) {
	// Extract node ID from path: /api/v1/nodes/{nodeID}[/heartbeat]
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/nodes/")
	if path == "" {
		JSONError(w, http.StatusBadRequest, "node_id required")
		return
	}

	parts := strings.SplitN(path, "/", 2)
	nodeID := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	switch r.Method {
	case http.MethodGet:
		if node, ok := s.nodeStore.Get(nodeID); ok {
			JSONok(w, node)
		} else {
			JSONError(w, http.StatusNotFound, "node not found")
		}
	case http.MethodDelete:
		if err := s.nodeStore.Unregister(nodeID); err != nil {
			JSONError(w, http.StatusInternalServerError, err.Error())
		} else {
			JSONok(w, map[string]string{"status": "ok"})
		}
	case http.MethodPost:
		if action == "heartbeat" {
			if err := s.nodeStore.Heartbeat(nodeID); err != nil {
				JSONError(w, http.StatusNotFound, err.Error())
			} else {
				JSONok(w, map[string]string{"status": "ok"})
			}
		} else if action == "detect-nat" {
			s.handleDetectNAT(w, r, nodeID)
		} else if action == "nat-type" {
			if node, ok := s.nodeStore.Get(nodeID); ok {
				JSONok(w, map[string]string{"nat_type": node.NatType})
			} else {
				JSONError(w, http.StatusNotFound, "node not found")
			}
		} else {
			JSONError(w, http.StatusNotFound, "endpoint not found")
		}
	default:
		JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleDetectNAT(w http.ResponseWriter, r *http.Request, nodeID string) {
	var req struct {
		NodeID     string `json:"node_id"`
		MappedIP   string `json:"mapped_ip"`
		MappedPort int    `json:"mapped_port"`
		SourceIP   string `json:"source_ip"`
		SourcePort int    `json:"source_port"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Simple NAT type detection
	natType := "unknown"
	if req.SourceIP == req.MappedIP {
		natType = "public"
	} else if req.MappedPort == req.SourcePort {
		natType = "full_cone"
	} else {
		natType = "port_restricted"
	}

	// Update node
	if node, ok := s.nodeStore.Get(nodeID); ok {
		node.NatType = natType
		s.nodeStore.Register(node)
	}

	JSONok(w, map[string]interface{}{
		"nat_type": natType,
	})
}

func (s *Server) handleRelayInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	JSONok(w, map[string]interface{}{
		"enabled":   true,
		"host":      "123.57.229.195",
		"port":      RelayPort,
	})
}

func (s *Server) handleSubnetInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	total, available := s.nodeStore.SubnetInfo()
	JSONok(w, map[string]interface{}{
		"subnet":             "10.10.170.0/24",
		"total_addresses":    total,
		"available_addresses": available,
	})
}

func (s *Server) handleAllocateIP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		NodeID      string `json:"node_id"`
		PreferredIP string `json:"preferred_ip"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	ip, err := s.nodeStore.AllocateIP(req.NodeID, req.PreferredIP)
	if err != nil {
		JSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	JSONok(w, map[string]interface{}{
		"success":    true,
		"alias_ip":   ip,
		"node_id":    req.NodeID,
	})
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	total, _ := s.nodeStore.SubnetInfo()
	nodes := s.nodeStore.GetAll()

	JSONok(w, map[string]interface{}{
		"subnet":      "10.10.170.0/24",
		"node_count":   len(nodes),
		"max_nodes":    total,
		"version":      version,
	})
}

func (s *Server) handleACLDefault(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		JSONok(w, map[string]string{
			"default_policy": s.aclStore.GetDefaultPolicy(),
		})
	case http.MethodPut:
		var req struct {
			Policy string `json:"policy"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			JSONError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if err := s.aclStore.SetDefaultPolicy(req.Policy); err != nil {
			JSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		JSONok(w, map[string]string{"default_policy": req.Policy})
	default:
		JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleACLRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rules := s.aclStore.GetRules()
		JSONok(w, map[string]interface{}{
			"rules": rules,
			"count": len(rules),
		})
	case http.MethodPost:
		var req struct {
			PeerID     string   `json:"peer_id"`
			Policy     string   `json:"policy"`
			AllowedIPs []string `json:"allowed_ips"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			JSONError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if err := s.aclStore.AddRule(req.PeerID, req.Policy, req.AllowedIPs); err != nil {
			JSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		JSONok(w, map[string]string{"status": "ok"})
	default:
		JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func main() {
	flag.IntVar(&port, "port", DefaultPort, "listen port")
	flag.StringVar(&subnet, "subnet", DefaultSubnet, "subnet in CIDR notation")
	flag.StringVar(&dbPath, "db", DBPathDefault, "database path")
	flag.StringVar(&listenHost, "host", "0.0.0.0", "listen host")
	flag.StringVar(&logLevel, "log-level", "info", "log level")
	flag.Parse()

	// Environment variables override defaults
	if v := os.Getenv("SDHAN_LISTEN_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			port = p
		}
	}
	if v := os.Getenv("SDHAN_SUBNET"); v != "" {
		subnet = v
	}
	if v := os.Getenv("SDHAN_DB_PATH"); v != "" {
		dbPath = v
	}
	if v := os.Getenv("SDHAN_LISTEN_HOST"); v != "" {
		listenHost = v
	}

	// Set ACL DB path based on main DB path
	aclDBPath := strings.Replace(dbPath, ".json", "-acl.json", 1)

	log.Printf("SDHAN Coordinator v%s starting...", version)
	log.Printf("Listening on %s:%d", listenHost, port)
	log.Printf("Subnet: %s", subnet)
	log.Printf("Database: %s", dbPath)

	// Create directories
	os.MkdirAll("/var/lib/sdhan", 0755)
	os.MkdirAll("/var/log/sdhan", 0755)

	// Initialize stores
	nodeStore, err := NewNodeStore(dbPath, subnet)
	if err != nil {
		log.Fatalf("Failed to initialize node store: %v", err)
	}

	aclStore, err := NewACLStore(aclDBPath)
	if err != nil {
		log.Fatalf("Failed to initialize ACL store: %v", err)
	}

	// Create server
	server := NewServer(nodeStore, aclStore)

	// Start relay server
	if err := server.relayServer.Start(); err != nil {
		log.Printf("Warning: failed to start relay server: %v", err)
	}

	// Start HTTP server
	addr := fmt.Sprintf("%s:%d", listenHost, port)
	httpServer := &http.Server{
		Addr:         addr,
		Handler:      server,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	// Handle shutdown
	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("Shutting down...")
		cancel()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		httpServer.Shutdown(shutdownCtx)
	}()

	// Stop relay server
	server.relayServer.Stop()

	log.Printf("Server started on %s", addr)
	if err := httpServer.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}

	log.Println("Server stopped")
}
