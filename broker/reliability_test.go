package broker

import (
	"bufio"
	"encoding/json"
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

// staff-audit P1.7: characterization tests for findings F-12, F-24 and F-25. A test named ...PinsFn asserts
// what the broker does today, which the finding calls wrong.

// brokerWithMax is a listening broker connected to a mock Max, and one client connection to it.
func brokerWithMax(t *testing.T) (*Broker, net.Conn) {
	t.Helper()
	sockPath := filepath.Join(shortDir(t), "max.sock")
	listen := filepath.Join(shortDir(t), "broker.sock")
	mock := mockMaxServer(t, sockPath)
	t.Cleanup(func() { mock.Close() })
	b := New(sockPath, listen)
	if err := b.Listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Stop)
	if err := b.ConnectToMax(); err != nil {
		t.Fatal(err)
	}
	c, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return b, c
}

func readLine(t *testing.T, c net.Conn) string {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		t.Fatalf("no reply: %v", err)
	}
	return line
}

func TestForwardRestoresIDsOfEveryKind(t *testing.T) {
	_, c := brokerWithMax(t)
	for _, id := range []string{`"abc"`, `42`, `-7`, `9007199254740991`, `null`, `""`} {
		c.Write([]byte(`{"id":` + id + `,"action":"ping"}` + "\n"))
		if line := readLine(t, c); !strings.Contains(line, `"id":`+id+`,`) && !strings.Contains(line, `"id":`+id+`}`) {
			t.Errorf("id %s not restored: %s", id, line)
		}
	}
}

// F-12: a numeric id comes back as it was sent, on a success reply and on an error reply.
func TestForwardKeepsLargeNumericID(t *testing.T) {
	_, c := brokerWithMax(t)
	for _, id := range []string{`9007199254740993`, `123456789012345678901234567890`, `1.50`} {
		c.Write([]byte(`{"id":` + id + `,"action":"ping"}` + "\n"))
		if line := readLine(t, c); !strings.Contains(line, `"id":`+id+`,`) || !strings.Contains(line, `"success":true`) {
			t.Errorf("id %s: reply %s", id, line)
		}
	}
	// Without Max the broker answers itself, with the same id.
	listen := filepath.Join(shortDir(t), "broker.sock")
	b := New(filepath.Join(t.TempDir(), "unused.sock"), listen)
	if err := b.Listen(); err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	c2, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	c2.Write([]byte(`{"id":9007199254740993,"action":"ping"}` + "\n"))
	if line := readLine(t, c2); !strings.Contains(line, `"id":9007199254740993,`) || !strings.Contains(line, `"success":false`) {
		t.Errorf("error reply: %s", line)
	}
}

// Numbers in params reach Max as written.
func TestForwardKeepsParamNumbers(t *testing.T) {
	sockPath := filepath.Join(shortDir(t), "max.sock")
	listen := filepath.Join(shortDir(t), "broker.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	os.Chmod(sockPath, 0o600)
	got := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, _ := bufio.NewReader(conn).ReadString('\n')
		got <- line
		var req struct {
			ID string `json:"id"`
		}
		json.Unmarshal([]byte(line), &req)
		conn.Write([]byte(`{"id":"` + req.ID + `","success":true}` + "\n"))
	}()
	b := New(sockPath, listen)
	if err := b.Listen(); err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	if err := b.ConnectToMax(); err != nil {
		t.Fatal(err)
	}
	c, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte(`{"id":"r","action":"x","params":{"n":9007199254740993,"f":0.10}}` + "\n"))
	readLine(t, c)
	if line := <-got; !strings.Contains(line, `"n":9007199254740993`) || !strings.Contains(line, `"f":0.10`) {
		t.Errorf("Max received %s", line)
	}
}

// deadlineConn records the write deadline in force at each write.
type deadlineConn struct {
	net.Conn
	deadline time.Time
	atWrite  []time.Time
}

func (d *deadlineConn) SetWriteDeadline(t time.Time) error {
	d.deadline = t
	return d.Conn.SetWriteDeadline(t)
}

func (d *deadlineConn) Write(p []byte) (int, error) {
	d.atWrite = append(d.atWrite, d.deadline)
	return d.Conn.Write(p)
}

// F-24: every reply to an agent, control or forwarded, is written with its own deadline.
func TestEveryAgentWriteHasItsOwnDeadline(t *testing.T) {
	b, _ := brokerWithMax(t)
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()
	go func() { // drain the replies
		buf := make([]byte, 4096)
		for {
			if _, err := client.Read(buf); err != nil {
				return
			}
		}
	}()
	dc := &deadlineConn{Conn: server}
	steps := []func(){
		func() { b.handleBrokerMessage(dc, BrokerMessage{Type: "tx_end", AgentID: "a"}) },
		func() { b.forwardToMax(dc, []byte(`{"id":"r1","action":"ping"}`)) },
		func() {
			b.handleBrokerMessage(dc, BrokerMessage{Type: "register", AgentID: "a", SessionID: "s", ScopeMode: "shared", PatcherScope: "P.maxpat"})
		},
		func() { b.handleBrokerMessage(dc, BrokerMessage{Type: "deregister", AgentID: "a"}) },
		func() { b.handleBrokerMessage(dc, BrokerMessage{Type: "no_such_type"}) },
		func() { sendErrorToAgent(dc, "x", "boom") },
	}
	for i, step := range steps {
		dc.deadline = time.Now().Add(-time.Hour) // a deadline left over from long ago
		before := time.Now()
		step()
		if len(dc.atWrite) != i+1 {
			t.Fatalf("step %d: %d write(s)", i, len(dc.atWrite))
		}
		if d := dc.atWrite[i]; d.Before(before.Add(maxIOTimeout-time.Second)) || d.After(time.Now().Add(maxIOTimeout)) {
			t.Fatalf("step %d: write deadline %v is not maxIOTimeout from now", i, d)
		}
	}
}

