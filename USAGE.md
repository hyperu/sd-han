# SD-LAN User Guide

This guide covers using SD-LAN after deployment.

## Connection Modes

SD-LAN supports two connection modes:

| Mode | Coordinator Required? | Description |
|------|---------------------|-------------|
| **Coordinator Mode** | Yes | Automatic peer discovery via coordinator server |
| **Direct P2P Mode** | No | Manual hole punching, peer IPs known in advance |

---

## Quick Start (Coordinator Mode)

### 1. Install SD-LAN

```bash
# Download binary
wget https://github.com/your-org/sd-lan/releases/download/v1.2.0/sd-lan-linux-amd64.tar.gz
tar -xzf sd-lan-linux-amd64.tar.gz
sudo mv sd-lan-daemon sd-lan-cli sd-lan-p2p /usr/local/bin/

# Or build from source
git clone https://github.com/your-org/sd-lan.git
cd sd-lan
make build
sudo make install
```

### 2. Configure Node

Edit `/etc/sd-lan/config.yaml`:

```yaml
node_id: "beijing-office"
alias_ip: "10.10.170.1"
subnet: "10.10.170.0/24"

coordinator:
  url: "https://coordinator.your-domain.com:51821"

wireguard:
  listen_port: 51820
```

### 3. Start Daemon

```bash
# Manual start
sudo sd-lan-daemon -config /etc/sd-lan/config.yaml

# Or via systemd
sudo systemctl start sd-lan-daemon
```

### 4. Check Status

```bash
sd-lan-cli status
```

Output:
```
=== SD-LAN Status ===
Running:   true
Connected: false
Peers:     0
Uptime:    2m30s
Public IP: 203.0.113.1
```

---

## Direct P2P Mode (No Coordinator)

Connect peers directly without a coordinator server using UDP hole punching.

### How It Works

```
Peer A (behind NAT)                           Peer B (behind NAT)
   |                                                |
   |  UDP Hole Punching (port 51820)                |  UDP Hole Punching
   |  ---------------------------------------->      |  <--------------------------------------
   |                                                |
   |           Both peers know each other's          |
   |           public IP:port in advance            |
   |                                                |
   +-------------------- P2P Established ------------+
                          (UDP tunnel)
```

### Step 1: Discover Your Public IP:Port

Both peers must know each other's public IP and port. Use STUN to discover:

```bash
# Discover your public IP and port
sd-lan-p2p discover -port 51820
```

Output:
```
=== Your Public Address ===
Public IP:   203.0.113.50
Public Port: 12345     <-- Different from local port!
NAT Type:    NAT

=== Share this with your peer ===
IP:   203.0.113.50
Port: 12345
```

### Step 2: Exchange Addresses

Share your public IP:port with your peer through any channel (email, chat, phone, etc.).

### Step 3: Establish Connection

**Peer A (Listener Mode):**
```bash
# Start listening for incoming P2P connection
sd-lan-p2p listen -id office-beijing -port 51820
```

**Peer B (Connector Mode):**
```bash
# Connect to Peer A (using their IP:port from Step 1)
sd-lan-p2p connect -id office-shanghai \
    -peer office-beijing \
    -host 203.0.113.50 \
    -port 12345
```

### P2P Command Reference

```bash
# Discover public IP and port
sd-lan-p2p discover -port 51820

# Listen for incoming connections
sd-lan-p2p listen -id mynode -port 51820

# Connect to a peer
sd-lan-p2p connect -id mynode -peer othernode -host 203.0.113.50 -port 51820

# With debug logging
sd-lan-p2p -debug connect ...
```

### NAT Compatibility for P2P

| Your NAT Type | P2P Possible? | Notes |
|--------------|----------------|-------|
| **Public IP** | Yes | Direct connection, no punching needed |
| **Full Cone** | Yes | Hole punching works reliably |
| **Port Restricted** | Yes* | Usually works with most peers |
| **Symmetric** | **No** | Cannot do P2P, use coordinator mode |

**Symmetric NAT users**: Use the coordinator-based mode instead.

---

## CLI Commands (Coordinator Mode)

### Status

Show daemon status:

```bash
sd-lan-cli status
sd-lan-cli -json status  # JSON output
```

Output includes:
- Running state
- Connected peers count
- Uptime
- Public IP address

### Peers

List connected peers:

```bash
sd-lan-cli peers
```

Output:
```
=== Connected Peers ===
Node ID       Alias IP       Status    Latency   Traffic
------------------------------------------------------------
shanghai-1    10.10.170.2   p2p       25ms     ↑1.2 MiB ↓3.4 MiB
hongkong-1   10.10.170.3   relay     45ms     ↑256 KiB ↓512 KiB
```

