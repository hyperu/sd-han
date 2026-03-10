#!/bin/bash
# SDHAN macOS Installation Script
#
# Usage:
#   ./install.sh                    # Install client (sdhan)

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL_DIR="/usr/local/bin"
CONFIG_DIR="/etc/sdhan"
LOG_DIR="/var/log/sdhan"
RUN_DIR="/var/run/sdhan"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_info "SDHAN macOS Installation Script"
log_info "================================="

# Check for required dependencies
log_info "Checking dependencies..."
if ! command -v wireguard-go &> /dev/null; then
    log_warn "wireguard-go not found."
    log_warn "Install with: brew install wireguard-tools"
fi

# Create directories
log_info "Creating directories..."
sudo mkdir -p "$CONFIG_DIR"
sudo mkdir -p "$LOG_DIR"
sudo mkdir -p "$RUN_DIR"

# Install binaries
log_info "Installing binaries..."
if [[ -f "$SCRIPT_DIR/sdhan" ]]; then
    sudo cp "$SCRIPT_DIR/sdhan" "$INSTALL_DIR/"
    sudo chmod +x "$INSTALL_DIR/sdhan"
    log_info "  Installed: sdhan (daemon)"
else
    log_error "sdhan binary not found in $SCRIPT_DIR"
    exit 1
fi

if [[ -f "$SCRIPT_DIR/sdhan-cli" ]]; then
    sudo cp "$SCRIPT_DIR/sdhan-cli" "$INSTALL_DIR/"
    sudo chmod +x "$INSTALL_DIR/sdhan-cli"
    log_info "  Installed: sdhan-cli (CLI tool)"
else
    log_warn "sdhan-cli binary not found, skipping CLI installation"
fi

# Install default config
if [[ ! -f "$CONFIG_DIR/config.yaml" ]]; then
    log_info "Installing default config..."
    sudo cp "$SCRIPT_DIR/config.yaml.example" "$CONFIG_DIR/config.yaml"
    sudo chmod 644 "$CONFIG_DIR/config.yaml"
    log_info "  Created: $CONFIG_DIR/config.yaml"
else
    log_info "  Config exists: $CONFIG_DIR/config.yaml"
fi

# Create launchd plist for auto-start
log_info "Creating launchd service..."
cat << 'EOF' | sudo tee /Library/LaunchDaemons/com.sdhan.daemon.plist > /dev/null
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.sdhan.daemon</string>
    <key>ProgramArguments</key>
    <array>
        <string>/usr/local/bin/sdhan</string>
        <string>--config</string>
        <string>/etc/sdhan/config.yaml</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>StandardOutPath</key>
    <string>/var/log/sdhan/sdhan.log</string>
    <key>StandardErrorPath</key>
    <string>/var/log/sdhan/sdhan.err</string>
</dict>
</plist>
EOF

# Load launchd service
log_info "Loading launchd service..."
sudo launchctl bootout system/com.sdhan.daemon 2>/dev/null || true
sudo launchctl bootstrap system /Library/LaunchDaemons/com.sdhan.daemon.plist || true

log_info ""
log_info "=========================================="
log_info "Installation complete!"
log_info "=========================================="
log_info ""
log_info "Binaries installed:"
log_info "  /usr/local/bin/sdhan"
log_info "  /usr/local/bin/sdhan-cli"
log_info ""
log_info "Config file:"
log_info "  /etc/sdhan/config.yaml"
log_info ""
log_info "Next steps:"
log_info "  1. Edit config: sudo nano /etc/sdhan/config.yaml"
log_info "     - Set node_id (e.g., 'my-macbook')"
log_info "     - Set coordinator URL"
log_info "  2. Restart service:"
log_info "     sudo launchctl kickstart -k system/com.sdhan.daemon"
log_info "  3. Check status:"
log_info "     sdhan-cli status"
log_info ""
log_info "View logs:"
log_info "  tail -f /var/log/sdhan/sdhan.log"
