// Package platform provides platform-specific implementations for SD-HAN.
//
// This package abstracts platform-specific operations like network configuration,
// firewall management, and system interaction.
package platform

import (
	"bytes"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
)

// Platform is the interface for platform-specific operations.
type Platform interface {
	ConfigureWireGuard() error
	AddRoute(destination string, gateway string) error
	RemoveRoute(destination string) error
	ConfigureNAT() error
	DisableNAT() error
	GetDefaultGateway() (string, error)
	GetOutboundInterface() (string, error)
	GetLocalIPs() ([]netip.Addr, error)
	SetupFirewall() error
	ResetFirewall() error
	EnableIPForwarding() error
	DisableIPForwarding() error
	WaitForInterface(name string, timeout int) error
	GetPublicIP() (string, error)
}

// platform is the concrete implementation.
type platform struct {
	wgInterface string
}

// NewPlatform creates a platform-specific implementation.
func NewPlatform(wgInterface string) Platform {
	if wgInterface == "" {
		switch runtime.GOOS {
		case "darwin":
			wgInterface = "utun0"
		case "freebsd":
			wgInterface = "wg0"
		default:
			wgInterface = "wg0"
		}
	}
	return &platform{wgInterface: wgInterface}
}

// =============================================
// Platform Interface Methods
// =============================================

// ConfigureWireGuard sets up WireGuard interface.
func (p *platform) ConfigureWireGuard() error {
	return nil
}

// AddRoute adds a route to the specified destination.
func (p *platform) AddRoute(cidr, via string) error {
	switch runtime.GOOS {
	case "darwin":
		return p.addRouteDarwin(cidr, via)
	case "freebsd":
		return p.addRouteFreeBSD(cidr, via)
	default:
		return p.addRouteLinux(cidr, via)
	}
}

// RemoveRoute removes a route to the specified destination.
func (p *platform) RemoveRoute(cidr string) error {
	switch runtime.GOOS {
	case "darwin":
		return p.removeRouteDarwin(cidr)
	case "freebsd":
		return p.removeRouteFreeBSD(cidr)
	default:
		return p.removeRouteLinux(cidr)
	}
}

// ConfigureNAT configures NAT.
func (p *platform) ConfigureNAT() error {
	switch runtime.GOOS {
	case "darwin":
		return nil
	case "freebsd":
		return nil
	default:
		return p.configureNATLinux()
	}
}

// DisableNAT disables NAT.
func (p *platform) DisableNAT() error {
	switch runtime.GOOS {
	case "darwin", "freebsd":
		return nil
	default:
		return p.disableNATLinux()
	}
}

// GetDefaultGateway returns the default gateway IP.
func (p *platform) GetDefaultGateway() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		return p.getDefaultGatewayDarwin()
	case "freebsd":
		return p.getDefaultGatewayFreeBSD()
	default:
		return p.getDefaultGatewayLinux()
	}
}

// GetOutboundInterface returns the outbound interface name.
func (p *platform) GetOutboundInterface() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		return p.getOutboundInterfaceDarwin()
	case "freebsd":
		return p.getOutboundInterfaceFreeBSD()
	default:
		return p.getOutboundInterfaceLinux()
	}
}

// GetLocalIPs returns all local IP addresses.
func (p *platform) GetLocalIPs() ([]netip.Addr, error) {
	return p.getLocalIPs()
}

// SetupFirewall sets up firewall rules.
func (p *platform) SetupFirewall() error {
	switch runtime.GOOS {
	case "darwin", "freebsd":
		return nil
	default:
		return p.setupFirewallLinux()
	}
}

// ResetFirewall resets firewall rules.
func (p *platform) ResetFirewall() error {
	switch runtime.GOOS {
	case "darwin", "freebsd":
		return nil
	default:
		return p.resetFirewallLinux()
	}
}

// EnableIPForwarding enables IP forwarding.
func (p *platform) EnableIPForwarding() error {
	switch runtime.GOOS {
	case "darwin":
		return nil
	case "freebsd":
		return p.enableIPForwardingFreeBSD()
	default:
		return p.enableIPForwardingLinux()
	}
}

