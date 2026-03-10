# CLAUDE.md - AI Agent Guide for SD-HAN

This document helps AI agents understand and contribute to the SD-HAN project.

## Project Overview

**SD-HAN** (Software Defined Home Area Network) is a WireGuard-based VPN solution for connecting nodes across cities via a coordinator server.

### Key Technologies
- **Go 1.25+** - Main implementation language (daemon, CLI, coordinator)
- **WireGuard** - VPN tunnel protocol (via wireguard-go)
- **STUN** - NAT traversal detection
- **UDP Hole Punching** - P2P connection establishment
- **SQLite** - Coordinator node persistence (via JSON file)

### Architecture
```
┌─────────────┐     ┌─────────────────┐     ┌─────────────┐
│   Client A  │◄───►│   Coordinator   │◄───►│   Client B  │
│  (Behind   │     │  (Aliyun VPS)   │     │  (Behind   │
│   NAT)     │     │   :51821        │     │   NAT)     │
└─────────────┘     └─────────────────┘     └─────────────┘
        │                    │                     │
        └──── P2P via UDP Hole Punching ───────────┘
              (or relay if NAT prevents it)
```

## Project Structure

```
sd-han/
├── cmd/                    # CLI entrypoints
│   ├── daemon/main.go     # Daemon entrypoint
│   ├── cli/main.go        # CLI tool
│   ├── p2p/main.go        # Standalone P2P tool
│   ├── sdhand/main.go     # Coordinator server (Go)
│   └── winsvc/main.go     # Windows service entrypoint
├── internal/              # Private packages
│   ├── config/            # Configuration parsing
│   ├── daemon/            # Daemon core logic
│   │   ├── coordinator.go   # Coordinator client
│   │   └── peer_manager.go  # Peer state tracking
│   ├── nat/               # NAT traversal (detection + hole punching)
│   │   └── nat.go            # All NAT logic (no detector.go/puncher.go)
│   ├── wireguard/         # WireGuard integration
│   ├── mtu/               # MTU management
│   ├── route/             # Route management
│   ├── platform/          # OS abstraction (Linux/macOS/Windows)
│   ├── acl/               # ACL management
│   └── p2p/               # P2P protocol implementation
├── pkg/                   # Public packages
│   ├── socket/            # Unix socket IPC
│   ├── wait/              # Backoff wait utilities
│   ├── logger/            # Logging utilities
│   └── types/             # Core data structures
├── coordinator/           # Coordinator deployment
│   └── Dockerfile.go     # Go coordinator Docker image
└── tests/                # Tests
    ├── unit/             # Unit tests
    └── integration/      # Integration tests (docker-compose based)
```

## Common Tasks

### Running Tests
```bash
# All tests
go test ./... -v

# Single test file
go test ./tests/unit/nat_test.go -v

# Single test function
go test -v -run TestNATDetection ./tests/unit/

# Unit tests only
go test ./tests/unit/... -v

# Integration tests (requires docker-compose)
cd tests && docker-compose up -d
go test ./tests/integration/... -v

# With coverage
go test -cover ./...
```

### Building
```bash
# Build all binaries (daemon, CLI, P2P, Coordinator)
make build

# Build specific binary
make build-daemon
make build-cli
make build-p2p
make build-coordinator

# Build for all platforms
make build-all

# Cross-compile for specific OS/arch
GOOS=linux GOARCH=amd64 make build
GOOS=darwin GOARCH=arm64 make build

# Run linter
make lint

# Format code
make format

# Vet
make vet
```

### Running Locally
```bash
# Start coordinator (Go implementation)
make run-coordinator

# Start daemon
./bin/sd-han-daemon-linux-amd64 --config config.yaml

# Or use make
make run-daemon
```

### Running Integration Tests
```bash
# Start test environment
cd tests && docker-compose up -d

# Run Go integration tests
go test ./tests/integration/... -v

# Stop environment
cd tests && docker-compose down
```

## Code Conventions

