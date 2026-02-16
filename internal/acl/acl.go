package acl

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Policy represents ACL policy type
type Policy string

const (
	PolicyAllow Policy = "allow"
	PolicyDeny  Policy = "deny"
)

// ACLRule represents a single ACL rule
type ACLRule struct {
	PeerID     string   `json:"peer_id"`
	Policy     Policy   `json:"policy"`
	AllowedIPs []string `json:"allowed_ips,omitempty"`
	BlockedIPs []string `json:"blocked_ips,omitempty"`
	CreatedAt  string   `json:"created_at"`
}

// ACLInfo represents ACL configuration summary
type ACLInfo struct {
	DefaultPolicy string `json:"default_policy"`
	RulesCount    int    `json:"rules_count"`
	BlockedCount  int    `json:"blocked_count"`
}

// CheckRequest represents an ACL check request
type CheckRequest struct {
	PeerID   string `json:"peer_id"`
	TargetIP string `json:"target_ip"`
}

// CheckResponse represents an ACL check response
type CheckResponse struct {
	PeerID   string `json:"peer_id"`
	TargetIP string `json:"target_ip"`
	Allowed  bool   `json:"allowed"`
	Reason   string `json:"reason"`
}

// Client is an ACL client for the coordinator
type Client struct {
	baseURL string
	client  *http.Client
}

// NewClient creates a new ACL client
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// GetInfo returns ACL configuration summary
func (c *Client) GetInfo(ctx context.Context) (*ACLInfo, error) {
	url := fmt.Sprintf("%s/api/v1/acl", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var info ACLInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &info, nil
}

// GetRules returns all ACL rules
func (c *Client) GetRules(ctx context.Context) ([]ACLRule, error) {
	url := fmt.Sprintf("%s/api/v1/acl/rules", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var rules []ACLRule
	if err := json.NewDecoder(resp.Body).Decode(&rules); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return rules, nil
}

// SetDefaultPolicy sets the default ACL policy
func (c *Client) SetDefaultPolicy(ctx context.Context, policy Policy) error {
	url := fmt.Sprintf("%s/api/v1/acl/default", c.baseURL)

	body := struct {
		Policy string `json:"policy"`
	}{Policy: string(policy)}

	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	return nil
}

// AddRule adds or updates an ACL rule
func (c *Client) AddRule(ctx context.Context, rule ACLRule) error {
	url := fmt.Sprintf("%s/api/v1/acl/rules", c.baseURL)

	data, err := json.Marshal(rule)
	if err != nil {
		return fmt.Errorf("marshal body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	return nil
}

// RemoveRule removes an ACL rule
func (c *Client) RemoveRule(ctx context.Context, peerID string) error {
	url := fmt.Sprintf("%s/api/v1/acl/rules/%s", c.baseURL, peerID)

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("rule not found")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	return nil
}

// BlockPeer blocks a peer
func (c *Client) BlockPeer(ctx context.Context, peerID string) error {
	url := fmt.Sprintf("%s/api/v1/acl/block/%s", c.baseURL, peerID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusConflict {
		return fmt.Errorf("peer already blocked")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	return nil
}

// UnblockPeer unblocks a peer
func (c *Client) UnblockPeer(ctx context.Context, peerID string) error {
	url := fmt.Sprintf("%s/api/v1/acl/block/%s", c.baseURL, peerID)

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("peer not found in blocked list")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	return nil
}

// CheckAccess checks if a peer can access a target IP
func (c *Client) CheckAccess(ctx context.Context, peerID, targetIP string) (*CheckResponse, error) {
	url := fmt.Sprintf("%s/api/v1/acl/check/%s/%s", c.baseURL, peerID, targetIP)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var result CheckResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &result, nil
}

// GetBlockedPeers returns list of blocked peers
func (c *Client) GetBlockedPeers(ctx context.Context) ([]string, error) {
	url := fmt.Sprintf("%s/api/v1/acl/blocked", c.baseURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var result struct {
		BlockedPeers []string `json:"blocked_peers"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return result.BlockedPeers, nil
}
