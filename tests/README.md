# SD-LAN Test Environment

This directory contains the test environment for SD-LAN development.

## Overview

The test environment uses Docker Compose to create:
- Multiple NAT scenarios (Full Cone, Port Restricted, Symmetric)
- Test coordinator server
- Test client nodes behind different NAT types

## Quick Start

```bash
# Build and start all services
make up

# Run basic connectivity tests
make test-connectivity

# View logs
make logs

# Clean up
make down
```

## NAT Scenarios

### Full Cone NAT (Easiest)
```bash
make test-fullcone
```
- Client A and B behind independent Full Cone NATs
- Should achieve direct P2P connection

### Port Restricted NAT (Harder)
```bash
make test-port-restricted
```
- Simulates more restrictive home routers
- May require multiple punch attempts

### Symmetric NAT (Hardest)
```bash
make test-symmetric
```
- Most challenging NAT type
- May require relay fallback

## Directory Structure

```
tests/
├── docker-compose.yml     # Main test orchestration
├── Makefile              # Test commands
├── config.client.yaml    # Sample client config
├── Dockerfile.client     # Client Docker image
├── README.md            # This file
└── unit/                # Unit tests
    ├── config_test.go
    ├── types_test.go
    └── nat_test.go
```

## Running Individual Tests

### Build Client Binary
```bash
make build-cli        # Linux AMD64 (default)
make build-cli GOOS=darwin GOARCH=arm64  # macOS Apple Silicon
make build-cli GOOS=windows GOARCH=amd64 # Windows
```

### Run Connectivity Tests
```bash
make test-connectivity  # Test coordinator API
make test-coordinator    # Full coordinator API tests
```

### Debug Commands
```bash
make exec-a            # Shell into client-a
make exec-b            # Shell into client-b
make exec-coord        # Shell into coordinator
make debug-nat         # Check NAT rules
make debug-routes      # Check routing tables
```

## Adding New Tests

### Unit Tests
Add Go tests to `tests/unit/`:
```bash
# Run unit tests
cd ..
go test ./tests/unit/...
```

### Integration Tests
Add Python/Shell scripts to test specific scenarios:
```bash
# Example: Test P2P connection
docker-compose exec client-a /bin/sh -c "sd-lan-cli status"
docker-compose exec client-b /bin/sh -c "sd-lan-cli peers"
```

## Network Topology

```
Internet
    |
    |  Docker bridge network (10.10.0.0/16)
    |
+-----------+     +-------------+     +-------------+
| NAT Type  |     | Coordinator |     | NAT Type   |
| Full Cone |-----|  10.10.x.5  |-----| Port Rest. |
| 10.10.10.x|     +-------------+     | 10.10.20.x |
|     |     |           |             |     |      |
|  client-a|           |             |  client-b  |
+-----------+           +-------------+------------+
```

## Safety Notes

- **ALL route/iptables changes are tested in Docker only**
- Use `dry_run: true` in config to preview changes
- Rollback is enabled by default for safety
- Never test destructive operations on production hosts

## Troubleshooting

### Services Not Starting
```bash
# Check Docker is running
docker ps

# Check container logs
docker-compose logs

# Rebuild images
docker-compose build --no-cache
```

### Connectivity Issues
```bash
# Verify networks exist
docker network ls | grep sd-lan

# Check firewall rules
docker-compose exec client-a iptables -L -n
```

### Coordinator Not Responding
```bash
# Check coordinator health
curl http://localhost:51821/health

# Check coordinator logs
docker-compose logs coordinator
```
