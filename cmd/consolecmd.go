// cmd/consolecmd.go
package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

var consoleCmd = &cobra.Command{
	Use:   "console",
	Short: "Read Max console log",
}

var consoleMarkCmd = &cobra.Command{
	Use:   "mark",
	Short: "Mark current log position (returns offset)",
	RunE: func(cmd *cobra.Command, args []string) error {
		logPath := transport.DefaultLogPath()
		offset, err := transport.ConsoleMark(logPath)
		if err != nil {
			return err
		}
		fmt.Println(offset)
		return nil
	},
}

// defaultConsoleTail is how many lines console read prints when no offset is given.
const defaultConsoleTail = 40

var consoleTail int

var consoleReadCmd = &cobra.Command{
	Use:   "read [offset]",
	Short: "Read log entries since an offset (from console mark), or the last lines",
	Long: `Reads Max.log entries.

  max9cli console read            the last 40 lines
  max9cli console read --tail 10  the last 10 lines
  max9cli console read 51234      every line since offset 51234 (from max9cli console mark)
  max9cli console read 51234 --tail 5  the last 5 lines since that offset`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runConsoleRead(os.Stdout, transport.DefaultLogPath(), args, consoleTail)
	},
}

// runConsoleRead prints entries since args[0] (all of them, or the last tail when tail > 0), or with
// no offset the last tail lines (defaultConsoleTail when tail is 0).
func runConsoleRead(w io.Writer, logPath string, args []string, tail int) error {
	if tail < 0 {
		return fmt.Errorf("--tail must be 0 or more, got %d", tail)
	}
	var offset int64
	if len(args) == 1 {
		var err error
		offset, err = strconv.ParseInt(args[0], 10, 64)
		if err != nil || offset < 0 {
			return fmt.Errorf("invalid offset: %s (use the number printed by max9cli console mark)", args[0])
		}
	} else if tail == 0 {
		tail = defaultConsoleTail
	}
	entries, readErr := transport.ConsoleReadSince(logPath, offset)
	if entries == nil && readErr != nil {
		return readErr
	}
	if tail > 0 && len(entries) > tail {
		entries = entries[len(entries)-tail:]
	}
	if flagJSON {
		if entries == nil {
			entries = []transport.ConsoleEntry{}
		}
		b, _ := json.MarshalIndent(entries, "", "  ")
		fmt.Fprintln(w, string(b))
		return readErr
	}
	for _, e := range entries {
		if e.Timestamp != "" {
			fmt.Fprintf(w, "[%s] %s\n", e.Timestamp, e.Text)
		} else {
			fmt.Fprintln(w, e.Text)
		}
	}
	return readErr
}

func init() {
	consoleCmd.AddCommand(consoleMarkCmd)
	consoleReadCmd.Flags().IntVar(&consoleTail, "tail", 0, "print only the last N lines (default 40 when no offset is given)")
	consoleCmd.AddCommand(consoleReadCmd)
	rootCmd.AddCommand(consoleCmd)
}
