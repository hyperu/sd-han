# macOS Service Management for SDHAN

## Using launchd (Recommended)

macOS uses `launchd` for service management.

### Install Service

```bash
# Copy plist to LaunchAgents (per-user)
mkdir -p ~/Library/LaunchAgents
cp deploy/launchd/com.sdhan.daemon.plist ~/Library/LaunchAgents/

# Or copy to LaunchDaemons (system-wide, requires root)
sudo cp deploy/launchd/com.sdhan.daemon.plist /Library/LaunchDaemons/

# Create directories
sudo mkdir -p /var/log/sdhan
sudo mkdir -p /etc/sdhan

# Copy config
sudo cp config.yaml.example /etc/sdhan/config.yaml

# Load and start the service
# For per-user:
launchctl load ~/Library/LaunchAgents/com.sdhan.daemon.plist
launchctl start com.sdhan.daemon

# For system-wide:
sudo launchctl load /Library/LaunchDaemons/com.sdhan.daemon.plist
sudo launchctl start com.sdhan.daemon
```

### Manage Service

```bash
# Check status
launchctl list | grep sdhan

# Stop service (per-user)
launchctl stop com.sdhan.daemon

# Start service (per-user)
launchctl start com.sdhan.daemon

# Unload service (prevents auto-start)
launchctl unload ~/Library/LaunchAgents/com.sdhan.daemon.plist

# View logs
tail -f /var/log/sdhan/daemon.log

# Reload configuration
launchctl unload ~/Library/LaunchAgents/com.sdhan.daemon.plist
launchctl load ~/Library/LaunchAgents/com.sdhan.daemon.plist
```

### For System-Wide Daemon

```bash
# Edit plist to change user to root
sudo cp deploy/launchd/com.sdhan.daemon.plist /Library/LaunchDaemons/

# Edit the plist to change UserName to root (optional)
# Or use LaunchAgents for per-user VPN access

# Load as root
sudo launchctl load /Library/LaunchDaemons/com.sdhan.daemon.plist
sudo launchctl start com.sdhan.daemon
```

### Troubleshooting

```bash
# Check if service is loaded
launchctl list | grep sdhan

# Check stderr for errors
tail /var/log/sdhan/daemon.log

# Manual test (not as service)
sudo /usr/local/bin/sdhan-daemon -config /etc/sdhan/config.yaml

# Check ports
sudo lsof -i :51820
sudo lsof -i :51821

# Reload after config change
launchctl unload ~/Library/LaunchAgents/com.sdhan.daemon.plist
launchctl load ~/Library/LaunchAgents/com.sdhan.daemon.plist
```

### Using Homebrew (Alternative)

If you use Homebrew to install:

```bash
# Install via Homebrew (when available)
brew install sdhan

# Start automatically at login
brew services start sdhan

# Check status
brew services list

# Stop
brew services stop sdhan
```

## Notes

- On macOS, WireGuard requires [WireGuard for macOS](https://www.wireguard.com/install/)
- Alternatively, use `wireguard-go` for userspace implementation
- CLI socket location: `/var/run/sdhan/sdhan.sock`
