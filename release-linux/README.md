# SDHAN v2.0.2 Release - Linux AMD64

## Files

- `sdhan-coordinator-linux-amd64-v2.0.2.tar.gz` - Coordinator server (2.6M)
- `sdhan-daemon-linux-amd64-v2.0.2.tar.gz` - Peer daemon + CLI (4.5M)

## Checksums

```
7c9b05bd2ad13f25387587d66f07664329c582f457affd763d6c4c932ff409ed  sdhan-coordinator-linux-amd64-v2.0.2.tar.gz
db28907b903c9e3d527d8a06b70e0c1c82eab4a2fc8b175f6136a589ca0c4931  sdhan-daemon-linux-amd64-v2.0.2.tar.gz
```

Verify with: `sha256sum -c SHA256SUMS.txt`

## Installation

### Coordinator
```bash
tar xzf sdhan-coordinator-linux-amd64-v2.0.2.tar.gz
cd sdhan-coordinator-linux-amd64
sudo ./install-coordinator.sh
```

### Daemon (Peer)
```bash
tar xzf sdhan-daemon-linux-amd64-v2.0.2.tar.gz
cd sdhan-daemon-linux-amd64
sudo ./install-daemon.sh
```

## Requirements

- Linux x86_64 (AMD64)
- WireGuard kernel module (for daemon)
- systemd (for service management)
- Root/sudo access
