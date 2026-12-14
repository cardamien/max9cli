// transport/uds_test.go
package transport

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// isolateFromBroker points HOME at an empty folder, so no broker is discovered (F-2): with a broker
// running under the caller's HOME, Send went to it, and through it to the real Max, instead of the mock.
func isolateFromBroker(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
}

func startMockServer(t *testing.T, handler func(req Request) Response) string {
	t.Helper()
	isolateFromBroker(t)
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "test.sock")

	listener, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("failed to create listener: %v", err)
	}
	os.Chmod(sockPath, 0o600) // the CLI dials only a socket closed to other users
	t.Cleanup(func() { listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				var req Request
				dec := json.NewDecoder(c)
				if err := dec.Decode(&req); err != nil {
					return
				}
				resp := handler(req)
				data, _ := json.Marshal(resp)
				c.Write(append(data, '\n'))
			}(conn)
		}
	}()

	return sockPath
}

func TestSend_Success(t *testing.T) {
	sockPath := startMockServer(t, func(req Request) Response {
		return Response{
			ID:      req.ID,
			Success: true,
			Result:  map[string]any{"varname": "osc1"},
			Errors:  []string{},
		}
	})

	resp, err := Send(sockPath, "test-session", "add_object", map[string]any{
		"obj_type": "cycle~",
		"position": []float64{100, 200},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp.Success {
		t.Error("expected success")
	}
	if resp.ID == "" {
		t.Error("expected non-empty ID")
	}
}

// F-2: a broker under the caller's HOME receives nothing from a test that uses the mock server.
func TestSendSkipsHomeBroker(t *testing.T) {
	var brokerHits int32
	fakeBroker(t, func(c net.Conn) {
		atomic.AddInt32(&brokerHits, 1)
		c.Close()
	})
	var mockHits int32
	sockPath := startMockServer(t, func(req Request) Response {
		atomic.AddInt32(&mockHits, 1)
		return Response{ID: req.ID, Success: true}
	})
	if _, err := Send(sockPath, "test-session", "add_object", nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b, m := atomic.LoadInt32(&brokerHits), atomic.LoadInt32(&mockHits); b != 0 || m != 1 {
		t.Fatalf("broker got %d request(s), mock got %d; want 0 and 1", b, m)
	}
}

func TestSend_SocketNotFound(t *testing.T) {
	isolateFromBroker(t)
	_, err := Send("/tmp/nonexistent.sock", "test", "ls", nil)
	if err == nil {
		t.Fatal("expected error for missing socket")
	}
}

func TestSend_ErrorResponse(t *testing.T) {
	sockPath := startMockServer(t, func(req Request) Response {
		return Response{
			ID:      req.ID,
			Success: false,
			Result:  nil,
			Errors:  []string{"Object not found: osc1"},
		}
	})

	resp, err := Send(sockPath, "test-session", "remove_object", map[string]any{"varname": "osc1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Success {
		t.Error("expected failure")
	}
	if len(resp.Errors) != 1 {
		t.Fatalf("expected 1 error, got %d", len(resp.Errors))
	}
}

func TestSend_Timeout(t *testing.T) {
	isolateFromBroker(t)
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "test.sock")

	listener, _ := net.Listen("unix", sockPath)
	t.Cleanup(func() { listener.Close() })
	os.Chmod(sockPath, 0o600)

	go func() {
		conn, _ := listener.Accept()
		// Never respond — trigger timeout
		time.Sleep(10 * time.Second)
		conn.Close()
	}()

	_, err := SendWithTimeout(sockPath, "test", "ls", nil, 200*time.Millisecond)
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestSend_LargeResponse(t *testing.T) {
	// Simulate a patcher with many objects — response > 64KB
	bigResult := make([]map[string]any, 1000)
	for i := range bigResult {
		bigResult[i] = map[string]any{"varname": "obj" + string(rune('0'+i%10)), "class": "newobj"}
	}

	sockPath := startMockServer(t, func(req Request) Response {
		return Response{ID: req.ID, Success: true, Result: bigResult}
	})

	resp, err := Send(sockPath, "test", "get_objects_in_patch", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp.Success {
		t.Error("expected success for large response")
	}
}

func TestNewUUID_Format(t *testing.T) {
	id := newUUID()
	if len(id) < 30 {
		t.Errorf("expected UUID-like string, got: %s", id)
	}
	// Should have dashes
	if id[8] != '-' || id[13] != '-' {
		t.Errorf("expected dashes in UUID format, got: %s", id)
	}
}

func TestResolveSocketPath_Default(t *testing.T) {
	path := ResolveSocketPath("")
	if path == "" {
		t.Error("expected non-empty default path")
	}
}

func TestResolveSocketPath_Flag(t *testing.T) {
	path := ResolveSocketPath("/custom/path.sock")
	if path != "/custom/path.sock" {
		t.Errorf("expected custom path, got: %s", path)
	}
}

func TestResolveSocketPath_Env(t *testing.T) {
	t.Setenv("MAX9CLI_SOCKET", "/env/path.sock")
	path := ResolveSocketPath("")
	if path != "/env/path.sock" {
		t.Errorf("expected env path, got: %s", path)
	}
}

// A symlink to the binary (for example one placed on PATH) must find max.sock next to the real binary.
func TestSocketPathForSymlinkedBinary(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	binDir := filepath.Join(root, "bin")
	for _, d := range []string{realDir, binDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(realDir, "max9cli")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(realDir, "max.sock")
	if err := os.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(binDir, "max9cli")
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())

	want, _ := filepath.EvalSymlinks(sock)
	if got := socketPathFor(link); got != want {
		t.Fatalf("socketPathFor(symlink) = %q, want %q", got, want)
	}
	if got := socketPathFor(exe); got != want {
		t.Fatalf("socketPathFor(real) = %q, want %q", got, want)
	}
}

func TestSocketPathForFallsBackToHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	exe := filepath.Join(t.TempDir(), "max9cli")
	if got, want := socketPathFor(exe), filepath.Join(home, ".max9cli", "max.sock"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
