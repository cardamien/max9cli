package broker

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// shortDir is a temporary folder with a short path: Unix socket paths are limited to about 104 bytes.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "m9b")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// countingMax is a fake Max socket that counts the request lines it receives. With stray set, it
// writes a reply to some other request before each real reply, as a late reply would arrive.
func countingMax(t *testing.T, path string, stray bool) *int32 {
	t.Helper()
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	os.Chmod(path, 0o600)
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
				sc := bufio.NewScanner(c)
				for sc.Scan() {
					atomic.AddInt32(&n, 1)
					var req struct {
						ID string `json:"id"`
					}
					json.Unmarshal(sc.Bytes(), &req)
					if stray {
						c.Write([]byte(`{"id":"late-reply","success":true,"result":"stale","errors":[]}` + "\n"))
					}
					data, _ := json.Marshal(map[string]any{"id": req.ID, "success": true, "result": "fresh", "errors": []string{}})
					c.Write(append(data, '\n'))
				}
			}(c)
		}
	}()
	return &n
}

// startBroker runs a broker on a private socket in a fresh short folder, connected to a counting Max.
func startBroker(t *testing.T, stray bool) (*Broker, string, *int32) {
	t.Helper()
	dir := shortDir(t)
	count := countingMax(t, filepath.Join(dir, "max.sock"), stray)
	b := New(filepath.Join(dir, "max.sock"), filepath.Join(dir, "home", ".max9cli", "broker.sock"))
	return b, filepath.Join(dir, "home", ".max9cli", "broker.sock"), count
}

func listenAndConnect(t *testing.T, b *Broker) {
	t.Helper()
	if err := b.Listen(); err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(b.Stop)
	if err := b.ConnectToMax(); err != nil {
		t.Fatalf("ConnectToMax: %v", err)
	}
}

// expectClosed reads until EOF and fails if the connection stays open.
func expectClosed(t *testing.T, c net.Conn) {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	sc := bufio.NewScanner(c)
	for sc.Scan() {
	}
	if ne, ok := sc.Err().(net.Error); ok && ne.Timeout() {
		t.Fatal("connection still open (read timed out instead of EOF)")
	}
}

// The socket folder is 0700 and the socket 0600, so no other user can reach it.
func TestBrokerSocketIsPrivate(t *testing.T) {
	b, listen, _ := startBroker(t, false)
	listenAndConnect(t, b)
	st, err := os.Lstat(listen)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode()&os.ModeSocket == 0 || st.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode = %v, want a socket with 0600", st.Mode())
	}
	dst, err := os.Lstat(filepath.Dir(listen))
	if err != nil {
		t.Fatal(err)
	}
	if dst.Mode().Perm() != 0o700 {
		t.Fatalf("folder mode = %v, want 0700", dst.Mode().Perm())
	}
}

// A client whose uid is not this user's is closed before any request reaches Max.
func TestBrokerRefusesOtherUID(t *testing.T) {
	b, listen, count := startBroker(t, false)
	b.peerUID = func(net.Conn) (int, error) { return os.Geteuid() + 1, nil }
	listenAndConnect(t, b)
	c, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	c.Write([]byte(`{"id":"r1","action":"ls","params":{}}` + "\n"))
	expectClosed(t, c)
	time.Sleep(50 * time.Millisecond)
	if got := atomic.LoadInt32(count); got != 0 {
		t.Fatalf("Max received %d request(s) from another user; want 0", got)
	}
}

// A client whose uid cannot be read is refused too.
func TestBrokerRefusesUnknownPeer(t *testing.T) {
	b, listen, count := startBroker(t, false)
	b.peerUID = func(net.Conn) (int, error) { return -1, os.ErrPermission }
	listenAndConnect(t, b)
	c, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	c.Write([]byte(`{"id":"r1","action":"ls","params":{}}` + "\n"))
	expectClosed(t, c)
	if got := atomic.LoadInt32(count); got != 0 {
		t.Fatalf("Max received %d request(s); want 0", got)
	}
}

// A line that is not JSON (an HTTP request, say) closes the connection: the JSON body that follows
// never reaches Max.
func TestBrokerClosesOnNonJSON(t *testing.T) {
	b, listen, count := startBroker(t, false)
	listenAndConnect(t, b)
	c, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	c.Write([]byte("POST / HTTP/1.1\r\nContent-Type: text/plain\r\n\r\n" + `{"id":"x","action":"ls","params":{}}` + "\n"))
	expectClosed(t, c)
	time.Sleep(50 * time.Millisecond)
	if got := atomic.LoadInt32(count); got != 0 {
		t.Fatalf("Max received %d request(s) after a non-JSON line; want 0", got)
	}
}

// A reply that does not carry the request's id (a late reply to an earlier request) is dropped.
func TestBrokerMatchesRepliesByID(t *testing.T) {
	b, listen, _ := startBroker(t, true)
	listenAndConnect(t, b)
	c, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	sc := bufio.NewScanner(c)
	for _, id := range []string{"r1", "r2"} {
		c.Write([]byte(`{"id":"` + id + `","action":"ls","params":{}}` + "\n"))
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		if !sc.Scan() {
			t.Fatalf("%s: no reply: %v", id, sc.Err())
		}
		var resp struct {
			ID     string `json:"id"`
			Result string `json:"result"`
		}
		if err := json.Unmarshal(sc.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.ID != id || resp.Result != "fresh" {
			t.Fatalf("%s: got reply %s", id, sc.Text())
		}
	}
}

// A file at the socket path that is not a socket is left alone and the broker does not start.
func TestBrokerKeepsNonSocketFile(t *testing.T) {
	dir := shortDir(t)
	listen := filepath.Join(dir, "broker.sock")
	if err := os.WriteFile(listen, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	b := New(filepath.Join(dir, "max.sock"), listen)
	if err := b.Listen(); err == nil {
		b.Stop()
		t.Fatal("Listen replaced a regular file")
	}
	if data, err := os.ReadFile(listen); err != nil || string(data) != "keep" {
		t.Fatalf("file changed: %q, %v", data, err)
	}
}

// A symlinked socket folder is refused.
func TestBrokerRefusesSymlinkFolder(t *testing.T) {
	dir := shortDir(t)
	real := filepath.Join(dir, "real")
	os.Mkdir(real, 0o700)
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	b := New(filepath.Join(dir, "max.sock"), filepath.Join(link, "broker.sock"))
	if err := b.Listen(); err == nil {
		b.Stop()
		t.Fatal("Listen accepted a symlinked folder")
	}
}
