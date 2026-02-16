# SD-LAN Deployment Guide

This guide covers deploying SD-LAN (Software-Defined LAN) in production.

## Overview

SD-LAN is a WireGuard-based virtual LAN solution that enables secure peer-to-peer connections across different networks and NAT types.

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

## Prerequisites

### Coordinator Server
- Python 3.10+
- 1GB RAM minimum
- SQLite (built-in)
- Network access on port 51821

### Client Nodes
- Linux (kernel 5.0+ recommended)
- Go 1.25+
- Root/sudo access for network configuration
- WireGuard tools (`wg`, `wg-quick`) or `wireguard-go`

## Deployment Options

### Option 1: Docker/Podman (Recommended)

#### Coordinator
```bash
# Build coordinator image
cd sd-lan/coordinator
docker build -t sd-lan-coordinator .

# Run coordinator
docker run -d \
  --name sd-lan-coordinator \
  -p 51821:51821 \
  -v /data/sd-lan:/data \
  sd-lan-coordinator
```

#### Client Nodes
```bash
# Build client image
cd sd-lan
docker build -t sd-lan-client -f tests/Dockerfile.client .

# Run client
docker run -d \
  --name sd-lan-client \
  --cap-add NET_ADMIN \
  --device /dev/net/tun \
  sd-lan-client
```

### Option 2: Binary Installation

#### Build from Source
```bash
# Clone and build
git clone https://github.com/your-org/sd-lan.git
cd sd-lan

# Build daemon and CLI
make build

# Install binaries
sudo make install
```

#### Installation
```bash
# Install binaries and systemd services
sudo make install

# Create config directory
sudo mkdir -p /etc/sd-lan
sudo cp config.yaml.example /etc/sd-lan/config.yaml

# Enable and start service
sudo systemctl enable sd-lan-daemon
sudo systemctl start sd-lan-daemon
```

### Option 3: Systemd Service (from source)

Service files are included in `deploy/systemd/`:

```bash
# Install systemd service (from repository root)
sudo make install-systemd

# Or manually install:
sudo cp deploy/systemd/sd-lan-daemon.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable sd-lan-daemon
sudo systemctl start sd-lan-daemon
```

## Coordinator Setup

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `SD_LAN_CONFIG` | `/etc/sd-lan/config.yaml` | Config file path |
| `SD_LAN_DB_PATH` | `/tmp/sd-lan.db` | SQLite database path |
| `SD_LAN_SUBNET` | `10.10.170.0/24` | Virtual LAN subnet |
| `SD_LAN_LISTEN_HOST` | `0.0.0.0` | Listen address |
| `SD_LAN_LISTEN_PORT` | `51821` | Listen port |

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
sudo mkdir -p /opt/sd-lan /var/lib/sd-lan /var/log/sd-lan

# Enable and start
sudo systemctl enable sd-lan-coordinator
sudo systemctl start sd-lan-coordinator
```

Service file is at `deploy/systemd/sd-lan-coordinator.service`.

## Client Configuration

### Minimal Config (`/etc/sd-lan/config.yaml`)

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
  file: "/var/log/sd-lan/daemon.log"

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
      path: "/var/log/sd-lan/coordinator.log"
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
sudo journalctl -u sd-lan-daemon -f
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
cp /var/lib/sd-lan/coordinator.db /backup/sd-lan-$(date +%Y%m%d).db

# Restore
cp /backup/sd-lan-*.db /var/lib/sd-lan/coordinator.db
```

### Configuration
```bash
# Backup config
cp /etc/sd-lan/config.yaml /backup/config-$(hostname).yaml
```
