package broker

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// closingListener wraps net.Listener and closes all accepted connections on Close.
type closingListener struct {
	net.Listener
	mu    sync.Mutex
	conns []net.Conn
}

func (cl *closingListener) Accept() (net.Conn, error) {
	c, err := cl.Listener.Accept()
	if err != nil {
		return nil, err
	}
	cl.mu.Lock()
	cl.conns = append(cl.conns, c)
	cl.mu.Unlock()
	return c, nil
}

func (cl *closingListener) Close() error {
	err := cl.Listener.Close()
	cl.mu.Lock()
	defer cl.mu.Unlock()
	for _, c := range cl.conns {
		c.Close()
	}
	cl.conns = nil
	return err
}

// mockMaxServer creates a UDS listener (0600, as Max's agent makes it) that answers every request line
// with success and the request's id.
func mockMaxServer(t *testing.T, socketPath string) net.Listener {
	t.Helper()
	inner, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatalf("mock Max server: %v", err)
	}
	os.Chmod(socketPath, 0o600)
	ln := &closingListener{Listener: inner}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sc := bufio.NewScanner(c)
				for sc.Scan() {
					var req struct {
						ID string `json:"id"`
					}
					json.Unmarshal(sc.Bytes(), &req)
					resp := map[string]any{
						"id": req.ID, "success": true,
						"result": map[string]any{"status": "ok"},
						"errors": []string{},
					}
					data, _ := json.Marshal(resp)
					c.Write(append(data, '\n'))
				}
			}(conn)
		}
	}()
	return ln
}

func TestConnectToMax(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "max.sock")
	mock := mockMaxServer(t, sockPath)
	defer mock.Close()

	h := NewHealthMonitor(sockPath)
	err := h.Connect()
	if err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	defer h.Close()

	if !h.IsConnected() {
		t.Error("should be connected")
	}
}

// Stop must close the broker's connection to Max, so Max sees the client go away.
func TestStopClosesMaxConnection(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "max.sock")
	inner, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer inner.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := inner.Accept()
		if err == nil {
			accepted <- c
		}
	}()

	os.Chmod(sockPath, 0o600)

	b := New(sockPath, "")
	if err := b.ConnectToMax(); err != nil {
		t.Fatalf("ConnectToMax: %v", err)
	}
	var server net.Conn
	select {
	case server = <-accepted:
	case <-time.After(2 * time.Second):
		t.Fatal("server never saw the broker connect")
	}
	defer server.Close()

	b.Stop()
	if b.health.IsConnected() {
		t.Error("health monitor still reports connected after Stop")
	}
	server.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := server.Read(make([]byte, 1)); err == nil {
		t.Fatal("read succeeded; expected EOF after Stop")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("connection still open after Stop (read timed out instead of EOF)")
	}
}
