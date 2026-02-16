// Package config provides configuration loading and validation for SD-LAN.
//
// This package handles loading configuration from YAML files, applying environment
// variable overrides, and validating the configuration.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"sd-lan/pkg/types"
)

// DefaultConfig returns the default configuration.
func DefaultConfig() *types.Config {
	return &types.Config{
		NodeID:   "",
		AliasIP:  "",
		Subnet:   "10.10.170.0/24",
		Coordinator: types.CoordinatorCfg{
			URL:              "http://localhost:51821",
			HeartbeatInterval: 30,
		},
		WireGuard: types.WireGuardCfg{
			ListenPort: 51820,
			Interface:  "wg0",
		},
		NAT: types.NATCfg{
			Enabled:           true,
			PunchInterval:     1,
			PunchCount:       10,
			KeepaliveInterval: 20,
			AutoTraverseThresh: 3,
		},
		STUN: types.STUNCfg{
			Servers: []string{},
			Timeout: 5,
		},
		MTU: types.MTUCfg{
			Mode:        "auto",
			ManualMTU:   1426,
			NetworkType: "vpn",
		},
		Logging: types.LoggingCfg{
			Level:       "info",
			File:        "/var/log/sd-lan/daemon.log",
			MaxSize:     "10M",
			BackupCount: 3,
		},
		Safety: types.SafetyCfg{
			DryRun:            false,
			RollbackEnabled:   true,
			ConfirmDestructive: true,
		},
	}
}

// Load reads configuration from a YAML file and applies environment overrides.
func Load(path string) (*types.Config, error) {
	// Apply defaults
	cfg := DefaultConfig()

	// Load from file if it exists
	if path != "" {
		if _, err := os.Stat(path); err == nil {
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("failed to read config file: %w", err)
			}

			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, fmt.Errorf("failed to parse config file: %w", err)
			}
		}
	}

	// Apply environment variable overrides
	applyEnvOverrides(cfg)

	// Validate configuration
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}

	return cfg, nil
}

// applyEnvOverrides applies environment variable overrides to the configuration.
func applyEnvOverrides(cfg *types.Config) {
	// Node ID
	if v := os.Getenv("SD_LAN_NODE_ID"); v != "" {
		cfg.NodeID = v
	}

	// Alias IP
	if v := os.Getenv("SD_LAN_ALIAS_IP"); v != "" {
		cfg.AliasIP = v
	}

	// Subnet
	if v := os.Getenv("SD_LAN_SUBNET"); v != "" {
		cfg.Subnet = v
	}

	// Coordinator URL
	if v := os.Getenv("SD_LAN_COORDINATOR_URL"); v != "" {
		cfg.Coordinator.URL = v
	}

	// Coordinator heartbeat interval
	if v := os.Getenv("SD_LAN_COORDINATOR_HEARTBEAT"); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			cfg.Coordinator.HeartbeatInterval = i
		}
	}

	// WireGuard listen port
	if v := os.Getenv("SD_LAN_WG_LISTEN_PORT"); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			cfg.WireGuard.ListenPort = i
		}
	}

	// WireGuard interface
	if v := os.Getenv("SD_LAN_WG_INTERFACE"); v != "" {
		cfg.WireGuard.Interface = v
	}

	// NAT traversal enabled
	if v := os.Getenv("SD_LAN_NAT_ENABLED"); v != "" {
		cfg.NAT.Enabled = strings.ToLower(v) == "true"
	}

	// STUN servers (comma-separated)
	if v := os.Getenv("SD_LAN_STUN_SERVERS"); v != "" {
		servers := strings.Split(v, ",")
		for i := range servers {
			servers[i] = strings.TrimSpace(servers[i])
		}
		cfg.STUN.Servers = servers
	}

	// STUN timeout
	if v := os.Getenv("SD_LAN_STUN_TIMEOUT"); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			cfg.STUN.Timeout = i
		}
	}

	// Safety dry-run mode
	if v := os.Getenv("SD_LAN_SAFETY_DRY_RUN"); v != "" {
		cfg.Safety.DryRun = strings.ToLower(v) == "true"
	}

	// Logging level
	if v := os.Getenv("SD_LAN_LOG_LEVEL"); v != "" {
		cfg.Logging.Level = v
	}
}

// LoadConfig loads configuration from the specified path.
func LoadConfig(path string) (*types.Config, error) {
	return Load(path)
}
