// cmd/agentversion.go
package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"time"

	"github.com/Cardamien/max9cli/transport"
)

// cliBuild returns the git commit the binary was built from (Go records it when `go build` runs in
// the repository), with "+dirty" when the tree had uncommitted changes.
func cliBuild() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	rev, dirty, when := "", false, ""
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		case "vcs.time":
			when = s.Value
		}
	}
	if rev == "" {
		return "unknown (built outside git)"
	}
	if len(rev) > 9 {
		rev = rev[:9]
	}
	if dirty {
		rev += "+dirty"
	}
	if when != "" {
		rev += " (" + when + ")"
	}
	return rev
}

var agentHashRE = regexp.MustCompile(`(?m)^(const AGENT_CODE_HASH = ")([0-9a-f]*)(";)$`)

// AgentCodeHash computes the fingerprint embed_dispatcher.py writes into dispatcher.js: sha256 of
// the file with the hash value blank, first 12 hex digits. It also returns the value written there.
func AgentCodeHash(js []byte) (computed, written string, ok bool) {
	m := agentHashRE.FindSubmatch(js)
	if m == nil {
		return "", "", false
	}
	blank := agentHashRE.ReplaceAll(js, []byte("${1}${3}"))
	sum := sha256.Sum256(blank)
	return hex.EncodeToString(sum[:])[:12], string(m[2]), true
}

// agentSourcePath finds agent/dispatcher.js next to the binary, or under MAX9CLI_REPO.
func agentSourcePath() string {
	if r := os.Getenv("MAX9CLI_REPO"); r != "" {
		return filepath.Join(r, "tools", "max9cli", "agent", "dispatcher.js")
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		return filepath.Join(filepath.Dir(exe), "agent", "dispatcher.js")
	}
	return ""
}

// agentVersionSend asks the running agent; tests replace it so no Max is needed.
var agentVersionSend = transport.SendWithTimeout

// agentVersionLines reports the running agent against the source on disk. ok is false when the
// running agent is reachable and differs from the source (Max has not reloaded the new code).
func agentVersionLines() (lines []string, ok bool) {
	ok = true
	diskHash := ""
	if p := agentSourcePath(); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			comp, written, found := AgentCodeHash(b)
			switch {
			case !found:
				lines = append(lines, "agent source: "+p+" has no AGENT_CODE_HASH line")
			case comp != written:
				lines = append(lines, fmt.Sprintf("agent source: %s (edited since embedding: hash %s, file says %s; run agent/embed_dispatcher.py --write)", comp, comp, written))
				diskHash = comp
			default:
				lines = append(lines, "agent source: "+comp)
				diskHash = comp
			}
		} else {
			lines = append(lines, "agent source: not found ("+p+")")
		}
	}
	sid, err := sessionID()
	if err != nil {
		lines = append(lines, "running agent: not asked ("+firstLine(err.Error())+")")
		return lines, ok
	}
	resp, err := agentVersionSend(socketPath(), sid, "agent_version", nil, 2*time.Second)
	if err != nil {
		lines = append(lines, "running agent: not reached ("+firstLine(err.Error())+")")
		return lines, ok
	}
	m, _ := resp.Result.(map[string]any)
	h, _ := m["code_hash"].(string)
	switch {
	case !resp.Success || h == "":
		lines = append(lines, "running agent: older than the agent_version action (reload bootstrap or restart Max)")
		ok = false
	case diskHash != "" && h != diskHash:
		lines = append(lines, fmt.Sprintf("running agent: %s, version %v: STALE, differs from the source (reload bootstrap or restart Max)", h, m["version"]))
		ok = false
	default:
		lines = append(lines, fmt.Sprintf("running agent: %s, version %v: matches the source", h, m["version"]))
	}
	return lines, ok
}
