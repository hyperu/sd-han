# macOS Service Management for SD-HAN

## Using launchd (Recommended)

macOS uses `launchd` for service management.

### Install Service

```bash
# Copy plist to LaunchAgents (per-user)
mkdir -p ~/Library/LaunchAgents
cp deploy/launchd/com.sd-han.daemon.plist ~/Library/LaunchAgents/

# Or copy to LaunchDaemons (system-wide, requires root)
sudo cp deploy/launchd/com.sd-han.daemon.plist /Library/LaunchDaemons/

# Create directories
sudo mkdir -p /var/log/sd-han
sudo mkdir -p /etc/sd-han

# Copy config
sudo cp config.yaml.example /etc/sd-han/config.yaml

# Load and start the service
# For per-user:
launchctl load ~/Library/LaunchAgents/com.sd-han.daemon.plist
launchctl start com.sd-han.daemon

# For system-wide:
sudo launchctl load /Library/LaunchDaemons/com.sd-han.daemon.plist
sudo launchctl start com.sd-han.daemon
```

### Manage Service

```bash
# Check status
launchctl list | grep sd-han

# Stop service (per-user)
launchctl stop com.sd-han.daemon

# Start service (per-user)
launchctl start com.sd-han.daemon

# Unload service (prevents auto-start)
launchctl unload ~/Library/LaunchAgents/com.sd-han.daemon.plist

# View logs
tail -f /var/log/sd-han/daemon.log

# Reload configuration
launchctl unload ~/Library/LaunchAgents/com.sd-han.daemon.plist
launchctl load ~/Library/LaunchAgents/com.sd-han.daemon.plist
```

### For System-Wide Daemon

```bash
# Edit plist to change user to root
sudo cp deploy/launchd/com.sd-han.daemon.plist /Library/LaunchDaemons/

# Edit the plist to change UserName to root (optional)
# Or use LaunchAgents for per-user VPN access

# Load as root
sudo launchctl load /Library/LaunchDaemons/com.sd-han.daemon.plist
sudo launchctl start com.sd-han.daemon
```

### Troubleshooting

```bash
# Check if service is loaded
launchctl list | grep sd-han

# Check stderr for errors
tail /var/log/sd-han/daemon.log

# Manual test (not as service)
sudo /usr/local/bin/sd-han-daemon -config /etc/sd-han/config.yaml

# Check ports
sudo lsof -i :51820
sudo lsof -i :51821

# Reload after config change
launchctl unload ~/Library/LaunchAgents/com.sd-han.daemon.plist
launchctl load ~/Library/LaunchAgents/com.sd-han.daemon.plist
```

### Using Homebrew (Alternative)

If you use Homebrew to install:

```bash
# Install via Homebrew (when available)
brew install sd-han

# Start automatically at login
brew services start sd-han

# Check status
brew services list

# Stop
brew services stop sd-han
```

## Notes

- On macOS, WireGuard requires [WireGuard for macOS](https://www.wireguard.com/install/)
- Alternatively, use `wireguard-go` for userspace implementation
- CLI socket location: `/var/run/sd-han/sd-han.sock`
