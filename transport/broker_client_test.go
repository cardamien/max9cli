package transport

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// shortHome sets HOME to a fresh folder with a short path (Unix socket paths are limited to about
// 104 bytes) and returns it.
func shortHome(t *testing.T) string {
	t.Helper()
	home, err := os.MkdirTemp("", "m9h")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".max9cli"), 0o700); err != nil {
		t.Fatal(err)
	}
	return home
}

// fakeBroker listens on ~/.max9cli/broker.sock (0600) under a temporary HOME and runs handle on every
// connection.
func fakeBroker(t *testing.T, handle func(c net.Conn)) {
	t.Helper()
	shortHome(t)
	ln, err := net.Listen("unix", BrokerSocketPath())
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	os.Chmod(BrokerSocketPath(), 0o600)
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go handle(c)
		}
	}()
}

// countingSocket is a direct agent socket that counts the requests it receives.
// It lives in a short temporary directory: Unix socket paths are limited to about 104 bytes.
func countingSocket(t *testing.T) (string, *int32) {
	t.Helper()
	dir, err := os.MkdirTemp("", "m9")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	os.Chmod(sock, 0o600)
	t.Cleanup(func() { ln.Close() })
	var n int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				var req Request
				if json.NewDecoder(c).Decode(&req) != nil {
					return
				}
				atomic.AddInt32(&n, 1)
				data, _ := json.Marshal(Response{ID: req.ID, Success: true})
				c.Write(append(data, '\n'))
			}(c)
		}
	}()
	return sock, &n
}

// A broker that reads the request and then drops the connection may already have passed it to
// Max: the client must report the failure and must not send the request again on the socket.
func TestSendBrokerDropAfterReadDoesNotResend(t *testing.T) {
	sock, direct := countingSocket(t)
	var brokered int32
	fakeBroker(t, func(c net.Conn) {
		defer c.Close()
		if bufio.NewScanner(c).Scan() {
			atomic.AddInt32(&brokered, 1)
		}
	})

	_, err := SendWithTimeout(sock, "s", "add_object", map[string]any{"text": "cycle~"}, 2*time.Second)
	if err == nil {
		t.Fatal("expected an error when the broker drops the request")
	}
	if got := atomic.LoadInt32(&brokered); got != 1 {
		t.Fatalf("broker received %d requests, want 1", got)
	}
	if got := atomic.LoadInt32(direct); got != 0 {
		t.Fatalf("request was re-sent on the direct socket %d time(s); want 0", got)
	}
}

// A broker that never answers must time out on the caller's timeout, without a direct re-send.
func TestSendBrokerUsesCallerTimeout(t *testing.T) {
	sock, direct := countingSocket(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	fakeBroker(t, func(c net.Conn) {
		defer c.Close()
		<-release
	})

	start := time.Now()
	_, err := SendWithTimeout(sock, "s", "ls", nil, 300*time.Millisecond)
	if err == nil {
		t.Fatal("expected a timeout")
	}
	if el := time.Since(start); el > 3*time.Second {
		t.Fatalf("took %s; the caller's 300 ms timeout was not used", el)
	}
	if got := atomic.LoadInt32(direct); got != 0 {
		t.Fatalf("request was re-sent on the direct socket %d time(s); want 0", got)
	}
}

// A broker socket that nobody listens on means the request was never sent: use the direct socket.
func TestSendBrokerUnreachableFallsBack(t *testing.T) {
	sock, direct := countingSocket(t)
	shortHome(t)
	ln, err := net.Listen("unix", BrokerSocketPath())
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	ln.Close() // the file stays, nobody listens
	os.Chmod(BrokerSocketPath(), 0o600)

	resp, err := SendWithTimeout(sock, "s", "ls", nil, 2*time.Second)
	if err != nil || resp == nil || !resp.Success {
		t.Fatalf("direct fallback failed: resp=%v err=%v", resp, err)
	}
	if got := atomic.LoadInt32(direct); got != 1 {
		t.Fatalf("direct socket received %d requests, want 1", got)
	}
}

func TestSendViaBrokerDialErrorIsUnreachable(t *testing.T) {
	_, err := SendViaBroker(filepath.Join(shortHome(t), "missing.sock"), "s", "ls", nil, time.Second)
	if !errors.Is(err, ErrBrokerUnreachable) {
		t.Fatalf("err = %v, want ErrBrokerUnreachable", err)
	}
}

// A broker socket that other users may open, or a regular file in its place, is not used.
func TestDiscoverBrokerRefusesUnsafeSocket(t *testing.T) {
	shortHome(t)
	path := BrokerSocketPath()
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	os.Chmod(path, 0o666)
	if got := DiscoverBroker(); got != "" {
		t.Fatalf("DiscoverBroker() = %q for a 0666 socket, want \"\"", got)
	}
	os.Chmod(path, 0o600)
	if got := DiscoverBroker(); got != path {
		t.Fatalf("DiscoverBroker() = %q for a 0600 socket, want %q", got, path)
	}
}

// The Max socket is dialled only when it is this user's socket, closed to others.
func TestCheckOwnSocket(t *testing.T) {
	dir := shortHome(t)
	sock := filepath.Join(dir, "m.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	os.Chmod(sock, 0o660)
	if err := CheckOwnSocket(sock); err == nil {
		t.Fatal("accepted a group-writable socket")
	}
	if _, err := SendWithTimeout(sock, "s", "ls", nil, time.Second); err == nil || !strings.Contains(err.Error(), "open to other users") {
		t.Fatalf("Send to a group-writable socket: err = %v", err)
	}
	os.Chmod(sock, 0o600)
	if err := CheckOwnSocket(sock); err != nil {
		t.Fatalf("refused a private socket: %v", err)
	}
	file := filepath.Join(dir, "f.sock")
	os.WriteFile(file, nil, 0o600)
	if err := CheckOwnSocket(file); err == nil {
		t.Fatal("accepted a regular file")
	}
	link := filepath.Join(dir, "l.sock")
	os.Symlink(sock, link)
	if err := CheckOwnSocket(link); err == nil {
		t.Fatal("accepted a symlink to a socket")
	}
}
