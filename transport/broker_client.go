// transport/broker_client.go
package transport

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// ErrBrokerUnreachable wraps a failure to dial the broker. Only this error means the request was
// never sent, so only it allows a retry on the direct socket.
var ErrBrokerUnreachable = errors.New("broker not reachable")

// brokerDialTimeout bounds the broker dial; the caller's timeout bounds the request itself.
const brokerDialTimeout = 5 * time.Second

// SendViaBroker sends a request through the broker socket at path instead of direct UDS, waiting at
// most timeout for the reply.
func SendViaBroker(path string, sessionID string, action string, params map[string]any, timeout time.Duration) (*Response, error) {
	// Same check as DiscoverBroker, for callers that pass a path of their own: never send a request
	// to a socket another user owns or can open. Nothing was sent, so the direct socket may be tried.
	if err := CheckOwnSocket(path); err != nil {
		return nil, fmt.Errorf("%w at %s: %v", ErrBrokerUnreachable, path, err)
	}
	dial := brokerDialTimeout
	if timeout > 0 && timeout < dial {
		dial = timeout
	}
	conn, err := net.DialTimeout("unix", path, dial)
	if err != nil {
		return nil, fmt.Errorf("%w at %s: %v", ErrBrokerUnreachable, path, err)
	}
	defer conn.Close()

	req := Request{
		ID:        newUUID(),
		SessionID: sessionID,
		Action:    action,
		Params:    params,
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal: %w", err)
	}
	data = append(data, '\n')

	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write(data); err != nil {
		return nil, fmt.Errorf("broker send: %w", err)
	}

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0), 4<<20)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("broker read (the request was sent and may have run): %w", err)
		}
		return nil, fmt.Errorf("broker closed the connection without a reply (the request was sent and may have run)")
	}

	var resp Response
	if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("broker response parse: %w", err)
	}
	return &resp, nil
}

// BrokerSocketPath is the socket max9cli serve listens on: ~/.max9cli/broker.sock.
func BrokerSocketPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".max9cli", "broker.sock")
}

// DiscoverBroker returns the broker socket path when a socket there belongs to this user and is closed
// to others (CheckOwnSocket); otherwise "", and requests go to Max directly.
func DiscoverBroker() string {
	path := BrokerSocketPath()
	if CheckOwnSocket(path) != nil {
		return ""
	}
	return path
}
