package broker

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestWritePIDFile(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "broker.pid")

	err := WritePIDFile(pidFile)
	if err != nil {
		t.Fatalf("WritePIDFile failed: %v", err)
	}

	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("read PID file: %v", err)
	}

	pid, err := strconv.Atoi(string(data))
	if err != nil {
		t.Fatalf("PID not an integer: %v", err)
	}
	if pid != os.Getpid() {
		t.Errorf("PID mismatch: got %d, want %d", pid, os.Getpid())
	}
}

func TestRemovePIDFile(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "broker.pid")

	_ = WritePIDFile(pidFile)
	RemovePIDFile(pidFile)

	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Error("PID file should be removed")
	}
}

func TestIsStalePID(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "broker.pid")

	// Write a PID that doesn't exist (PID 99999999)
	os.WriteFile(pidFile, []byte("99999999"), 0600)

	if !IsStalePID(pidFile) {
		t.Error("should detect stale PID")
	}

	// Write our own PID (alive)
	os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())), 0600)

	if IsStalePID(pidFile) {
		t.Error("should not flag live PID as stale")
	}
}

func TestCleanStalePID(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "broker.pid")

	os.WriteFile(pidFile, []byte("99999999"), 0600)

	cleaned := CleanStalePID(pidFile)
	if !cleaned {
		t.Error("should have cleaned stale PID")
	}
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Error("stale PID file should be removed")
	}
}

func TestBrokerListenAndStop(t *testing.T) {
	listen := filepath.Join(shortDir(t), "broker.sock")
	b := New("/tmp/fake.sock", listen)
	if err := b.Listen(); err != nil {
		t.Fatalf("Listen failed: %v", err)
	}

	// Verify we can connect
	conn, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatalf("connect to broker: %v", err)
	}
	conn.Close()

	// Stop
	b.Stop()

	// Verify we cannot connect after stop
	_, err = net.DialTimeout("unix", listen, 500*time.Millisecond)
	if err == nil {
		t.Error("should not connect after stop")
	}
}

func TestRequestRouting(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "max.sock")

	// Start mock Max server (mockMaxServer from health_test.go)
	mock := mockMaxServer(t, sockPath)
	defer mock.Close()

	// Start broker
	listen := filepath.Join(shortDir(t), "broker.sock")
	b := New(sockPath, listen)
	if err := b.Listen(); err != nil {
		t.Fatalf("Listen: %v", err)
	}
	if err := b.ConnectToMax(); err != nil {
		t.Fatalf("ConnectToMax: %v", err)
	}
	defer b.Stop()

	// Connect agent via the broker socket
	conn, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatalf("agent connect: %v", err)
	}
	defer conn.Close()

	// Register agent
	regMsg := BrokerMessage{
		Type:         "register",
		AgentID:      "test-agent-1",
		SessionID:    "sess_test",
		ScopeMode:    "exclusive",
		PatcherScope: "Test.maxpat",
	}
	regData, _ := json.Marshal(regMsg)
	conn.Write(append(regData, '\n'))

	// Read registration ack
	scanner := bufio.NewScanner(conn)
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if !scanner.Scan() {
		t.Fatal("no registration ack")
	}
	conn.SetReadDeadline(time.Time{})
	var ack BrokerMessage
	json.Unmarshal(scanner.Bytes(), &ack)
	if !ack.Success {
		t.Fatalf("registration failed: %s", ack.Error)
	}

	// Send a Max request through the broker
	req := map[string]any{
		"id":         "req-001",
		"session_id": "sess_test",
		"action":     "list_objects",
		"params":     map[string]any{},
		"agent_id":   "test-agent-1",
		"patcher":    "Test.maxpat",
	}
	reqData, _ := json.Marshal(req)
	conn.Write(append(reqData, '\n'))

	// Read response
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if !scanner.Scan() {
		t.Fatal("no response from broker")
	}
	var resp map[string]any
	json.Unmarshal(scanner.Bytes(), &resp)
	if resp["success"] != true {
		t.Errorf("request failed: %v", resp["errors"])
	}
}
