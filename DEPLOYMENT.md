# SDHAN Deployment Guide

This guide covers deploying SDHAN (Software-Defined Home Area Network) in production.

## Overview

SDHAN is a WireGuard-based virtual LAN solution that enables secure peer-to-peer connections across different networks and NAT types.

### Architecture

```
┌─────────────────┐     ┌──────────────────┐     ┌─────────────────┐
│   Node A        │     │   Coordinator   │     │   Node B        │
│  (Beijing)      │◄────►│   (Aliyun)     │◄────►│  (Shanghai)     │
│  10.10.170.1    │     │   API + WebSocket│    │  10.10.170.2   │
│  NAT: Full Cone │     │   SQLite DB     │     │  NAT: Symmetric │
└─────────────────┘     └──────────────────┘     └─────────────────┘
         │                       │                        │
         └───────────────────────┴────────────────────────┘
                          P2P via UDP Hole Punching
```

## Supported Platforms

### Platform Support Matrix

| Platform | Version | Service Manager | WireGuard Mode | Status |
|----------|---------|----------------|----------------|--------|
| **Linux** | Kernel 5.4+ (5.0+ rec.) | systemd | Native/Userspace | ✅ Full |
| **macOS** | 12+ (Monterey) | launchd | Userspace | ✅ Full |
| **Windows** | 10 1903+ / Server 2016+ | NSSM | Userspace | ✅ Full |
| **FreeBSD** | 13.0+ | rc.d | Userspace | ✅ Full |

### Version Details

#### Linux
- **Kernel**: 5.4+ for native WireGuard (wireguard-linux module)
- **Older Kernels**: Use `wireguard-go` (userspace implementation)
- **Compatible Distros**:
  - Ubuntu 20.04+
  - Debian 11+
  - RHEL 8+ / CentOS 8+
  - Fedora 34+
  - Arch Linux
  - openSUSE Leap 15.4+
- **Service Manager**: systemd

