# Windows Service Management for SDHAN

## Using NSSM (Recommended)

NSSM (Non-Sucking Service Manager) is the recommended way to run SDHAN as a Windows service.

### Install NSSM

```powershell
# Using Chocolatey
choco install nssm

# Or download from: https://nssm.cc/download
```

### Install SDHAN Service

```powershell
# Create directories
mkdir "C:\Program Files\SDHAN"
mkdir "C:\Program Files\SDHAN\logs"

# Copy binary
cp bin/sdhan-daemon-windows-amd64.exe "C:\Program Files\SDHAN\"

# Create config
cp config.yaml.example "C:\Program Files\SDHAN\config.yaml"
# Edit config.yaml with your settings

# Install service using NSSM
nssm install sdhan-daemon "C:\Program Files\SDHAN\sdhan-daemon-windows-amd64.exe"
nssm set sdhan-daemon AppParameters "-config C:\Program Files\SDHAN\config.yaml"
nssm set sdhan-daemon AppDirectory "C:\Program Files\SDHAN"
nssm set sdhan-daemon DisplayName "SDHAN Daemon"
nssm set sdhan-daemon Description "Software Defined Home Area Network - WireGuard-based VPN daemon"
nssm set sdhan-daemon AppStdout "C:\Program Files\SDHAN\logs\daemon.log"
nssm set sdhan-daemon AppStderr "C:\Program Files\SDHAN\logs\daemon.log"
nssm set sdhan-daemon AppExit Default 1

# Start the service
nssm start sdhan-daemon

# Check status
nssm status sdhan-daemon
```

### Manage Service

```powershell
# Start
nssm start sdhan-daemon

# Stop
nssm stop sdhan-daemon

# Restart
nssm restart sdhan-daemon

# View logs
nssm get sdhan-daemon AppStdout

# Edit parameters
nssm set sdhan-daemon AppParameters "-config C:\Program Files\SDHAN\config.yaml -debug"

# Remove service
nssm stop sdhan-daemon
nssm remove sdhan-daemon confirm
```

## Using sc.exe (Built-in)

Windows has a built-in service manager, but it's more limited.

```powershell
# Create service (basic)
sc create sdhan-daemon binPath= "C:\Program Files\SDHAN\sdhan-daemon-windows-amd64.exe -config C:\Program Files\SDHAN\config.yaml"
sc config sdhan-daemon start= auto

# Start service
sc start sdhan-daemon

# Stop service
sc stop sdhan-daemon

# Delete service
sc delete sdhan-daemon
```

Note: The built-in `sc` doesn't support stdout/stderr redirection. Use NSSM for better logging.

## Using Windows Service Go Wrapper

For a native Go implementation, you can compile `cmd/winsvc/main.go`:

```bash
# Build Windows service wrapper
GOOS=windows GOARCH=amd64 go build -o sdhan-winsvc.exe ./cmd/winsvc
```

Then register as a Windows service:

```powershell
sdhan-winsvc install
sdhan-winsvc start
sdhan-winsvc stop
sdhan-winsvc remove
```

## Troubleshooting

### Check if service is running
```powershell
Get-Service sdhan-daemon
# or
nssm status sdhan-daemon
```

### View logs
```powershell
# NSSM logs
nssm get sdhan-daemon AppStdout

# or file
Get-Content "C:\Program Files\SDHAN\logs\daemon.log" -Wait
```

### Common issues
1. **Access denied**: Run PowerShell as Administrator
2. **Config not found**: Ensure config.yaml path is correct
3. **WireGuard not installed**: Install WireGuard for Windows
4. **Port in use**: Change listen port in config
