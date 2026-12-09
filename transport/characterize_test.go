package transport

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestResolveSocketPathPrecedence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("MAX9CLI_SOCKET", "")

	if got := ResolveSocketPath("~/flag.sock"); got != filepath.Join(home, "flag.sock") {
		t.Fatalf("flag path = %q", got)
	}
	t.Setenv("MAX9CLI_SOCKET", "~/env.sock")
	if got := ResolveSocketPath(""); got != filepath.Join(home, "env.sock") {
		t.Fatalf("env path = %q", got)
	}
	if got := ResolveSocketPath("/explicit.sock"); got != "/explicit.sock" {
		t.Fatalf("explicit flag should win over env, got %q", got)
	}
}

func TestSessionResolutionPrecedenceAndFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	sessFile := filepath.Join(dir, "session")

	t.Setenv(EnvSession, "")
	t.Setenv(EnvSessionFrom, "")

	id, src := ResolveSessionID("cli-flag", sessFile)
	if id != "cli-flag" || src != "flag" {
		t.Fatalf("flag precedence = (%q, %q)", id, src)
	}

	t.Setenv(EnvSession, "explicit-env")
	id, src = ResolveSessionID("", sessFile)
	if id != "explicit-env" || src != EnvSession {
		t.Fatalf("MAX9CLI_SESSION = (%q, %q)", id, src)
	}

	t.Setenv(EnvSession, "")
	t.Setenv(EnvSessionFrom, "TEST_AGENT_SESSION_KEY")
	t.Setenv("TEST_AGENT_SESSION_KEY", "abc123")
	id, src = ResolveSessionID("", sessFile)
	if id != "env_abc123" || src != "TEST_AGENT_SESSION_KEY" {
		t.Fatalf("MAX9CLI_SESSION_ENV = (%q, %q)", id, src)
	}

	t.Setenv("TEST_AGENT_SESSION_KEY", "")
	id1, src1 := ResolveSessionID("", sessFile)
	if src1 != "file" || id1 == "" {
		t.Fatalf("file fallback = (%q, %q)", id1, src1)
	}
	id2, src2 := ResolveSessionID("", sessFile)
	if id2 != id1 || src2 != "file" {
		t.Fatalf("second file read = (%q, %q), want %q", id2, src2, id1)
	}

	id3 := ForceNewSessionID(sessFile)
	if id3 == id1 || id3 == "" {
		t.Fatalf("ForceNewSessionID returned %q (old %q)", id3, id1)
	}
}

func TestShortIDFormat(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{4}$`)
	for i := 0; i < 10; i++ {
		if id := ShortID(); !re.MatchString(id) {
			t.Fatalf("ShortID() = %q, want 4 lowercase hex chars", id)
		}
	}
}

func TestConsoleReadSinceRotationAndMissing(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.log")
	if _, err := ConsoleMark(missing); err == nil {
		t.Fatal("expected error for missing log file")
	}

	logPath := filepath.Join(dir, "Max.log")
	content := "2026-12-09 12:00:00.123 first line\n\nplain line without timestamp\n"
	if err := os.WriteFile(logPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// Offset larger than file simulates Max.log rotation -> reads from byte 0.
	entries, err := ConsoleReadSince(logPath, 999999)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2: %+v", len(entries), entries)
	}
	if entries[0].Timestamp != "2026-12-09 12:00:00.123" || entries[0].Text != "first line" {
		t.Fatalf("entry[0] = %+v", entries[0])
	}
	if entries[1].Timestamp != "" || entries[1].Text != "plain line without timestamp" {
		t.Fatalf("entry[1] = %+v", entries[1])
	}
}
