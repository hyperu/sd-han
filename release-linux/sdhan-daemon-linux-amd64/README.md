# SDHAN Daemon v2.0.2 (Linux AMD64)

## Prerequisites

WireGuard must be installed:
```bash
# Arch Linux
sudo pacman -S wireguard-tools
sudo modprobe wireguard

# Ubuntu/Debian
sudo apt install wireguard

# CentOS/RHEL
sudo yum install wireguard-tools
```

## Quick Installation

```bash
# Run installation script
sudo ./install-daemon.sh

# Or manually:
sudo cp sdhan-daemon sdhan-cli /usr/local/bin/
sudo cp sdhan-daemon.service /etc/systemd/system/
sudo mkdir -p /etc/sdhan
sudo cp config.yaml.example /etc/sdhan/config.yaml
# Edit /etc/sdhan/config.yaml with your settings
sudo systemctl daemon-reload
sudo systemctl enable sdhan-daemon
sudo systemctl start sdhan-daemon
```

## Manual Run

```bash
sudo ./sdhan-daemon --config config.yaml
```

## Verify

```bash
sdhan-cli status
sdhan-cli peers
```

## Firewall

Allow UDP port 51820 for WireGuard:
```bash
sudo ufw allow 51820/udp
```