// DisableIPForwarding disables IP forwarding.
func (p *platform) DisableIPForwarding() error {
	switch runtime.GOOS {
	case "darwin", "freebsd":
		return nil
	default:
		return p.disableIPForwardingLinux()
	}
}

// WaitForInterface waits for a network interface.
func (p *platform) WaitForInterface(name string, timeout int) error {
	return nil
}

// GetPublicIP returns the public IP address.
func (p *platform) GetPublicIP() (string, error) {
	switch runtime.GOOS {
	case "darwin", "freebsd":
		return "", fmt.Errorf("not implemented on %s", runtime.GOOS)
	default:
		return p.getPublicIPLinux()
	}
}

// =============================================
// Linux-specific implementations
// =============================================

func (p *platform) addRouteLinux(cidr, via string) error {
	args := []string{"route", "add"}
	if via != "" {
		args = append(args, "via", via)
	}
	args = append(args, "dev", p.wgInterface)

	cmd := exec.Command("ip", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to add route: %w: %s", err, output)
	}
	return nil
}

func (p *platform) removeRouteLinux(cidr string) error {
	cmd := exec.Command("ip", "route", "del", cidr)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to remove route: %w: %s", err, output)
	}
	return nil
}

func (p *platform) configureNATLinux() error {
	return nil
}

func (p *platform) disableNATLinux() error {
	return nil
}

func (p *platform) getDefaultGatewayLinux() (string, error) {
	cmd := exec.Command("ip", "route", "show", "default")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get default gateway: %w", err)
	}
	re := regexp.MustCompile(`default via (\d+\.\d+\.\d+\.\d+)`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) < 2 {
		return "", fmt.Errorf("no default gateway found")
	}
	return matches[1], nil
}

func (p *platform) getOutboundInterfaceLinux() (string, error) {
	cmd := exec.Command("ip", "route", "show", "default")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`default via [0-9.]+ dev (\S+)`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) < 2 {
		return "eth0", nil
	}
	return matches[1], nil
}

func (p *platform) getLocalIPs() ([]netip.Addr, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var ips []netip.Addr
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				addr, _ := netip.ParseAddr(ipnet.IP.String())
				ips = append(ips, addr)
			}
		}
	}
	return ips, nil
}

func (p *platform) setupFirewallLinux() error {
	return nil
}

func (p *platform) resetFirewallLinux() error {
	return nil
}

func (p *platform) enableIPForwardingLinux() error {
	cmd := exec.Command("sysctl", "-w", "net.ipv4.ip_forward=1")
	_, err := cmd.CombinedOutput()
	if err != nil {
		cmd := exec.Command("sh", "-c", "echo 1 > /proc/sys/net/ipv4/ip_forward")
		_, err = cmd.CombinedOutput()
	}
	return err
}

func (p *platform) disableIPForwardingLinux() error {
	cmd := exec.Command("sysctl", "-w", "net.ipv4.ip_forward=0")
	_, err := cmd.CombinedOutput()
	return err
}

func (p *platform) getPublicIPLinux() (string, error) {
	cmd := exec.Command("curl", "-s", "https://api.ipify.org")
	output, err := cmd.CombinedOutput()
	if err != nil {
		cmd = exec.Command("curl", "-s", "https://ifconfig.me")
		output, err = cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("failed to get public IP: %w", err)
		}
	}
	ip := strings.TrimSpace(string(output))
	if _, err := netip.ParseAddr(ip); err != nil {
		return "", fmt.Errorf("invalid public IP: %s", ip)
	}
	return ip, nil
}

// =============================================
// Darwin/macOS-specific implementations
// =============================================

func (p *platform) addRouteDarwin(cidr, via string) error {
	args := []string{"route", "add"}
	if via != "" {
		args = append(args, "-gateway", via)
	}
	args = append(args, cidr)

	cmd := exec.Command("networksetup", args...)
	_, err := cmd.CombinedOutput()
	if err != nil {
		// Try route command directly
		cmd = exec.Command("route", "add", cidr, via)
		_, err = cmd.CombinedOutput()
	}
	return err
}

func (p *platform) removeRouteDarwin(cidr string) error {
	cmd := exec.Command("route", "delete", cidr)
	_, err := cmd.CombinedOutput()
	return err
}

