package cmd

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Cardamien/max9cli/db"
	"github.com/spf13/cobra"
)

const CLIVersion = "0.12.0"

// defaultMaxApp is the Max bundle whose version the database should match.
// MAX9CLI_MAX_APP overrides it.
const defaultMaxApp = "/Applications/Max.app"

var plistVersionRE = regexp.MustCompile(`<key>CFBundleShortVersionString</key>\s*<string>([^<]*)</string>`)

// installedMaxVersion reads CFBundleShortVersionString from the Max bundle's
// Info.plist (XML directly; binary plists through /usr/bin/plutil).
func installedMaxVersion(app string) (string, error) {
	plist := filepath.Join(app, "Contents", "Info.plist")
	data, err := os.ReadFile(plist)
	if err != nil {
		return "", err
	}
	if m := plistVersionRE.FindSubmatch(data); m != nil {
		return strings.TrimSpace(string(m[1])), nil
	}
	if bytes.HasPrefix(data, []byte("bplist")) {
		out, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleShortVersionString", "raw", plist).Output()
		if err != nil {
			return "", fmt.Errorf("plutil: %w", err)
		}
		return strings.TrimSpace(string(out)), nil
	}
	return "", fmt.Errorf("no CFBundleShortVersionString in %s", plist)
}

// dbVersionStatus compares the Max version the database was built from with the
// installed Max. It returns the report lines and whether the two match.
func dbVersionStatus(app, dbPath string) ([]string, bool) {
	var lines []string
	installed, ierr := installedMaxVersion(app)
	if ierr != nil {
		lines = append(lines, fmt.Sprintf("Max installed: unknown (%v)", ierr))
	} else {
		lines = append(lines, fmt.Sprintf("Max installed: %s (%s)", installed, app))
	}
	conn, err := db.OpenDB(dbPath)
	if err != nil {
		return append(lines, fmt.Sprintf("Database: unavailable (%v)", firstLine(err.Error()))), false
	}
	defer conn.Close()
	var built, date string
	conn.QueryRow("SELECT value FROM metadata WHERE key = 'max_version'").Scan(&built)
	conn.QueryRow("SELECT value FROM metadata WHERE key = 'build_date'").Scan(&date)
	lines = append(lines, fmt.Sprintf("Database: built from Max %s on %s (%s)", built, date, dbPath))
	if ierr != nil {
		return append(lines, "Database status: UNKNOWN (installed Max version unreadable)"), false
	}
	if built != installed {
		return append(lines, fmt.Sprintf("Database status: STALE (built from %s, installed %s); rebuild it: dbbuild/README.md", built, installed)), false
	}
	return append(lines, "Database status: OK (matches installed Max)"), true
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Show the CLI build, the running agent, and the database against the installed Max",
	Long: "Print the CLI version and the git commit it was built from, the fingerprint of agent/dispatcher.js and of the\n" +
		"agent running in Max (asked with a 2 s timeout; --offline skips it), and compare the Max version the knowledge\n" +
		"database was built from with the installed Max. --check exits 1 when the database is stale or the running agent differs.",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Printf("max9cli %s, build %s\n", CLIVersion, cliBuild())
		agentOK := true
		if off, _ := cmd.Flags().GetBool("offline"); !off {
			var al []string
			al, agentOK = agentVersionLines()
			for _, l := range al {
				fmt.Println(l)
			}
		}
		fmt.Printf("Expected schema version: %d\n", db.ExpectedSchemaVersion)
		app := os.Getenv("MAX9CLI_MAX_APP")
		if app == "" {
			app = defaultMaxApp
		}
		lines, ok := dbVersionStatus(app, db.ResolveDBPath(flagDB))
		for _, l := range lines {
			fmt.Println(l)
		}
		// --check promises exit 1; a plain error exited 2, the code for a failed call
		if check, _ := cmd.Flags().GetBool("check"); check && !ok {
			return &exitCodeError{code: 1, msg: "knowledge database does not match the installed Max"}
		}
		if check, _ := cmd.Flags().GetBool("check"); check && !agentOK {
			return &exitCodeError{code: 1, msg: "the running agent does not match agent/dispatcher.js"}
		}
		return nil
	},
}

func init() {
	versionCmd.Flags().Bool("check", false, "exit 1 when the database does not match the installed Max, or the running agent differs from its source")
	versionCmd.Flags().Bool("offline", false, "do not contact the running agent")
	rootCmd.AddCommand(versionCmd)
}
