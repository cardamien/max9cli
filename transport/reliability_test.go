package transport

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Phase 2 regression tests: each one failed before its fix.

func TestSendViaBrokerRefusesOpenSocket(t *testing.T) {
	path := filepath.Join(shortHome(t), "open.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	os.Chmod(path, 0o666)
	_, err = SendViaBroker(path, "s", "ping", nil, time.Second)
	if !errors.Is(err, ErrBrokerUnreachable) {
		t.Fatalf("want ErrBrokerUnreachable for a socket open to others, got %v", err)
	}
}

func TestForceNewSessionIDPrivate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "session")
	id := ForceNewSessionID(p)
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("session file mode %04o, want 0600", st.Mode().Perm())
	}
	if data, _ := os.ReadFile(p); string(data) != id {
		t.Fatalf("file holds %q, want %q", data, id)
	}
}

func TestSendRejectsUnencodableParams(t *testing.T) {
	path := filepath.Join(shortHome(t), "max.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	os.Chmod(path, 0o600)
	t.Setenv("HOME", t.TempDir()) // no broker
	_, err = SendWithTimeout(path, "s", "x", map[string]any{"f": func() {}}, time.Second)
	if err == nil || !strings.Contains(err.Error(), "marshal") {
		t.Fatalf("want a marshal error before sending, got %v", err)
	}
}