### Go Standards
- **Line length**: Max 120 characters
- **Naming**: camelCase for variables, PascalCase for exports
- **Error handling**: Always handle errors explicitly, no `_` ignores
- **Context**: Pass `context.Context` as first argument to long-running functions

### Module Patterns

#### NAT Type Definition
```go
// NATType represents the type of NAT (from pkg/types/types.go)
type NATType string

const (
    NATFullCone       NATType = "full_cone"
    NATPortRestricted NATType = "port_restricted"
    NATSymmetric      NATType = "symmetric"
    NATPublic         NATType = "public"
    NATPortForward    NATType = "port_forward"
    NATUnknown        NATType = "unknown"
)

// CanPunch returns true if this NAT type supports hole punching
func (n NATType) CanPunch() bool {
    return n == NATFullCone || n == NATPortRestricted || n == NATPublic || n == NATPortForward
}
```

#### Platform Interface
```go
type Platform interface {
    ConfigureWireGuard() error
    AddRoute(destination string, gateway string) error
    RemoveRoute(destination string) error
    ConfigureNAT() error
    DisableNAT() error
    GetDefaultGateway() (string, error)
    GetOutboundInterface() (string, error)
    GetLocalIPs() ([]netip.Addr, error)
    SetupFirewall() error
    ResetFirewall() error
    EnableIPForwarding() error
    DisableIPForwarding() error
    WaitForInterface(name string, timeout int) error
    GetPublicIP() (string, error)
}
```

#### Message Format (UDP Hole Punching)
```
Bytes 0-15:  "SD-HAN-HANDSHAKE" (magic)
Bytes 16-17: Peer port (big-endian uint16)
Bytes 18-25: Timestamp (big-endian uint64)
```

### Test Structure
```go
func TestFeature(t *testing.T) {
    tests := []struct {
        name string
        input string
        expected string
    }{
        {"case1", "input", "expected"},
    }

    for _, tc := range tests {
        t.Run(tc.name, func(t *testing.T) {
            result := YourFunction(tc.input)
            if result != tc.expected {
                t.Errorf("Expected %s, got %s", tc.expected, result)
            }
        })
    }
}
```

## NAT Traversal Logic

### NAT Types (pkg/types/types.go)
- `public` - No NAT, direct connection
- `full_cone` - Full cone NAT (easiest to traverse)
- `port_restricted` - Port-restricted cone NAT
- `symmetric` - Symmetric NAT (hardest, requires relay)
- `port_forward` - Port forwarding configured
- `unknown` - Unable to determine

### Compatibility Matrix
| Local NAT | Peer NAT | Can P2P? | Notes |
|-----------|----------|----------|-------|
| Full Cone | Full Cone | ✅ Yes | Easiest case |
| Full Cone | Port Restricted | ✅ Yes | Works |
| Full Cone | Symmetric | ✅ Yes | Full cone punches through |
| Port Restricted | Port Restricted | ✅ Yes | Needs careful timing |
| Port Restricted | Symmetric | ❌ No | Needs relay |
| Symmetric | Symmetric | ❌ No | Needs relay |

### Detection Modes
- **Mode 0 (Simple)**: Both ends are public/easy NAT
- **Mode 1**: HardNAT ↔ EasyNAT, peer is port-preserving
- **Mode 2**: HardNAT ↔ EasyNAT, peer is irregular
- **Mode 3**: HardNAT ↔ HardNAT, both regular
- **Mode 4**: HardNAT ↔ HardNAT, one regular, one not

## Key Files to Understand

1. **`pkg/types/types.go`** - Core data structures (NAT types, peer state, config)
2. **`internal/nat/nat.go`** - NAT classification and hole punching logic
3. **`internal/wireguard/keys.go`** - WireGuard key generation
4. **`internal/daemon/coordinator.go`** - Coordinator HTTP client
5. **`coordinator/main.py`** - Flask server handling node registration and peer lists
6. **`internal/p2p/p2p.go`** - P2P protocol implementation
7. **`cmd/cli/main.go`** - CLI tool implementation

## Development Workflow

