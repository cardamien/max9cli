// transport/session_test.go
package transport

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestGetOrCreateSessionID_FlagOverride(t *testing.T) {
	id := GetOrCreateSessionID("custom-session", "")
	if id != "custom-session" {
		t.Errorf("expected flag value, got: %s", id)
	}
}

func TestGetOrCreateSessionID_CreatesNew(t *testing.T) {
	clearSessionEnv(t)
	dir := t.TempDir()
	sessionFile := filepath.Join(dir, "session")

	id := GetOrCreateSessionID("", sessionFile)
	if id == "" {
		t.Error("expected generated session ID")
	}

	// File should exist now
	data, err := os.ReadFile(sessionFile)
	if err != nil {
		t.Fatalf("session file not created: %v", err)
	}
	if string(data) != id {
		t.Errorf("file content %q != returned ID %q", string(data), id)
	}
}

func TestGetOrCreateSessionID_ReadsExisting(t *testing.T) {
	clearSessionEnv(t)
	dir := t.TempDir()
	sessionFile := filepath.Join(dir, "session")
	os.WriteFile(sessionFile, []byte("existing-id"), 0644)

	id := GetOrCreateSessionID("", sessionFile)
	if id != "existing-id" {
		t.Errorf("expected existing-id, got: %s", id)
	}
}

func TestNewSessionID_WritesFile(t *testing.T) {
	dir := t.TempDir()
	sessionFile := filepath.Join(dir, "session")

	id := ForceNewSessionID(sessionFile)
	if id == "" {
		t.Error("expected new session ID")
	}

	data, _ := os.ReadFile(sessionFile)
	if string(data) != id {
		t.Error("file content should match new ID")
	}
}

func TestDefaultSessionPath(t *testing.T) {
	path := DefaultSessionPath()
	if path == "" {
		t.Error("expected non-empty path")
	}
}

// clearSessionEnv unsets the env sources so tests see only flag and file.
func clearSessionEnv(t *testing.T) {
	t.Helper()
	t.Setenv(EnvSession, "")
	t.Setenv(EnvSessionFrom, "")
}

func TestResolveSessionID_Precedence(t *testing.T) {
	dir := t.TempDir()
	sessionFile := filepath.Join(dir, "session")
	os.WriteFile(sessionFile, []byte("file-id"), 0644)

	cases := []struct {
		name, flag, env, agent, wantID, wantSource string
	}{
		{"flag wins", "flag-id", "env-id", "abc", "flag-id", "flag"},
		{"env beats agent variable", "", "env-id", "abc", "env-id", EnvSession},
		{"agent variable beats file", "", "", "abc", "env_abc", "AGENT_SESSION_ID"},
		{"file fallback", "", "", "", "file-id", "file"},
	}
	t.Setenv(EnvSessionFrom, "AGENT_SESSION_ID")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(EnvSession, c.env)
			t.Setenv("AGENT_SESSION_ID", c.agent)
			id, source := ResolveSessionID(c.flag, sessionFile)
			if id != c.wantID || source != c.wantSource {
				t.Errorf("got (%q, %q), want (%q, %q)", id, source, c.wantID, c.wantSource)
			}
		})
	}
}

func TestResolveSessionID_EnvDoesNotTouchFile(t *testing.T) {
	dir := t.TempDir()
	sessionFile := filepath.Join(dir, "session")
	t.Setenv(EnvSession, "")
	t.Setenv(EnvSessionFrom, "AGENT_SESSION_ID")
	t.Setenv("AGENT_SESSION_ID", "abc")

	ResolveSessionID("", sessionFile)
	if _, err := os.Stat(sessionFile); !os.IsNotExist(err) {
		t.Error("env-derived session must not create the shared session file")
	}
}

func TestSessionEnvNameFromConf(t *testing.T) {
	p := filepath.Join(t.TempDir(), "max9cli.conf")
	os.WriteFile(p, []byte("# comment\nsession_env = MY_AGENT_SESSION\n"), 0644)
	if got := confValue(p, "session_env"); got != "MY_AGENT_SESSION" {
		t.Fatalf("confValue = %q", got)
	}
	if got := confValue(filepath.Join(t.TempDir(), "none"), "session_env"); got != "" {
		t.Fatalf("missing file gave %q", got)
	}
}

// staff-audit P1.8: the shared session file, for findings F-26 and F-27.

