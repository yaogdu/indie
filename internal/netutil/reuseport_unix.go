//go:build darwin || linux

package netutil

import (
	"context"
	"net"
	"syscall"
)

// ListenTCP enables SO_REUSEADDR/SO_REUSEPORT so a replacement indie process can
// bind the same port before the draining worker exits.
func ListenTCP(addr string) (net.Listener, error) {
	lc := net.ListenConfig{
		Control: func(_ string, _ string, c syscall.RawConn) error {
			var sockErr error
			if err := c.Control(func(fd uintptr) {
				if err := syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); err != nil {
					sockErr = err
					return
				}
				sockErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEPORT, 1)
			}); err != nil {
				return err
			}
			return sockErr
		},
	}
	return lc.Listen(context.Background(), "tcp", addr)
}
