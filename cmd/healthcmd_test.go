package cmd

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Cardamien/max9cli/transport"
)

func withProbe(t *testing.T, h *transport.Health, err error) {
	t.Helper()
	old := probeHealth
	probeHealth = func(string, time.Duration) (*transport.Health, error) { return h, err }
	t.Cleanup(func() { probeHealth = old })
}

func exitCode(err error) int {
	var ec *exitCodeError
	if errors.As(err, &ec) {
		return ec.code
	}
	if err != nil {
		return 2
	}
	return 0
}

func TestHealthExitCodes(t *testing.T) {
	cases := []struct {
		name string
		h    *transport.Health
		err  error
		code int
		out  string
	}{
		{"responsive", &transport.Health{Alive: true, Server: "max9cli.server", Version: "0.1.0", MainResponsive: true}, nil, 0, "max: responsive"},
		{"busy", &transport.Health{Alive: true, Server: "max9cli.server", MainLastSeenMs: 4200, Queued: 2,
			Pending: []transport.PendingItem{{ID: "abc", AgeMs: 4100}}}, nil, 1, "BUSY (main thread last ran 4.2 s ago)"},
		{"never-ran", &transport.Health{Alive: true, Server: "max9cli.server", UptimeS: 12, MainLastSeenMs: -1},
			nil, 1, "BUSY (main thread has not run since the server started, up 12 s)"},
		{"node", nil, transport.ErrNoHealth, 2, ""},
		{"none", nil, errors.New("connection refused"), 2, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			withProbe(t, c.h, c.err)
			var buf bytes.Buffer
			err := runHealth(&buf, "/x.sock")
			if got := exitCode(err); got != c.code {
				t.Fatalf("exit %d, want %d (%v)", got, c.code, err)
			}
			if c.out != "" && !strings.Contains(buf.String(), c.out) {
				t.Fatalf("output %q lacks %q", buf.String(), c.out)
			}
		})
	}
}
