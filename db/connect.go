package db

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const ExpectedSchemaVersion = 9

// DefaultDBPath returns the XDG-compliant default path.
func DefaultDBPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "max9cli", "max_knowledge.db")
}

// ResolveDBPath returns the DB path from flag, env, or default.
func ResolveDBPath(flagValue string) string {
	if flagValue != "" {
		return expandHome(flagValue)
	}
	if env := os.Getenv("MAX9CLI_DB"); env != "" {
		return expandHome(env)
	}
	return DefaultDBPath()
}

// OpenDB opens the database read-only and verifies schema version.
func OpenDB(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("database not found: %s\nRun: max9cli db install <path>", path)
	}

	// Build the URI so that ?, # and % in the path stay part of the file name.
	dsn := (&url.URL{Scheme: "file", OmitHost: true, Path: path, RawQuery: "mode=ro"}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if err := VerifySchema(db); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}

// VerifySchema checks that the schema version matches expected.
func VerifySchema(db *sql.DB) error {
	var version string
	err := db.QueryRow("SELECT value FROM metadata WHERE key = 'schema_version'").Scan(&version)
	if err != nil {
		return fmt.Errorf("cannot read schema version: %w", err)
	}
	if version != fmt.Sprintf("%d", ExpectedSchemaVersion) {
		return fmt.Errorf("schema version mismatch: expected %d, found %s\nRun: max9cli db install <path>", ExpectedSchemaVersion, version)
	}
	return nil
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[2:])
	}
	return path
}