func (p *platform) getDefaultGatewayDarwin() (string, error) {
	cmd := exec.Command("route", "get", "default")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`gateway: (\d+\.\d+\.\d+\.\d+)`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) < 2 {
		return "", fmt.Errorf("no default gateway found")
	}
	return matches[1], nil
}

func (p *platform) getOutboundInterfaceDarwin() (string, error) {
	cmd := exec.Command("route", "get", "default")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "en0", nil
	}
	re := regexp.MustCompile(`interface: (\S+)`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) < 2 {
		return "en0", nil
	}
	return matches[1], nil
}

// =============================================
// FreeBSD-specific implementations
// =============================================

func (p *platform) addRouteFreeBSD(cidr, via string) error {
	args := []string{"route", "add"}
	if via != "" {
		args = append(args, "-gateway", via)
	}
	args = append(args, cidr)

	cmd := exec.Command("route", args...)
	_, err := cmd.CombinedOutput()
	return err
}

func (p *platform) removeRouteFreeBSD(cidr string) error {
	cmd := exec.Command("route", "delete", cidr)
	_, err := cmd.CombinedOutput()
	return err
}

func (p *platform) getDefaultGatewayFreeBSD() (string, error) {
	cmd := exec.Command("route", "get", "default")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`gateway: (\d+\.\d+\.\d+\.\d+)`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) < 2 {
		return "", fmt.Errorf("no default gateway found")
	}
	return matches[1], nil
}

func (p *platform) getOutboundInterfaceFreeBSD() (string, error) {
	cmd := exec.Command("route", "get", "default")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "em0", nil
	}
	re := regexp.MustCompile(`interface: (\S+)`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) < 2 {
		return "em0", nil
	}
	return matches[1], nil
}

func (p *platform) enableIPForwardingFreeBSD() error {
	// FreeBSD uses sysctl for IP forwarding
	cmd := exec.Command("sysctl", "net.inet.ip.forwarding=1")
	_, err := cmd.CombinedOutput()
	return err
}

// =============================================
// Helper functions
// =============================================

// GetInterfaceIP returns the IP address of the specified interface.
func GetInterfaceIP(interfaceName string) (string, error) {
	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("ipconfig", "getifaddr", interfaceName)
		output, err := cmd.CombinedOutput()
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(output)), nil
	case "freebsd":
		cmd := exec.Command("ifconfig", interfaceName)
		output, err := cmd.CombinedOutput()
		if err != nil {
			return "", err
		}
		re := regexp.MustCompile(`inet (\d+\.\d+\.\d+\.\d+)`)
		matches := re.FindStringSubmatch(string(output))
		if len(matches) < 2 {
			return "", fmt.Errorf("no IP found for %s", interfaceName)
		}
		return matches[1], nil
	default:
		cmd := exec.Command("ip", "addr", "show", interfaceName)
		output, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("failed to get interface info: %w", err)
		}
		re := regexp.MustCompile(`inet (\d+\.\d+\.\d+\.\d+)`)
		matches := re.FindStringSubmatch(string(output))
		if len(matches) < 2 {
			return "", fmt.Errorf("no IP address found for interface %s", interfaceName)
		}
		return matches[1], nil
	}
}

// IsProcessRunning checks if a process with the given name is running.
func IsProcessRunning(name string) (bool, error) {
	cmd := exec.Command("pgrep", "-x", name)
	output, err := cmd.CombinedOutput()
	if err != nil {
		// pgrep returns exit code 1 when no process matches
		// Check if this is an exit error with exit code 1
		if exitErr, ok := err.(*exec.ExitError); ok {
			if exitErr.ExitCode() == 1 {
				return false, nil
			}
		}
		// Also check output for "no process found" message
		outputStr := string(output)
		if strings.Contains(outputStr, "no process found") {
			return false, nil
		}
		return false, err
	}
	return len(bytes.TrimSpace(output)) > 0, nil
}

// GetHostname returns the system hostname.
func GetHostname() (string, error) {
	hostname, err := exec.Command("hostname").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get hostname: %w", err)
	}
	return strings.TrimSpace(string(hostname)), nil
}
