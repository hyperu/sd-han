#!/bin/bash
# SDHAN Coordinator Installation Script for Linux (systemd)
# Usage: sudo ./install-coordinator.sh

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_DIR="/usr/local/bin"
CONFIG_DIR="/etc/sdhan"
LOG_DIR="/var/log/sdhan"
DATA_DIR="/var/lib/sdhan"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }

log_info "SDHAN Coordinator Installation Script"
log_info "======================================"

# Check for root
if [[ $EUID -ne 0 ]]; then
   log_error "This script must be run as root (use sudo)"
   exit 1
fi

# Create directories
log_info "Creating directories..."
mkdir -p "$BIN_DIR" "$CONFIG_DIR" "$LOG_DIR" "$DATA_DIR"
chmod 755 "$DATA_DIR" "$LOG_DIR"

# Install binary
log_info "Installing coordinator binary..."
if [[ -f "$SCRIPT_DIR/sdhan-coordinator" ]]; then
    cp "$SCRIPT_DIR/sdhan-coordinator" "$BIN_DIR/sdhan-coordinator"
    chmod +x "$BIN_DIR/sdhan-coordinator"
    log_info "  Installed: sdhan-coordinator"
elif [[ -f "$SCRIPT_DIR/sdhan-coordinator-linux-amd64" ]]; then
    cp "$SCRIPT_DIR/sdhan-coordinator-linux-amd64" "$BIN_DIR/sdhan-coordinator"
    chmod +x "$BIN_DIR/sdhan-coordinator"
    log_info "  Installed: sdhan-coordinator"
else
    log_error "Coordinator binary not found in $SCRIPT_DIR"
    exit 1
fi

# Create sdhan user
log_info "Creating sdhan system user..."
if ! id sdhan &>/dev/null; then
    useradd -r -s /bin/false sdhan
fi
chown -R sdhan:sdhan "$DATA_DIR" "$LOG_DIR" 2>/dev/null || true

# Install systemd service
log_info "Installing systemd service..."
if [[ -f "$SCRIPT_DIR/sdhan-coordinator.service" ]]; then
    cp "$SCRIPT_DIR/sdhan-coordinator.service" /etc/systemd/system/sdhan-coordinator.service
    log_info "  Installed: /etc/systemd/system/sdhan-coordinator.service"
else
    log_warn "Systemd service file not found"
fi

log_info ""
log_info "=========================================="
log_info "Installation complete!"
log_info "=========================================="
log_info ""
log_info "Next steps:"
log_info "  1. Reload systemd: sudo systemctl daemon-reload"
log_info "  2. Enable service: sudo systemctl enable sdhan-coordinator"
log_info "  3. Start service: sudo systemctl start sdhan-coordinator"
log_info "  4. Check status: sudo systemctl status sdhan-coordinator"
log_info "  5. Open firewall: sudo ufw allow 51821/tcp  # or your firewall"
log_info ""
log_info "View logs: journalctl -u sdhan-coordinator -f"
log_info ""
