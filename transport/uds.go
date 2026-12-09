// transport/uds.go
package transport

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const DefaultTimeout = 15 * time.Second

// DefaultSocketPath returns the expanded default socket path.
// Matches the agent's default (max9cli.server): max.sock next to the real binary,
// so a symlink to the binary placed on PATH still finds it.
func DefaultSocketPath() string {
	exe, _ := os.Executable()
	return socketPathFor(exe)
}

// socketPathFor resolves exe through symlinks and returns max.sock beside it when that file exists,
// else ~/.max9cli/max.sock. Either is checked with CheckOwnSocket before it is dialled (dialMax).
func socketPathFor(exe string) string {
	if exe != "" {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		repoSocket := filepath.Join(filepath.Dir(exe), "max.sock")
		if _, err := os.Lstat(repoSocket); err == nil {
			return repoSocket
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".max9cli", "max.sock")
}

// ResolveSocketPath returns socket path from flag, env, or default.
func ResolveSocketPath(flagValue string) string {
	if flagValue != "" {
		return expandHome(flagValue)
	}
	if env := os.Getenv("MAX9CLI_SOCKET"); env != "" {
		return expandHome(env)
	}
	return DefaultSocketPath()
}

type Request struct {
	ID        string         `json:"id"`
	SessionID string         `json:"session_id"`
	Action    string         `json:"action"`
	Params    map[string]any `json:"params"`
}

type Response struct {
	ID      string   `json:"id"`
	Success bool     `json:"success"`
	Result  any      `json:"result"`
	Errors  []string `json:"errors"`
}

// Send opens a UDS connection, sends a request, waits for response, closes.
func Send(socketPath string, sessionID string, action string, params map[string]any) (*Response, error) {
	return SendWithTimeout(socketPath, sessionID, action, params, DefaultTimeout)
}

// SendWithTimeout is Send with a custom timeout.
func SendWithTimeout(socketPath string, sessionID string, action string, params map[string]any, timeout time.Duration) (*Response, error) {
	// Try the broker first. Fall back to the direct socket only when the broker cannot be dialed:
	// once the request is written, the broker may have passed it to Max, and sending it again
	// would run a mutating command twice.
	if brokerSock := DiscoverBroker(); brokerSock != "" {
		resp, err := SendViaBroker(brokerSock, sessionID, action, params, timeout)
		if !errors.Is(err, ErrBrokerUnreachable) {
			return resp, err
		}
	}

	expanded := expandHome(socketPath)

	conn, err := dialMax(expanded, timeout)
	if err != nil {
		return nil, dialError(expanded, err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(timeout))

	req := Request{
		ID:        newUUID(),
		SessionID: sessionID,
		Action:    action,
		Params:    params,
	}

	// Send request (newline-delimited). Params from a caller may hold a value JSON cannot encode.
	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal: %w", err)
	}
	data = append(data, '\n')
	if _, err := conn.Write(data); err != nil {
		return nil, fmt.Errorf("send failed: %w", err)
	}

	// Read response (one line of JSON, up to 4MB)
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0), 4<<20)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			if isTimeout(err) {
				// probe while this connection is still open, so the request still shows as pending
				return nil, diagnoseTimeout(expanded, req.ID, timeout, err)
			}
			return nil, fmt.Errorf("read response failed: %w", err)
		}
		return nil, fmt.Errorf("empty response from Max")
	}

	var resp Response
	if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("parse response failed: %w", err)
	}

	return &resp, nil
}

// CheckOwnSocket refuses a path that is not a socket (a symlink included), belongs to another user, or
// gives any permission to group or others. Max's agent creates its socket 0600.
func CheckOwnSocket(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("%s is not a socket", path)
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); !ok || int(sys.Uid) != os.Geteuid() {
		return fmt.Errorf("%s belongs to another user", path)
	}
	if perm := st.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf("%s is open to other users (mode %04o)", path, perm)
	}
	return nil
}

// dialMax dials the Max socket at path after CheckOwnSocket.
func dialMax(path string, timeout time.Duration) (net.Conn, error) {
	if err := CheckOwnSocket(path); err != nil {
		return nil, err
	}
	return net.DialTimeout("unix", path, timeout)
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[2:])
	}
	return path
}

func newUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// ShortID returns a 4-char hex string for auto-generated varnames.
func ShortID() string {
	b := make([]byte, 2)
	rand.Read(b)
	return fmt.Sprintf("%04x", b)
}
