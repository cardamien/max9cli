package broker

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return true // corrupt file = stale; kill(0 or -n) would probe a process group, not the broker
	}
	// Signal 0 checks if process exists without sending a signal. EPERM: it exists, owned by another user.
	err = syscall.Kill(pid, 0)
	return err != nil && err != syscall.EPERM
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
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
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
		txConns:     make(map[string]net.Conn),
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
	b.mu.Lock()
	b.listener = ln
	b.mu.Unlock()
	go b.acceptLoop(ln)
	return nil
}

// Stop shuts down the broker. Safe to call more than once (serve calls it on a signal and on exit).
func (b *Broker) Stop() {
	b.stopOnce.Do(func() {
		close(b.done)
		b.mu.Lock()
		ln, health := b.listener, b.health
		for _, agent := range b.agents {
			agent.Conn.Close()
		}
		b.mu.Unlock()
		if ln != nil {
			ln.Close()
		}
		if health != nil {
			health.Close()
		}
	})
}

// healthMonitor returns the Max connection holder, nil before ConnectToMax.
func (b *Broker) healthMonitor() *HealthMonitor {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.health
}

func (b *Broker) acceptLoop(ln net.Listener) {
	for {
		conn, err := ln.Accept()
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
	h := NewHealthMonitor(b.socketPath)
	b.mu.Lock()
	b.health = h
	b.mu.Unlock()
	return h.Connect()
}

// handleAgent processes messages from a single agent connection.
func (b *Broker) handleAgent(conn net.Conn) {
	defer conn.Close()
	defer b.handleAgentDisconnect(conn)

	scanner := bufio.NewScanner(conn)
	// Start small and grow to the same 4 MiB cap: an eager 4 MiB per agent connection cost 4 MiB for every
	// short-lived CLI call.
	scanner.Buffer(make([]byte, 0, 64*1024), 4<<20)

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
	if errors.Is(scanner.Err(), bufio.ErrTooLong) {
		sendErrorToAgent(conn, "", "request line over 4 MiB; closing the connection")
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
			b.mu.Lock()
			b.txConns[msg.AgentID] = conn // released when this connection drops (handleAgentDisconnect)
			b.mu.Unlock()
		}
		data, _ := json.Marshal(resp)
		writeToAgent(conn, append(data, '\n'))
	case "tx_end":
		b.txManager.End(msg.AgentID)
		b.mu.Lock()
		delete(b.txConns, msg.AgentID)
		b.mu.Unlock()
		resp := BrokerMessage{Type: "tx_end_ack", Success: true}
		data, _ := json.Marshal(resp)
		writeToAgent(conn, append(data, '\n'))
	default:
		resp := BrokerMessage{
			Type:    "error",
			Success: false,
			Error:   fmt.Sprintf("unknown broker message type: %s", msg.Type),
		}
		data, _ := json.Marshal(resp)
		writeToAgent(conn, append(data, '\n'))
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
	writeToAgent(conn, append(data, '\n'))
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
	writeToAgent(conn, append(data, '\n'))
}

// forwardToMax strips broker-specific fields, sends the request to Max, and
// returns the response to the agent. maxConnMu serializes concurrent requests.
func (b *Broker) forwardToMax(conn net.Conn, raw []byte) {
	// Decode into a generic map so we can strip broker-only fields.
	// Numbers stay as written (UseNumber): through float64 an integer id above 2^53 came back changed,
	// and so did such a number in params on its way to Max.
	var req map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		sendErrorToAgent(conn, "", fmt.Sprintf("invalid JSON: %v", err))
		return
	}

	// Strip fields that Max doesn't understand.
	delete(req, "agent_id")
	delete(req, "patcher")

	// Replies are matched to requests by id: a request without a string id gets one. A client id of
	// another kind (a number, null, "") is put back on the reply, so the client can still match it.
	origID, hadID := req["id"]
	id, _ := origID.(string)
	restoreID := hadID && id == ""
	if id == "" {
		id = newRequestID()
		req["id"] = id
	}

	cleaned, err := json.Marshal(req)
	if err != nil {
		sendErrorToAgent(conn, "", fmt.Sprintf("marshal error: %v", err))
		return
	}

	line, errMsg := b.exchangeWithMax(id, cleaned)
	if errMsg != "" {
		if restoreID {
			sendErrorToAgentID(conn, origID, errMsg)
		} else {
			sendErrorToAgent(conn, id, errMsg)
		}
		return
	}
	if restoreID {
		var reply map[string]json.RawMessage
		if raw, err := json.Marshal(origID); err == nil && json.Unmarshal(line, &reply) == nil {
			reply["id"] = raw
			if data, err := json.Marshal(reply); err == nil {
				line = append(data, '\n')
			}
		}
	}
	// Forward the response to the agent, outside maxConnMu so a slow agent cannot stall the others.
	writeToAgent(conn, line)
}

