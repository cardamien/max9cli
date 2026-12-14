package db

import (
	"database/sql"
	"testing"
)

func TestLookupObject_Found(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	results, err := LookupObject(conn, "cycle~", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Module != "msp" {
		t.Errorf("expected module msp, got %s", results[0].Module)
	}
}

func TestLookupObject_MultiModule(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	results, err := LookupObject(conn, "delay", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results (max + gen-dsp), got %d", len(results))
	}
}

func TestLookupObject_ModuleFilter(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	results, err := LookupObject(conn, "delay", "gen-dsp")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Digest != "Sample delay" {
		t.Errorf("expected gen-dsp delay, got %s", results[0].Digest)
	}
}

func TestLookupObject_NotFound(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	results, err := LookupObject(conn, "nonexistent~", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected 0 results, got %d", len(results))
	}
}

func TestSearchObjects(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	resp, err := SearchObjects(conn, "oscillator", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) == 0 {
		t.Fatal("expected results for 'oscillator'")
	}
}

func TestListObjects_ByModule(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	resp, err := ListObjects(conn, "msp", "", "", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) != 1 {
		t.Fatalf("expected 1 msp object, got %d", len(resp.Results))
	}
}

func TestListObjects_ByPrefix(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	resp, err := ListObjects(conn, "", "live.", "", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) != 1 {
		t.Fatalf("expected 1 live.* object, got %d", len(resp.Results))
	}
}

// F-20: the --prefix filter is a literal name prefix; LIKE's % and _ are not wildcards in it.
func TestListObjects_PrefixIsLiteral(t *testing.T) {
	dbPath := seedTestDB(t, func(w *sql.DB) {
		w.Exec(`INSERT INTO objects (name, module, digest) VALUES ('%', 'max', 'Modulo'), ('a_b', 'max', 'Underscore'), ('axb', 'max', 'No underscore'), ('c\d', 'max', 'Backslash')`)
	})
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	for prefix, want := range map[string]int{
		"cyc":   1, // cycle~
		"CYC":   1, // LIKE ignores ASCII case, as before
		"zzz":   0,
		"%":     1, // the object named %, not every object
		"_ycle": 0,
		"a_":    1, // a_b, not axb
		`c\`:    1, // c\d
	} {
		resp, err := ListObjects(conn, "", prefix, "", 20)
		if err != nil {
			t.Fatalf("prefix %q: %v", prefix, err)
		}
		if len(resp.Results) != want || resp.Total != want {
			t.Errorf("prefix %q: %d result(s), total %d, want %d", prefix, len(resp.Results), resp.Total, want)
		}
	}
}
