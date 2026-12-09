// transport/console_test.go
package transport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConsoleMark_ReturnsOffset(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "Max.log")
	os.WriteFile(logPath, []byte("line1\nline2\n"), 0644)

	offset, err := ConsoleMark(logPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if offset != 12 {
		t.Errorf("expected offset 12, got %d", offset)
	}
}

func TestConsoleRead_ReadsNewContent(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "Max.log")
	os.WriteFile(logPath, []byte("old line\n"), 0644)

	offset := int64(9) // after "old line\n"

	// Append new content
	f, _ := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0644)
	f.WriteString("2026-03-14 10:00:00.000 error: inlet~: No such object\n")
	f.WriteString("2026-03-14 10:00:01.000 some info message\n")
	f.Close()

	entries, err := ConsoleReadSince(logPath, offset)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
}

func TestConsoleRead_NoNewContent(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "Max.log")
	os.WriteFile(logPath, []byte("old line\n"), 0644)

	entries, err := ConsoleReadSince(logPath, 9)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("expected 0 entries, got %d", len(entries))
	}
}

func TestConsoleMark_MissingFile(t *testing.T) {
	_, err := ConsoleMark("/nonexistent/Max.log")
	if err == nil {
		t.Error("expected error for missing log file")
	}
}

// A line longer than the default 64 KB scanner buffer must not hide the lines after it.
func TestConsoleRead_LongLineThenError(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "Max.log")
	long := "2026-03-14 10:00:00.000 print: " + strings.Repeat("x", 100*1024)
	content := long + "\n2026-03-14 10:00:01.000 error: newobj: foo~: No such object\n"
	if err := os.WriteFile(logPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	entries, err := ConsoleReadSince(logPath, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if len(entries[0].Text) < 100*1024 {
		t.Errorf("long line truncated to %d bytes", len(entries[0].Text))
	}
	if !strings.Contains(entries[1].Text, "No such object") {
		t.Errorf("second entry = %q", entries[1].Text)
	}
}

// A line past the 4 MB limit is reported as an error, not silently dropped.
func TestConsoleRead_TooLongLineIsAnError(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "Max.log")
	if err := os.WriteFile(logPath, []byte("ok\n"+strings.Repeat("y", consoleMaxLine+10)+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	entries, err := ConsoleReadSince(logPath, 0)
	if err == nil {
		t.Fatal("expected an error for a line over the limit")
	}
	if len(entries) != 1 {
		t.Fatalf("expected the 1 entry before the long line, got %d", len(entries))
	}
}
