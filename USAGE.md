# SD-HAN User Guide

This guide covers using SD-HAN after deployment.

## Connection Modes

SD-HAN supports two connection modes:

| Mode | Coordinator Required? | Description |
|------|---------------------|-------------|
| **Coordinator Mode** | Yes | Automatic peer discovery via coordinator server |
| **Direct P2P Mode** | No | Manual hole punching, peer IPs known in advance |

---

## Quick Start (Coordinator Mode)

### 1. Install SD-HAN

```bash
# Download binary
wget https://github.com/your-org/sd-han/releases/download/v1.2.0/sd-han-linux-amd64.tar.gz
tar -xzf sd-han-linux-amd64.tar.gz
sudo mv sd-han-daemon sd-han-cli sd-han-p2p /usr/local/bin/

# Or build from source
git clone https://github.com/your-org/sd-han.git
cd sd-han
make build
sudo make install
```

### 2. Configure Node

Edit `/etc/sd-han/config.yaml`:

```yaml
node_id: "beijing-desktop"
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
sudo sd-han-daemon -config /etc/sd-han/config.yaml

# Or via systemd
sudo systemctl start sd-han-daemon
```

### 4. Check Status

```bash
sd-han-cli status
```

Output:
```
=== SD-HAN Status ===
Version:    v1.4.0
Node ID:    beijing-desktop
Alias IP:   10.10.170.1
Running:    true
Connected:  true
Peers:      2
Uptime:     2 hours 30 minutes
Public IP:  203.0.113.1
Coordinator: https://coordinator.example.com:51821
```

### 5. Check NAT Type

```bash
sd-han-cli nat
```

Output:
```
=== NAT Information ===
NAT Type:    full_cone
Mapped IP:   203.0.113.1
Mapped Port: 12345
Hole Punch:  true

This NAT type supports hole punching well.
P2P connections should work reliably.
```

### 6. Run NAT Detection

```bash
sd-han-cli detect-nat
```

Output:
```
Detecting NAT type...
(This may take a few seconds)

=== NAT Detection Result ===
NAT Type:     full_cone
Mapped IP:    203.0.113.1
Mapped Port:  12345
Can Punch:    true

Interpretation:
Your NAT type allows P2P connections through UDP hole punching.
You should be able to connect directly to peers.
```

### 7. List Peers

```bash
sd-han-cli peers
```

Output:
```
=== Connected Peers ===
Node ID          Alias IP        Status      Latency
-------------------------------------------------------
shanghai-laptop       10.10.170.2    p2p         25ms
hongkong-server      10.10.170.3    relay       45ms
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
sd-han-p2p discover -port 51820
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
sd-han-p2p listen -id home-beijing -port 51820
```

**Peer B (Connector Mode):**
```bash
# Connect to Peer A (using their IP:port from Step 1)
sd-han-p2p connect -id home-shanghai \
    -peer home-beijing \
    -host 203.0.113.50 \
    -port 12345
```

### P2P Command Reference

```bash
# Discover public IP and port
sd-han-p2p discover -port 51820

# Listen for incoming connections
sd-han-p2p listen -id mynode -port 51820

# Connect to a peer
sd-han-p2p connect -id mynode -peer othernode -host 203.0.113.50 -port 51820

# With debug logging
sd-han-p2p -debug connect ...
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

### Global Options

| Option | Description |
|--------|-------------|
| `-socket <path>` | Path to UNIX control socket (default: `/var/run/sd-han.sock`) |
| `-json` | Output in JSON format |

### Status

Show daemon status:

```bash
sd-han-cli status
sd-han-cli -json status
```

Output includes:
- Version, Node ID, Alias IP
- Running state
- Connected peers count
- Uptime
- Public IP address
- Coordinator URL

### Peers

List connected peers:

```bash
sd-han-cli peers
sd-han-cli -json peers
```

Output:
```
=== Connected Peers ===
Node ID          Alias IP        Status      Latency
-------------------------------------------------------
shanghai-laptop       10.10.170.2    p2p         25ms
hongkong-server      10.10.170.3    relay       45ms
```

### Config

Show current configuration:

```bash
sd-han-cli config
sd-han-cli -json config
```

Output:
```
=== Daemon Configuration ===
Node ID:      beijing-desktop
Alias IP:     10.10.170.1
Subnet:       10.10.170.0/24
Coordinator:   https://coordinator.example.com:51821
Interface:    wg0
Listen Port:  51820
NAT Enabled:  true
MTU Mode:     auto
MTU Value:    1420
```

### Stats

Show traffic statistics:

```bash
sd-han-cli stats
sd-han-cli -json stats
```

Output:
```
=== Traffic Statistics ===
Uptime:       2 hours 30 minutes
Total Peers:  2
Connected:    2
Pending:      0
Failed:       0

WireGuard Transfer:
  Sent:       15.23 MiB
  Received:   32.45 MiB
