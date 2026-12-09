package broker

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Phase 2 regression tests: each one failed before its fix.

func TestStopTwiceDoesNotPanic(t *testing.T) {
	b := New(filepath.Join(t.TempDir(), "unused.sock"), filepath.Join(shortDir(t), "broker.sock"))
	if err := b.Listen(); err != nil {
		t.Fatal(err)
	}
	b.Stop()
	b.Stop()
}

func TestForwardWithoutConnectToMaxFails(t *testing.T) {
	listen := filepath.Join(shortDir(t), "broker.sock")
	b := New(filepath.Join(t.TempDir(), "unused.sock"), listen)
	if err := b.Listen(); err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	c, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sendMaxReq(t, c, "r1", "s", "ping")
	resp := readMaxResp(t, c)
	if resp["success"] != false || !strings.Contains(strings.Join(errStrings(resp), " "), "not connected to Max") {
		t.Fatalf("want not-connected error, got %+v", resp)
	}
}

func TestForwardRestoresNonStringID(t *testing.T) {
	sockPath := filepath.Join(shortDir(t), "max.sock")
	listen := filepath.Join(shortDir(t), "broker.sock")
	mock := mockMaxServer(t, sockPath)
	defer mock.Close()
	b := New(sockPath, listen)
	if err := b.Listen(); err != nil {
		t.Fatal(err)
	}
	if err := b.ConnectToMax(); err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	c, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte(`{"id":42,"action":"ping"}` + "\n"))
	if resp := readMaxResp(t, c); resp["id"] != float64(42) || resp["success"] != true {
		t.Fatalf("numeric id not restored: %+v", resp)
	}
}

func TestMaxConnectionLossFailsFast(t *testing.T) {
	sockPath := filepath.Join(shortDir(t), "max.sock")
	listen := filepath.Join(shortDir(t), "broker.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	os.Chmod(sockPath, 0o600)
	go func() { // reads one request, then drops the connection without a reply
		c, err := ln.Accept()
		if err != nil {
			return
		}
		bufio.NewReader(c).ReadBytes('\n')
		c.Close()
	}()
	b := New(sockPath, listen)
	if err := b.Listen(); err != nil {
		t.Fatal(err)
	}
	if err := b.ConnectToMax(); err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	c, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sendMaxReq(t, c, "r1", "s", "ping")
	if resp := readMaxResp(t, c); resp["success"] != false {
		t.Fatalf("first request should fail: %+v", resp)
	}
	start := time.Now()
	sendMaxReq(t, c, "r2", "s", "ping")
	resp := readMaxResp(t, c)
	if !strings.Contains(strings.Join(errStrings(resp), " "), "not connected to Max") || time.Since(start) > 5*time.Second {
		t.Fatalf("after losing Max, want an immediate not-connected error, got %+v after %v", resp, time.Since(start))
	}
}

func TestReRegisterExclusiveSameAgent(t *testing.T) {
	r := NewRegistry()
	if err := r.Register("a1", "s", "exclusive", "P", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.Register("a1", "s", "exclusive", "P", nil, nil); err != nil {
		t.Fatalf("an agent re-registering its own exclusive scope was refused: %v", err)
	}
}

func TestPatcherTreeReturnsCopy(t *testing.T) {
	r := NewRegistry()
	r.Register("a1", "s", "shared", "P", nil, nil)
	tree := r.PatcherTree("a1")
	tree[0] = "changed"
	if !r.HasScope("a1", "P") {
		t.Fatal("changing the returned slice changed the registry")
	}
}

func TestTxExpiredLockReleasedOnBegin(t *testing.T) {
	tm := NewTxManager()
	tm.timeout = 10 * time.Millisecond
	if err := tm.Begin("a1", "P"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := tm.Begin("a2", "P"); err != nil {
		t.Fatalf("expired lock still blocks: %v", err)
	}
}

func TestPIDFileWhitespaceAndNonPositive(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "pid")
	os.WriteFile(p, []byte(" "+strconv.Itoa(os.Getpid())+"\n"), 0o600)
	if IsStalePID(p) || ReadPID(p) != os.Getpid() {
		t.Fatalf("own PID with whitespace: stale=%v read=%d", IsStalePID(p), ReadPID(p))
	}
	for _, v := range []string{"0", "-1"} {
		os.WriteFile(p, []byte(v), 0o600)
		if !IsStalePID(p) || ReadPID(p) != 0 {
			t.Fatalf("PID %s: stale=%v read=%d, want stale and 0", v, IsStalePID(p), ReadPID(p))
		}
	}
	os.WriteFile(p, []byte("1"), 0o600) // launchd: alive, owned by root (EPERM)
	if os.Geteuid() != 0 && IsStalePID(p) {
		t.Fatal("PID 1 reported stale: EPERM means the process exists")
	}
}

func errStrings(resp map[string]any) []string {
	var out []string
	if es, ok := resp["errors"].([]any); ok {
		for _, e := range es {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}
