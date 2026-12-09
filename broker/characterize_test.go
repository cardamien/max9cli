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

func TestBrokerControlMessagesAndDisconnectCleanup(t *testing.T) {
	sockPath := filepath.Join(shortDir(t), "max.sock")
	listen := filepath.Join(shortDir(t), "broker.sock")

	mock := mockMaxServer(t, sockPath)
	defer mock.Close()

	b := New(sockPath, listen)
	if err := b.Listen(); err != nil {
		t.Fatalf("Listen: %v", err)
	}
	if err := b.ConnectToMax(); err != nil {
		t.Fatalf("ConnectToMax: %v", err)
	}
	defer b.Stop()

	c1, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	// Register + begin tx on c1.
	sendBrokerMsg(t, c1, BrokerMessage{
		Type: "register", AgentID: "a1", SessionID: "s1", ScopeMode: "exclusive", PatcherScope: "P.maxpat",
	})
	if ack := readBrokerMsg(t, c1); !ack.Success {
		t.Fatalf("register a1 failed: %+v", ack)
	}

	sendBrokerMsg(t, c1, BrokerMessage{Type: "tx_begin", AgentID: "a1", Patcher: "P.maxpat"})
	if ack := readBrokerMsg(t, c1); ack.Type != "tx_begin_ack" || !ack.Success {
		t.Fatalf("tx_begin a1 = %+v", ack)
	}

	// Second agent fails tx_begin on same patcher.
	c2, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()

	sendBrokerMsg(t, c2, BrokerMessage{Type: "tx_begin", AgentID: "a2", Patcher: "P.maxpat"})
	if ack := readBrokerMsg(t, c2); ack.Type != "tx_begin_ack" || ack.Success {
		t.Fatalf("expected tx_begin conflict, got %+v", ack)
	}

	// Unknown broker message type returns error ack.
	sendBrokerMsg(t, c2, BrokerMessage{Type: "no_such_type"})
	if ack := readBrokerMsg(t, c2); ack.Type != "error" || ack.Success {
		t.Fatalf("expected error ack for unknown type, got %+v", ack)
	}

	// Closing c1 releases both registry scope and tx lock.
	c1.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !b.txManager.IsLocked("P.maxpat") && !b.registry.HasScope("a1", "P.maxpat") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if b.txManager.IsLocked("P.maxpat") || b.registry.HasScope("a1", "P.maxpat") {
		t.Fatal("disconnect did not release scope and tx lock")
	}

	// c2 can now acquire tx_begin and release via tx_end.
	sendBrokerMsg(t, c2, BrokerMessage{Type: "tx_begin", AgentID: "a2", Patcher: "P.maxpat"})
	if ack := readBrokerMsg(t, c2); !ack.Success {
		t.Fatalf("tx_begin a2 after a1 disconnect failed: %+v", ack)
	}
	sendBrokerMsg(t, c2, BrokerMessage{Type: "tx_end", AgentID: "a2"})
	if ack := readBrokerMsg(t, c2); ack.Type != "tx_end_ack" || !ack.Success {
		t.Fatalf("tx_end a2 = %+v", ack)
	}
	if b.txManager.IsLocked("P.maxpat") {
		t.Fatal("tx_end did not release lock")
	}
}

func TestBrokerInvalidJSONClosesConnection(t *testing.T) {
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

	_, _ = c.Write([]byte("not json\n"))
	resp := readMaxResp(t, c)
	if resp["success"] != false {
		t.Fatalf("expected failure response on invalid JSON, got %+v", resp)
	}
}

func TestBrokerForwardStripsFieldsAndDropsStaleReplies(t *testing.T) {
	sockPath := filepath.Join(shortDir(t), "max.sock")
	listen := filepath.Join(shortDir(t), "broker.sock")

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(sockPath, 0o600)
	defer ln.Close()

	var seenMu sync.Mutex
	var lastReq map[string]any
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			var req map[string]any
			if json.Unmarshal(sc.Bytes(), &req) != nil {
				continue
			}
			seenMu.Lock()
			lastReq = req
			seenMu.Unlock()
			// Emit a stale reply for an old ID first, then the matching reply.
			stale, _ := json.Marshal(map[string]any{"id": "stale-old-id", "success": true, "result": "wrong"})
			_, _ = conn.Write(append(stale, '\n'))
			good, _ := json.Marshal(map[string]any{"id": req["id"], "success": true, "result": "right"})
			_, _ = conn.Write(append(good, '\n'))
		}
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

	// Send request without id, plus broker-only fields agent_id & patcher.
	raw, _ := json.Marshal(map[string]any{
		"action":   "ping",
		"agent_id": "a1",
		"patcher":  "P.maxpat",
	})
	_, _ = c.Write(append(raw, '\n'))
	resp := readMaxResp(t, c)
	if resp["result"] != "right" {
		t.Fatalf("expected matching reply after stale drop, got %+v", resp)
	}
	if id, _ := resp["id"].(string); id == "" {
		t.Fatalf("expected broker-assigned string id, got %+v", resp["id"])
	}

	seenMu.Lock()
	defer seenMu.Unlock()
	if _, hasAgent := lastReq["agent_id"]; hasAgent {
		t.Error("broker did not strip agent_id")
	}
	if _, hasPatcher := lastReq["patcher"]; hasPatcher {
		t.Error("broker did not strip patcher")
	}
}

func TestBrokerConcurrentForwarding(t *testing.T) {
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

	const nAgents = 6
	var wg sync.WaitGroup
	errCh := make(chan error, nAgents)
	for i := 0; i < nAgents; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			c, err := net.DialTimeout("unix", listen, time.Second)
			if err != nil {
				errCh <- err
				return
			}
			defer c.Close()
			id := "req-" + string(rune('a'+idx))
			sendMaxReq(t, c, id, "s", "ping")
			resp := readMaxResp(t, c)
			if resp["id"] != id || resp["success"] != true {
				t.Errorf("agent %d got mismatched response: %+v", idx, resp)
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent agent error: %v", err)
	}
}

func TestPIDAndRegistryEdgeCases(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.pid")
	if IsStalePID(missing) {
		t.Error("missing PID file should not be reported stale")
	}
	if ReadPID(missing) != 0 {
		t.Error("ReadPID on missing file should return 0")
	}

	corrupt := filepath.Join(t.TempDir(), "corrupt.pid")
	_ = os.WriteFile(corrupt, []byte("abc"), 0o600)
	if !IsStalePID(corrupt) {
		t.Error("corrupt PID file should be reported stale")
	}
	if ReadPID(corrupt) != 0 {
		t.Error("ReadPID on corrupt file should return 0")
	}

	r := NewRegistry()
	if r.CanMutate("unknown", "P.maxpat") {
		t.Error("unregistered agent must not mutate")
	}
	if r.PatcherTree("unknown") != nil {
		t.Error("unregistered PatcherTree should be nil")
	}
	_ = r.Register("a1", "s1", "shared", "P.maxpat", []string{"P.maxpat", "P.maxpat/sub"}, nil)
	if !r.CanMutate("a1", "P.maxpat/sub") {
		t.Error("shared agent should mutate its subtree")
	}
	if r.CanMutate("a1", "Other.maxpat") {
		t.Error("shared agent must not mutate outside subtree")
	}
	if err := r.Register("a2", "s2", "exclusive", "P.maxpat", nil, nil); err == nil {
		t.Error("exclusive after shared should fail")
	}
}
