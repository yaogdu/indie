//go:build !(darwin || linux)

package netutil

import "net"

func ListenTCP(addr string) (net.Listener, error) {
	return net.Listen("tcp", addr)
}
