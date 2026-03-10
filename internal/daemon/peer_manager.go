// Package daemon provides peer management for SDHAN.
//
// This package handles:
// - Peer state tracking (online/offline, connection status)
// - Connection retry and failover logic
// - Peer discovery and synchronization
package daemon

import (
	"context"
	"fmt"
	"sync"
	"time"

	"sd-han/internal/nat"
	"sd-han/internal/wireguard"
	"sd-han/pkg/types"
)

// ConnectionQuality represents the quality of a peer connection.
type ConnectionQuality int

const (
	QualityUnknown ConnectionQuality = iota
	QualityExcellent
	QualityGood
	QualityFair
	QualityPoor
	QualityFailed
)

// PeerManager manages peer connections and states.
type PeerManager struct {
	peers      map[string]*ManagedPeer
	connCache  *ConnectionCache
	wgTunnel   *wireguard.Tunnel
	puncher    *nat.Puncher
	cfg        PeerManagerConfig
	mu         sync.RWMutex
}

// PeerManagerConfig holds configuration for the peer manager.
type PeerManagerConfig struct {
	MaxRetries           int
	RetryBaseDelay       time.Duration
	MaxRetryDelay        time.Duration
	ConnectionTimeout    time.Duration
	KeepaliveInterval    time.Duration
	AutoReconnect        bool
	PreferP2P           bool
}

// ManagedPeer represents a managed peer with full state.
type ManagedPeer struct {
	Info          types.PeerInfo
	Status        types.ConnectionStatus
	Quality       ConnectionQuality
	LastSeen      time.Time
	LastAttempt   time.Time
	RetryCount    int
	Endpoint      string
	Latency       time.Duration
	BytesSent     uint64
	BytesReceived uint64
	connCache     *types.ConnectionCacheEntry
}

// ConnectionCache stores cached connection states.
type ConnectionCache struct {
	entries map[string]*types.ConnectionCacheEntry
	mu      sync.RWMutex
}

// NewPeerManager creates a new peer manager.
func NewPeerManager(wgTunnel *wireguard.Tunnel, puncher *nat.Puncher, cfg PeerManagerConfig) *PeerManager {
	if cfg.MaxRetries == 0 {
		cfg.MaxRetries = 3
	}
	if cfg.RetryBaseDelay == 0 {
		cfg.RetryBaseDelay = 1 * time.Second
	}
	if cfg.MaxRetryDelay == 0 {
		cfg.MaxRetryDelay = 30 * time.Second
	}
	if cfg.ConnectionTimeout == 0 {
		cfg.ConnectionTimeout = 10 * time.Second
	}
	if cfg.KeepaliveInterval == 0 {
		cfg.KeepaliveInterval = 20 * time.Second
	}

	return &PeerManager{
		peers:     make(map[string]*ManagedPeer),
		connCache: NewConnectionCache(),
		wgTunnel:  wgTunnel,
		puncher:   puncher,
		cfg:       cfg,
	}
}

// NewConnectionCache creates a new connection cache.
func NewConnectionCache() *ConnectionCache {
	return &ConnectionCache{
		entries: make(map[string]*types.ConnectionCacheEntry),
	}
}

// UpdatePeers updates the peer list from coordinator data.
func (pm *PeerManager) UpdatePeers(peers []types.PeerInfo) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	// Create a set of new peer node IDs
	newPeerIDs := make(map[string]bool)
	for _, p := range peers {
		newPeerIDs[p.NodeID] = true
	}

	// Remove peers that are no longer in the list
	for nodeID := range pm.peers {
		if !newPeerIDs[nodeID] {
			pm.disconnectPeer(nodeID)
			delete(pm.peers, nodeID)
		}
	}

	// Add or update peers
	for _, p := range peers {
		if existing, ok := pm.peers[p.NodeID]; ok {
			// Update existing peer info
			existing.Info = p
		} else {
			// Add new peer
			pm.peers[p.NodeID] = &ManagedPeer{
				Info:       p,
				Status:     types.StatusPending,
				Quality:    QualityUnknown,
				LastSeen:   time.Now(),
				LastAttempt: time.Time{},
			}
		}
	}
}

