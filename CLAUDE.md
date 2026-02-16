# CLAUDE.md - AI Agent Guide for SD-HAN

This document helps AI agents understand and contribute to the SD-HAN project.

## Project Overview

**SD-HAN** (Software Defined Home Area Network) is a WireGuard-based VPN solution for connecting nodes across cities via a coordinator server.

### Key Technologies
- **Go 1.21+** - Main implementation language
- **Python/FastAPI** - Coordinator server
- **WireGuard** - VPN tunnel protocol
- **STUN** - NAT traversal detection
- **UDP Hole Punching** - P2P connection establishment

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
│   └── cli/main.go        # CLI tool
├── internal/              # Private packages
│   ├── config/            # Configuration parsing
│   ├── daemon/            # Daemon core logic
│   │   ├── coordinator.go   # Coordinator client
│   │   └── peer_manager.go   # Peer state tracking
│   ├── nat/               # NAT traversal
│   │   ├── detector.go       # STUN client
│   │   └── puncher.go        # UDP hole punching
│   ├── wireguard/         # WireGuard integration
│   ├── mtu/               # MTU management
│   ├── route/             # Route management
│   └── platform/          # OS abstraction (Linux/macOS/Windows)
├── pkg/                   # Public packages
│   ├── socket/            # Unix socket IPC
│   ├── utils/             # Utilities
│   └── types/             # Core data structures
├── coordinator/           # Python coordinator server
│   ├── main.py           # FastAPI server
│   ├── acl.py            # ACL implementation
│   └── models.py         # Database models
└── tests/                # Tests
    ├── unit/             # Unit tests
    └── integration/      # Integration tests
```

## Common Tasks

### Running Tests
```bash
# All tests
go test ./tests/... -v

# Unit tests only
go test ./tests/unit/...

# Integration tests (requires coordinator)
COORDINATOR_URL=http://localhost:51821 go test ./tests/integration/...
```

### Building
```bash
# Build daemon
make build

# Build for all platforms
make build-all

# Run linter
make lint
```

### Running Locally
```bash
# Start coordinator
cd coordinator && python main.py

# Start daemon
./sdhan-daemon --config config.yaml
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
// NATType represents the type of NAT
type NATType string

const (
    NATFullCone      NATType = "full_cone"
    NATPortRestricted NATType = "port_restricted"
    NATSymmetric     NATType = "symmetric"
    NATPublic        NATType = "public"
    NATUnknown       NATType = "unknown"
)

// CanPunch returns true if this NAT type supports hole punching
func (n NATType) CanPunch() bool {
    return n == NATFullCone || n == NATPortRestricted || n == NATPublic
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

1. **`internal/nat/nat.go`** - NAT classification and traversal logic
2. **`internal/wireguard/keys.go`** - WireGuard key generation
3. **`internal/daemon/coordinator.go`** - Coordinator API client
4. **`coordinator/main.py`** - Coordinator REST API
5. **`pkg/types/types.go`** - Core data structures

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
wireguard:
  listen_port: 51820
  interface: "wg0"
nat_traversal:
  enabled: true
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
- `POST /api/v1/nodes/register` - Register a node
- `POST /api/v1/nodes/{id}/heartbeat` - Send heartbeat
- `GET /api/v1/nodes` - List all nodes
- `GET /api/v1/acl` - Get ACL rules

### Message Types (Go types)
```go
const (
    MsgTypeRegister     = "register"
    MsgTypeHeartbeat    = "heartbeat"
    MsgTypePeers        = "peers"
    MsgTypePunch        = "punch"
    MsgTypeRelayOffer   = "relay_offer"
    MsgTypeRelayAnswer  = "relay_answer"
)
```

## Performance Considerations

- **Keepalive**: 20 seconds for NAT traversal
- **TTL**: Varies by connection type (P2P: 40 min, Relay: 13 min)
- **MTU**: Auto-detected, default 1420

## Useful Commands

```bash
# Generate WireGuard keys
go run ./cmd/cli keys generate

# Check NAT type
go run ./cmd/cli nat detect

# List peers
go run ./cmd/cli peers list

# View logs
journalctl -u sd-han -f
```
