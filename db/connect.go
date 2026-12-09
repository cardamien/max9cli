package db

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const ExpectedSchemaVersion = 9

// ErrNotFound matches (errors.Is) the error of a lookup that found no row; its message is unchanged.
var ErrNotFound = errors.New("not found")

type notFoundError struct{ msg string }

func (e notFoundError) Error() string        { return e.msg }
func (e notFoundError) Is(target error) bool { return target == ErrNotFound }

func notFound(format string, a ...any) error { return notFoundError{fmt.Sprintf(format, a...)} }

// DefaultDBPath returns $XDG_DATA_HOME/max9cli/max_knowledge.db, or ~/.local/share/max9cli/max_knowledge.db
// when XDG_DATA_HOME is unset or not absolute (the XDG rule).
func DefaultDBPath() string {
	if x := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "max9cli", "max_knowledge.db")
	}
	return legacyDBPath()
}

func legacyDBPath() string {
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
	// A database installed under ~/.local/share before XDG_DATA_HOME was set is still found.
	p := DefaultDBPath()
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		if _, err := os.Stat(legacyDBPath()); err == nil {
			return legacyDBPath()
		}
	}
	return p
}

// OpenDB opens the database read-only and verifies schema version.
func OpenDB(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("database not found: %s\nRun: max9cli db install <path>", path)
	} else if err != nil {
		return nil, fmt.Errorf("cannot read database %s: %w", path, err)
	}

	// Build the URI so that ?, # and % in the path stay part of the file name. busy_timeout: wait for a
	// db install that is writing the file instead of failing at once with SQLITE_BUSY.
	dsn := (&url.URL{Scheme: "file", OmitHost: true, Path: path, RawQuery: "mode=ro&_pragma=busy_timeout(5000)"}).String()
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
