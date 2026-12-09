// transport/health.go
package transport

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

// HealthTimeout bounds a health probe. max9cli.server answers on its socket thread and waits at most
// 100 ms for Max's main thread, so a healthy server replies well within this.
const HealthTimeout = 2 * time.Second

// Health is max9cli.server's own state, answered without Max's main thread
// (external/README.md).
type Health struct {
	Alive          bool          `json:"alive"`
	Server         string        `json:"server"`
	Version        string        `json:"version"`
	UptimeS        float64       `json:"uptime_s"`
	MainResponsive bool          `json:"main_responsive"`
	MainLastSeenMs float64       `json:"main_last_seen_ms"`
	Queued         int           `json:"queued"`
	Pending        []PendingItem `json:"pending"`
}

// MainThreadState says when Max's main thread last ran. The server reports main_last_seen_ms -1
// when the main thread has not drained a request since the server started.
func (h *Health) MainThreadState() string {
	if h.MainLastSeenMs < 0 {
		return fmt.Sprintf("its main thread has not run since the server started (up %.0f s)", h.UptimeS)
	}
	return fmt.Sprintf("its main thread has not run for %.1f s", h.MainLastSeenMs/1000)
}

// PendingItem is a request the server has passed to Max and not yet answered.
type PendingItem struct {
	ID    string  `json:"id"`
	AgeMs float64 `json:"age_ms"`
}

// ErrNoHealth means a server answered but does not know the health action (an agent without the health action).
var ErrNoHealth = errors.New("the socket server does not answer health (agent without the health action)")

// ProbeHealth asks the socket server at path for its state, on a connection of its own.
func ProbeHealth(path string, timeout time.Duration) (*Health, error) {
	conn, err := dialMax(expandHome(path), timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(timeout))
	data, err := json.Marshal(Request{ID: "health-" + ShortID(), Action: "health"})
	if err != nil {
		return nil, err
	}
	if _, err := conn.Write(append(data, '\n')); err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0), 1<<20)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("empty reply")
	}
	var resp struct {
		Success bool     `json:"success"`
		Result  *Health  `json:"result"`
		Errors  []string `json:"errors"`
	}
	if err := json.Unmarshal(sc.Bytes(), &resp); err != nil {
		return nil, err
	}
	if !resp.Success || resp.Result == nil || !resp.Result.Alive {
		return nil, ErrNoHealth
	}
	return resp.Result, nil
}

// TimeoutError is a request that got no reply in time, with what a health probe found.
type TimeoutError struct {
	Timeout   time.Duration
	Cause     error
	Diagnosis string
	Busy      bool // Max's main thread did not answer the probe
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("no reply within %s (read response failed: %v)\n  %s", e.Timeout, e.Cause, e.Diagnosis)
}

func (e *TimeoutError) Unwrap() error { return e.Cause }

// diagnoseTimeout runs while the timed-out connection is still open, so the request is still pending.
func diagnoseTimeout(path, reqID string, timeout time.Duration, cause error) *TimeoutError {
	te := &TimeoutError{Timeout: timeout, Cause: cause}
	h, err := ProbeHealth(path, HealthTimeout)
	switch {
	case errors.Is(err, ErrNoHealth):
		te.Diagnosis = "The agent has no health action, so it cannot tell a busy Max from a dead agent. " +
			"If Max is busy the request may still run: read the patch state (ls, ga) before re-sending a command that adds something."
		return te
	case err != nil:
		te.Diagnosis = "The socket server did not answer a health check either (" + err.Error() + "): the agent is hung or gone, " +
			"or Max is busy. " +
			"Run max9cli health again later; if it still fails, reopen bootstrap (rules/setup-recovery.md)."
		return te
	}
	var mine *PendingItem
	for i := range h.Pending {
		if h.Pending[i].ID == reqID {
			mine = &h.Pending[i]
		}
	}
	queued := ""
	if h.Queued > 0 {
		queued = fmt.Sprintf(", %d request(s) queued", h.Queued)
	}
	switch {
	case !h.MainResponsive:
		te.Busy = true
		te.Diagnosis = "Max is busy: " + h.MainThreadState() + queued + ". "
		if mine != nil {
			te.Diagnosis += fmt.Sprintf("This request is still waiting (%.1f s) and may run later: ", mine.AgeMs/1000)
		} else {
			te.Diagnosis += "This request may already have run: "
		}
		te.Diagnosis += "read the patch state (ls, ga) before re-sending a command that adds something, or retry later."
	case mine != nil:
		te.Diagnosis = fmt.Sprintf("Max is responsive, but this request has had no answer for %.1f s: the dispatcher dropped it or is still "+
			"working on it. Check the Max console (max9cli console read <offset>) and the patch state before re-sending.", mine.AgeMs/1000)
	default:
		te.Diagnosis = "Max is responsive and this request is no longer pending: it ran, but the reply did not arrive in time. " +
			"Read the patch state (ls, ga) before re-sending."
	}
	return te
}

// isTimeout reports a read deadline that expired.
func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// dialError explains a failed connection: no socket file, or a file nobody listens on.
func dialError(path string, err error) error {
	if _, statErr := os.Lstat(path); statErr == nil && strings.Contains(err.Error(), "connection refused") {
		return fmt.Errorf("Max agent not listening: the socket file exists but no server answers\n  (%s)\n"+
			"  The agent stopped (max9cli.server stops only with its patch) "+
			"or Max quit uncleanly. Reopen bootstrap (rules/setup-recovery.md).", path)
	}
	if os.IsNotExist(err) || strings.Contains(err.Error(), "no such file") || strings.Contains(err.Error(), "connection refused") {
		return fmt.Errorf("Max not running or the agent patch (bootstrap) not open\n  (socket not found: %s)", path)
	}
	return fmt.Errorf("connection failed: %w", err)
}
