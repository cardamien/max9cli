// transport/health_test.go
package transport

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAgent never answers ordinary requests; it answers health with whatever reply() builds, given the
// id of the last ordinary request it received.
func fakeAgent(t *testing.T, reply func(lastID string) string) string {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	os.Chmod(sock, 0o600) // the CLI dials only a socket closed to other users
	t.Cleanup(func() { ln.Close() })
	var mu sync.Mutex
	last := ""
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sc := bufio.NewScanner(c)
				for sc.Scan() {
					var req Request
					json.Unmarshal(sc.Bytes(), &req)
					if req.Action != "health" {
						mu.Lock()
						last = req.ID
						mu.Unlock()
						continue // never answer: the client times out
					}
					mu.Lock()
					r := reply(last)
					mu.Unlock()
					if r != "" {
						c.Write([]byte(r + "\n"))
					}
				}
			}(c)
		}
	}()
	return sock
}

func healthJSON(responsive bool, pending string) string {
	r := map[string]any{"alive": true, "server": "max9cli.server", "version": "t", "uptime_s": 5,
		"main_responsive": responsive, "main_last_seen_ms": 4200, "queued": 1, "pending": []any{}}
	if pending != "" {
		r["pending"] = []any{map[string]any{"id": pending, "age_ms": 300}}
	}
	b, _ := json.Marshal(map[string]any{"id": "h", "success": true, "result": r, "errors": []any{}})
	return string(b)
}

func sendShort(t *testing.T, sock string) error {
	t.Helper()
	t.Setenv("HOME", t.TempDir()) // no broker.port: talk to the socket directly
	_, err := SendWithTimeout(sock, "s", "list_objects", nil, 300*time.Millisecond)
	if err == nil {
		t.Fatal("expected a timeout")
	}
	return err
}

func TestTimeoutBusy(t *testing.T) {
	sock := fakeAgent(t, func(last string) string { return healthJSON(false, last) })
	err := sendShort(t, sock)
	var te *TimeoutError
	if !errors.As(err, &te) || !te.Busy {
		t.Fatalf("want busy TimeoutError, got %v", err)
	}
	for _, want := range []string{"no reply within 300ms", "i/o timeout", "Max is busy", "4.2 s", "1 request(s) queued", "still waiting"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in: %v", want, err)
		}
	}
}

func TestTimeoutResponsiveStillPending(t *testing.T) {
	sock := fakeAgent(t, func(last string) string { return healthJSON(true, last) })
	err := sendShort(t, sock)
	if !strings.Contains(err.Error(), "Max is responsive, but this request has had no answer") {
		t.Fatalf("got %v", err)
	}
}

func TestTimeoutResponsiveNotPending(t *testing.T) {
	sock := fakeAgent(t, func(string) string { return healthJSON(true, "") })
	err := sendShort(t, sock)
	if !strings.Contains(err.Error(), "no longer pending") {
		t.Fatalf("got %v", err)
	}
}

func TestTimeoutNoHealthAction(t *testing.T) {
	sock := fakeAgent(t, func(string) string {
		return `{"id":"h","success":false,"result":null,"errors":["Unknown action: health"]}`
	})
	err := sendShort(t, sock)
	if !strings.Contains(err.Error(), "no health action") {
		t.Fatalf("got %v", err)
	}
}

func TestTimeoutNoHealthAnswer(t *testing.T) {
	sock := fakeAgent(t, func(string) string { return "" })
	start := time.Now()
	err := sendShort(t, sock)
	if !strings.Contains(err.Error(), "hung or gone") {
		t.Fatalf("got %v", err)
	}
	if d := time.Since(start); d > HealthTimeout+2*time.Second {
		t.Fatalf("diagnosis took %s", d)
	}
}

func TestProbeHealth(t *testing.T) {
	sock := fakeAgent(t, func(string) string { return healthJSON(true, "") })
	h, err := ProbeHealth(sock, time.Second)
	if err != nil || !h.MainResponsive || h.Server != "max9cli.server" || h.Queued != 1 {
		t.Fatalf("got %+v, %v", h, err)
	}
}

func TestDialStaleSocketFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	sock := filepath.Join(t.TempDir(), "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	ln.Close() // file stays, nobody listens
	os.Chmod(sock, 0o600)
	if _, err := os.Lstat(sock); err != nil {
		t.Fatalf("stale file missing: %v", err)
	}
	_, err = SendWithTimeout(sock, "s", "lp", nil, time.Second)
	if err == nil || !strings.Contains(err.Error(), "socket file exists but no server answers") {
		t.Fatalf("got %v", err)
	}
	_, err = SendWithTimeout(filepath.Join(t.TempDir(), "none.sock"), "s", "lp", nil, time.Second)
	if err == nil || !strings.Contains(err.Error(), "Max not running") {
		t.Fatalf("got %v", err)
	}
}

func TestMainThreadStateNeverRan(t *testing.T) {
	h := &Health{UptimeS: 7, MainLastSeenMs: -1}
	got := h.MainThreadState()
	if !strings.Contains(got, "has not run since the server started (up 7 s)") || strings.Contains(got, "-0.0") {
		t.Fatalf("got %q", got)
	}
	h = &Health{MainLastSeenMs: 2500}
	if got := h.MainThreadState(); got != "its main thread has not run for 2.5 s" {
		t.Fatalf("got %q", got)
	}
}
