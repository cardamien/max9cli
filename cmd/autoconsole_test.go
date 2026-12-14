package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cardamien/max9cli/transport"
)

// runConsoleCheck simulates one command: a changing action, then Max appending lines to the log.
func runConsoleCheck(t *testing.T, action string, params map[string]any, appended string) (string, error) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "Max.log")
	if err := os.WriteFile(log, []byte("[2026-11-27 10:00:00.000000 error] old line before the mark\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldPath, oldQuiet := autoConsolePath, consoleQuiet
	autoConsolePath = func() string { return log }
	consoleQuiet = 30 * time.Millisecond
	defer func() {
		autoConsolePath, consoleQuiet = oldPath, oldQuiet
		autoConsole.active, autoConsole.off = false, false
	}()

	autoConsole.off, flagNoConsoleCheck = false, false // apply tests leave off set
	noteAction(action, params)
	f, _ := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString(appended)
	f.Close()
	var out bytes.Buffer
	err := finishConsoleCheck(&out)
	return out.String(), err
}

func TestConsoleCheckFailsOnUnattributedError(t *testing.T) {
	out, err := runConsoleCheck(t, "send_message_to_object", map[string]any{"varname": "osc", "message": "nonsense"},
		"[2026-11-27 11:04:41.557765 error] [1878638] doesn't understand \"nonsense\"\n")
	var ec *exitCodeError
	if !errors.As(err, &ec) || ec.code != exitConsole {
		t.Fatalf("want exit %d, got %v", exitConsole, err)
	}
	if !strings.Contains(out, "CONSOLE doesn't understand") || strings.Contains(out, "old line") {
		t.Fatalf("output %q", out)
	}
}

func TestConsoleCheckForeignLineOnlyWarns(t *testing.T) {
	out, err := runConsoleCheck(t, "send_message_to_object", map[string]any{"varname": "osc", "message": "440"},
		"[2026-11-27 11:04:41.557765 error] otherthing: doesn't understand \"x\"\n")
	if err != nil {
		t.Fatalf("foreign line failed the command: %v", err)
	}
	if !strings.Contains(out, "other session?") {
		t.Fatalf("output %q", out)
	}
}

func TestConsoleCheckSkipsReadOnlyAndOptOut(t *testing.T) {
	if _, err := runConsoleCheck(t, "get_objects_in_patch", nil, "[x error] doesn't understand \"y\"\n"); err != nil {
		t.Fatalf("read-only action was checked: %v", err)
	}
	t.Setenv("MAX9CLI_CONSOLE_CHECK", "0")
	if _, err := runConsoleCheck(t, "send_message_to_object", map[string]any{"message": "y"}, "[x error] doesn't understand \"y\"\n"); err != nil {
		t.Fatalf("opt-out ignored: %v", err)
	}
}

func TestConsoleReadSinceAfterRotation(t *testing.T) {
	log := filepath.Join(t.TempDir(), "Max.log")
	os.WriteFile(log, []byte("new short file\n"), 0o644)
	entries, err := transport.ConsoleReadSince(log, 99999)
	if err != nil || len(entries) != 1 {
		t.Fatalf("rotated log: %v %v", entries, err)
	}
}

func TestConsoleAtomLinesMerge(t *testing.T) {
	out, err := runConsoleCheck(t, "connect_objects", map[string]any{"src_varname": "T"},
		"[2026-11-27 11:11:18.374066 error] [1878638] connecting \n[2026-11-27 11:11:18.374073 error] [1878638] outlet \n[2026-11-27 11:11:18.374075 error] [1878638] 1 \n[2026-11-27 11:11:18.374076 error] [1878638] to \n")
	if err == nil || strings.Count(out, "CONSOLE") != 1 || !strings.Contains(out, "connecting outlet 1 to") {
		t.Fatalf("not merged: %q", out)
	}
}
