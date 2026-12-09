package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

// probeHealth is replaced in tests.
var probeHealth = transport.ProbeHealth

var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "Ask the agent's socket server whether Max is responsive (no Max main thread needed)",
	Long: `Asks max9cli.server for its own state on a connection of its own. It answers even while Max's main
thread is busy, so it tells a busy Max from a dead agent.

Exit 0: the server is up and Max's main thread answered within 100 ms.
Exit 1: the server is up but Max is busy (requests wait in its queue).
Exit 2: no server answers, or the agent has no health action (reopen bootstrap).`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runHealth(os.Stdout, socketPath())
	},
}

func runHealth(w io.Writer, path string) error {
	h, err := probeHealth(path, transport.HealthTimeout)
	if errors.Is(err, transport.ErrNoHealth) {
		return &exitCodeError{code: 2, msg: "the agent answers but has no health action; " +
			"reopen bootstrap to load the current agent (rules/setup-recovery.md)"}
	}
	if err != nil {
		return &exitCodeError{code: 2, msg: fmt.Sprintf("no socket server answers at %s (%v); reopen bootstrap (rules/setup-recovery.md)", path, err)}
	}
	if flagJSON {
		data, _ := json.MarshalIndent(h, "", "  ")
		fmt.Fprintln(w, string(data))
	} else {
		state := "responsive"
		if !h.MainResponsive {
			state = fmt.Sprintf("BUSY (main thread last ran %.1f s ago)", h.MainLastSeenMs/1000)
			if h.MainLastSeenMs < 0 { // the server's "never since start" value
				state = fmt.Sprintf("BUSY (main thread has not run since the server started, up %.0f s)", h.UptimeS)
			}
		}
		fmt.Fprintf(w, "server: %s %s, up %.0f s\n", h.Server, h.Version, h.UptimeS)
		fmt.Fprintf(w, "max: %s\n", state)
		fmt.Fprintf(w, "queued: %d, pending: %d\n", h.Queued, len(h.Pending))
		for _, p := range h.Pending {
			fmt.Fprintf(w, "  %s  %.1f s\n", p.ID, p.AgeMs/1000)
		}
	}
	if !h.MainResponsive {
		return &exitCodeError{code: 1, msg: "Max is busy"}
	}
	return nil
}

func init() {
	rootCmd.AddCommand(healthCmd)
}