func TestGetOrCreateSessionID_EmptyFileGetsANewID(t *testing.T) {
	clearSessionEnv(t)
	sessionFile := filepath.Join(t.TempDir(), "session")
	os.WriteFile(sessionFile, []byte(" \n"), 0o644)
	id := GetOrCreateSessionID("", sessionFile)
	if !strings.HasPrefix(id, "sess_") {
		t.Fatalf("id %q", id)
	}
	if again := GetOrCreateSessionID("", sessionFile); again != id {
		t.Fatalf("second call %q, want %q", again, id)
	}
}

func TestGetOrCreateSessionID_CreatesTheFolder(t *testing.T) {
	clearSessionEnv(t)
	sessionFile := filepath.Join(t.TempDir(), "a", "b", "session")
	id := GetOrCreateSessionID("", sessionFile)
	if data, err := os.ReadFile(sessionFile); err != nil || string(data) != id {
		t.Fatalf("file %q, %v; want %q", data, err, id)
	}
}

func TestSessionFileThatCannotBeWritten(t *testing.T) {
	clearSessionEnv(t)
	// F-26: when the ID cannot be stored (here a directory sits at the file's path), the strict
	// functions return an error; the older ones still return a generated ID.
	sessionFile := filepath.Join(t.TempDir(), "session")
	if err := os.Mkdir(sessionFile, 0o700); err != nil {
		t.Fatal(err)
	}
	if id, source, err := ResolveSessionIDStrict("", sessionFile); err == nil || source != "file" {
		t.Fatalf("ResolveSessionIDStrict = (%q, %q, %v), want an error from the file", id, source, err)
	}
	if id, err := NewSessionID(sessionFile); err == nil || !strings.HasPrefix(id, "sess_") {
		t.Fatalf("NewSessionID = (%q, %v), want an error", id, err)
	}
	if a := GetOrCreateSessionID("", sessionFile); !strings.HasPrefix(a, "sess_") {
		t.Fatalf("GetOrCreateSessionID %q", a)
	}
	if c := ForceNewSessionID(sessionFile); !strings.HasPrefix(c, "sess_") {
		t.Fatalf("ForceNewSessionID %q", c)
	}
	if left, _ := os.ReadDir(filepath.Dir(sessionFile)); len(left) != 1 {
		t.Fatalf("temporary files left behind: %v", left)
	}
	// A flag or environment ID never touches the file, so it resolves without an error.
	if id, source, err := ResolveSessionIDStrict("mine", sessionFile); err != nil || id != "mine" || source != "flag" {
		t.Fatalf("flag: (%q, %q, %v)", id, source, err)
	}
	t.Setenv(EnvSession, "fromenv")
	if id, _, err := ResolveSessionIDStrict("", sessionFile); err != nil || id != "fromenv" {
		t.Fatalf("env: (%q, %v)", id, err)
	}
}

// F-27: concurrent first callers all get the one ID that reached the file; an explicit rotation
// still replaces it.
func TestConcurrentFirstCallersShareOneID(t *testing.T) {
	clearSessionEnv(t)
	for _, n := range []int{2, 8, 64} {
		sessionFile := filepath.Join(t.TempDir(), "session")
		ids := make([]string, n)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				ids[i] = GetOrCreateSessionID("", sessionFile)
			}(i)
		}
		close(start)
		wg.Wait()
		distinct := map[string]bool{}
		for _, id := range ids {
			if !strings.HasPrefix(id, "sess_") {
				t.Fatalf("n=%d: id %q", n, id)
			}
			distinct[id] = true
		}
		final := GetOrCreateSessionID("", sessionFile)
		if !distinct[final] {
			t.Fatalf("n=%d: the file holds %q, which no caller received", n, final)
		}
		if again := GetOrCreateSessionID("", sessionFile); again != final {
			t.Fatalf("n=%d: later calls disagree: %q then %q", n, final, again)
		}
		if len(distinct) != 1 {
			t.Fatalf("n=%d: %d distinct ids, want 1", n, len(distinct))
		}
		if left, _ := os.ReadDir(filepath.Dir(sessionFile)); len(left) != 1 {
			t.Fatalf("n=%d: temporary files left behind: %v", n, left)
		}
		if rotated := ForceNewSessionID(sessionFile); rotated == final || GetOrCreateSessionID("", sessionFile) != rotated {
			t.Fatalf("n=%d: rotation did not replace %q", n, final)
		}
	}
}
