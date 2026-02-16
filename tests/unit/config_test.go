package types_test

import (
	"os"
	"path/filepath"
	"testing"

	"sd-han/internal/config"
	"sd-han/pkg/types"
)

// =============================================
// Test Default Config
// =============================================

func TestDefaultConfig(t *testing.T) {
	cfg := config.DefaultConfig()

	if cfg.Subnet != "10.10.170.0/24" {
		t.Errorf("Expected default subnet '10.10.170.0/24', got '%s'", cfg.Subnet)
	}

	if cfg.Coordinator.URL != "http://localhost:51821" {
		t.Errorf("Expected default coordinator URL 'http://localhost:51821', got '%s'", cfg.Coordinator.URL)
	}

	if cfg.WireGuard.ListenPort != 51820 {
		t.Errorf("Expected default WG port 51820, got %d", cfg.WireGuard.ListenPort)
	}

	if cfg.WireGuard.Interface != "wg0" {
		t.Errorf("Expected default WG interface 'wg0', got '%s'", cfg.WireGuard.Interface)
	}

	if cfg.NAT.Enabled != true {
		t.Error("Expected NAT to be enabled by default")
	}

	if cfg.MTU.Mode != "auto" {
		t.Errorf("Expected default MTU mode 'auto', got '%s'", cfg.MTU.Mode)
	}
}

// =============================================
// Test Config Loading from File
// =============================================

func TestLoadConfigFromFile(t *testing.T) {
	// Create a temporary config file
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	configContent := `
node_id: test-node
alias_ip: 10.10.170.100
subnet: 10.10.170.0/24

coordinator:
  url: "http://coordinator.test:51821"
  heartbeat_interval: 60

wireguard:
  listen_port: 51830
  interface: "wg1"

nat_traversal:
  enabled: false

mtu:
  mode: "standard"
  manual_mtu: 1400

logging:
  level: "debug"
  file: "/tmp/test.log"

safety:
  dry_run: true
  rollback_enabled: false
  confirm_destructive: false
`

	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Verify values
	if cfg.NodeID != "test-node" {
		t.Errorf("Expected node_id 'test-node', got '%s'", cfg.NodeID)
	}

	if cfg.AliasIP != "10.10.170.100" {
		t.Errorf("Expected alias_ip '10.10.170.100', got '%s'", cfg.AliasIP)
	}

	if cfg.Subnet != "10.10.170.0/24" {
		t.Errorf("Expected subnet '10.10.170.0/24', got '%s'", cfg.Subnet)
	}

	if cfg.Coordinator.URL != "http://coordinator.test:51821" {
		t.Errorf("Expected coordinator URL 'http://coordinator.test:51821', got '%s'", cfg.Coordinator.URL)
	}

	if cfg.Coordinator.HeartbeatInterval != 60 {
		t.Errorf("Expected heartbeat_interval 60, got %d", cfg.Coordinator.HeartbeatInterval)
	}

	if cfg.WireGuard.ListenPort != 51830 {
		t.Errorf("Expected WG listen port 51830, got %d", cfg.WireGuard.ListenPort)
	}

	if cfg.WireGuard.Interface != "wg1" {
		t.Errorf("Expected WG interface 'wg1', got '%s'", cfg.WireGuard.Interface)
	}

	if cfg.NAT.Enabled != false {
		t.Error("Expected NAT to be disabled")
	}

	if cfg.MTU.Mode != "standard" {
		t.Errorf("Expected MTU mode 'standard', got '%s'", cfg.MTU.Mode)
	}

	if cfg.MTU.ManualMTU != 1400 {
		t.Errorf("Expected manual MTU 1400, got %d", cfg.MTU.ManualMTU)
	}

	if cfg.Logging.Level != "debug" {
		t.Errorf("Expected log level 'debug', got '%s'", cfg.Logging.Level)
	}

	if cfg.Safety.DryRun != true {
		t.Error("Expected dry_run to be true")
	}
}

// =============================================
// Test Config File Not Found
// =============================================

