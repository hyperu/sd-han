# Windows Service Management for SD-HAN

## Using NSSM (Recommended)

NSSM (Non-Sucking Service Manager) is the recommended way to run SD-HAN as a Windows service.

### Install NSSM

```powershell
# Using Chocolatey
choco install nssm

# Or download from: https://nssm.cc/download
```

### Install SD-HAN Service

```powershell
# Create directories
mkdir "C:\Program Files\SD-HAN"
mkdir "C:\Program Files\SD-HAN\logs"

# Copy binary
cp bin/sd-han-daemon-windows-amd64.exe "C:\Program Files\SD-HAN\"

# Create config
cp config.yaml.example "C:\Program Files\SD-HAN\config.yaml"
# Edit config.yaml with your settings

# Install service using NSSM
nssm install sd-han-daemon "C:\Program Files\SD-HAN\sd-han-daemon-windows-amd64.exe"
nssm set sd-han-daemon AppParameters "-config C:\Program Files\SD-HAN\config.yaml"
nssm set sd-han-daemon AppDirectory "C:\Program Files\SD-HAN"
nssm set sd-han-daemon DisplayName "SD-HAN Daemon"
nssm set sd-han-daemon Description "Software Defined Home Area Network - WireGuard-based VPN daemon"
nssm set sd-han-daemon AppStdout "C:\Program Files\SD-HAN\logs\daemon.log"
nssm set sd-han-daemon AppStderr "C:\Program Files\SD-HAN\logs\daemon.log"
nssm set sd-han-daemon AppExit Default 1

# Start the service
nssm start sd-han-daemon

# Check status
nssm status sd-han-daemon
```

### Manage Service

```powershell
# Start
nssm start sd-han-daemon

# Stop
nssm stop sd-han-daemon

# Restart
nssm restart sd-han-daemon

# View logs
nssm get sd-han-daemon AppStdout

# Edit parameters
nssm set sd-han-daemon AppParameters "-config C:\Program Files\SD-HAN\config.yaml -debug"

# Remove service
nssm stop sd-han-daemon
nssm remove sd-han-daemon confirm
```

## Using sc.exe (Built-in)

Windows has a built-in service manager, but it's more limited.

```powershell
# Create service (basic)
sc create sd-han-daemon binPath= "C:\Program Files\SD-HAN\sd-han-daemon-windows-amd64.exe -config C:\Program Files\SD-HAN\config.yaml"
sc config sd-han-daemon start= auto

# Start service
sc start sd-han-daemon

# Stop service
sc stop sd-han-daemon

# Delete service
sc delete sd-han-daemon
```

Note: The built-in `sc` doesn't support stdout/stderr redirection. Use NSSM for better logging.

## Using Windows Service Go Wrapper

For a native Go implementation, you can compile `cmd/winsvc/main.go`:

```bash
# Build Windows service wrapper
GOOS=windows GOARCH=amd64 go build -o sd-han-winsvc.exe ./cmd/winsvc
```

Then register as a Windows service:

```powershell
sd-han-winsvc install
sd-han-winsvc start
sd-han-winsvc stop
sd-han-winsvc remove
```

## Troubleshooting

### Check if service is running
```powershell
Get-Service sd-han-daemon
# or
nssm status sd-han-daemon
```

### View logs
```powershell
# NSSM logs
nssm get sd-han-daemon AppStdout

# or file
Get-Content "C:\Program Files\SD-HAN\logs\daemon.log" -Wait
```

### Common issues
1. **Access denied**: Run PowerShell as Administrator
2. **Config not found**: Ensure config.yaml path is correct
3. **WireGuard not installed**: Install WireGuard for Windows
4. **Port in use**: Change listen port in config