```

### NAT

Show NAT type information from cache:

```bash
sd-han-cli nat
sd-han-cli -json nat
```

### Detect-NAT

Run NAT type detection with STUN:

```bash
sd-han-cli detect-nat
```

This performs actual STUN queries to determine your NAT type.

### Connect

Connect to a specific peer:

```bash
sd-han-cli connect shanghai-laptop
```

### Disconnect

Disconnect from a peer:

```bash
sd-han-cli disconnect shanghai-laptop
```

### Version

Show version:

```bash
sd-han-cli version
```

Output:
```
SD-HAN CLI v1.4.0 (abc1234, 2024-01-15)
```

## Configuration File

### Node Settings

```yaml
# Unique node identifier
node_id: "beijing-desktop"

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
- `SD-HAN_STUN_SERVERS` - Comma-separated list of STUN servers
- `SD-HAN_STUN_TIMEOUT` - Timeout in seconds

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
  file: "/var/log/sd-han/daemon.log"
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

### 5. ACL Management

Access Control Lists (ACLs) allow you to control which peers can connect to your node.

#### View Default Policy

```bash
# View current ACL settings via coordinator API
curl http://coordinator:51821/api/v1/acl/default
```

Response:
```json
{
  "default_policy": "allow"
}
```

#### Set Default Policy

```bash
# Allow all peers by default (default)
curl -X PUT -H "Content-Type: application/json" \
  -d '{"policy": "allow"}' \
  http://coordinator:51821/api/v1/acl/default

# Deny all peers by default
curl -X PUT -H "Content-Type: application/json" \
  -d '{"policy": "deny"}' \
  http://coordinator:51821/api/v1/acl/default
```

#### Add ACL Rule

```bash
# Allow specific peer
curl -X POST -H "Content-Type: application/json" \
  -d '{
    "peer_id": "shanghai-laptop",
    "policy": "allow",
    "allowed_ips": ["10.10.170.0/24"]
  }' \
  http://coordinator:51821/api/v1/acl/rules

# Deny specific peer
curl -X POST -H "Content-Type: application/json" \
  -d '{
    "peer_id": "unknown-node",
    "policy": "deny"
  }' \
  http://coordinator:51821/api/v1/acl/rules
```

#### List ACL Rules

```bash
curl http://coordinator:51821/api/v1/acl/rules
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

#### Remove ACL Rule

```bash
curl -X DELETE http://coordinator:51821/api/v1/acl/rules/shanghai-laptop
```

#### Block/Unblock Peers

```bash
# Block a peer
curl -X POST http://coordinator:51821/api/v1/acl/block/unknown-node

# List blocked peers
curl http://coordinator:51821/api/v1/acl/blocked

# Unblock a peer
curl -X DELETE http://coordinator:51821/api/v1/acl/block/unknown-node
```

#### Check ACL

```bash
# Check if peer can access target IP
curl "http://coordinator:51821/api/v1/acl/check/shanghai-laptop/10.10.170.2"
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

---

## NAT Types

SD-HAN detects four NAT types:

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

### Home to Home VPN

```yaml
# Beijing home desktop
node_id: "beijing-desktop"
alias_ip: "10.10.170.1"
```

```yaml
# Shanghai home laptop
node_id: "shanghai-laptop"
alias_ip: "10.10.170.2"
```

After both register with coordinator, they will automatically discover each other and establish P2P connection.

### Cloud Server Access

```yaml
# Home PC
node_id: "home-pc"
alias_ip: "10.10.170.10"
nat_traversal:
  punch_count: 15  # More attempts for home NAT
```

### Remote Access

Use SD-HAN to access home network resources:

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
sd-han-cli status
# Look for "Running: true"

# Or check systemd
systemctl status sd-han-daemon
```

### View Logs

```bash
# View daemon logs
sudo journalctl -u sd-han-daemon -f

# Or from log file
tail -f /var/log/sd-han/daemon.log
```

### Debug Mode

Enable debug logging in config:

```yaml
logging:
  level: "debug"
```

Then restart daemon:

```bash
sudo systemctl restart sd-han-daemon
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
3. Restart daemon: `sudo systemctl restart sd-han-daemon`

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
sudo chmod 660 /var/run/sd-han/sd-han.sock

# Allow only admin group
sudo chown root:admin /var/run/sd-han/sd-han.sock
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
sudo sd-han-daemon -regenerate-keys

# Restart daemon
sudo systemctl restart sd-han-daemon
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
    - "home-beijing"
    - "home-shanghai"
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
sd-han-cli help     # Show CLI help
sd-han-cli -h      # Show flag help
```

### Logs

```bash
# Daemon logs
journalctl -u sd-han-daemon -f

# Debug mode
sd-han-daemon -config /etc/sd-han/config.yaml -debug
```

### Report Issues

When reporting issues, include:

1. OS version: `uname -a`
2. SD-HAN version: `sd-han-cli version`
3. Config (sanitized): `sd-han-cli config`
4. Logs: Relevant log excerpts
5. Network diagram (optional)

```bash
# Gather debug info
uname -a >> debug.txt
sd-han-cli version >> debug.txt
sd-han-cli config >> debug.txt
journalctl -u sd-han-daemon --since "1 hour ago" >> debug.txt
```
