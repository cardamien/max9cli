// cmd/patchercmd.go
package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var patcherCmd = &cobra.Command{
	Use:   "patch",
	Short: "Patcher operations",
}

// saveWaitTimeout bounds the wait for the saved file to change on disk.
var saveWaitTimeout = 10 * time.Second

// diskPath turns Max's "Macintosh HD:/Users/..." form into a POSIX path.
func diskPath(maxPath string) string {
	if i := strings.Index(maxPath, ":/"); i >= 0 {
		return maxPath[i+1:]
	}
	return maxPath
}

// fileSnap is a file's state before a save. Written means its content or modification time changed
// (an unchanged patcher is rewritten with the same bytes, so md5 alone would never change); with no
// snapshot, a modification time at or after start counts as written.
type fileSnap struct {
	path  string
	ok    bool
	sum   string
	mod   time.Time
	start time.Time
}

func takeFileSnap(p string) fileSnap {
	s := fileSnap{path: p, start: time.Now().Truncate(time.Second)}
	if st, err := os.Stat(p); err == nil {
		s.sum, _ = fileMD5(p)
		s.mod, s.ok = st.ModTime(), true
	}
	return s
}

// waitFileWritten polls fp until it differs from before, for at most saveWaitTimeout.
func waitFileWritten(fp string, before fileSnap) bool {
	if before.start.IsZero() {
		before.start = time.Now().Truncate(time.Second)
	}
	deadline := time.Now().Add(saveWaitTimeout)
	for {
		if st, err := os.Stat(fp); err == nil {
			if before.ok {
				// Max may be rewriting the file: an unreadable file is not yet a changed one
				if sum, err := fileMD5(fp); err == nil && (sum != before.sum || !st.ModTime().Equal(before.mod)) {
					return true
				}
			} else if !st.ModTime().Before(before.start) {
				return true
			}
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// currentPatcherFile returns the file of the session's current top-level patcher as lp reports it
// ("(unsaved)" when it has none), or "" when the current patcher is not a window (a subpatcher).
func currentPatcherFile() (string, error) {
	resp, err := sendPatch("list_open_patchers", nil)
	if err != nil {
		return "", err
	}
	l, _ := resp.Result.([]any)
	for _, p := range l {
		m, _ := p.(map[string]any)
		if cur, _ := m["is_current"].(bool); cur {
			return fmt.Sprint(m["filepath"]), nil
		}
	}
	return "", nil
}

var patchSaveCmd = &cobra.Command{
	Use:   "save [filepath]",
	Short: "Save the current patcher to its file and wait until the file is written",
	Long: "Save the current patcher to its own file. The agent sends Max's write and answers at once, so this waits\n" +
		"(up to 10 s) until the file on disk has changed before reporting saved: true; --no-wait skips that.\n" +
		"Refused: a patcher with no file (Max would open a blocking Save panel) and a filepath other than the\n" +
		"patcher's own (the agent cannot save-as). For a new patch, create a file-backed one with max9cli np <path>.maxpat.",
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		noWait, _ := cmd.Flags().GetBool("no-wait")
		cur, err := currentPatcherFile()
		if err != nil {
			return err
		}
		if cur == "(unsaved)" {
			return fmt.Errorf("refused: the current patcher has no file, and saving it would open a blocking Save panel; create a file-backed patcher with max9cli np <path>.maxpat and build there")
		}
		// A relative path names a file under the working directory, as everywhere else in the CLI.
		argAbs := ""
		if len(args) > 0 {
			argAbs, _ = filepath.Abs(args[0])
		}
		if len(args) > 0 && (cur == "" || filepath.Clean(diskPath(cur)) != argAbs) {
			return fmt.Errorf("refused: patch save cannot save-as (the agent ignores the path and writes the patcher's own file, %s); copy the file on disk instead", cur)
		}
		// Snapshot the file before the save (see fileSnap).
		before := fileSnap{start: time.Now().Truncate(time.Second)}
		if cur != "" {
			before = takeFileSnap(diskPath(cur))
		}
		resp, err := sendPatch("patcher_save", map[string]any{})
		if err != nil {
			return err
		}
		res, _ := resp.Result.(map[string]any)
		if resp.Success && fmt.Sprint(res["saved"]) == "dialog" {
			resp.Success = false
			resp.Errors = append(resp.Errors, "Max opened a Save dialog: the patcher has no file")
		}
		if resp.Success && !noWait {
			fp, _ := res["filepath"].(string) // fmt.Sprint(nil) waited 10 s on a file named "<nil>"
			if fp == "" {
				fp = cur
			}
			fp = diskPath(fp)
			if !waitFileWritten(fp, before) {
				return fmt.Errorf("save sent, but %s did not change within %s", fp, saveWaitTimeout)
			}
		}
		return printResponse(resp)
	},
}

var patchSaveVoiceCmd = &cobra.Command{
	Use:   "save-voice",
	Short: "Save the entered poly~ / pfft~ voice to its file; Max reloads every voice from it",
	Long: "After es <poly~ or pfft~ varname> and edits, save the voice patcher to its own .maxpat. Max reloads every\n" +
		"voice from that file, so the edit lasts and reaches all voices. Refused outside a poly~ / pfft~ and for a\n" +
		"voice with no file. Waits (up to 10 s) until the file changes.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Snapshot the voice file before sending: Max may finish writing before the reply arrives.
		before := fileSnap{start: time.Now().Truncate(time.Second)}
		if pr, err := sendPatch("get_patcher_property", map[string]any{"property": "filepath"}); err == nil && pr.Success {
			if m, _ := pr.Result.(map[string]any); m != nil {
				if fp, _ := m["value"].(string); fp != "" {
					before = takeFileSnap(diskPath(fp))
				}
			}
		}
		resp, err := sendPatch("save_voice", nil)
		if err != nil {
			return err
		}
		res, _ := resp.Result.(map[string]any)
		if fpv, _ := res["filepath"].(string); resp.Success && (fpv != "" || before.path != "") {
			fp := before.path
			if fpv != "" {
				fp = diskPath(fpv)
			}
			if before.path != fp {
				before = fileSnap{start: before.start}
			}
			if !waitFileWritten(fp, before) {
				return fmt.Errorf("save_voice sent, but %s did not change within %s", fp, saveWaitTimeout)
			}
		}
		return printResponse(resp)
	},
}

var patchCleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Mark patcher as not dirty",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("patcher_clean", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var patchDirtyCmd = &cobra.Command{
	Use:   "dirty",
	Short: "Check if patcher has unsaved changes",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_patch_dirty", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var patchLockCmd = &cobra.Command{
	Use:   "lock",
	Short: "Lock the patcher",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("set_patch_lock_state", map[string]any{"locked": true})
		if err != nil {
			return err
		}
		if !flagJSON && resp.Success {
			fmt.Println("locked")
			return nil
		}
		return printResponse(resp)
	},
}

