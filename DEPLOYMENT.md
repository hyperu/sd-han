# SD-HAN Deployment Guide

This guide covers deploying SD-HAN (Software-Defined Home Area Network) in production.

## Overview

SD-HAN is a WireGuard-based virtual LAN solution that enables secure peer-to-peer connections across different networks and NAT types.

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

**Note**: SD-HAN uses `wireguard-go` by default on all platforms for maximum compatibility. Native kernel modules provide better performance but require additional installation on non-Linux platforms.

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
# Build coordinator image
cd sd-han/coordinator
docker build -t sd-han-coordinator .

# Run coordinator
docker run -d \
  --name sd-han-coordinator \
  -p 51821:51821 \
  -v /data/sd-han:/data \
  sd-han-coordinator
```

#### Client Nodes
```bash
# Build client image
cd sd-han
docker build -t sd-han-client -f tests/Dockerfile.client .

# Run client
docker run -d \
  --name sd-han-client \
  --cap-add NET_ADMIN \
  --device /dev/net/tun \
  sd-han-client
```

## Platform-Specific Installation

### Linux (systemd)

```bash
# Build or download binaries for Linux
make build-linux

# Install binaries and systemd service
sudo make install

# Create config directory
sudo mkdir -p /etc/sd-han
sudo cp config.yaml.example /etc/sd-han/config.yaml

# Enable and start service
sudo systemctl enable sd-han-daemon
sudo systemctl start sd-han-daemon

# Check status
sudo systemctl status sd-han-daemon

# View logs
sudo journalctl -u sd-han-daemon -f
```

**Manual Service Installation:**
```bash
sudo cp deploy/systemd/sd-han-daemon.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable sd-han-daemon
sudo systemctl start sd-han-daemon
```

### macOS (launchd)

```bash
# Build for macOS
make build-darwin

# Create directories
mkdir -p ~/Library/LaunchAgents
mkdir -p /var/log/sd-han
mkdir -p /etc/sd-han

# Copy binary
cp bin/sd-han-daemon-darwin-amd64 /usr/local/bin/sd-han-daemon
cp bin/sd-han-cli-darwin-amd64 /usr/local/bin/sd-han-cli

# Install launchd plist (per-user)
cp deploy/launchd/com.sd-han.daemon.plist ~/Library/LaunchAgents/

# Or for system-wide (requires root)
sudo cp deploy/launchd/com.sd-han.daemon.plist /Library/LaunchDaemons/

# Load and start service
launchctl load ~/Library/LaunchAgents/com.sd-han.daemon.plist
launchctl start com.sd-han.daemon

# Check status
launchctl list | grep sd-han

# Manage service
launchctl stop com.sd-han.daemon    # Stop
launchctl start com.sd-han.daemon   # Start
launchctl unload ~/Library/LaunchAgents/com.sd-han.daemon.plist  # Unload

# View logs
tail -f /var/log/sd-han/daemon.log
```

**Homebrew Alternative (when available):**
```bash
brew install sd-han
brew services start sd-han
brew services list
```

### Windows (NSSM)

```powershell
# Build for Windows
make build-windows

# Install NSSM (if not installed)
choco install nssm

# Create directories
mkdir "C:\Program Files\SD-HAN"
mkdir "C:\Program Files\SD-HAN\logs"

# Copy binary
cp bin/sd-han-daemon-windows-amd64.exe "C:\Program Files\SD-HAN\"
cp config.yaml.example "C:\Program Files\SD-HAN\config.yaml"

# Edit config.yaml with your settings

# Install service using NSSM
nssm install sd-han-daemon "C:\Program Files\SD-HAN\sd-han-daemon-windows-amd64.exe"
nssm set sd-han-daemon AppParameters "-config C:\Program Files\SD-HAN\config.yaml"
nssm set sd-han-daemon AppDirectory "C:\Program Files\SD-HAN"
nssm set sd-han-daemon DisplayName "SD-HAN Daemon"
nssm set sd-han-daemon Description "Software Defined Home Area Network - VPN daemon"
nssm set sd-han-daemon AppStdout "C:\Program Files\SD-HAN\logs\daemon.log"
nssm set sd-han-daemon AppStderr "C:\Program Files\SD-HAN\logs\daemon.log"
nssm set sd-han-daemon AppExit Default 1

