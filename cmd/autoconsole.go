// cmd/autoconsole.go
package cmd

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Cardamien/max9cli/transport"
)

// Automatic console check. Max can accept a command over the socket and still reject it, writing
// the reason only to its console (Max.log). Every command that sends a changing action now marks
// the log before its first such action and, once the command has finished, reads what Max wrote:
// an error line it can tie to the command (or that names nothing) makes the command exit 7.
// Lines that name another object are shown as possibly another session's and do not fail it.
//
// Measured on Max 9.2.1 (2026-11-27): the error line reaches Max.log 20-45 ms after the CLI has its
// answer, so the reader waits until the log has been quiet for consoleQuiet (capped at consoleMax).
// Opt out with --no-console-check or MAX9CLI_CONSOLE_CHECK=0 (apply has its own check).

var (
	flagNoConsoleCheck bool

	autoConsolePath  = transport.DefaultLogPath
	consoleQuiet     = 150 * time.Millisecond
	consoleMax       = 1500 * time.Millisecond
	consolePollEvery = 10 * time.Millisecond

	autoConsole struct {
		active  bool // a changing action was sent during this command
		off     bool // the command does its own console check (apply)
		mark    int64
		markErr error
		tokens  map[string]bool
		since   int64 // ms since 1970 when the command's first changing action was sent
	}
)

// readOnlyActions never change a patch. Anything not listed (including actions added later) is
// checked: an unneeded check costs a short wait, a missed one hides a failure.
var readOnlyActions = setOf(
	"list_open_patchers", "get_objects_in_patch", "get_boxtext", "getboxattr", "getboxattrnames",
	"get_patchlines", "get_patcher_property", "get_patcher_context", "get_patch_lock_state",
	"get_patch_dirty", "get_objects_in_selected", "get_object_value", "get_object_io_info",
	"get_object_hidden", "get_object_connections", "get_object_attributes", "get_obj_property",
	"get_avoid_rect_position", "patcher_getattrnames", "patcher_getattr", "patcher_find",
	"param_info_getnames", "param_info_getinfo", "param_info", "understands", "session_list",
	// Changing the session's target edits no patch: sp paid the 150 ms wait on every call.
	"switch_to_patcher", "enter_subpatcher", "exit_subpatcher", "enter_parent_patcher", "agent_lock",
	"agent_unlock", "session_destroy", "console_owned", "wind_get_all", "max_get_all", "global_get", "jsthis_get", "dict_get",
	"dict_keys", "dict_getnames", "dict_contains", "dict_stringify", "buffer_info", "buffer_length",
	"buffer_peek", "polybuffer_info", "polybuffer_dump", "lapi_get", "lapi_getcount", "lapi_getstring",
	"lapi_info", "lapi_children", "lapi_get_all_properties", "file_get_property", "help_object",
	"check_signal_safety", "health", "agent_version",
)

func consoleCheckEnabled() bool {
	if flagNoConsoleCheck || autoConsole.off {
		return false
	}
	v := strings.ToLower(os.Getenv("MAX9CLI_CONSOLE_CHECK"))
	return v != "0" && v != "off" && v != "false"
}

// noteAction is called by sendPatch before each send.
func noteAction(action string, params map[string]any) {
	if readOnlyActions[action] || !consoleCheckEnabled() {
		return
	}
	if !autoConsole.active {
		autoConsole.active = true
		autoConsole.tokens = map[string]bool{}
		autoConsole.mark, autoConsole.markErr = transport.ConsoleMark(autoConsolePath())
		autoConsole.since = time.Now().UnixMilli()
	}
	collectTokens(params, autoConsole.tokens)
}

// collectTokens gathers every word of the params (names, classes, attributes, messages): a console
// line naming one of them belongs to this command.
func collectTokens(v any, toks map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for _, e := range x {
			collectTokens(e, toks)
		}
	case []any:
		for _, e := range x {
			collectTokens(e, toks)
		}
	case []batchOp:
		for _, op := range x {
			collectTokens(op.Params, toks)
		}
	case string:
		for _, f := range strings.Fields(x) {
			toks[strings.TrimPrefix(f, "@")] = true
		}
	}
}

// waitConsoleQuiet waits until the log has not grown for consoleQuiet.
func waitConsoleQuiet(path string) {
	start := time.Now()
	last := time.Now()
	size, _ := transport.ConsoleMark(path)
	for time.Since(start) < consoleMax {
		time.Sleep(consolePollEvery)
		s, _ := transport.ConsoleMark(path)
		if s != size {
			size, last = s, time.Now()
		} else if time.Since(last) >= consoleQuiet {
			return
		}
	}
}

