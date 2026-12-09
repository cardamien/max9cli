package broker

import (
	"bufio"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/Cardamien/max9cli/transport"
)

// HealthMonitor holds the broker's UDS connection to Max. It does not reconnect: after Max
// restarts, restart the broker.
type HealthMonitor struct {
	mu         sync.Mutex
	conn       net.Conn
	reader     *bufio.Reader // the one reader of conn, kept across requests so no reply is lost
	socketPath string
	connected  bool
}

func NewHealthMonitor(socketPath string) *HealthMonitor {
	return &HealthMonitor{socketPath: socketPath}
}

func (h *HealthMonitor) Connect() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := transport.CheckOwnSocket(h.socketPath); err != nil {
		return fmt.Errorf("connect to Max: %w", err)
	}
	conn, err := net.DialTimeout("unix", h.socketPath, 5*time.Second)
	if err != nil {
		return fmt.Errorf("connect to Max: %w", err)
	}
	h.conn = conn
	h.reader = bufio.NewReader(conn)
	h.connected = true
	return nil
}

func (h *HealthMonitor) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conn != nil {
		h.conn.Close()
		// Conn and Reader return nil from now on: requests fail with "not connected to Max" at once.
		h.conn = nil
		h.reader = nil
		h.connected = false
	}
}

func (h *HealthMonitor) IsConnected() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.connected
}

func (h *HealthMonitor) Conn() net.Conn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conn
}

// Reader returns the buffered reader of the Max connection. Callers hold the broker's maxConnMu.
func (h *HealthMonitor) Reader() *bufio.Reader {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.reader
}
