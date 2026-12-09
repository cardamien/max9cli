package db

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenDB_ValidDB(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, err := OpenDB(dbPath)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	defer conn.Close()
}

func TestOpenDB_MissingFile(t *testing.T) {
	_, err := OpenDB("/nonexistent/path.db")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestOpenDB_WrongSchemaVersion(t *testing.T) {
	dbPath := seedTestDB(t, withSchemaVersion(99))
	_, err := OpenDB(dbPath)
	if err == nil {
		t.Fatal("expected error for wrong schema version")
	}
}

func TestVerifySchema_Valid(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()
	err := VerifySchema(conn)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

// A path with URI characters (?, #, %, space) opens the file it names, read-only.
func TestOpenDB_PathWithURICharacters(t *testing.T) {
	src := seedTestDB(t)
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "a b%20c#d?e")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "x?mode=rwc.db")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	conn, err := OpenDB(path)
	if err != nil {
		t.Fatalf("OpenDB(%q): %v", path, err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`CREATE TABLE t (x)`); err == nil {
		t.Fatal("write succeeded; the database must open read-only")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("folder holds %d entries, want only the database (no file created from a cut-off path)", len(entries))
	}
}