#### macOS
- **Version**: 12 Monterey or later recommended (11 Big Sur minimum)
- **Architecture**: Intel (amd64) & Apple Silicon (arm64)
- **WireGuard**: Uses `wireguard-go` (userspace)
- **Optional**: [WireGuard for macOS](https://www.wireguard.com/install/) for kernel module
- **Service Manager**: launchd

#### Windows
- **Version**: Windows 10 1903+ or Windows Server 2016+
- **Recommended**: Windows 11 / Server 2022 for best performance
- **WireGuard**: Uses `wireguard-go` (userspace)
- **Service Manager**: NSSM (Non-Sucking Service Manager)

#### FreeBSD
- **Version**: 13.0+ (tested), 12.x should work
- **WireGuard**: Uses `wireguard-go` (no native kernel support)
- **Service Manager**: rc.d

### WireGuard Implementation Mode

| Platform | Native Kernel Module | Userspace (wireguard-go) |
|----------|---------------------|-------------------------|
| Linux | ✅ kernel 5.5+ | ✅ always available |
| macOS | ⚠️ requires external driver | ✅ default |
| Windows | ⚠️ requires WDK | ✅ default |
| FreeBSD | ❌ not available | ✅ default |

**Note**: SDHAN uses `wireguard-go` by default on all platforms for maximum compatibility. Native kernel modules provide better performance but require additional installation on non-Linux platforms.

### Platform-Specific Documentation

Detailed platform-specific guides are available:
- [Linux (systemd)](deploy/systemd/)
- [macOS (launchd)](deploy/launchd/README.md)
- [Windows (NSSM)](deploy/windows/README.md)
- [FreeBSD (rc.d)](deploy/freebsd/README.md)

## Deployment Options

### Option 1: Docker/Podman (Recommended)

#### Coordinator
```bash
# Build coordinator image (Go implementation)
cd sdhan/coordinator
docker build -t sdhan-coordinator .

# Run coordinator
docker run -d \
  --name sdhan-coordinator \
  -p 51821:51821 \
  -v /data/sdhan:/var/lib/sdhan \
  sdhan-coordinator
```

#### Client Nodes
```bash
# Build client image
cd sdhan
docker build -t sdhan-client -f tests/Dockerfile.client .

# Run client
docker run -d \
  --name sdhan-client \
  --cap-add NET_ADMIN \
  --device /dev/net/tun \
  sdhan-client
```

## Platform-Specific Installation

### Linux (systemd)

```bash
# Build or download binaries for Linux
make build-linux

# Install binaries and systemd services
sudo make install

# Create config directory
sudo mkdir -p /etc/sdhan
sudo cp config.yaml.example /etc/sdhan/config.yaml

# Install coordinator service (if running coordinator server)
sudo make install-coordinator

# Enable and start services
sudo systemctl enable sdhan-daemon sdhan-coordinator
sudo systemctl start sdhan-daemon sdhan-coordinator

# Check status
sudo systemctl status sdhan-daemon
sudo systemctl status sdhan-coordinator

# View logs
sudo journalctl -u sdhan-daemon -f
sudo journalctl -u sdhan-coordinator -f
```

**Manual Service Installation:**
```bash
# Daemon service
sudo cp deploy/systemd/sdhan-daemon.service /etc/systemd/system/

# Coordinator service (Go implementation)
sudo cp deploy/systemd/sdhan-coordinator.service /etc/systemd/system/

sudo systemctl daemon-reload
sudo systemctl enable sdhan-daemon sdhan-coordinator
sudo systemctl start sdhan-daemon sdhan-coordinator
```

### macOS (launchd)

```bash
# Build for macOS
make build-darwin

# Create directories
mkdir -p ~/Library/LaunchAgents
mkdir -p /var/log/sdhan
mkdir -p /etc/sdhan

# Copy binary
cp bin/sdhan-daemon-darwin-amd64 /usr/local/bin/sdhan-daemon
cp bin/sdhan-cli-darwin-amd64 /usr/local/bin/sdhan-cli

# Install launchd plist (per-user)
cp deploy/launchd/com.sdhan.daemon.plist ~/Library/LaunchAgents/

# Or for system-wide (requires root)
sudo cp deploy/launchd/com.sdhan.daemon.plist /Library/LaunchDaemons/

# Load and start service
launchctl load ~/Library/LaunchAgents/com.sdhan.daemon.plist
launchctl start com.sdhan.daemon

# Check status
launchctl list | grep sdhan

# Manage service
launchctl stop com.sdhan.daemon    # Stop
launchctl start com.sdhan.daemon   # Start
launchctl unload ~/Library/LaunchAgents/com.sdhan.daemon.plist  # Unload

# View logs
tail -f /var/log/sdhan/daemon.log
```

**Homebrew Alternative (when available):**
```bash
brew install sdhan
brew services start sdhan
brew services list
```

### Windows (NSSM)

```powershell
# Build for Windows
make build-windows

# Install NSSM (if not installed)
choco install nssm

# Create directories
mkdir "C:\Program Files\SDHAN"
mkdir "C:\Program Files\SDHAN\logs"

# Copy binary
cp bin/sdhan-daemon-windows-amd64.exe "C:\Program Files\SDHAN\"
cp config.yaml.example "C:\Program Files\SDHAN\config.yaml"

# Edit config.yaml with your settings

# Install service using NSSM
nssm install sdhan-daemon "C:\Program Files\SDHAN\sdhan-daemon-windows-amd64.exe"
nssm set sdhan-daemon AppParameters "-config C:\Program Files\SDHAN\config.yaml"
nssm set sdhan-daemon AppDirectory "C:\Program Files\SDHAN"
nssm set sdhan-daemon DisplayName "SDHAN Daemon"
nssm set sdhan-daemon Description "Software Defined Home Area Network - VPN daemon"
nssm set sdhan-daemon AppStdout "C:\Program Files\SDHAN\logs\daemon.log"
nssm set sdhan-daemon AppStderr "C:\Program Files\SDHAN\logs\daemon.log"
nssm set sdhan-daemon AppExit Default 1

# Start the service
nssm start sdhan-daemon

# Manage service
nssm status sdhan-daemon      # Check status
nssm stop sdhan-daemon        # Stop
nssm restart sdhan-daemon      # Restart
nssm edit sdhan-daemon         # Edit parameters
nssm remove sdhan-daemon confirm  # Remove service
```

**Using sc.exe (built-in):**
```powershell
# Create service (basic, no logging)
sc create sdhan-daemon binPath= "C:\Program Files\SDHAN\sdhan-daemon-windows-amd64.exe -config C:\Program Files\SDHAN\config.yaml"
sc config sdhan-daemon start= auto
sc start sdhan-daemon
```

### FreeBSD (rc.d)

```bash
# Build for FreeBSD
make build-freebsd

# Create directories
sudo mkdir -p /usr/local/etc/rc.d
sudo mkdir -p /var/log/sdhan
sudo mkdir -p /etc/sdhan

# Copy binary
sudo cp bin/sdhan-daemon-freebsd-amd64 /usr/local/bin/sdhan-daemon
sudo cp bin/sdhan-cli-freebsd-amd64 /usr/local/bin/sdhan-cli

# Copy rc.d script
sudo cp deploy/freebsd/sdhan /usr/local/etc/rc.d/sdhan
sudo chmod +x /usr/local/etc/rc.d/sdhan

# Copy config
sudo cp config.yaml.example /etc/sdhan/config.yaml

# Enable service
echo 'sd_han_enable="YES"' | sudo tee -a /etc/rc.conf
echo 'sd_han_config="/etc/sdhan/config.yaml"' | sudo tee -a /etc/rc.conf

# Start service
sudo service sdhan start

# Manage service
sudo service sdhan status    # Check status
sudo service sdhan stop      # Stop
sudo service sdhan restart   # Restart
sudo service sdhan reload    # Reload config

# View logs
tail -f /var/log/sdhan/daemon.log
```

### Building All Platforms

```bash
# Build for all platforms at once
make build-all

# Or individually
make build-linux    # Linux (amd64)
make build-darwin   # macOS (amd64 + arm64)
make build-windows  # Windows (amd64)
make build-freebsd  # FreeBSD (amd64)
```

Binaries are output to `bin/` directory:
```
bin/
├── sdhan-daemon-linux-amd64
├── sdhan-cli-linux-amd64
├── sdhan-p2p-linux-amd64
├── sdhan-daemon-darwin-amd64
├── sdhan-daemon-darwin-arm64
├── sdhan-cli-darwin-amd64
├── sdhan-cli-darwin-arm64
├── sdhan-daemon-windows-amd64.exe
├── sdhan-cli-windows-amd64.exe
├── sdhan-daemon-freebsd-amd64
└── sdhan-cli-freebsd-amd64
```

## Build from Source

```bash
# Clone and build
git clone https://github.com/your-org/sdhan.git
cd sdhan

# Build for current platform
make build

# Or build for specific platform
make build-linux
make build-darwin
make build-windows
make build-freebsd

# Build for all platforms
make build-all
```

## Coordinator Setup

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `SDHAN_CONFIG` | `/etc/sdhan/config.yaml` | Config file path |
| `SDHAN_DB_PATH` | `/tmp/sdhan.db` | SQLite database path |
| `SDHAN_SUBNET` | `10.10.170.0/24` | Virtual LAN subnet |
| `SDHAN_LISTEN_HOST` | `0.0.0.0` | Listen address |
| `SDHAN_LISTEN_PORT` | `51821` | Listen port |

### Configure Firewall

```bash
# UFW
sudo ufw allow 51821/tcp
sudo ufw allow 51821/udp

# firewalld
sudo firewall-cmd --add-port=51821/tcp
sudo firewall-cmd --add-port=51821/udp
sudo firewall-cmd --permanent --add-port=51821/tcp
sudo firewall-cmd --permanent --add-port=51821/udp
```

### Run with Systemd

```bash
# Install coordinator service
sudo make install-coordinator

# Create required directories
sudo mkdir -p /opt/sdhan /var/lib/sdhan /var/log/sdhan

# Enable and start
sudo systemctl enable sdhan-coordinator
sudo systemctl start sdhan-coordinator
```

Service file is at `deploy/systemd/sdhan-coordinator.service`.

## Coordinator API Reference

### REST Endpoints

#### Health Check

```bash
GET /health
```

Response:
```json
{
  "status": "ok",
  "timestamp": 1704067200
}
```

#### Register Node

```bash
POST /api/v1/nodes/register
Content-Type: application/json

{
  "node_id": "beijing-desktop",
  "public_key": "abc123xyz...",
  "listen_port": 51820,
  "alias_ip": "10.10.170.1"
}
```

Response:
```json
{
  "status": "ok",
  "node_id": "beijing-desktop",
  "nat_type": "full_cone"
}
```

#### Heartbeat

```bash
POST /api/v1/nodes/{node_id}/heartbeat
```

Response:
```json
{"status": "ok"}
```

#### List Nodes

```bash
GET /api/v1/nodes
```

Response:
```json
{
  "nodes": [
    {
      "node_id": "beijing-desktop",
      "alias_ip": "10.10.170.1",
      "public_key": "...",
      "nat_type": "full_cone",
      "last_seen": 1704067200,
      "reachable": true
    }
  ]
}
```

#### Allocate IP

```bash
POST /api/v1/ipam/allocate
Content-Type: application/json

{
  "node_id": "beijing-desktop",
  "subnet": "10.10.170.0/24"
}
```

Response:
```json
{
  "ip": "10.10.170.2",
  "subnet": "10.10.170.0/24"
}
```

#### NAT Detection

```bash
POST /api/v1/nodes/detect-nat
Content-Type: application/json

{
  "node_id": "beijing-desktop",
  "stun_servers": ["stun.l.google.com:19302"],
  "mapped_ip": "203.0.113.1",
  "mapped_port": 12345,
  "source_ip": "192.168.1.100",
  "source_port": 54321
}
```

Response:
```json
{
  "nat_type": "full_cone",
  "mapped_ip": "203.0.113.1",
  "mapped_port": 12345,
  "success": true,
  "message": "Full Cone NAT detected"
}
```

#### Query NAT Type

```bash
GET /api/v1/nodes/{node_id}/nat-type
```

Response:
```json
{
  "node_id": "beijing-desktop",
  "nat_type": "full_cone"
}
```

### ACL Endpoints

#### Get Default Policy

```bash
GET /api/v1/acl/default
```

Response:
```json
{
  "default_policy": "allow"
}
```

#### Set Default Policy

```bash
PUT /api/v1/acl/default
Content-Type: application/json

{
  "policy": "deny"
}
```

Response:
```json
{
  "status": "ok",
  "default_policy": "deny"
}
```

#### List ACL Rules

```bash
GET /api/v1/acl/rules
```

Response:
```json
{
  "rules": [
    {
      "peer_id": "shanghai-laptop",
      "policy": "allow",
      "allowed_ips": ["10.10.170.0/24"]
    }
  ],
  "count": 1
}
```

#### Add ACL Rule

```bash
POST /api/v1/acl/rules
Content-Type: application/json

{
  "peer_id": "shanghai-laptop",
  "policy": "allow",
  "allowed_ips": ["10.10.170.0/24"]
}
```

Response:
```json
{
  "status": "ok",
  "rule": {
    "peer_id": "shanghai-laptop",
    "policy": "allow",
    "allowed_ips": ["10.10.170.0/24"]
  }
}
```

#### Remove ACL Rule

```bash
DELETE /api/v1/acl/rules/{peer_id}
```

Response:
```json
{"status": "ok"}
```

#### List Blocked Peers

```bash
GET /api/v1/acl/blocked
```

Response:
```json
{
  "blocked_peers": ["unknown-node"],
  "count": 1
}
```

#### Block Peer

```bash
POST /api/v1/acl/block/{peer_id}
```

Response:
```json
{
  "status": "ok",
  "peer_id": "unknown-node",
  "action": "blocked"
}
```

#### Unblock Peer

```bash
DELETE /api/v1/acl/block/{peer_id}
```

Response:
```json
{
  "status": "ok",
  "peer_id": "unknown-node",
  "action": "unblocked"
}
```

#### Check ACL

```bash
GET /api/v1/acl/check/{peer_id}/{target_ip}
```

Response:
```json
{
  "allowed": true,
  "reason": "allowed by rule",
  "peer_id": "shanghai-laptop",
  "target_ip": "10.10.170.2"
}
```

### WebSocket Endpoint

Connect for real-time peer updates:

```bash
ws://coordinator:51821/api/v1/ws/{node_id}
```

Events received:
- `peer_connected` - New peer available
- `peer_disconnected` - Peer went offline
- `nat_updated` - Peer's NAT type changed

## Client Configuration

### Minimal Config (`/etc/sdhan/config.yaml`)

```yaml
node_id: "beijing-desktop"
alias_ip: "10.10.170.1"
subnet: "10.10.170.0/24"

coordinator:
  url: "https://coordinator.your-domain.com:51821"

wireguard:
  listen_port: 51820
  interface: "wg0"

nat_traversal:
  enabled: true
```

### Full Config Options

```yaml
# Node Identification
node_id: "your-device-name"  # e.g., "beijing-desktop", "home-laptop"
alias_ip: "10.10.170.X"  # Unique in subnet
subnet: "10.10.170.0/24"

# Coordinator
coordinator:
  url: "http://coordinator:51821"
  heartbeat_interval: 30  # seconds

# WireGuard
wireguard:
  listen_port: 51820
  interface: "wg0"

# NAT Traversal
nat_traversal:
  enabled: true
  punch_interval: 1
  punch_count: 10
  keepalive_interval: 20
  auto_traverse_threshold: 3

# MTU
mtu:
  mode: "auto"  # auto, conservative, standard, manual
  manual_mtu: 1426

# Logging
logging:
  level: "info"
  file: "/var/log/sdhan/daemon.log"

# Safety
safety:
  dry_run: false
  rollback_enabled: true
  confirm_destructive: true
```

## Security Considerations

### Firewall Rules

On each client node, allow only necessary traffic:

```bash
# Allow WireGuard
sudo ufw allow 51820/udp

# Allow CLI socket (local only)
sudo ufw allow from 127.0.0.1 to 127.0.0.1 port 51830

# Deny everything else by default
sudo ufw default deny incoming
sudo ufw default allow outgoing
```

### TLS for Coordinator

For production, use TLS:
```python
# coordinator/main.py
import uvicorn
uvicorn.run(app, host="0.0.0.0", port=51821, ssl_certfile="cert.pem", ssl_keyfile="key.pem")
```

Or use a reverse proxy (nginx):
```nginx
server {
    listen 443 ssl;
    server_name coordinator.your-domain.com;

    ssl_certificate /etc/ssl/certs/coordinator.crt;
    ssl_certificate_key /etc/ssl/private/coordinator.key;

    location / {
        proxy_pass http://127.0.0.1:51821;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
    }
}
```

## High Availability

### Multiple Coordinators

For HA, run multiple coordinator instances with a load balancer:

```yaml
# nginx upstream
upstream sd_lan_coordinator {
    server 10.0.0.1:51821;
    server 10.0.0.2:51821;
    server 10.0.0.3:51821;
}
```

All coordinators should share the same database (PostgreSQL recommended):

```python
# Use PostgreSQL instead of SQLite
# connector = await aiosqlite.connect(postgres_url)
```

### Health Checks

Configure health checks:
```bash
# Coordinator health
curl http://coordinator:51821/health

# Response: {"status":"ok","timestamp":...}
```

## Monitoring

### Metrics Endpoint

Add metrics endpoint to coordinator:

```python
@app.get("/metrics")
async def metrics():
    return {
        "nodes_online": len(node_store.get_all()),
        "connections": ws_manager.get_connection_count()
    }
```

### Log Aggregation

Configure logging to send to centralized system:

```yaml
logging:
  level: "info"
  handlers:
    - type: "syslog"
      address: "/dev/log"
    - type: "file"
      path: "/var/log/sdhan/coordinator.log"
```

## Troubleshooting

### Check Coordinator Health
```bash
curl http://coordinator:51821/health
```

### Check Node Registration
```bash
curl http://coordinator:51821/api/v1/nodes
```

### View Daemon Logs
```bash
sudo journalctl -u sdhan-daemon -f
```

### Common Issues

1. **Connection refused**: Check coordinator is running and firewall allows port
2. **NAT traversal failed**: One or both nodes may be behind symmetric NAT
3. **WireGuard handshake failed**: Check time synchronization (NTP)
4. **IP conflict**: Ensure unique alias IPs across all nodes

## Performance Tuning

### Coordinator
- Increase worker count: `UVICORN_WORKERS=4`
- Use PostgreSQL for high node count

### Client
- Adjust `keepalive_interval` based on NAT requirements
- Use `conservative` MTU mode for cellular networks

## Backup and Recovery

### Coordinator Database
```bash
# Backup
cp /var/lib/sdhan/coordinator.db /backup/sdhan-$(date +%Y%m%d).db

# Restore
cp /backup/sdhan-*.db /var/lib/sdhan/coordinator.db
```

### Configuration
```bash
# Backup config
cp /etc/sdhan/config.yaml /backup/config-$(hostname).yaml
```