### Connect

Connect to a specific peer:

```bash
sd-lan-cli connect shanghai-office
```

### Disconnect

Disconnect from a peer:

```bash
sd-lan-cli disconnect shanghai-office
```

### Config

Show current configuration:

```bash
sd-lan-cli config
```

### Stats

Show traffic statistics:

```bash
sd-lan-cli stats
```

Output:
```
=== Traffic Statistics ===
Total Sent:     15.23 MiB
Total Received: 32.45 MiB
```

### NAT

Show NAT type detection:

```bash
sd-lan-cli nat
```

### Version

Show version:

```bash
sd-lan-cli version
```

## Configuration File

### Node Settings

```yaml
# Unique node identifier
node_id: "office-beijing-1"

# Your virtual IP (must be unique)
alias_ip: "10.10.170.1"

# Virtual LAN subnet
subnet: "10.10.170.0/24"
```

### Coordinator Settings

```yaml
coordinator:
  url: "https://coordinator.your-domain.com:51821"
  heartbeat_interval: 30  # seconds between heartbeats
```

### NAT Traversal Settings

```yaml
nat_traversal:
  enabled: true              # Enable NAT traversal
  punch_interval: 1         # seconds between punch attempts
  punch_count: 10           # total punch attempts
  keepalive_interval: 20    # seconds between UDP keepalives
  auto_traverse_threshold: 3 # attempts before using relay
```

### STUN Server Settings

STUN servers are used to discover your public IP:port for P2P connections. Default servers are Google STUN (stun.l.google.com:19302).

```yaml
stun:
  servers:                  # Leave empty to use defaults
    - "stun.l.google.com:19302"
    - "stun.cloudflare.com:3478"
    - "stunserver.org:3478"
  timeout: 5               # Query timeout in seconds
```

Common STUN servers:
| Server | Address |
|--------|---------|
| Google | stun.l.google.com:19302 |
| Cloudflare | stun.cloudflare.com:3478 |
| STUN Server Test | stunserver.org:3478 |
| Twilio | global.stun.twilio.com:3478 |

Environment variables:
- `SD_LAN_STUN_SERVERS` - Comma-separated list of STUN servers
- `SD_LAN_STUN_TIMEOUT` - Timeout in seconds

### MTU Settings

```yaml
mtu:
  mode: "auto"        # auto, conservative, standard, manual
  manual_mtu: 1426    # only for manual mode
  network_type: "vpn" # ethernet, cellular, vpn
```

Mode options:
- **auto**: Detect best MTU using PMTUD
- **conservative**: Use lowest MTU for maximum compatibility
- **standard**: Use standard VPN MTU
- **manual**: Use specified MTU value

### Logging Settings

```yaml
logging:
  level: "info"                     # debug, info, warn, error
  file: "/var/log/sd-lan/daemon.log"
  max_size: "10M"
  backup_count: 3
```

### Safety Settings

```yaml
safety:
  dry_run: false              # Preview changes without applying
  rollback_enabled: true        # Rollback on failure
  confirm_destructive: true     # Confirm dangerous operations
```

## NAT Types

SD-LAN detects four NAT types:

| NAT Type | P2P Possible? | Description |
|----------|---------------|-------------|
| **Public** | Yes | Direct connection, no NAT |
| **Full Cone** | Yes | Easy to traverse |
| **Port Restricted** | Yes* | Usually works |
| **Symmetric** | No | Requires relay |

### What Your NAT Type Means

- **Public IP**: You can connect directly to any peer
- **Full Cone NAT**: Most P2P connections will work
- **Port Restricted**: P2P may work with some peers
- **Symmetric NAT**: You can only connect through relay

## Connection States

Peers can be in these states:

| State | Description |
|-------|-------------|
| **p2p** | Direct peer-to-peer connection |
| **relay** | Connected via relay node |
| **cloud** | Connected via cloud relay |
| **pending** | Connection in progress |
| **failed** | Connection attempt failed |

## Example Use Cases

### Office to Office VPN

```yaml
# Beijing office
node_id: "beijing-office"
alias_ip: "10.10.170.1"
```

```yaml
# Shanghai office
node_id: "shanghai-office"
alias_ip: "10.10.170.2"
```

After both register with coordinator, they will automatically discover each other and establish P2P connection.

### Home to Cloud Server

```yaml
# Home PC
node_id: "home-pc"
alias_ip: "10.10.170.10"
nat_traversal:
  punch_count: 15  # More attempts for home NAT
```

### Remote Access

Use SD-LAN to access home network resources:

