// transport/console.go
package transport

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// consoleMaxLine is the longest Max.log line ConsoleReadSince accepts.
const consoleMaxLine = 4 << 20

// ConsoleEntry is a parsed Max.log line.
type ConsoleEntry struct {
	Timestamp string `json:"timestamp"`
	Text      string `json:"text"`
}

// DefaultLogPath returns the Max.log path on macOS.
func DefaultLogPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "Cycling '74", "Max 9", "Logs", "Max.log")
}

// ConsoleMark returns the current byte offset of the log file (end of file).
func ConsoleMark(logPath string) (int64, error) {
	info, err := os.Stat(logPath)
	if err != nil {
		return 0, fmt.Errorf("cannot access Max.log: %w", err)
	}
	return info.Size(), nil
}

// ConsoleReadSince reads log entries added after the given byte offset.
func ConsoleReadSince(logPath string, offset int64) ([]ConsoleEntry, error) {
	f, err := os.Open(logPath)
	if err != nil {
		return nil, fmt.Errorf("cannot open Max.log: %w", err)
	}
	defer f.Close()

	// Max rotates Max.log on launch: an offset past the end means a new file, read it whole.
	if info, err := f.Stat(); err == nil && info.Size() < offset {
		offset = 0
	}
	if _, err := f.Seek(offset, 0); err != nil {
		return nil, fmt.Errorf("seek failed: %w", err)
	}

	var entries []ConsoleEntry
	scanner := bufio.NewScanner(f)
	// One console line can be long (a dumped dictionary or list): allow up to 4 MB per line.
	scanner.Buffer(make([]byte, 0, 64*1024), consoleMaxLine)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		entry := ConsoleEntry{Text: line}
		// Try to extract timestamp (first 23 chars if they look like a timestamp)
		if len(line) > 23 && line[4] == '-' && line[10] == ' ' {
			entry.Timestamp = line[:23]
			entry.Text = strings.TrimSpace(line[23:])
		}
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		return entries, fmt.Errorf("read Max.log: %w", err)
	}
	return entries, nil
}
