//go:build linux
// +build linux

package nat

import (
	"net"
	"syscall"
)

// SO_REUSEPORT constant - defined numerically to avoid platform dependency
const soReuseport = 15

// setReusePort sets SO_REUSEPORT and SO_REUSEADDR on the UDP connection
func setReusePort(conn *net.UDPConn) {
	rawConn, err := conn.SyscallConn()
	if err != nil {
		return
	}

	ctrlErr := rawConn.Control(func(fd uintptr) {
		syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, soReuseport, 1)
		syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	})

	_ = ctrlErr // Silent failure - NAT traversal still works for Full Cone NAT
}
