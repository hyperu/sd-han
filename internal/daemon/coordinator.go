// Package daemon provides the core daemon functionality for SDHAN.
//
// This package handles:
// - Coordinator communication and registration
// - Peer management and state tracking
// - NAT traversal coordination
package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"sd-han/pkg/types"
)

// CoordinatorClient handles communication with the SD-HAN coordinator.
type CoordinatorClient struct {
	baseURL    string
	httpClient *http.Client
	nodeID     string
	publicKey  string
	aliasIP    string
	listenPort int
	publicIP   string
	publicPort int
	lastPeers  []types.PeerInfo
	mu         sync.RWMutex
}

// NewCoordinatorClient creates a new coordinator client.
func NewCoordinatorClient(baseURL, nodeID, publicKey, aliasIP string, listenPort int) *CoordinatorClient {
	return &CoordinatorClient{
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		nodeID:     nodeID,
		publicKey:  publicKey,
		aliasIP:    aliasIP,
		listenPort: listenPort,
	}
}

// SetPublicIP sets the public IP for this node.
func (c *CoordinatorClient) SetPublicIP(ip string) {
	c.mu.Lock()
	c.publicIP = ip
	c.mu.Unlock()
}

// SetPublicPort sets the public port for this node (for port forwarding).
func (c *CoordinatorClient) SetPublicPort(port int) {
	c.mu.Lock()
	c.publicPort = port
	c.mu.Unlock()
}

// doRequest performs an HTTP request with the given method and body.
func (c *CoordinatorClient) doRequest(ctx context.Context, method, path string, body interface{}) ([]byte, error) {
	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("request failed with status: %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	return data, nil
}

// Register registers the node with the coordinator.
func (c *CoordinatorClient) Register(ctx context.Context, natType types.NATType) (*types.RegisterResponse, error) {
	req := types.RegisterRequest{
		NodeID:     c.nodeID,
		PublicKey:  c.publicKey,
		AliasIP:    c.aliasIP,
		Port:       c.listenPort,
		NATType:    natType,
		PublicIP:   c.publicIP,
		PublicPort: c.publicPort,
	}

	data, err := c.doRequest(ctx, "POST", "/api/v1/nodes/register", req)
	if err != nil {
		return nil, err
	}

	var result types.RegisterResponse
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	c.mu.Lock()
	c.lastPeers = result.Peers
	c.mu.Unlock()

	return &result, nil
}

// Heartbeat sends a heartbeat to the coordinator.
func (c *CoordinatorClient) Heartbeat(ctx context.Context) error {
	req := types.CoordinatorMessage{
		Type:   types.MsgTypeHeartbeat,
		NodeID: c.nodeID,
	}

	_, err := c.doRequest(ctx, "POST", fmt.Sprintf("/api/v1/nodes/%s/heartbeat", c.nodeID), req)
	return err
}

// Unregister removes the node from the coordinator.
func (c *CoordinatorClient) Unregister(ctx context.Context) error {
	_, err := c.doRequest(ctx, "DELETE", fmt.Sprintf("/api/v1/nodes/%s", c.nodeID), nil)
	return err
}

// GetPeers retrieves the list of peers from the coordinator.
func (c *CoordinatorClient) GetPeers(ctx context.Context) ([]types.PeerInfo, error) {
	req := types.CoordinatorMessage{
		Type:   types.MsgTypePeerList,
		NodeID: c.nodeID,
	}

	data, err := c.doRequest(ctx, "GET", "/api/v1/nodes", req)
	if err != nil {
		return nil, err
	}

	var result types.PeerListResponse
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	c.mu.Lock()
	c.lastPeers = result.Peers
	c.mu.Unlock()

	return result.Peers, nil
}

// GetLastPeers returns the cached peer list.
func (c *CoordinatorClient) GetLastPeers() []types.PeerInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lastPeers
}

// RequestTraversal requests NAT traversal assistance from the coordinator.
func (c *CoordinatorClient) RequestTraversal(ctx context.Context, targetNodeID string) error {
	req := types.CoordinatorMessage{
		Type:        types.MsgTypeTraversalRequest,
		NodeID:      c.nodeID,
		TargetNodeID: targetNodeID,
		PublicKey:   c.publicKey,
	}

	_, err := c.doRequest(ctx, "POST", "/api/v1/traversal/request", req)
	return err
}

// NotifyTraversalComplete notifies the coordinator that traversal succeeded.
func (c *CoordinatorClient) NotifyTraversalComplete(ctx context.Context, targetNodeID string, success bool) error {
	req := types.CoordinatorMessage{
		Type:   types.MsgTypeTraversalResponse,
		NodeID: c.nodeID,
	}

	_, err := c.doRequest(ctx, "POST", "/api/v1/traversal/complete", req)
	return err
}

// GetSubnets retrieves subnet information from the coordinator.
func (c *CoordinatorClient) GetSubnets(ctx context.Context) ([]string, error) {
	data, err := c.doRequest(ctx, "GET", "/api/v1/ipam/subnet", nil)
	if err != nil {
		return nil, err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	subnets, ok := result["subnets"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid subnets format")
	}

	var subnetStrings []string
	for _, s := range subnets {
		if str, ok := s.(string); ok {
			subnetStrings = append(subnetStrings, str)
		}
	}

	return subnetStrings, nil
}

// HealthCheck checks if the coordinator is healthy.
func (c *CoordinatorClient) HealthCheck(ctx context.Context) error {
	_, err := c.doRequest(ctx, "GET", "/health", nil)
	return err
}

// CoordinatorStats holds coordinator connection statistics.
type CoordinatorStats struct {
	LastSuccessful time.Time
	LastHeartbeat  time.Time
	TotalRequests  int64
	FailedRequests int64
}

// GetStats returns coordinator client statistics.
func (c *CoordinatorClient) GetStats() CoordinatorStats {
	// Implementation would track these metrics
	return CoordinatorStats{}
}
