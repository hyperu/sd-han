# FreeBSD Service Management for SD-HAN

## Using rc.d (Recommended)

FreeBSD uses the `rc.d` system for service management.

### Install Service

```bash
# Create directories
sudo mkdir -p /usr/local/etc/rc.d
sudo mkdir -p /var/log/sd-han
sudo mkdir -p /etc/sd-han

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

# Check status
sudo service sd-han status
```

### Manage Service

```bash
# Start
sudo service sd-han start

# Stop
sudo service sd-han stop

# Restart
sudo service sd-han restart

# Reload config
sudo service sd-han reload

# Check status
sudo service sd-han status

# View logs
tail -f /var/log/sd-han/daemon.log
```

### rc.d Script

Create `/usr/local/etc/rc.d/sd-han`:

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

command="/usr/local/bin/sd-han-daemon"
command_args="-config /etc/sd-han/config.yaml"
pidfile="/var/run/sd-han/sd-han.pid"

# Load rc.conf variables
load_rc_config $name

# Run as root by default
sd_han_user="root"

# Logging
sd_han_log="/var/log/sd-han/daemon.log"

run_rc_command "$1"
```

## Using systemd (FreeBSD 13+)

If using FreeBSD 13+ with systemd:

```bash
# Copy systemd service file
sudo cp deploy/systemd/sd-han-daemon.service /usr/local/etc/systemd/system/

# Enable and start
sudo systemctl enable sd-han-daemon
sudo systemctl start sd-han-daemon

# Check status
sudo systemctl status sd-han-daemon
```

## Troubleshooting

```bash
# Check if running
pgrep -f sd-han-daemon

# Manual test
sudo /usr/local/bin/sd-han-daemon -config /etc/sd-han/config.yaml

# Check ports
sockstat -4 -l | grep 51820

# View logs
tail -f /var/log/sd-han/daemon.log

# Check config syntax
/usr/local/bin/sd-han-daemon -config /etc/sd-han/config.yaml -check
```

## Notes

- On FreeBSD, install WireGuard tools: `pkg install wireguard`
- Default interface: `wg0`
- For userspace WireGuard: `pkg install wireguard-go`