# Start the service
nssm start sd-han-daemon

# Manage service
nssm status sd-han-daemon      # Check status
nssm stop sd-han-daemon        # Stop
nssm restart sd-han-daemon      # Restart
nssm edit sd-han-daemon         # Edit parameters
nssm remove sd-han-daemon confirm  # Remove service
```

**Using sc.exe (built-in):**
```powershell
# Create service (basic, no logging)
sc create sd-han-daemon binPath= "C:\Program Files\SD-HAN\sd-han-daemon-windows-amd64.exe -config C:\Program Files\SD-HAN\config.yaml"
sc config sd-han-daemon start= auto
sc start sd-han-daemon
```

### FreeBSD (rc.d)

```bash
# Build for FreeBSD
make build-freebsd

# Create directories
sudo mkdir -p /usr/local/etc/rc.d
sudo mkdir -p /var/log/sd-han
sudo mkdir -p /etc/sd-han

# Copy binary
sudo cp bin/sd-han-daemon-freebsd-amd64 /usr/local/bin/sd-han-daemon
sudo cp bin/sd-han-cli-freebsd-amd64 /usr/local/bin/sd-han-cli

# Copy rc.d script
sudo cp deploy/freebsd/sd-han /usr/local/etc/rc.d/sd-han
sudo chmod +x /usr/local/etc/rc.d/sd-han

# Copy config
sudo cp config.yaml.example /etc/sd-han/config.yaml

# Enable service
echo 'sd_han_enable="YES"' | sudo tee -a /etc/rc.conf
echo 'sd_han_config="/etc/sd-han/config.yaml"' | sudo tee -a /etc/rc.conf

# Start service
sudo service sd-han start

# Manage service
sudo service sd-han status    # Check status
sudo service sd-han stop      # Stop
sudo service sd-han restart   # Restart
sudo service sd-han reload    # Reload config

# View logs
tail -f /var/log/sd-han/daemon.log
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
├── sd-han-daemon-linux-amd64
├── sd-han-cli-linux-amd64
├── sd-han-p2p-linux-amd64
├── sd-han-daemon-darwin-amd64
├── sd-han-daemon-darwin-arm64
├── sd-han-cli-darwin-amd64
├── sd-han-cli-darwin-arm64
├── sd-han-daemon-windows-amd64.exe
├── sd-han-cli-windows-amd64.exe
├── sd-han-daemon-freebsd-amd64
└── sd-han-cli-freebsd-amd64
```

## Build from Source

```bash
# Clone and build
git clone https://github.com/your-org/sd-han.git
cd sd-han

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
| `SD-HAN_CONFIG` | `/etc/sd-han/config.yaml` | Config file path |
| `SD-HAN_DB_PATH` | `/tmp/sd-han.db` | SQLite database path |
| `SD-HAN_SUBNET` | `10.10.170.0/24` | Virtual LAN subnet |
| `SD-HAN_LISTEN_HOST` | `0.0.0.0` | Listen address |
| `SD-HAN_LISTEN_PORT` | `51821` | Listen port |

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
sudo mkdir -p /opt/sd-han /var/lib/sd-han /var/log/sd-han

# Enable and start
sudo systemctl enable sd-han-coordinator
sudo systemctl start sd-han-coordinator
```

Service file is at `deploy/systemd/sd-han-coordinator.service`.

## Client Configuration

### Minimal Config (`/etc/sd-han/config.yaml`)

```yaml
node_id: "beijing-office"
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
node_id: "your-unique-node-name"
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
  file: "/var/log/sd-han/daemon.log"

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
      path: "/var/log/sd-han/coordinator.log"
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
sudo journalctl -u sd-han-daemon -f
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
cp /var/lib/sd-han/coordinator.db /backup/sd-han-$(date +%Y%m%d).db

# Restore
cp /backup/sd-han-*.db /var/lib/sd-han/coordinator.db
```

### Configuration
```bash
# Backup config
cp /etc/sd-han/config.yaml /backup/config-$(hostname).yaml
```