// failingConn refuses every write and records whether it was closed.
type failingConn struct {
	net.Conn
	closed bool
}

func (f *failingConn) Write([]byte) (int, error) { return 0, os.ErrDeadlineExceeded }
func (f *failingConn) Close() error              { f.closed = true; return f.Conn.Close() }

func TestFailedAgentWriteClosesTheConnection(t *testing.T) {
	b, _ := brokerWithMax(t)
	server, client := net.Pipe()
	defer client.Close()
	fc := &failingConn{Conn: server}
	b.handleBrokerMessage(fc, BrokerMessage{Type: "register", AgentID: "a", SessionID: "s", ScopeMode: "exclusive", PatcherScope: "P.maxpat"})
	if !fc.closed {
		t.Fatal("the connection stays open after its acknowledgement could not be written")
	}
	// The closed connection's cleanup releases the claim it could not acknowledge.
	b.handleAgentDisconnect(fc)
	if b.registry.HasScope("a", "P.maxpat") {
		t.Fatal("the unacknowledged claim is still registered")
	}
}

// F-25: a dropped connection releases every registration and transaction it owns.
func TestDisconnectReleasesEverythingTheConnectionOwns(t *testing.T) {
	b, c := brokerWithMax(t)
	// One connection holds two registrations and a transaction under a third id.
	for _, m := range []BrokerMessage{
		{Type: "register", AgentID: "a1", SessionID: "s", ScopeMode: "exclusive", PatcherScope: "P.maxpat"},
		{Type: "register", AgentID: "a2", SessionID: "s", ScopeMode: "exclusive", PatcherScope: "Q.maxpat"},
		{Type: "tx_begin", AgentID: "a3", Patcher: "T.maxpat"},
	} {
		sendBrokerMsg(t, c, m)
		if ack := readBrokerMsg(t, c); !ack.Success {
			t.Fatalf("%s %s: %+v", m.Type, m.AgentID, ack)
		}
	}
	c.Close()
	held := func() bool {
		return b.registry.HasScope("a1", "P.maxpat") || b.registry.HasScope("a2", "Q.maxpat") || b.txManager.IsLocked("T.maxpat")
	}
	deadline := time.Now().Add(2 * time.Second)
	for held() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if held() {
		t.Fatalf("still held: a1 %v, a2 %v, T locked %v", b.registry.HasScope("a1", "P.maxpat"), b.registry.HasScope("a2", "Q.maxpat"), b.txManager.IsLocked("T.maxpat"))
	}
}

// An agent that registered again over a second connection, and a transaction ended and begun again there,
// belong to the second connection: closing the first releases neither.
func TestDisconnectKeepsWhatMovedToAnotherConnection(t *testing.T) {
	b, c1 := brokerWithMax(t)
	c2, err := net.DialTimeout("unix", b.listenPath, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	say := func(c net.Conn, m BrokerMessage) {
		t.Helper()
		sendBrokerMsg(t, c, m)
		if ack := readBrokerMsg(t, c); !ack.Success {
			t.Fatalf("%s %s: %+v", m.Type, m.AgentID, ack)
		}
	}
	reg := BrokerMessage{Type: "register", AgentID: "a1", SessionID: "s", ScopeMode: "exclusive", PatcherScope: "P.maxpat"}
	say(c1, reg)
	say(c1, BrokerMessage{Type: "tx_begin", AgentID: "a1", Patcher: "P.maxpat"})
	say(c2, reg)
	say(c2, BrokerMessage{Type: "tx_end", AgentID: "a1"})
	say(c2, BrokerMessage{Type: "tx_begin", AgentID: "a1", Patcher: "P.maxpat"})
	c1.Close()
	time.Sleep(200 * time.Millisecond) // time for the first connection's cleanup to run
	if !b.registry.HasScope("a1", "P.maxpat") || !b.txManager.IsLocked("P.maxpat") {
		t.Fatalf("closing the first connection released the second one's claim (%v) or transaction (%v)", b.registry.HasScope("a1", "P.maxpat"), b.txManager.IsLocked("P.maxpat"))
	}
	c2.Close()
	deadline := time.Now().Add(2 * time.Second)
	for (b.registry.HasScope("a1", "P.maxpat") || b.txManager.IsLocked("P.maxpat")) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if b.registry.HasScope("a1", "P.maxpat") || b.txManager.IsLocked("P.maxpat") {
		t.Fatal("closing the owning connection did not release them")
	}
}
