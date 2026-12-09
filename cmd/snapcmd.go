// cmd/snapcmd.go
package cmd

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

// Snapshots of the target patcher. Max's SnapshotAPI snapshots the patch that contains the calling
// script, so the agent (in bootstrap) could not reach the target (2026-11-10). Since 2026-11-27 the agent
// drops agent/m9helper.js into the target's top patcher for each call and removes it (snapshot_call).
// Snapshots hold the values of parameter-enabled objects (live.*, or @parameter_enable 1).

func snapshotCall(method string, args ...any) error {
	if args == nil {
		args = []any{}
	}
	resp, err := sendPatch("snapshot_call", map[string]any{"method": method, "args": args})
	if err != nil {
		return err
	}
	return printResponse(resp)
}

func slotArg(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("slot must be a whole number from 0: %q", s)
	}
	return n, nil
}

var snapCmd = &cobra.Command{
	Use:   "snap",
	Short: "Snapshots of the target patcher's parameter values (SnapshotAPI, through a helper in the target)",
}

var snapListCmd = &cobra.Command{
	Use:   "list",
	Short: "Number of snapshots in the target patcher",
	Args:  cobra.NoArgs,
	RunE:  func(cmd *cobra.Command, args []string) error { return snapshotCall("getnumsnapshots") },
}

var snapSaveCmd = &cobra.Command{
	Use:   "save",
	Short: "Add a snapshot of the current parameter values",
	Args:  cobra.NoArgs,
	RunE:  func(cmd *cobra.Command, args []string) error { return snapshotCall("addsnapshot") },
}

var snapRestoreCmd = &cobra.Command{
	Use:   "restore <slot>",
	Short: "Restore the parameter values of snapshot <slot> (from 0)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		n, err := slotArg(args[0])
		if err != nil {
			return err
		}
		return snapshotCall("restore", n)
	},
}

var snapDeleteCmd = &cobra.Command{
	Use:   "delete <slot>",
	Short: "Delete snapshot <slot>",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		n, err := slotArg(args[0])
		if err != nil {
			return err
		}
		return snapshotCall("deletesnapshot", n)
	},
}

var snapSetNameCmd = &cobra.Command{
	Use:   "setname <slot> <name>",
	Short: "Name snapshot <slot>",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		n, err := slotArg(args[0])
		if err != nil {
			return err
		}
		return snapshotCall("setsnapshotname", n, args[1])
	},
}

var snapCallCmd = &cobra.Command{
	Use:   "call <method> ['<json args array>']",
	Short: "Call any SnapshotAPI method (methods lists them)",
	Long: "Call a SnapshotAPI method in the target patcher, e.g.\n" +
		"  max9cli snap call methods\n  max9cli snap call getsnapshotname '[0]'\n  max9cli snap call movesnapshot '[0, 2]'",
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		var a []any
		if len(args) == 2 {
			if err := json.Unmarshal([]byte(args[1]), &a); err != nil {
				return fmt.Errorf("args must be a JSON array: %v", err)
			}
		}
		return snapshotCall(args[0], a...)
	},
}

func init() {
	snapCmd.AddCommand(snapListCmd, snapSaveCmd, snapRestoreCmd, snapDeleteCmd, snapSetNameCmd, snapCallCmd)
	rootCmd.AddCommand(snapCmd)
}
