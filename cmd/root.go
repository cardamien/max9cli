package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/spf13/cobra"
)

var (
	flagDB      string
	flagBrief   bool
	flagFull    bool
	flagJSON    bool
	flagLimit   int
	flagSocket  string
	flagSession string
)

var rootCmd = &cobra.Command{
	Use:   "max9cli",
	Short: "Drive a running Max 9 and query the Max knowledge database",
	Long: `max9cli builds, edits and inspects patches in a running Max 9 through the agent's socket, reads the
Max console, and queries a local database of Max objects, help patches and guides.
Output is short plain text by default (--json for machines). Help for one command:
max9cli <command> --help, or max9cli help <command>.`,
}

func Execute() {
	// Errors and usage are printed here, once: cobra's default printed the error twice and dumped the
	// whole usage text on every runtime failure (252 calls in recorded agent sessions).
	rootCmd.SilenceErrors = true
	rootCmd.SilenceUsage = true
	setupGroups()
	cmd, err := rootCmd.ExecuteC()
	if err == nil {
		err = finishConsoleCheck(os.Stderr)
	}
	if err != nil {
		resetConsoleCheck()
		reportError(os.Stderr, cmd, err)
		var ec *exitCodeError
		if errors.As(err, &ec) {
			os.Exit(ec.code)
		}
		os.Exit(2)
	}
}

// usageErrRE matches errors about how a command was called (not about what it did).
var usageErrRE = regexp.MustCompile(`arg\(s\)|unknown flag|unknown shorthand|flag needs an argument|unknown command|invalid argument|bad flag syntax`)

// reportError prints the error, plus one usage line when the call itself was malformed.
func reportError(w io.Writer, cmd *cobra.Command, err error) {
	fmt.Fprintf(w, "Error: %v\n", err)
	if cmd != nil && usageErrRE.MatchString(err.Error()) {
		fmt.Fprintf(w, "Usage: %s  (%s --help for flags)\n", cmd.UseLine(), cmd.CommandPath())
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&flagDB, "db", "", "database path (default: ~/.local/share/max9cli/max_knowledge.db)")
	rootCmd.PersistentFlags().BoolVar(&flagBrief, "brief", false, "minimal output (doc: inlets, outlets, arguments only)")
	rootCmd.PersistentFlags().BoolVar(&flagFull, "full", false, "complete reference output")
	rootCmd.PersistentFlags().BoolVar(&flagJSON, "json", false, "JSON output")
	rootCmd.PersistentFlags().IntVar(&flagLimit, "limit", 20, "max results for search/list commands")
	rootCmd.PersistentFlags().StringVar(&flagSocket, "socket", "", "UDS socket path (default: next to binary or ~/.max9cli/max.sock, env: MAX9CLI_SOCKET)")
	rootCmd.PersistentFlags().BoolVar(&flagNoConsoleCheck, "no-console-check", false, "do not read the Max console after a changing command (env: MAX9CLI_CONSOLE_CHECK=0)")
	rootCmd.PersistentFlags().StringVar(&flagSession, "session", "", "session ID override")
}

// outputMode returns "brief", "full", or "json" based on flags.
// --json takes precedence over --full, --brief is default.
func outputMode() string {
	if flagJSON {
		return "json"
	}
	if flagFull {
		return "full"
	}
	return "brief"
}
