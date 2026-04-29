//go:build !linux
// +build !linux

package nat

import "net"

// setReusePort is a no-op on non-Linux platforms.
// Port sharing is not consistently supported across all platforms.
func setReusePort(conn *net.UDPConn) {
	// No-op on non-Linux platforms
}
