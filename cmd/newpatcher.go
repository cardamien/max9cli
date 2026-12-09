// cmd/newpatcher.go
package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// minPatcherBytes: Max opens a .maxpat shorter than 256 bytes in its text editor instead of as a patcher,
// whatever the JSON says (measured 2026-11-25, Max 9.2.1: 254 and 255 bytes opened as text, 256 to 258 as
// patchers; rules/setup-recovery.md). An empty patcher written by hand is usually under that.
const minPatcherBytes = 256

// newPatcherWait bounds the wait for the new window to show in lp.
var newPatcherWait = 10 * time.Second

var maxVersionRE = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)`)

// emptyPatcherJSON is an empty patcher in the layout Max itself saves (tab-indented, the standard header),
// so the file is well above minPatcherBytes and opens as a patcher.
func emptyPatcherJSON(major, minor, revision int) string {
	return fmt.Sprintf(`{
	"patcher" : 	{
		"fileversion" : 1,
		"appversion" : 		{
			"major" : %d,
			"minor" : %d,
			"revision" : %d,
			"architecture" : "x64",
			"modernui" : 1
		}
,
		"classnamespace" : "box",
		"rect" : [ 100.0, 100.0, 640.0, 480.0 ],
		"gridsize" : [ 15.0, 15.0 ],
		"boxes" : [  ],
		"lines" : [  ],
		"dependency_cache" : [  ],
		"autosave" : 0
	}

}
`, major, minor, revision)
}

// installedMaxTriple reads the installed Max version as major, minor, revision (9, 2, 0 when unreadable).
func installedMaxTriple() (int, int, int) {
	v, err := installedMaxVersion(truthApp())
	if err == nil {
		if m := maxVersionRE.FindStringSubmatch(v); m != nil {
			a, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			c, _ := strconv.Atoi(m[3])
			return a, b, c
		}
	}
	return 9, 2, 0
}

// openPatcherEntry returns the lp entry whose file is path, or nil.
func openPatcherEntry(path string) (map[string]any, error) {
	resp, err := sendPatch("list_open_patchers", nil)
	if err != nil {
		return nil, err
	}
	want := realPath(path)
	l, _ := resp.Result.([]any)
	for _, p := range l {
		m, _ := p.(map[string]any)
		if realPath(diskPath(fmt.Sprint(m["filepath"]))) == want {
			return m, nil
		}
	}
	return nil, nil
}

// realPath resolves symlinks (macOS reports /var/... as /private/var/...), falling back to the cleaned path.
func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

var newPatcherCmd = &cobra.Command{
	Use:     "new-patcher <path.maxpat>",
	Aliases: []string{"np"},
	Short:   "Write an empty patcher file, open it in Max in the background, and target it",
	Long: "Write an empty .maxpat at <path> in the layout Max saves (never under 256 bytes: Max opens a smaller\n" +
		".maxpat in its text editor), open it with open -g in the Max that serves the agent (/Applications/Max.app,\n" +
		"MAX9CLI_MAX_APP overrides), wait until lp lists it, then switch this session to it.\n" +
		"Refuses an existing file. --no-open only writes the file; --no-switch opens without changing the target.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		noOpen, _ := cmd.Flags().GetBool("no-open")
		noSwitch, _ := cmd.Flags().GetBool("no-switch")
		path, err := filepath.Abs(args[0])
		if err != nil {
			return err
		}
		if filepath.Ext(path) != ".maxpat" {
			return fmt.Errorf("refused: %s does not end in .maxpat", path)
		}
		body := emptyPatcherJSON(installedMaxTriple())
		if len(body) < minPatcherBytes {
			return fmt.Errorf("internal: empty patcher template is %d bytes, under %d", len(body), minPatcherBytes)
		}
		// O_EXCL: refuses any existing name, a dangling symlink included, without a check-then-write race.
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("refused: %s exists; open it with open -g -a %s, or pick another path", path, truthApp())
		}
		if err != nil {
			return err
		}
		_, err = f.WriteString(body)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		if noOpen {
			fmt.Printf("written: %s (%d bytes)\n", path, len(body))
			return nil
		}
		if out, err := exec.Command("open", "-g", "-a", truthApp(), path).CombinedOutput(); err != nil {
			return fmt.Errorf("written %s, but open failed: %v %s", path, err, strings.TrimSpace(string(out)))
		}
		deadline := time.Now().Add(newPatcherWait)
		var entry map[string]any
		for {
			entry, err = openPatcherEntry(path)
			if err != nil {
				return err
			}
			if entry != nil || time.Now().After(deadline) {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		if entry == nil {
			return fmt.Errorf("written and opened %s, but lp does not list it after %s: another Max may have taken the open (Live's bundled Max shares the bundle id; rules/setup-recovery.md)", path, newPatcherWait)
		}
		name := fmt.Sprint(entry["name"])
		if noSwitch {
			fmt.Printf("opened: %s (name %s)\n", path, name)
			return nil
		}
		resp, err := sendPatch("switch_to_patcher", map[string]any{"patcher_name": name})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	newPatcherCmd.Flags().Bool("no-open", false, "only write the file")
	newPatcherCmd.Flags().Bool("no-switch", false, "open the file but keep the session's target")
	rootCmd.AddCommand(newPatcherCmd)
}