var patchUnlockCmd = &cobra.Command{
	Use:   "unlock",
	Short: "Unlock the patcher",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("set_patch_lock_state", map[string]any{"locked": false})
		if err != nil {
			return err
		}
		if !flagJSON && resp.Success {
			fmt.Println("unlocked")
			return nil
		}
		return printResponse(resp)
	},
}

var patchLockedCmd = &cobra.Command{
	Use:   "locked",
	Short: "Check lock state",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_patch_lock_state", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var findCmd = &cobra.Command{
	Use:   "find <query>",
	Short: "Deep recursive search in patcher",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		by := "text" // default
		if v, _ := cmd.Flags().GetBool("class"); v {
			by = "class"
		} else if v, _ := cmd.Flags().GetBool("varname"); v {
			by = "varname"
		}
		resp, err := sendPatch("patcher_find", map[string]any{
			"query": args[0], "by": by,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var hcoCmd = &cobra.Command{
	Use:   "hco <src> <outlet> <dst> <inlet>",
	Short: "Create hidden patchcord",
	Args:  cobra.MatchAll(cobra.ExactArgs(4), portArgs(1, 3)),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("hiddenconnect", map[string]any{
			"src_varname": args[0],
			"outlet_idx":  parseInt(args[1]),
			"dst_varname": args[2],
			"inlet_idx":   parseInt(args[3]),
		})
		if err != nil {
			return err
		}
		if !flagJSON && resp.Success {
			fmt.Printf("%s.%s -> %s.%s (hidden)\n", args[0], args[1], args[2], args[3])
			return nil
		}
		return printResponse(resp)
	},
}

var patchSetAttrCmd = &cobra.Command{
	Use:     "set-attr <attr> <value>",
	Aliases: []string{"psa"},
	Short:   "Set a patcher attribute (e.g. openinpresentation, gridsize)",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		value := strings.Join(args[1:], " ")
		resp, err := sendPatch("patcher_setattr", map[string]any{
			"attr_name":  args[0],
			"attr_value": value,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var patchGetAttrCmd = &cobra.Command{
	Use:     "get-attr <attr>",
	Aliases: []string{"pga"},
	Short:   "Get a patcher attribute value",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("patcher_getattr", map[string]any{
			"attr_name": args[0],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var patchGetAttrNamesCmd = &cobra.Command{
	Use:   "attr-names",
	Short: "List all patcher attribute names",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("patcher_getattrnames", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	findCmd.Flags().Bool("class", false, "search by maxclass")
	findCmd.Flags().Bool("varname", false, "search by varname")

	patchSaveCmd.Flags().Bool("no-wait", false, "do not wait for the file on disk to change")
	patcherCmd.AddCommand(patchSaveCmd)
	patcherCmd.AddCommand(patchSaveVoiceCmd)
	patcherCmd.AddCommand(patchCleanCmd)
	patcherCmd.AddCommand(patchDirtyCmd)
	patcherCmd.AddCommand(patchLockCmd)
	patcherCmd.AddCommand(patchUnlockCmd)
	patcherCmd.AddCommand(patchLockedCmd)
	patcherCmd.AddCommand(patchSetAttrCmd)
	patcherCmd.AddCommand(patchGetAttrCmd)
	patcherCmd.AddCommand(patchGetAttrNamesCmd)
	rootCmd.AddCommand(patcherCmd)
	rootCmd.AddCommand(findCmd)
	rootCmd.AddCommand(hcoCmd)
}
