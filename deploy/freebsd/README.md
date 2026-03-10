# FreeBSD Service Management for SDHAN

## Using rc.d (Recommended)

FreeBSD uses the `rc.d` system for service management.

### Install Service

```bash
# Create directories
sudo mkdir -p /usr/local/etc/rc.d
sudo mkdir -p /var/log/sdhan
sudo mkdir -p /etc/sdhan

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

# Check status
sudo service sdhan status
```

### Manage Service

```bash
# Start
sudo service sdhan start

# Stop
sudo service sdhan stop

# Restart
sudo service sdhan restart

# Reload config
sudo service sdhan reload

# Check status
sudo service sdhan status

# View logs
tail -f /var/log/sdhan/daemon.log
```

### rc.d Script

Create `/usr/local/etc/rc.d/sdhan`:

```bash
#!/bin/sh
#
# $FreeBSD$
#

# PROVIDE: sd_han
# REQUIRE: networking
# KEYWORD: shutdown

. /etc/rc.subr

name="sd_han"
rcvar="sd_han_enable"

command="/usr/local/bin/sdhan-daemon"
command_args="-config /etc/sdhan/config.yaml"
pidfile="/var/run/sdhan/sdhan.pid"

# Load rc.conf variables
load_rc_config $name

# Run as root by default
sd_han_user="root"

# Logging
sd_han_log="/var/log/sdhan/daemon.log"

run_rc_command "$1"
```

## Using systemd (FreeBSD 13+)

If using FreeBSD 13+ with systemd:

```bash
# Copy systemd service file
sudo cp deploy/systemd/sdhan-daemon.service /usr/local/etc/systemd/system/

# Enable and start
sudo systemctl enable sdhan-daemon
sudo systemctl start sdhan-daemon

# Check status
sudo systemctl status sdhan-daemon
```

## Troubleshooting

```bash
# Check if running
pgrep -f sdhan-daemon

# Manual test
sudo /usr/local/bin/sdhan-daemon -config /etc/sdhan/config.yaml

# Check ports
sockstat -4 -l | grep 51820

# View logs
tail -f /var/log/sdhan/daemon.log

# Check config syntax
/usr/local/bin/sdhan-daemon -config /etc/sdhan/config.yaml -check
```

## Notes

- On FreeBSD, install WireGuard tools: `pkg install wireguard`
- Default interface: `wg0`
- For userspace WireGuard: `pkg install wireguard-go`