func TestLoadConfigNotFound(t *testing.T) {
	// When file doesn't exist, should use defaults BUT validation will fail
	// because node_id is required
	_, err := config.Load("/nonexistent/path/config.yaml")
	if err == nil {
		t.Error("Expected error for missing config (requires node_id)")
	}
	// This error is expected because defaults require node_id validation
	t.Logf("Expected error: %v", err)
}

// =============================================
// Test Environment Variable Overrides
// =============================================

func TestEnvironmentOverrides(t *testing.T) {
	// Create a minimal config file
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	configContent := `
node_id: file-node
alias_ip: 10.10.170.1
subnet: 10.10.170.0/24
`

	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	// Set environment variables
	os.Setenv("SD-HAN_NODE_ID", "env-node")
	os.Setenv("SD-HAN_ALIAS_IP", "10.10.170.200")
	os.Setenv("SD-HAN_WG_LISTEN_PORT", "51999")
	defer func() {
		os.Unsetenv("SD-HAN_NODE_ID")
		os.Unsetenv("SD-HAN_ALIAS_IP")
		os.Unsetenv("SD-HAN_WG_LISTEN_PORT")
	}()

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Verify environment overrides took effect
	if cfg.NodeID != "env-node" {
		t.Errorf("Expected node_id 'env-node', got '%s'", cfg.NodeID)
	}

	if cfg.AliasIP != "10.10.170.200" {
		t.Errorf("Expected alias_ip '10.10.170.200', got '%s'", cfg.AliasIP)
	}

	if cfg.WireGuard.ListenPort != 51999 {
		t.Errorf("Expected WG listen port 51999, got %d", cfg.WireGuard.ListenPort)
	}
}

// =============================================
// Test STUN Servers from Environment
// =============================================

func TestSTUNServersFromEnv(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	configContent := `
node_id: test-node
alias_ip: 10.10.170.1
subnet: 10.10.170.0/24
`

	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	os.Setenv("SD-HAN_STUN_SERVERS", "stun1.example.com:3478, stun2.example.com:3478")
	defer os.Unsetenv("SD-HAN_STUN_SERVERS")

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	if len(cfg.STUN.Servers) != 2 {
		t.Errorf("Expected 2 STUN servers, got %d", len(cfg.STUN.Servers))
	}

	if cfg.STUN.Servers[0] != "stun1.example.com:3478" {
		t.Errorf("Expected first STUN server 'stun1.example.com:3478', got '%s'", cfg.STUN.Servers[0])
	}

	if cfg.STUN.Servers[1] != "stun2.example.com:3478" {
		t.Errorf("Expected second STUN server 'stun2.example.com:3478', got '%s'", cfg.STUN.Servers[1])
	}
}

// =============================================
// Test Empty Config Path
// =============================================


// =============================================
// Test Invalid YAML
// =============================================

func TestLoadInvalidYAML(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	// Write invalid YAML
	if err := os.WriteFile(configPath, []byte("invalid: yaml: content:"), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	_, err := config.Load(configPath)
	if err == nil {
		t.Error("Expected error for invalid YAML, got nil")
	}
}

// =============================================
// Test Config Validation
// =============================================

func TestConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		modify  func(*types.Config)
		wantErr bool
	}{
		{
			name: "valid config",
			modify: func(c *types.Config) {
				c.NodeID = "test-node"
				c.AliasIP = "10.10.170.1"
			},
			wantErr: false,
		},
		{
			name: "missing node_id",
			modify: func(c *types.Config) {
				c.NodeID = ""
				c.AliasIP = "10.10.170.1"
			},
			wantErr: true,
		},
		{
			name: "missing alias_ip",
			modify: func(c *types.Config) {
				c.NodeID = "test-node"
				c.AliasIP = ""
			},
			wantErr: true,
		},
		{
			name: "invalid port number",
			modify: func(c *types.Config) {
				c.NodeID = "test-node"
				c.AliasIP = "10.10.170.1"
				c.WireGuard.ListenPort = 70000
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			tc.modify(cfg)

			err := cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
