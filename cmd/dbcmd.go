package cmd

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Cardamien/max9cli/db"
	"github.com/spf13/cobra"
	_ "modernc.org/sqlite"
)

var dbCmd = &cobra.Command{
	Use:   "db",
	Short: "Database management commands",
}

var dbInstallCmd = &cobra.Command{
	Use:   "install <path>",
	Short: "Install a knowledge database for CLI use",
	Long:  "Copy and verify a Max knowledge database to the default location.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		srcPath := args[0]

		// Validate source
		srcInfo, err := os.Stat(srcPath)
		if err != nil {
			return fmt.Errorf("source not found: %s", srcPath)
		}
		if !srcInfo.Mode().IsRegular() {
			return fmt.Errorf("source is not a file: %s", srcPath)
		}

		// Check schema version. A URI built field by field keeps ?, # and % in the path part of the name.
		srcDSN := (&url.URL{Scheme: "file", OmitHost: true, Path: srcPath, RawQuery: "mode=ro"}).String()
		srcDB, err := sql.Open("sqlite", srcDSN)
		if err != nil {
			return fmt.Errorf("cannot open source: %w", err)
		}
		var version string
		err = srcDB.QueryRow("SELECT value FROM metadata WHERE key = 'schema_version'").Scan(&version)
		srcDB.Close()
		if err != nil {
			return fmt.Errorf("cannot read schema version from source: %w", err)
		}
		fmt.Printf("Source schema version: %s\n", version)
		if version != strconv.Itoa(db.ExpectedSchemaVersion) {
			// installing it would make every lookup fail with "schema version mismatch"
			return fmt.Errorf("source schema version %s, this max9cli needs %d; not installed", version, db.ExpectedSchemaVersion)
		}

		// SHA-256 of source
		srcHash, err := fileHash(srcPath)
		if err != nil {
			return fmt.Errorf("cannot hash source: %w", err)
		}

		// Create target directory
		destPath := db.DefaultDBPath()
		destDir := filepath.Dir(destPath)
		if err := os.MkdirAll(destDir, 0700); err != nil {
			return fmt.Errorf("cannot create directory: %w", err)
		}

		// Copy to a temp file of its own (two installs at once no longer share one name) + atomic rename
		tmp, err := os.CreateTemp(destDir, filepath.Base(destPath)+".*.tmp")
		if err != nil {
			return fmt.Errorf("cannot create temp file: %w", err)
		}
		tmpPath := tmp.Name()
		tmp.Close()
		if err := copyFile(srcPath, tmpPath); err != nil {
			os.Remove(tmpPath)
			return fmt.Errorf("copy failed: %w", err)
		}

		// Set permissions
		if err := os.Chmod(tmpPath, 0644); err != nil {
			os.Remove(tmpPath)
			return fmt.Errorf("chmod failed: %w", err)
		}

		// Verify hash
		dstHash, err := fileHash(tmpPath)
		if err != nil {
			os.Remove(tmpPath)
			return fmt.Errorf("cannot verify copy: %w", err)
		}
		if srcHash != dstHash {
			os.Remove(tmpPath)
			return fmt.Errorf("hash mismatch after copy")
		}

		// Atomic rename
		if err := os.Rename(tmpPath, destPath); err != nil {
			os.Remove(tmpPath)
			return fmt.Errorf("rename failed: %w", err)
		}

		fmt.Printf("Installed: %s\n", destPath)
		fmt.Printf("Size: %.1f MB\n", float64(srcInfo.Size())/(1024*1024))
		fmt.Printf("SHA-256: %s\n", srcHash)
		return nil
	},
}

var dbVerifyCmd = &cobra.Command{
	Use:   "verify",
	Short: "Verify the installed database",
	RunE: func(cmd *cobra.Command, args []string) error {
		path := db.ResolveDBPath(flagDB)

		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("database not found: %s", path)
		}
		fmt.Printf("Path: %s\n", path)
		fmt.Printf("Size: %.1f MB\n", float64(info.Size())/(1024*1024))

		// Check permissions
		mode := info.Mode().Perm()
		fmt.Printf("Permissions: %o\n", mode)

		conn, err := db.OpenDB(path)
		if err != nil {
			return err
		}
		defer conn.Close()

		var version, buildDate string
		conn.QueryRow("SELECT value FROM metadata WHERE key = 'schema_version'").Scan(&version)
		conn.QueryRow("SELECT value FROM metadata WHERE key = 'build_date'").Scan(&buildDate)

		fmt.Printf("Schema version: %s (expected: %d)\n", version, db.ExpectedSchemaVersion)
		fmt.Printf("Build date: %s\n", buildDate)
		// The schema version alone is read from one table: damage anywhere else passed as OK and showed
		// only when a lookup failed. integrity_check reads every page.
		problems, err := integrityProblems(conn)
		if err != nil {
			return fmt.Errorf("database is damaged: integrity check failed: %w\nRun: max9cli db install <path>", err)
		}
		if len(problems) > 0 {
			return fmt.Errorf("database is damaged: %s\nRun: max9cli db install <path>", strings.Join(problems, "; "))
		}
		fmt.Println("Integrity: ok")
		fmt.Println("Status: OK")
		return nil
	},
}

// integrityProblems runs SQLite's integrity_check and returns what it reports, nothing for a sound file.
func integrityProblems(conn *sql.DB) ([]string, error) {
	rows, err := conn.Query("PRAGMA integrity_check(10)")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var problems []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		if line != "ok" {
			problems = append(problems, line)
		}
	}
	return problems, rows.Err()
}

var dbStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show database status and statistics",
	RunE: func(cmd *cobra.Command, args []string) error {
		path := db.ResolveDBPath(flagDB)
		conn, err := db.OpenDB(path)
		if err != nil {
			return err
		}
		defer conn.Close()

		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("database %s: %w", path, err)
		}

		var version, buildDate string
		conn.QueryRow("SELECT value FROM metadata WHERE key = 'schema_version'").Scan(&version)
		conn.QueryRow("SELECT value FROM metadata WHERE key = 'build_date'").Scan(&buildDate)

		fmt.Printf("Path: %s\n", path)
		fmt.Printf("Size: %.1f MB\n", float64(info.Size())/(1024*1024))
		fmt.Printf("Schema: %s | Built: %s\n\n", version, buildDate)

		// Table counts
		tables := []struct {
			name  string
			label string
		}{
			{"objects", "Objects"},
			{"articles", "Articles"},
			{"tutorials", "Tutorials"},
			{"help_patches", "Help tabs"},
			{"help_comments", "Help comments"},
			{"js_api_classes", "JS API classes"},
			{"lom_classes", "LOM classes"},
		}

		for _, t := range tables {
			var count int
			err := conn.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s", t.name)).Scan(&count)
			if err != nil {
				fmt.Printf("  %-20s (not available)\n", t.label)
			} else {
				fmt.Printf("  %-20s %d\n", t.label, count)
			}
		}

		return nil
	},
}

func init() {
	dbCmd.AddCommand(dbInstallCmd)
	dbCmd.AddCommand(dbVerifyCmd)
	dbCmd.AddCommand(dbStatusCmd)
	rootCmd.AddCommand(dbCmd)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close() // a write that fails at close (disk full) must not install a short file
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
