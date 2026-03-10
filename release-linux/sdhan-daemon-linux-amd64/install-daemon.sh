#!/bin/bash
# SDHAN Daemon Installation Script for Linux (systemd)
# Usage: sudo ./install-daemon.sh

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_DIR="/usr/local/bin"
CONFIG_DIR="/etc/sdhan"
LOG_DIR="/var/log/sdhan"
RUN_DIR="/var/run/sdhan"
DATA_DIR="/var/lib/sdhan"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }

log_info "SDHAN Daemon Installation Script"
log_info "================================="

# Check for root
if [[ $EUID -ne 0 ]]; then
   log_error "This script must be run as root (use sudo)"
   exit 1
fi

# Check for WireGuard
if ! command -v wg &> /dev/null; then
    log_warn "WireGuard (wg) not found in PATH"
    log_warn "Install with: pacman -S wireguard-tools  # Arch"
    log_warn "Install with: apt install wireguard      # Debian/Ubuntu"
    log_warn "Install with: yum install wireguard      # CentOS/RHEL"
fi

# Create directories
log_info "Creating directories..."
mkdir -p "$BIN_DIR" "$CONFIG_DIR" "$LOG_DIR" "$RUN_DIR" "$DATA_DIR"
chmod 755 "$RUN_DIR" "$LOG_DIR" "$DATA_DIR"

# Install binaries
log_info "Installing binaries..."
if [[ -f "$SCRIPT_DIR/sdhan-daemon" ]]; then
    cp "$SCRIPT_DIR/sdhan-daemon" "$BIN_DIR/sdhan-daemon"
    chmod +x "$BIN_DIR/sdhan-daemon"
    log_info "  Installed: sdhan-daemon"
elif [[ -f "$SCRIPT_DIR/sdhan-daemon-linux-amd64" ]]; then
    cp "$SCRIPT_DIR/sdhan-daemon-linux-amd64" "$BIN_DIR/sdhan-daemon"
    chmod +x "$BIN_DIR/sdhan-daemon"
    log_info "  Installed: sdhan-daemon"
else
    log_error "Daemon binary not found in $SCRIPT_DIR"
    exit 1
fi

if [[ -f "$SCRIPT_DIR/sdhan-cli" ]]; then
    cp "$SCRIPT_DIR/sdhan-cli" "$BIN_DIR/sdhan-cli"
    chmod +x "$BIN_DIR/sdhan-cli"
    log_info "  Installed: sdhan-cli"
elif [[ -f "$SCRIPT_DIR/sdhan-cli-linux-amd64" ]]; then
    cp "$SCRIPT_DIR/sdhan-cli-linux-amd64" "$BIN_DIR/sdhan-cli"
    chmod +x "$BIN_DIR/sdhan-cli"
    log_info "  Installed: sdhan-cli"
else
    log_warn "CLI binary not found, skipping CLI installation"
fi

# Install config
if [[ ! -f "$CONFIG_DIR/config.yaml" ]]; then
    log_info "Installing default config..."
    if [[ -f "$SCRIPT_DIR/config.yaml.example" ]]; then
        cp "$SCRIPT_DIR/config.yaml.example" "$CONFIG_DIR/config.yaml"
        chmod 644 "$CONFIG_DIR/config.yaml"
        log_info "  Created: $CONFIG_DIR/config.yaml"
    fi
else
    log_info "  Config exists: $CONFIG_DIR/config.yaml"
fi

# Install systemd service
log_info "Installing systemd service..."
if [[ -f "$SCRIPT_DIR/sdhan.service" ]]; then
    cp "$SCRIPT_DIR/sdhan.service" /etc/systemd/system/sdhan-daemon.service
    log_info "  Installed: /etc/systemd/system/sdhan-daemon.service"
else
    log_warn "Systemd service file not found"
fi

# Create sdhan user for coordinator (optional)
if ! id sdhan &>/dev/null; then
    log_info "Creating sdhan system user..."
    useradd -r -s /bin/false sdhan || true
fi

log_info ""
log_info "=========================================="
log_info "Installation complete!"
log_info "=========================================="
log_info ""
log_info "Next steps:"
log_info "  1. Edit config: sudo nano /etc/sdhan/config.yaml"
log_info "     - Set node_id (e.g., 'my-server')"
log_info "     - Set alias_ip (e.g., '10.10.170.1')"
log_info "     - Set coordinator URL"
log_info "  2. Reload systemd: sudo systemctl daemon-reload"
log_info "  3. Enable service: sudo systemctl enable sdhan-daemon"
log_info "  4. Start service: sudo systemctl start sdhan-daemon"
log_info "  5. Check status: sudo systemctl status sdhan-daemon"
log_info ""
log_info "View logs: journalctl -u sdhan-daemon -f"
log_info ""
