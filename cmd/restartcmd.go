// cmd/restartcmd.go
package cmd

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// Replaced in tests.
var (
	maxRunning  = func() bool { return exec.Command("pgrep", "-x", "Max").Run() == nil }
	openMaxFile = func(app, path string) error {
		out, err := exec.Command("open", "-g", "-a", app, path).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%v %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	restartQuitWait   = 30 * time.Second
	restartLaunchWait = 60 * time.Second
	restartPoll       = 250 * time.Millisecond
)

var restartForce bool

var restartCmd = &cobra.Command{
	Use:   "restart",
	Short: "Quit and relaunch Max with bootstrap, refused while another patcher is open",
	Long: `Quits Max cleanly and reopens agent/bootstrap.maxpat in the background, then waits until the agent answers.

Max is shared by every session: a quit drops every session's target and runtime state. restart is refused
(exit 2) while any patcher other than bootstrap is open; close your own with clp first. --force skips that
check. It never force-quits: if Max does not exit within 30 s (a Save dialog, a hung Max), it stops (exit 1)
and leaves Max as it is.

Restart only when nothing else works: a rebuilt external under the same class name, or a long open-and-close
loop of v8 patches (memory is not returned). Test a rebuilt external under a new class name instead.
Sample rate, v8 edits and a re-embedded agent need no restart
(knowledge/workflow/testing/when-max-or-live-really-needs-a-restart.md).`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runRestart(os.Stdout, restartForce)
	},
}

// restartBlockers names every open patcher a quit would close, apart from bootstrap and Max's own
// internal window (listed as "(unnamed)" with no file).
func restartBlockers(list []any) []string {
	var out []string
	for _, p := range list {
		m, _ := p.(map[string]any)
		name := fmt.Sprint(m["name"])
		if name == "bootstrap" || (name == "(unnamed)" && fmt.Sprint(m["filepath"]) == "(unsaved)") {
			continue
		}
		out = append(out, fmt.Sprintf("%s (%v)", name, m["filepath"]))
	}
	return out
}

func waitUntil(limit time.Duration, ok func() bool) bool {
	deadline := time.Now().Add(limit)
	for !ok() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(restartPoll)
	}
	return true
}

func runRestart(w io.Writer, force bool) error {
	bootstrap := filepath.Join(filepath.Dir(socketPath()), "agent", "bootstrap.maxpat")
	if _, err := os.Stat(bootstrap); err != nil {
		return &exitCodeError{code: 2, msg: fmt.Sprintf("refused: no bootstrap at %s (the socket is not beside the max9cli folder)", bootstrap)}
	}
	autoConsole.off = true // a relaunch fills the console with Max's own start-up lines, none caused by this command
	start := time.Now()
	if maxRunning() {
		resp, err := sendPatch("list_open_patchers", nil)
		if err != nil {
			return &exitCodeError{code: 1, msg: fmt.Sprintf("Max runs but the agent does not answer (%v); see rules/setup-recovery.md", err)}
		}
		l, _ := resp.Result.([]any)
		if b := restartBlockers(l); len(b) > 0 && !force {
			return &exitCodeError{code: 2, msg: "refused: other patchers are open, and a quit would close them for every session:\n  " +
				strings.Join(b, "\n  ") + "\nclose your own with clp; ask before --force"}
		}
		qr, err := sendPatch("max_message", map[string]any{"message": "quit"})
		if err != nil && maxRunning() {
			return &exitCodeError{code: 1, msg: fmt.Sprintf("quit not sent: %v", err)}
		}
		if err == nil && qr != nil && !qr.Success { // a refused quit waited 30 s, then blamed a hung Max
			return &exitCodeError{code: 1, msg: fmt.Sprintf("the agent refused quit: %v", qr.Errors)}
		}
		if !waitUntil(restartQuitWait, func() bool { return !maxRunning() }) {
			return &exitCodeError{code: 1, msg: "Max did not quit within 30 s (a Save dialog or a hung Max); left as it is, see rules/setup-recovery.md"}
		}
	}
	quit := time.Since(start)
	if err := openMaxFile(truthApp(), bootstrap); err != nil {
		return &exitCodeError{code: 1, msg: fmt.Sprintf("relaunch failed: %v", err)}
	}
	answered := func() bool { r, err := sendPatch("list_open_patchers", nil); return err == nil && r.Success }
	if !waitUntil(restartLaunchWait, answered) {
		return &exitCodeError{code: 1, msg: "Max relaunched but the agent did not answer within 60 s; see rules/setup-recovery.md"}
	}
	fmt.Fprintf(w, "restarted: quit %.1f s, relaunch to agent %.1f s\n", quit.Seconds(), (time.Since(start) - quit).Seconds())
	return nil
}

func init() {
	restartCmd.Flags().BoolVar(&restartForce, "force", false, "restart even while other patchers are open")
	rootCmd.AddCommand(restartCmd)
}
