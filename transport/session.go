// transport/session.go
package transport

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultSessionPath returns ~/.max9cli/session
func DefaultSessionPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".max9cli", "session")
}

// Session ID environment sources, in precedence order after the --session flag.
const (
	// EnvSession is an explicit per-process override (subagents, other agents, scripts).
	EnvSession = "MAX9CLI_SESSION"
	// EnvSessionFrom names another environment variable whose value identifies the calling agent's
	// session, for agents that set one in every command they run: each value gets its own target with
	// no setup. Also settable as `session_env = NAME` in max9cli.conf next to the binary.
	EnvSessionFrom = "MAX9CLI_SESSION_ENV"
)

// SessionEnvName returns the variable named by MAX9CLI_SESSION_ENV, else by `session_env` in the
// max9cli.conf file next to the binary, else "".
func SessionEnvName() string {
	if v := strings.TrimSpace(os.Getenv(EnvSessionFrom)); v != "" {
		return v
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return confValue(filepath.Join(filepath.Dir(exe), "max9cli.conf"), "session_env")
}

// ConfRepo returns `repo` from the max9cli.conf file next to the binary ("" when unset). A relative
// path is taken from the binary's folder.
func ConfRepo() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	dir := filepath.Dir(exe)
	v := confValue(filepath.Join(dir, "max9cli.conf"), "repo")
	if v == "" || filepath.IsAbs(v) {
		return v
	}
	return filepath.Join(dir, v)
}

// confValue reads `key = value` from a small config file (# starts a comment).
func confValue(path, key string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ResolveSessionID returns the session ID and the source it came from: "flag", EnvSession, the
// variable SessionEnvName names, or "file" (the shared fallback).
// Env-derived IDs never read or write the shared session file.
// It hides a session file that cannot be written; commands use ResolveSessionIDStrict.
func ResolveSessionID(flagValue string, sessionFile string) (id string, source string) {
	id, source, _ = ResolveSessionIDStrict(flagValue, sessionFile)
	return id, source
}

// ResolveSessionIDStrict is ResolveSessionID with an error when the shared session file holds no ID
// and a new one cannot be stored: the returned ID would then differ on every command.
func ResolveSessionIDStrict(flagValue string, sessionFile string) (id string, source string, err error) {
	if flagValue != "" {
		return flagValue, "flag", nil
	}
	if env := strings.TrimSpace(os.Getenv(EnvSession)); env != "" {
		return env, EnvSession, nil
	}
	if name := SessionEnvName(); name != "" {
		if env := strings.TrimSpace(os.Getenv(name)); env != "" {
			return "env_" + env, name, nil
		}
	}
	id, err = getOrCreateSessionID(sessionFile)
	return id, "file", err
}

// GetOrCreateSessionID returns the session ID from flag, file, or generates new.
// It ignores the environment; use ResolveSessionID for the full precedence.
func GetOrCreateSessionID(flagValue string, sessionFile string) string {
	if flagValue != "" {
		return flagValue
	}
	id, _ := getOrCreateSessionID(sessionFile)
	return id
}

func getOrCreateSessionID(sessionFile string) (string, error) {
	if sessionFile == "" {
		sessionFile = DefaultSessionPath()
	}

	// Try reading existing
	data, err := os.ReadFile(sessionFile)
	if err == nil {
		id := strings.TrimSpace(string(data))
		if id != "" {
			return id, nil
		}
	}

	// Generate new. Publish it only if no file exists yet: of several first callers one wins, and
	// the others read the winner's ID instead of replacing it.
	id := "sess_" + newUUID()
	tmp, err := writeSessionTemp(sessionFile, id)
	if err != nil {
		return id, err
	}
	defer os.Remove(tmp)
	if err := os.Link(tmp, sessionFile); err == nil {
		return id, nil
	}
	if data, rerr := os.ReadFile(sessionFile); rerr == nil {
		if won := strings.TrimSpace(string(data)); won != "" {
			return won, nil
		}
	}
	// An empty file was there before: replace it.
	if err := os.Rename(tmp, sessionFile); err != nil {
		return id, fmt.Errorf("session file %s: %w", sessionFile, err)
	}
	return id, nil
}

// ForceNewSessionID generates a new session ID and writes it to file.
// It hides a failed write; commands use NewSessionID.
func ForceNewSessionID(sessionFile string) string {
	id, _ := NewSessionID(sessionFile)
	return id
}

// NewSessionID generates a new session ID and writes it to file, replacing the ID that was there.
// When the file cannot be written it returns the generated ID with an error: no later command will
// see that ID.
func NewSessionID(sessionFile string) (string, error) {
	if sessionFile == "" {
		sessionFile = DefaultSessionPath()
	}
	id := "sess_" + newUUID()
	tmp, err := writeSessionTemp(sessionFile, id)
	if err != nil {
		return id, err
	}
	// Rename over the session file: a concurrent reader sees the old ID or the new one, never an
	// empty or partial file.
	if err := os.Rename(tmp, sessionFile); err != nil {
		os.Remove(tmp)
		return id, fmt.Errorf("session file %s: %w", sessionFile, err)
	}
	return id, nil
}

// writeSessionTemp writes id to a temporary file beside sessionFile, creating the folder.
// 0600: the ID scopes this user's patcher target.
func writeSessionTemp(sessionFile, id string) (string, error) {
	dir := filepath.Dir(sessionFile)
	os.MkdirAll(dir, 0700)
	f, err := os.CreateTemp(dir, ".session-*")
	if err != nil {
		return "", fmt.Errorf("session file %s: %w", sessionFile, err)
	}
	_, err = f.WriteString(id)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", fmt.Errorf("session file %s: %w", sessionFile, err)
	}
	return f.Name(), nil
}