// writeToAgent writes one reply to an agent with its own deadline and closes the connection when the write
// fails. Only forwarded replies set a deadline before, and nothing reset it: on a connection idle for more
// than maxIOTimeout after a forward, a control message (register, tx_begin) took effect but its
// acknowledgement could no longer be written, and the error was ignored.
func writeToAgent(conn net.Conn, line []byte) {
	conn.SetWriteDeadline(time.Now().Add(maxIOTimeout))
	if _, err := conn.Write(line); err != nil {
		conn.Close()
	}
}

// maxIOTimeout bounds one write to Max, the wait for its reply, and the write back to the agent.
const maxIOTimeout = 30 * time.Second

// exchangeWithMax sends one request line to Max and returns Max's reply line for id, or an error
// message. maxConnMu serializes requests so they do not interleave on the one connection. A write
// failure or a broken read closes the Max connection, so later requests fail at once with "not
// connected to Max"; a read timeout keeps it (a late reply is dropped by id below).
func (b *Broker) exchangeWithMax(id string, request []byte) ([]byte, string) {
	health := b.healthMonitor()
	if health == nil {
		return nil, "not connected to Max"
	}
	b.maxConnMu.Lock()
	defer b.maxConnMu.Unlock()

	maxConn, reader := health.Conn(), health.Reader()
	if maxConn == nil || reader == nil {
		return nil, "not connected to Max"
	}

	maxConn.SetWriteDeadline(time.Now().Add(maxIOTimeout))
	_, err := maxConn.Write(append(request, '\n'))
	maxConn.SetWriteDeadline(time.Time{})
	if err != nil {
		health.Close()
		return nil, fmt.Sprintf("write to Max: %v", err)
	}

	// Read Max's replies on the connection's one reader until the one for this id. A reply to an
	// earlier request that timed out arrives late on the same connection: it is dropped, never
	// handed to this request.
	maxConn.SetReadDeadline(time.Now().Add(maxIOTimeout))
	defer maxConn.SetReadDeadline(time.Time{})
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			var ne net.Error
			if !(errors.As(err, &ne) && ne.Timeout()) {
				health.Close()
			}
			return nil, "no response from Max"
		}
		var head struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(line, &head) == nil && head.ID == id {
			return line, ""
		}
	}
}

// newRequestID returns 16 random bytes in hex.
func newRequestID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// handleAgentDisconnect releases everything conn owns: every agent registered over it, and every
// transaction begun over it, whatever agent id it named. Only the first registration was released before,
// and a transaction begun without a registration stayed locked until its timeout. An agent that has since
// registered again over another connection belongs to that one and is kept.
func (b *Broker) handleAgentDisconnect(conn net.Conn) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, state := range b.agents {
		if state.Conn == conn {
			b.registry.Deregister(id)
			delete(b.agents, id)
			b.txManager.CleanAgent(id)
		}
	}
	for id, c := range b.txConns {
		if c == conn {
			b.txManager.CleanAgent(id)
			delete(b.txConns, id)
		}
	}
}

// sendErrorToAgent writes a JSON error response back to an agent connection.
func sendErrorToAgent(conn net.Conn, id string, errMsg string) {
	sendErrorToAgentID(conn, id, errMsg)
}

// sendErrorToAgentID is sendErrorToAgent for an id of any JSON kind.
func sendErrorToAgentID(conn net.Conn, id any, errMsg string) {
	resp := map[string]any{
		"id":      id,
		"success": false,
		"errors":  []string{errMsg},
	}
	data, _ := json.Marshal(resp)
	writeToAgent(conn, append(data, '\n'))
}