1. **Pick a task** from the plan or create an issue
2. **Write tests first** (TDD approach)
3. **Implement the feature**
4. **Run tests**: `go test ./...`
5. **Run linter**: `make lint`
6. **Create PR** with clear description

## Safety Principles

⚠️ **Important**: When modifying network/routing:

1. **Always test in Docker first** - Never test iptables changes on host
2. **Dry-run mode** - Preview changes before applying
3. **Rollback capability** - Any change must be revertible
4. **Default deny** - Firewall rules should be explicit allow only

## Configuration

### Environment Variables
| Variable | Description |
|----------|-------------|
| `SD-HAN_NODE_ID` | Node identifier |
| `SD-HAN_ALIAS_IP` | VPN IP address |
| `SD-HAN_WG_LISTEN_PORT` | WireGuard listen port |
| `SD-HAN_STUN_SERVERS` | Comma-separated STUN servers |

### Config File (config.yaml)
```yaml
node_id: "my-node"
alias_ip: "10.10.170.1"
subnet: "10.10.170.0/24"

coordinator:
  url: "http://coordinator.example.com:51821"
  heartbeat_interval: 30

wireguard:
  listen_port: 51820
  interface: "wg0"

nat_traversal:
  enabled: true
  punch_interval: 1
  punch_count: 10
  keepalive_interval: 20
  auto_traverse_threshold: 3

stun:
  servers: []
  timeout: 5

mtu:
  mode: "auto"
  manual_mtu: 1426
  network_type: "vpn"

logging:
  level: "info"
  file: "/var/log/sd-han/daemon.log"
  max_size: "10M"
  backup_count: 3

safety:
  dry_run: false
  rollback_enabled: true
  confirm_destructive: true
```

## Common Errors and Solutions

### "NAT traversal failed"
- Check if both peers support the required NAT types
- Ensure UDP port is not blocked by firewall
- Try increasing traversal timeout

### "WireGuard handshake timeout"
- Verify public keys are correct
- Check if NAT keepalive is enabled
- Ensure both ends have matching AllowedIPs

## APIs and Protocols

### Coordinator REST API
- `GET /health` - Health check
- `POST /api/v1/nodes/register` - Register a node
- `POST /api/v1/nodes/{id}/heartbeat` - Send heartbeat
- `GET /api/v1/nodes` - List all nodes
- `GET /api/v1/acl` - Get ACL rules
- `GET /api/v1/acl/rules` - List ACL rules
- `PUT /api/v1/acl/default` - Set default ACL policy

### Message Types (pkg/types/types.go)
```go
const (
    MsgTypeRegister            = "register"
    MsgTypePeerList            = "peer_list"
    MsgTypeHeartbeat           = "heartbeat"
    MsgTypeTraversalRequest    = "traversal_request"
    MsgTypeTraversalResponse   = "traversal_response"
    MsgTypeNodeJoined          = "node_joined"
    MsgTypeNodeLeft            = "node_left"
    MsgTypeError               = "error"
)
```

## Performance Considerations

- **Keepalive**: 20 seconds for NAT traversal
- **TTL**: Varies by connection type (P2P: 40 min, Relay: 13 min)
- **MTU**: Auto-detected, default 1420

## CLI Commands (sd-han-cli)

```bash
# Status
sd-han-cli status           # Show daemon status
sd-han-cli -json status    # JSON output

# Peers
sd-han-cli peers           # List connected peers

# NAT
sd-han-cli nat             # Show cached NAT info
sd-han-cli detect-nat      # Run STUN detection

# Config
sd-han-cli config          # Show current config

# Stats
sd-han-cli stats           # Traffic statistics

# Connect/Disconnect
sd-han-cli connect <peer>  # Connect to peer
sd-han-cli disconnect <peer> # Disconnect from peer
```

## P2P Tool Commands (sd-han-p2p)

```bash
# Discover public IP:port
sd-han-p2p discover -port 51820

# Listen for incoming P2P connections
sd-han-p2p listen -id mynode -port 51820

# Connect to peer
sd-han-p2p connect -id mynode -peer othernode -host 203.0.113.50 -port 51820
```
