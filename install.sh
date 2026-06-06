#!/bin/bash
# install.sh - Installer for drive-api (No Go requirement at runtime)
# This script copies the pre-compiled binary, sets up config, and creates a systemd service.

set -e

# Colors for pretty printing
RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Determine the actual non-root user running this installation
ACTUAL_USER="${SUDO_USER:-$USER}"
ACTUAL_HOME=$(getent passwd "$ACTUAL_USER" | cut -d: -f6)

echo -e "${BLUE}=== Starting drive-api Installer ===${NC}"

# 1. Check if the pre-compiled binary exists
if [ ! -f ./drive-api ]; then
    echo -e "${RED}Error: Precompiled binary './drive-api' not found.${NC}"
    echo -e "Please compile it on your development machine first: 'go build -o drive-api .'"
    exit 1
fi

# 2. Copy binary to /usr/local/bin
echo -e "${BLUE}1. Installing binary to /usr/local/bin/drive-api...${NC}"
sudo cp ./drive-api /usr/local/bin/drive-api
sudo chmod +x /usr/local/bin/drive-api
echo -e "${GREEN}Binary installed successfully.${NC}"

# 3. Create default configuration directory & file
CONFIG_DIR="$ACTUAL_HOME/.config/drive-api"
CONFIG_FILE="$CONFIG_DIR/config.yaml"
STORAGE_DIR="$CONFIG_DIR/storage"

echo -e "${BLUE}2. Setting up configuration directory: $CONFIG_DIR...${NC}"
sudo -u "$ACTUAL_USER" mkdir -p "$CONFIG_DIR"
sudo -u "$ACTUAL_USER" mkdir -p "$STORAGE_DIR"

if [ ! -f "$CONFIG_FILE" ]; then
    echo -e "Creating default configuration file at $CONFIG_FILE..."
    sudo -u "$ACTUAL_USER" tee "$CONFIG_FILE" > /dev/null <<EOF
server:
  port: 8080
  host: "0.0.0.0"

auth:
  token: "my-secure-token-12345"

storage:
  root_dir: "./storage"
EOF
    sudo -u "$ACTUAL_USER" chmod 600 "$CONFIG_FILE"
    echo -e "${GREEN}Default configuration file created.${NC}"
else
    echo -e "Configuration file already exists. Skipping overwrite."
fi

# 4. Create systemd service
SERVICE_FILE="/etc/systemd/system/drive-api.service"
echo -e "${BLUE}3. Creating systemd service file at $SERVICE_FILE...${NC}"
sudo tee "$SERVICE_FILE" > /dev/null <<EOF
[Unit]
Description=Drive API Fileserver Daemon
After=network.target

[Service]
Type=simple
User=$ACTUAL_USER
ExecStart=/usr/local/bin/drive-api start
Restart=on-failure
Environment=HOME=$ACTUAL_HOME
WorkingDirectory=$ACTUAL_HOME

[Install]
WantedBy=multi-user.target
EOF

# 5. Enable and start service
echo -e "${BLUE}4. Starting drive-api systemd service...${NC}"
sudo systemctl daemon-reload
sudo systemctl enable drive-api.service
sudo systemctl restart drive-api.service
echo -e "${GREEN}Systemd service created, enabled, and started.${NC}"

echo -e "${GREEN}=== drive-api Installation Complete ===${NC}"
echo -e "App Binary Location: /usr/local/bin/drive-api"
echo -e "Configuration:      $CONFIG_FILE"
echo -e "Default Storage:    $STORAGE_DIR"
echo -e ""
echo -e "Useful Commands:"
echo -e "  - Check status:   sudo systemctl status drive-api"
echo -e "  - Read logs:      journalctl -u drive-api -f"
echo -e "  - Restart server: sudo systemctl restart drive-api"
echo -e "--------------------------------------------------------"