```bash
# From remote node
ssh user@10.10.170.1

# Access home printer
curl http://10.10.170.1:631

# Mount home NAS
mount -t cifs //10.10.170.1/share /mnt/home
```

## Troubleshooting

### Check if Daemon is Running

```bash
sd-lan-cli status
# Look for "Running: true"

# Or check systemd
systemctl status sd-lan-daemon
```

### View Logs

```bash
# View daemon logs
sudo journalctl -u sd-lan-daemon -f

# Or from log file
tail -f /var/log/sd-lan/daemon.log
```

### Debug Mode

Enable debug logging in config:

```yaml
logging:
  level: "debug"
```

Then restart daemon:

```bash
sudo systemctl restart sd-lan-daemon
```

### Common Issues

#### "No peers found"

1. Check coordinator is accessible:
   ```bash
   curl https://coordinator.your-domain.com/health
   ```

2. Verify node registration:
   ```bash
   curl https://coordinator.your-domain.com/api/v1/nodes
   ```

3. Check firewall allows outbound connections

#### "Connection failed"

1. Check NAT type (symmetric NAT cannot do P2P)
2. Verify WireGuard port is open
3. Check for time synchronization (NTP)

#### "Handshake failed"

1. Verify time is synchronized on both nodes
2. Check WireGuard keys are valid
3. Restart daemon: `sudo systemctl restart sd-lan-daemon`

### Test Connectivity

```bash
# Test coordinator connectivity
curl http://coordinator:51821/health

# Test WireGuard port
nc -zu your-public-ip 51820

# Test peer connectivity
ping 10.10.170.2  # Peer's virtual IP

# Check WireGuard interface
sudo wg show wg0
```

## Security Best Practices

### 1. Keep Software Updated

```bash
# Check for updates regularly
sudo apt update && sudo apt upgrade

# Or rebuild from latest source
git pull
make build
sudo make install
```

### 2. Restrict CLI Access

The CLI uses a UNIX socket. Restrict access:

```bash
# Set socket permissions
sudo chmod 660 /var/run/sd-lan/sd-lan.sock

# Allow only admin group
sudo chown root:admin /var/run/sd-lan/sd-lan.sock
```

### 3. Use TLS for Coordinator

In production, always use HTTPS:

```yaml
coordinator:
  url: "https://coordinator.your-domain.com:51821"
```

### 4. Firewall Rules

```bash
# Allow WireGuard port from trusted IPs only
sudo ufw allow from 10.0.0.0/8 to any port 51820 proto udp

# Deny all other inbound
sudo ufw default deny incoming
```

### 5. Rotate Keys Periodically

```bash
# Generate new keys
sudo sd-lan-daemon -regenerate-keys

# Restart daemon
sudo systemctl restart sd-lan-daemon
```

## Performance Tips

### Reduce Latency

1. **Use P2P when possible**: Symmetric NAT forces relay mode
2. **Choose nearby peers**: Lower latency to closer nodes
3. **Optimize MTU**: Use `auto` mode for best MTU discovery

### Increase Throughput

1. **Increase keepalive interval** if NAT is stable
2. **Use faster relay** if P2P is not possible
3. **Check bandwidth** on both ends

### Battery Life (Laptop)

Use conservative MTU mode:

```yaml
mtu:
  mode: "conservative"
  network_type: "cellular"
```

## Advanced Configuration

### Custom Routes

Add routes to access specific networks:

```yaml
routes:
  - destination: "192.168.1.0/24"
    gateway: ""  # Empty for direct route
    metric: 100
```

### Peer ACL

```yaml
acl:
  default_policy: allow  # allow, deny
  allowed_peers:
    - "office-beijing"
    - "office-shanghai"
  blocked_peers: []
```

### Multiple Subnets

```yaml
# Route to additional subnets
routes:
  - destination: "10.10.171.0/24"
  - destination: "10.10.172.0/24"
```

## Getting Help

### Commands Reference

```bash
sd-lan-cli help     # Show CLI help
sd-lan-cli -h      # Show flag help
```

### Logs

```bash
# Daemon logs
journalctl -u sd-lan-daemon -f

# Debug mode
sd-lan-daemon -config /etc/sd-lan/config.yaml -debug
```

### Report Issues

When reporting issues, include:

1. OS version: `uname -a`
2. SD-LAN version: `sd-lan-cli version`
3. Config (sanitized): `sd-lan-cli config`
4. Logs: Relevant log excerpts
5. Network diagram (optional)

```bash
# Gather debug info
uname -a >> debug.txt
sd-lan-cli version >> debug.txt
sd-lan-cli config >> debug.txt
journalctl -u sd-lan-daemon --since "1 hour ago" >> debug.txt
```