// finishConsoleCheck reads the console after a command that sent a changing action. It returns an
// exit-7 error when Max logged an error the command can have caused.
func finishConsoleCheck(w io.Writer) error {
	defer resetConsoleCheck()
	if !autoConsole.active {
		return nil
	}
	path := autoConsolePath()
	if autoConsole.markErr != nil {
		fmt.Fprintf(w, "console: not checked (%v)\n", autoConsole.markErr)
		return nil
	}
	waitConsoleQuiet(path)
	entries, err := transport.ConsoleReadSince(path, autoConsole.mark)
	if err != nil {
		fmt.Fprintf(w, "console: not checked (%v)\n", err)
		return nil
	}
	var lines []string
	for _, e := range entries {
		lines = append(lines, e.Text)
	}
	classified := ClassifyConsoleTokens(autoConsole.tokens, lines)
	var owned *consoleOwnership // asked once, and only when a line would fail the command
	owner := func() consoleOwnership {
		if owned == nil {
			o := ownedQuery(autoConsole.since)
			owned = &o
		}
		return *owned
	}
	var ours []string
	for _, c := range classified {
		switch {
		case hostOnlyRE.MatchString(c.Text):
			fmt.Fprintf(w, "console (warning, host-only) %s\n", c.Text)
		case c.Foreign:
			fmt.Fprintf(w, "console (other session?) %s\n", c.Text)
		default:
			if owner().otherSession(c.Text) {
				fmt.Fprintf(w, "console (other session's patcher) %s\n", c.Text)
				continue
			}
			fmt.Fprintf(w, "CONSOLE %s\n", c.Text)
			ours = append(ours, c.Text)
		}
	}
	if len(ours) > 0 {
		return &exitCodeError{code: exitConsole, msg: fmt.Sprintf("Max logged %d console error(s) after this command; it did not fully work (--no-console-check to skip)", len(ours))}
	}
	return nil
}

// resetConsoleCheck clears the per-command state, so a command that failed (and skipped the check) or
// set off (apply, restart) does not leave its mark, tokens or opt-out to the next command in this process.
func resetConsoleCheck() {
	autoConsole.active, autoConsole.off = false, false
	autoConsole.mark, autoConsole.markErr, autoConsole.tokens, autoConsole.since = 0, nil, nil, 0
}

// Lines Max writes with no source object that only mean the device is not running in Live: standalone Max
// has no parameter hub for live.banks and friends. Shown, never exit 7.
var hostOnlyRE = regexp.MustCompile(`could not get parameter hub`)

// consoleOwnership is the agent's answer to console_owned: the console lines its hidden
// [console @patcherfilter] objects caught since the command began, split into this session's patchers and
// other sessions' patchers.
type consoleOwnership struct {
	own, others []string
}

// otherSession is true when a Max.log line matches a line caught in another session's patcher and none
// caught in this session's. Lines with no source object reach no filter, so they stay ours.
func (o consoleOwnership) otherSession(line string) bool {
	n := normConsole(line)
	match := func(list []string) bool {
		for _, t := range list {
			if t = normConsole(t); t != "" && strings.Contains(n, t) {
				return true
			}
		}
		return false
	}
	return match(o.others) && !match(o.own)
}

var quoteRE = regexp.MustCompile(`["\x60]`)

// normConsole makes a Max.log line and a [console] line comparable: the log quotes symbols
// (doesn't understand "zz") where the console object does not.
func normConsole(s string) string {
	return strings.Join(strings.Fields(quoteRE.ReplaceAllString(s, "")), " ")
}

// ownedQuery asks the agent which patchers the console lines came from; tests replace it.
var ownedQuery = func(sinceMS int64) consoleOwnership {
	o := consoleOwnership{}
	resp, err := sendPatch("console_owned", map[string]any{"since_ms": sinceMS - 50})
	if err != nil || resp == nil || !resp.Success {
		return o // an older agent or no answer: keep the Max.log classification
	}
	m, _ := resp.Result.(map[string]any)
	pick := func(k string) []string {
		var out []string
		list, _ := m[k].([]any)
		for _, e := range list {
			if em, ok := e.(map[string]any); ok {
				out = append(out, fmt.Sprint(em["text"]))
			}
		}
		return out
	}
	o.own, o.others = pick("own"), pick("others")
	return o
}
