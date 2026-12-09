package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeLog(t *testing.T, n int) (string, int64) {
	t.Helper()
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	p := filepath.Join(t.TempDir(), "Max.log")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return p, int64(len("line 1\nline 2\n"))
}

func consoleLines(t *testing.T, path string, args []string, tail int) []string {
	t.Helper()
	var buf bytes.Buffer
	if err := runConsoleRead(&buf, path, args, tail); err != nil {
		t.Fatalf("runConsoleRead: %v", err)
	}
	return strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
}

func TestConsoleReadNoOffsetDefaultsToLast40(t *testing.T) {
	path, _ := writeLog(t, 100)
	got := consoleLines(t, path, nil, 0)
	if len(got) != 40 || got[0] != "line 61" || got[39] != "line 100" {
		t.Fatalf("got %d lines, first %q last %q", len(got), got[0], got[len(got)-1])
	}
}

func TestConsoleReadTail(t *testing.T) {
	path, _ := writeLog(t, 100)
	got := consoleLines(t, path, nil, 3)
	if strings.Join(got, ",") != "line 98,line 99,line 100" {
		t.Fatalf("got %v", got)
	}
}

func TestConsoleReadOffsetReadsAll(t *testing.T) {
	path, off := writeLog(t, 100)
	got := consoleLines(t, path, []string{fmt.Sprint(off)}, 0)
	if len(got) != 98 || got[0] != "line 3" {
		t.Fatalf("got %d lines, first %q", len(got), got[0])
	}
	got = consoleLines(t, path, []string{fmt.Sprint(off)}, 2)
	if strings.Join(got, ",") != "line 99,line 100" {
		t.Fatalf("offset + tail: got %v", got)
	}
}

func TestConsoleReadBadArgs(t *testing.T) {
	path, _ := writeLog(t, 3)
	var buf bytes.Buffer
	if err := runConsoleRead(&buf, path, []string{"abc"}, 0); err == nil {
		t.Error("expected an error for a non-numeric offset")
	}
	if err := runConsoleRead(&buf, path, nil, -1); err == nil {
		t.Error("expected an error for a negative --tail")
	}
}
