# SDHAN Coordinator v2.0.2 (Linux AMD64)

## Quick Installation

```bash
# Run installation script
sudo ./install-coordinator.sh

# Or manually:
sudo cp sdhan-coordinator /usr/local/bin/
sudo cp sdhan-coordinator.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable sdhan-coordinator
sudo systemctl start sdhan-coordinator
```

## Manual Run

```bash
./sdhan-coordinator --host 0.0.0.0 --port 51821 --subnet 10.10.170.0/24
```

## Verify

```bash
curl http://localhost:51821/health
```

## Firewall

Open port 51821/tcp for client connections:
```bash
sudo ufw allow 51821/tcp    # Ubuntu/Debian
sudo firewall-cmd --add-port=51821/tcp --permanent --reload  # CentOS/RHEL
```
