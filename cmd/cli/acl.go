package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"
)

// ACLClient handles ACL operations with the coordinator
type ACLClient struct {
	baseURL string
	client  *http.Client
}

// NewACLClient creates a new ACL client
func NewACLClient(baseURL string) *ACLClient {
	return &ACLClient{
		baseURL: baseURL,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// ACLInfo represents ACL configuration summary
type ACLInfo struct {
	DefaultPolicy string `json:"default_policy"`
	RulesCount    int    `json:"rules_count"`
	BlockedCount  int    `json:"blocked_count"`
}

// ACLRule represents a single ACL rule
type ACLRule struct {
	PeerID     string   `json:"peer_id"`
	Policy     string   `json:"policy"`
	AllowedIPs []string `json:"allowed_ips,omitempty"`
	BlockedIPs []string `json:"blocked_ips,omitempty"`
	CreatedAt  string   `json:"created_at"`
}

// ACLCheckResult represents an ACL check result
type ACLCheckResult struct {
	PeerID   string `json:"peer_id"`
	TargetIP string `json:"target_ip"`
	Allowed  bool   `json:"allowed"`
	Reason   string `json:"reason"`
}

// GetInfo returns ACL configuration summary
func (c *ACLClient) GetInfo() (*ACLInfo, error) {
	url := c.baseURL + "/api/v1/acl"
	resp, err := c.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var info ACLInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, fmt.Errorf("decode failed: %w", err)
	}

	return &info, nil
}

// GetRules returns all ACL rules
func (c *ACLClient) GetRules() ([]ACLRule, error) {
	url := c.baseURL + "/api/v1/acl/rules"
	resp, err := c.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var rules []ACLRule
	if err := json.NewDecoder(resp.Body).Decode(&rules); err != nil {
		return nil, fmt.Errorf("decode failed: %w", err)
	}

	return rules, nil
}

// GetBlockedPeers returns list of blocked peers
func (c *ACLClient) GetBlockedPeers() ([]string, error) {
	url := c.baseURL + "/api/v1/acl/blocked"
	resp, err := c.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var result struct {
		BlockedPeers []string `json:"blocked_peers"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode failed: %w", err)
	}

	return result.BlockedPeers, nil
}

// SetDefaultPolicy sets the default ACL policy
func (c *ACLClient) SetDefaultPolicy(policy string) error {
	url := c.baseURL + "/api/v1/acl/default"

	body := strings.NewReader(fmt.Sprintf(`{"policy":"%s"}`, policy))
	resp, err := c.client.Post(url, "application/json", body)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	return nil
}

// AddACLRule adds or updates an ACL rule
func (c *ACLClient) AddACLRule(peerID, policy string, allowedIPs, blockedIPs []string) error {
	url := c.baseURL + "/api/v1/acl/rules"

	// Build request body
	reqBody := fmt.Sprintf(`{"peer_id":"%s","policy":"%s"`, peerID, policy)
	if len(allowedIPs) > 0 {
		reqBody += `,"allowed_ips":[`
		for i, ip := range allowedIPs {
			if i > 0 {
				reqBody += ","
			}
			reqBody += fmt.Sprintf(`"%s"`, ip)
		}
		reqBody += "]"
	}
	if len(blockedIPs) > 0 {
		reqBody += `,"blocked_ips":[`
		for i, ip := range blockedIPs {
			if i > 0 {
				reqBody += ","
			}
			reqBody += fmt.Sprintf(`"%s"`, ip)
		}
		reqBody += "]"
	}
	reqBody += "}"

	resp, err := c.client.Post(url, "application/json", nil)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("unexpected status: %d - %s", resp.StatusCode, string(body))
	}

	return nil
}

// RemoveACLRule removes an ACL rule
func (c *ACLClient) RemoveACLRule(peerID string) error {
	url := c.baseURL + "/api/v1/acl/rules/" + peerID
	req, err := http.NewRequest(http.MethodDelete, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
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
func (c *ACLClient) BlockPeer(peerID string) error {
	url := c.baseURL + "/api/v1/acl/block/" + peerID
	resp, err := c.client.Post(url, "application/json", nil)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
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
func (c *ACLClient) UnblockPeer(peerID string) error {
	url := c.baseURL + "/api/v1/acl/block/" + peerID
	req, err := http.NewRequest(http.MethodDelete, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("peer not found")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	return nil
}

// CheckACL checks if a peer can access a target IP
func (c *ACLClient) CheckACL(peerID, targetIP string) (*ACLCheckResult, error) {
	url := fmt.Sprintf("%s/api/v1/acl/check/%s/%s", c.baseURL, peerID, targetIP)
	resp, err := c.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var result ACLCheckResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode failed: %w", err)
	}

	return &result, nil
}

// Helper function to get coordinator URL from config
func getCoordinatorURL() string {
	// Try environment variable first
	if url := os.Getenv("SD_HAN_COORDINATOR_URL"); url != "" {
		return url
	}

	// Default to localhost for testing
	return "http://localhost:51821"
}

func runACLInfo() {
	client := NewACLClient(getCoordinatorURL())

	info, err := client.GetInfo()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("ACL Configuration")
	fmt.Println("================")
	fmt.Printf("Default Policy: %s\n", info.DefaultPolicy)
	fmt.Printf("Rules Count:    %d\n", info.RulesCount)
	fmt.Printf("Blocked Peers:  %d\n", info.BlockedCount)
}

func runACLList() {
	client := NewACLClient(getCoordinatorURL())

	rules, err := client.GetRules()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(rules) == 0 {
		fmt.Println("No ACL rules configured.")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "PEER ID\tPOLICY\tALLOWED IPs")
	fmt.Fprintln(w, "-------\t------\t-----------")

	for _, r := range rules {
		allowedIPs := ""
		if len(r.AllowedIPs) > 0 {
			allowedIPs = fmt.Sprintf("%v", r.AllowedIPs)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\n", r.PeerID, r.Policy, allowedIPs)
	}
	w.Flush()
}

func runACLBlocked() {
	client := NewACLClient(getCoordinatorURL())

	blocked, err := client.GetBlockedPeers()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(blocked) == 0 {
		fmt.Println("No blocked peers.")
		return
	}

	fmt.Println("Blocked Peers:")
	for _, p := range blocked {
		fmt.Printf("  - %s\n", p)
	}
}

func runACLDefault(policy string) {
	if policy != "allow" && policy != "deny" {
		fmt.Fprintf(os.Stderr, "Error: policy must be 'allow' or 'deny'\n")
		os.Exit(1)
	}

	client := NewACLClient(getCoordinatorURL())

	if err := client.SetDefaultPolicy(policy); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Default policy set to: %s\n", policy)
}

func runACLAllow(peerID string, ips []string) {
	client := NewACLClient(getCoordinatorURL())

	if err := client.AddACLRule(peerID, "allow", ips, nil); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Allow rule added for: %s\n", peerID)
}

func runACLDeny(peerID string, ips []string) {
	client := NewACLClient(getCoordinatorURL())

	if err := client.AddACLRule(peerID, "deny", nil, ips); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Deny rule added for: %s\n", peerID)
}

func runACLRemove(peerID string) {
	client := NewACLClient(getCoordinatorURL())

	if err := client.RemoveACLRule(peerID); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("ACL rule removed for: %s\n", peerID)
}

func runACLBlock(peerID string) {
	client := NewACLClient(getCoordinatorURL())

	if err := client.BlockPeer(peerID); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Peer blocked: %s\n", peerID)
}

func runACLUnblock(peerID string) {
	client := NewACLClient(getCoordinatorURL())

	if err := client.UnblockPeer(peerID); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Peer unblocked: %s\n", peerID)
}

func runACLCheck(peerID, targetIP string) {
	client := NewACLClient(getCoordinatorURL())

	result, err := client.CheckACL(peerID, targetIP)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("ACL Check Result")
	fmt.Println("================")
	fmt.Printf("Peer:    %s\n", result.PeerID)
	fmt.Printf("Target:  %s\n", result.TargetIP)
	fmt.Printf("Allowed: %v\n", result.Allowed)
	fmt.Printf("Reason:  %s\n", result.Reason)
}

// Main ACL command handler for cobra integration
func handleACLCommand(args []string) {
	if len(args) < 1 {
		printACLUsage()
		os.Exit(1)
	}

	subCmd := args[0]

	switch subCmd {
	case "info", "list", "blocked":
		runSimpleACL(subCmd)
	case "default":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Error: 'default' requires a policy argument\n")
			os.Exit(1)
		}
		runACLDefault(args[1])
	case "allow":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Error: 'allow' requires a peer_id argument\n")
			os.Exit(1)
		}
		runACLAllow(args[2], parseIPs(args[2]))
	case "deny":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Error: 'deny' requires a peer_id argument\n")
			os.Exit(1)
		}
		runACLDeny(args[2], parseIPs(args[2]))
	case "remove":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Error: 'remove' requires a peer_id argument\n")
			os.Exit(1)
		}
		runACLRemove(args[1])
	case "block":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Error: 'block' requires a peer_id argument\n")
			os.Exit(1)
		}
		runACLBlock(args[1])
	case "unblock":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Error: 'unblock' requires a peer_id argument\n")
			os.Exit(1)
		}
		runACLUnblock(args[1])
	case "check":
		if len(args) < 3 {
			fmt.Fprintf(os.Stderr, "Error: 'check' requires peer_id and target_ip\n")
			os.Exit(1)
		}
		runACLCheck(args[1], args[2])
	case "help", "--help", "-h":
		printACLUsage()
	default:
		fmt.Fprintf(os.Stderr, "Error: unknown subcommand: %s\n", subCmd)
		printACLUsage()
		os.Exit(1)
	}
}

func runSimpleACL(subCmd string) {
	switch subCmd {
	case "info":
		runACLInfo()
	case "list":
		runACLList()
	case "blocked":
		runACLBlocked()
	}
}

func printACLUsage() {
	fmt.Println(`Usage: sd-han-cli acl <command> [arguments]

Commands:
  acl info               Show ACL configuration summary
  acl list               List all ACL rules
  acl blocked            List blocked peers
  acl default <policy>   Set default policy (allow|deny)
  acl allow <peer_id>    Allow all access for peer
  acl deny <peer_id>     Deny all access for peer
  acl remove <peer_id>   Remove ACL rule
  acl block <peer_id>    Block peer from connecting
  acl unblock <peer_id>  Unblock peer
  acl check <peer_id> <target_ip>  Check if peer can access IP

Examples:
  sd-han-cli acl info
  sd-han-cli acl default allow
  sd-han-cli acl allow client-a
  sd-han-cli acl deny client-b
  sd-han-cli acl block unknown-node
  sd-han-cli acl check client-a 10.10.170.1
`)
}

func parseIPs(s string) []string {
	// Simple comma-separated parser
	var result []string
	var current []byte
	for _, c := range s {
		if c == ',' {
			if len(current) > 0 {
				result = append(result, string(current))
				current = nil
			}
		} else if c != ' ' {
			current = append(current, byte(c))
		}
	}
	if len(current) > 0 {
		result = append(result, string(current))
	}
	return result
}