// ConnectPeer initiates a connection to a peer.
func (pm *PeerManager) ConnectPeer(ctx context.Context, nodeID string) error {
	pm.mu.Lock()
	peer, ok := pm.peers[nodeID]
	if !ok {
		pm.mu.Unlock()
		return fmt.Errorf("peer not found: %s", nodeID)
	}

	// Check connection cache (within lock to avoid race)
	if entry := pm.connCache.Get(peer.Info.AliasIP); entry != nil && entry.IsValid() && entry.Status.IsConnected() {
		// Use cached connection
		peer.Status = entry.Status
		peer.connCache = entry
		pm.mu.Unlock()
		return nil
	}

	// Update attempt time
	peer.LastAttempt = time.Now()

	// Determine connection strategy based on NAT types
	canPunch := nat.CanPunch(types.NATFullCone, peer.Info.NATType) // Use local NAT type

	if canPunch && pm.cfg.PreferP2P {
		// Try direct P2P connection with hole punching
		pm.mu.Unlock()
		return pm.connectP2P(ctx, peer)
	}

	// Fall back to relay
	pm.mu.Unlock()
	return pm.connectRelay(ctx, peer)
}

// connectP2P attempts direct peer-to-peer connection.
func (pm *PeerManager) connectP2P(ctx context.Context, peer *ManagedPeer) error {
	// Send traversal request to coordinator
	// (This would use the coordinator client)

	// Perform UDP hole punching
	if pm.puncher != nil {
		// Punch holes to the peer's public endpoint
		// peer.Info contains public IP and port
	}

	// Update peer status - use PublicIP (not PublicKey which is a WireGuard key)
	peerIP := peer.Info.PublicIP
	if peerIP == "" {
		// Fallback: if no public IP known, try using the NAT-derived endpoint
		// This would be obtained from the hole punching process
		peer.Status = types.StatusPending
		return fmt.Errorf("peer public IP not available for P2P connection")
	}
	peer.Status = types.StatusP2P
	// Use PublicPort if available (for port forwarding), otherwise use ListenPort
	if peer.Info.PublicPort > 0 {
		peer.Endpoint = fmt.Sprintf("%s:%d", peerIP, peer.Info.PublicPort)
	} else {
		peer.Endpoint = fmt.Sprintf("%s:%d", peerIP, peer.Info.ListenPort)
	}

	return nil
}

// connectRelay connects through a relay node.
func (pm *PeerManager) connectRelay(ctx context.Context, peer *ManagedPeer) error {
	peer.Status = types.StatusRelay
	peer.Endpoint = "relay" // Would be actual relay address
	return nil
}

// DisconnectPeer disconnects from a peer.
func (pm *PeerManager) DisconnectPeer(nodeID string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.disconnectPeer(nodeID)
}

// disconnectPeer internal disconnect.
func (pm *PeerManager) disconnectPeer(nodeID string) {
	peer, ok := pm.peers[nodeID]
	if !ok {
		return
	}

	// Remove from WireGuard
	if pm.wgTunnel != nil {
		pm.wgTunnel.RemovePeer(peer.Info.PublicKey)
	}

	// Remove from connection cache
	if peer.Info.AliasIP != "" {
		pm.connCache.Remove(peer.Info.AliasIP)
	}

	// Clear NAT mappings and other state
	peer.connCache = nil

	peer.Status = types.StatusPending
	peer.Endpoint = ""
}

// GetPeer returns a peer by ID.
func (pm *PeerManager) GetPeer(nodeID string) (*ManagedPeer, error) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	peer, ok := pm.peers[nodeID]
	if !ok {
		return nil, fmt.Errorf("peer not found: %s", nodeID)
	}

	return peer, nil
}

// GetAllPeers returns all managed peers.
func (pm *PeerManager) GetAllPeers() []*ManagedPeer {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	peers := make([]*ManagedPeer, 0, len(pm.peers))
	for _, p := range pm.peers {
		peers = append(peers, p)
	}

	return peers
}

