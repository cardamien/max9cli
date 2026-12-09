package broker

import (
	"bufio"
	"encoding/json"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func TestBrokerFullLifecycle(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "max.sock")
	pidFile := filepath.Join(dir, "broker.pid")
	listen := filepath.Join(shortDir(t), "broker.sock")

	// Start mock Max
	mock := mockMaxServer(t, sockPath)
	defer mock.Close()

	// Start broker
	b := New(sockPath, listen)
	if err := b.Listen(); err != nil {
		t.Fatalf("Listen: %v", err)
	}
	if err := WritePIDFile(pidFile); err != nil {
		t.Fatalf("PID: %v", err)
	}
	if err := b.ConnectToMax(); err != nil {
		t.Fatalf("ConnectToMax: %v", err)
	}
	defer func() {
		b.Stop()
		RemovePIDFile(pidFile)
	}()

	// Connect two agents
	agent1, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatalf("agent1 connect: %v", err)
	}
	defer agent1.Close()

	agent2, err := net.DialTimeout("unix", listen, time.Second)
	if err != nil {
		t.Fatalf("agent2 connect: %v", err)
	}
	defer agent2.Close()

	// Register agent1 exclusive on Device1
	sendBrokerMsg(t, agent1, BrokerMessage{
		Type:         "register",
		AgentID:      "agent-1",
		SessionID:    "sess_1",
		ScopeMode:    "exclusive",
		PatcherScope: "Device1.maxpat",
	})
	ack1 := readBrokerMsg(t, agent1)
	if !ack1.Success {
		t.Fatalf("agent1 register failed: %s", ack1.Error)
	}

	// Register agent2 exclusive on Device2
	sendBrokerMsg(t, agent2, BrokerMessage{
		Type:         "register",
		AgentID:      "agent-2",
		SessionID:    "sess_2",
		ScopeMode:    "exclusive",
		PatcherScope: "Device2.maxpat",
	})
	ack2 := readBrokerMsg(t, agent2)
	if !ack2.Success {
		t.Fatalf("agent2 register failed: %s", ack2.Error)
	}

	// Agent1 sends a Max request — should succeed
	sendMaxReq(t, agent1, "req-001", "sess_1", "list_objects")
	resp1 := readMaxResp(t, agent1)
	if resp1["success"] != true {
		t.Errorf("agent1 request failed: %v", resp1["errors"])
	}

	// Agent2 sends a Max request — should also succeed
	sendMaxReq(t, agent2, "req-002", "sess_2", "list_objects")
	resp2 := readMaxResp(t, agent2)
	if resp2["success"] != true {
		t.Errorf("agent2 request failed: %v", resp2["errors"])
	}

	// Deregister agent1
	sendBrokerMsg(t, agent1, BrokerMessage{
		Type:    "deregister",
		AgentID: "agent-1",
	})
	deregAck := readBrokerMsg(t, agent1)
	if !deregAck.Success {
		t.Errorf("deregister failed: %s", deregAck.Error)
	}
}

// Helpers

func sendBrokerMsg(t *testing.T, conn net.Conn, msg BrokerMessage) {
	t.Helper()
	data, _ := json.Marshal(msg)
	conn.Write(append(data, '\n'))
}

func readBrokerMsg(t *testing.T, conn net.Conn) BrokerMessage {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		t.Fatal("no response from broker")
	}
	conn.SetReadDeadline(time.Time{})
	var msg BrokerMessage
	if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
		t.Fatalf("parse broker response: %v\nraw: %s", err, scanner.Text())
	}
	return msg
}

func sendMaxReq(t *testing.T, conn net.Conn, id, sessionID, action string) {
	t.Helper()
	req := map[string]any{
		"id":         id,
		"session_id": sessionID,
		"action":     action,
		"params":     map[string]any{},
	}
	data, _ := json.Marshal(req)
	conn.Write(append(data, '\n'))
}

func readMaxResp(t *testing.T, conn net.Conn) map[string]any {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		t.Fatal("no Max response from broker")
	}
	conn.SetReadDeadline(time.Time{})
	var resp map[string]any
	if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
		t.Fatalf("parse Max response: %v\nraw: %s", err, scanner.Text())
	}
	return resp
}
