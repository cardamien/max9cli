package broker

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

const DefaultIdleTimeout = 30 * time.Minute

// WritePIDFile writes the current process PID to the given file.
func WritePIDFile(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create PID dir: %w", err)
	}
	return os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0600)
}

// RemovePIDFile removes the PID file if it exists.
func RemovePIDFile(path string) {
	os.Remove(path)
}

// IsStalePID checks if the PID file refers to a dead process.
func IsStalePID(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false // no file = not stale
	}
	pid, err := strconv.Atoi(string(data))
	if err != nil {
		return true // corrupt file = stale
	}
	// Signal 0 checks if process exists without sending a signal
	err = syscall.Kill(pid, 0)
	return err != nil
}

// CleanStalePID removes the PID file if it refers to a dead process. Returns true if cleaned.
func CleanStalePID(path string) bool {
	if IsStalePID(path) {
		RemovePIDFile(path)
		return true
	}
	return false
}

// ReadPID reads the PID from the file. Returns 0 if file doesn't exist or is invalid.
func ReadPID(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(string(data))
	if err != nil {
		return 0
	}
	return pid
}

// New creates a Broker that forwards requests to the Max socket socketPath and listens for agents on the
// Unix socket listenPath.
func New(socketPath, listenPath string) *Broker {
	return &Broker{
		agents:      make(map[string]*AgentState),
		registry:    NewRegistry(),
		txManager:   NewTxManager(),
		socketPath:  socketPath,
		listenPath:  listenPath,
		peerUID:     peerUID,
		idleTimeout: DefaultIdleTimeout,
		done:        make(chan struct{}),
	}
}

// Listen creates the agent socket and starts accepting. Its folder must be a real folder owned by this
// user (made 0700); a file already at the path is removed only when it is a socket nobody answers on;
// the socket is created under umask 077 and set to 0600. Every connection is then checked for the
// peer's uid (acceptLoop), as max9cli.server does.
func (b *Broker) Listen() error {
	dir := filepath.Dir(b.listenPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("%s is not a folder (a symlink is refused)", dir)
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); !ok || int(sys.Uid) != os.Geteuid() {
		return fmt.Errorf("%s belongs to another user", dir)
	}
	if st.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
	}
	if st, err := os.Lstat(b.listenPath); err == nil {
		if st.Mode()&os.ModeSocket == 0 {
			return fmt.Errorf("%s exists and is not a socket; not removing it", b.listenPath)
		}
		if c, err := net.DialTimeout("unix", b.listenPath, time.Second); err == nil {
			c.Close()
			return fmt.Errorf("another broker answers on %s", b.listenPath)
		}
		if err := os.Remove(b.listenPath); err != nil {
			return fmt.Errorf("remove stale socket: %w", err)
		}
	}
	old := syscall.Umask(0o077)
	ln, err := net.Listen("unix", b.listenPath)
	syscall.Umask(old)
	if err != nil {
		return err
	}
	if err := os.Chmod(b.listenPath, 0o600); err != nil {
		ln.Close()
		return err
	}
	b.listener = ln
	go b.acceptLoop()
	return nil
}

// Stop shuts down the broker.
func (b *Broker) Stop() {
	close(b.done)
	if b.listener != nil {
		b.listener.Close()
	}
	b.mu.Lock()
	for _, agent := range b.agents {
		agent.Conn.Close()
	}
	b.mu.Unlock()
	if b.health != nil {
		b.health.Close()
	}
}

func (b *Broker) acceptLoop() {
	for {
		conn, err := b.listener.Accept()
		if err != nil {
			select {
			case <-b.done:
				return
			default:
				continue
			}
		}
		// Only this user's processes may talk to Max through the broker.
		if uid, err := b.peerUID(conn); err != nil || uid != os.Geteuid() {
			conn.Close()
			continue
		}
		go b.handleAgent(conn)
	}
}

// ConnectToMax creates a HealthMonitor and establishes the UDS connection to Max.
func (b *Broker) ConnectToMax() error {
	b.health = NewHealthMonitor(b.socketPath)
	return b.health.Connect()
}

// handleAgent processes messages from a single agent connection.
func (b *Broker) handleAgent(conn net.Conn) {
	defer conn.Close()
	defer b.handleAgentDisconnect(conn)

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 4*1024*1024), 4*1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		// A line that is not JSON closes the connection: the client is not a max9cli client.
		if !json.Valid(line) {
			sendErrorToAgent(conn, "", "invalid JSON; closing the connection")
			return
		}
		// Try to parse as a BrokerMessage (has a "type" field).
		var msg BrokerMessage
		if err := json.Unmarshal(line, &msg); err == nil && msg.Type != "" {
			b.handleBrokerMessage(conn, msg)
		} else {
			// Treat as a raw Max request and forward it.
			b.forwardToMax(conn, line)
		}
	}
}

