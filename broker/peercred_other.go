//go:build !darwin && !linux

package broker

import (
	"errors"
	"net"
)

// peerUID is not implemented here, so the broker refuses every connection.
func peerUID(net.Conn) (int, error) {
	return -1, errors.New("peer credentials not supported on this system")
}
