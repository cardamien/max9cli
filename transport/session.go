// transport/session.go
package transport

import (
	"bufio"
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
func ResolveSessionID(flagValue string, sessionFile string) (id string, source string) {
	if flagValue != "" {
		return flagValue, "flag"
	}
	if env := strings.TrimSpace(os.Getenv(EnvSession)); env != "" {
		return env, EnvSession
	}
	if name := SessionEnvName(); name != "" {
		if env := strings.TrimSpace(os.Getenv(name)); env != "" {
			return "env_" + env, name
		}
	}
	return GetOrCreateSessionID("", sessionFile), "file"
}

// GetOrCreateSessionID returns the session ID from flag, file, or generates new.
// It ignores the environment; use ResolveSessionID for the full precedence.
func GetOrCreateSessionID(flagValue string, sessionFile string) string {
	if flagValue != "" {
		return flagValue
	}
	if sessionFile == "" {
		sessionFile = DefaultSessionPath()
	}

	// Try reading existing
	data, err := os.ReadFile(sessionFile)
	if err == nil {
		id := strings.TrimSpace(string(data))
		if id != "" {
			return id
		}
	}

	// Generate new
	return ForceNewSessionID(sessionFile)
}

// ForceNewSessionID generates a new session ID and writes it to file.
func ForceNewSessionID(sessionFile string) string {
	if sessionFile == "" {
		sessionFile = DefaultSessionPath()
	}
	id := "sess_" + newUUID()

	// Ensure directory exists
	dir := filepath.Dir(sessionFile)
	os.MkdirAll(dir, 0700)

	// Write a temp file and rename it over the session file: a concurrent reader sees the old ID or the
	// new one, never an empty or partial file. 0600: the ID scopes this user's patcher target.
	if f, err := os.CreateTemp(dir, ".session-*"); err == nil {
		_, werr := f.WriteString(id)
		cerr := f.Close()
		if werr != nil || cerr != nil || os.Rename(f.Name(), sessionFile) != nil {
			os.Remove(f.Name())
		}
	}
	return id
}