// handleBrokerMessage dispatches broker-level control messages.
func (b *Broker) handleBrokerMessage(conn net.Conn, msg BrokerMessage) {
	switch msg.Type {
	case "register":
		b.handleRegister(conn, msg)
	case "deregister":
		b.handleDeregister(conn, msg)
	case "tx_begin":
		err := b.txManager.Begin(msg.AgentID, msg.Patcher)
		resp := BrokerMessage{Type: "tx_begin_ack"}
		if err != nil {
			resp.Success = false
			resp.Error = err.Error()
		} else {
			resp.Success = true
		}
		data, _ := json.Marshal(resp)
		conn.Write(append(data, '\n'))
	case "tx_end":
		b.txManager.End(msg.AgentID)
		resp := BrokerMessage{Type: "tx_end_ack", Success: true}
		data, _ := json.Marshal(resp)
		conn.Write(append(data, '\n'))
	default:
		resp := BrokerMessage{
			Type:    "error",
			Success: false,
			Error:   fmt.Sprintf("unknown broker message type: %s", msg.Type),
		}
		data, _ := json.Marshal(resp)
		conn.Write(append(data, '\n'))
	}
}

// handleRegister validates scope constraints then stores the agent.
func (b *Broker) handleRegister(conn net.Conn, msg BrokerMessage) {
	err := b.registry.Register(msg.AgentID, msg.SessionID, msg.ScopeMode, msg.PatcherScope, nil, msg.Zone)
	resp := BrokerMessage{Type: "register_ack", AgentID: msg.AgentID}
	if err != nil {
		resp.Success = false
		resp.Error = err.Error()
	} else {
		resp.Success = true
		resp.PatcherTree = b.registry.PatcherTree(msg.AgentID)

		b.mu.Lock()
		b.agents[msg.AgentID] = &AgentState{
			AgentID:      msg.AgentID,
			SessionID:    msg.SessionID,
			ScopeMode:    msg.ScopeMode,
			PatcherScope: msg.PatcherScope,
			Conn:         conn,
			ConnectedAt:  time.Now(),
		}
		b.mu.Unlock()
	}
	data, _ := json.Marshal(resp)
	conn.Write(append(data, '\n'))
}

// handleDeregister removes an agent from the registry and the scope tracker.
func (b *Broker) handleDeregister(conn net.Conn, msg BrokerMessage) {
	b.registry.Deregister(msg.AgentID)
	b.mu.Lock()
	delete(b.agents, msg.AgentID)
	b.mu.Unlock()

	resp := BrokerMessage{
		Type:    "deregister_ack",
		AgentID: msg.AgentID,
		Success: true,
	}
	data, _ := json.Marshal(resp)
	conn.Write(append(data, '\n'))
}

// forwardToMax strips broker-specific fields, sends the request to Max, and
// returns the response to the agent. maxConnMu serializes concurrent requests.
func (b *Broker) forwardToMax(conn net.Conn, raw []byte) {
	// Decode into a generic map so we can strip broker-only fields.
	var req map[string]any
	if err := json.Unmarshal(raw, &req); err != nil {
		sendErrorToAgent(conn, "", fmt.Sprintf("invalid JSON: %v", err))
		return
	}

	// Strip fields that Max doesn't understand.
	delete(req, "agent_id")
	delete(req, "patcher")

	// Replies are matched to requests by id: a request without a string id gets one.
	id, _ := req["id"].(string)
	if id == "" {
		id = newRequestID()
		req["id"] = id
	}

	cleaned, err := json.Marshal(req)
	if err != nil {
		sendErrorToAgent(conn, "", fmt.Sprintf("marshal error: %v", err))
		return
	}

	// Serialize access to Max so requests don't interleave.
	b.maxConnMu.Lock()
	defer b.maxConnMu.Unlock()

	maxConn := b.health.Conn()
	if maxConn == nil {
		sendErrorToAgent(conn, "", "not connected to Max")
		return
	}

	// Write request to Max.
	if _, err := maxConn.Write(append(cleaned, '\n')); err != nil {
		sendErrorToAgent(conn, "", fmt.Sprintf("write to Max: %v", err))
		return
	}

	// Read Max's replies on the connection's one reader until the one for this id. A reply to an
	// earlier request that timed out arrives late on the same connection: it is dropped, never
	// handed to this request.
	reader := b.health.Reader()
	maxConn.SetReadDeadline(time.Now().Add(30 * time.Second))
	defer maxConn.SetReadDeadline(time.Time{})
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			sendErrorToAgent(conn, id, "no response from Max")
			return
		}
		var head struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(line, &head) == nil && head.ID == id {
			// Forward the response verbatim to the agent.
			conn.Write(line)
			return
		}
	}
}

// newRequestID returns 16 random bytes in hex.
func newRequestID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// handleAgentDisconnect removes the agent identified by conn from the registry.
func (b *Broker) handleAgentDisconnect(conn net.Conn) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, state := range b.agents {
		if state.Conn == conn {
			b.registry.Deregister(id)
			delete(b.agents, id)
			b.txManager.CleanAgent(id)
			break
		}
	}
}

// sendErrorToAgent writes a JSON error response back to an agent connection.
func sendErrorToAgent(conn net.Conn, id string, errMsg string) {
	resp := map[string]any{
		"id":      id,
		"success": false,
		"errors":  []string{errMsg},
	}
	data, _ := json.Marshal(resp)
	conn.Write(append(data, '\n'))
}