// GetConnectedPeers returns only connected peers.
func (pm *PeerManager) GetConnectedPeers() []*ManagedPeer {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	var peers []*ManagedPeer
	for _, p := range pm.peers {
		if p.Status.IsConnected() {
			peers = append(peers, p)
		}
	}

	return peers
}

// GetPeerByAliasIP returns a peer by alias IP.
func (pm *PeerManager) GetPeerByAliasIP(aliasIP string) (*ManagedPeer, error) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	for _, p := range pm.peers {
		if p.Info.AliasIP == aliasIP {
			return p, nil
		}
	}

	return nil, fmt.Errorf("peer not found with alias IP: %s", aliasIP)
}

// UpdatePeerLatency updates the latency measurement for a peer.
func (pm *PeerManager) UpdatePeerLatency(nodeID string, latency time.Duration) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if peer, ok := pm.peers[nodeID]; ok {
		peer.Latency = latency
		peer.Quality = qualityFromLatency(latency)
	}
}

// UpdatePeerStats updates traffic statistics for a peer.
func (pm *PeerManager) UpdatePeerStats(nodeID string, sent, received uint64) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if peer, ok := pm.peers[nodeID]; ok {
		peer.BytesSent = sent
		peer.BytesReceived = received
	}
}

// qualityFromLatency converts latency to connection quality.
func qualityFromLatency(latency time.Duration) ConnectionQuality {
	ms := latency.Milliseconds()

	switch {
	case ms < 30:
		return QualityExcellent
	case ms < 50:
		return QualityGood
	case ms < 100:
		return QualityFair
	case ms < 200:
		return QualityPoor
	default:
		return QualityFailed
	}
}

// SetPeerStatus sets the status of a peer.
func (pm *PeerManager) SetPeerStatus(nodeID string, status types.ConnectionStatus) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if peer, ok := pm.peers[nodeID]; ok {
		peer.Status = status
		if status.IsConnected() {
			peer.LastSeen = time.Now()
		}
	}
}

// ShouldRetry determines if a peer connection should be retried.
func (pm *PeerManager) ShouldRetry(peer *ManagedPeer) bool {
	return peer.RetryCount < pm.cfg.MaxRetries
}

// GetNextRetryDelay calculates the delay before next retry.
func (pm *PeerManager) GetNextRetryDelay(peer *ManagedPeer) time.Duration {
	delay := pm.cfg.RetryBaseDelay * (1 << uint(peer.RetryCount))
	if delay > pm.cfg.MaxRetryDelay {
		delay = pm.cfg.MaxRetryDelay
	}
	return delay
}

// ConnectionCache methods

// Get returns a cached connection entry.
func (c *ConnectionCache) Get(targetIP string) *types.ConnectionCacheEntry {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, ok := c.entries[targetIP]
	if !ok {
		return nil
	}

	if entry.IsValid() {
		return entry
	}

	// Remove expired entry
	delete(c.entries, targetIP)
	return nil
}

// Set stores a connection cache entry.
func (c *ConnectionCache) Set(entry *types.ConnectionCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries[entry.TargetIP] = entry
}

// Remove removes a cached connection.
func (c *ConnectionCache) Remove(targetIP string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.entries, targetIP)
}

// Clear removes all cached connections.
func (c *ConnectionCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries = make(map[string]*types.ConnectionCacheEntry)
}

// Stats returns peer manager statistics.
func (pm *PeerManager) Stats() PeerManagerStats {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	stats := PeerManagerStats{
		TotalPeers:    len(pm.peers),
		Connected:     0,
		Pending:       0,
		Failed:        0,
	}

	for _, p := range pm.peers {
		switch p.Status {
		case types.StatusP2P, types.StatusRelay, types.StatusCloud:
			stats.Connected++
		case types.StatusPending:
			stats.Pending++
		case types.StatusFailed:
			stats.Failed++
		}
	}

	return stats
}

// PeerManagerStats holds statistics about the peer manager.
type PeerManagerStats struct {
	TotalPeers    int
	Connected     int
	Pending       int
	Failed        int
}
