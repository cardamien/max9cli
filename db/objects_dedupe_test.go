package db

import (
	"database/sql"
	"testing"

	"github.com/Cardamien/max9cli/internal"
)

// The 9.1.3 DB held each web_objects row twice (module "MSP" and "msp"); a join
// on LOWER(module) then returned every object twice.
func TestLookupObject_DuplicateWebRowsGiveOneResult(t *testing.T) {
	dbPath := seedTestDB(t)
	w, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Exec(`INSERT INTO web_objects (name, module, description, output_description, source_url) VALUES ('cycle~', 'msp', 'lower-case copy', '', 'https://example.invalid/cycle~')`); err != nil {
		t.Fatal(err)
	}
	w.Close()

	conn, _ := OpenDB(dbPath)
	defer conn.Close()
	results, err := LookupObject(conn, "cycle~", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result with duplicate web rows, got %d", len(results))
	}
	if results[0].WebDescription != "lower-case copy" {
		t.Errorf("the exact-case web row should win, got %q", results[0].WebDescription)
	}
}

func TestSplitRNBO(t *testing.T) {
	in := []internal.ObjectResult{{Name: "cycle~", Module: "msp"}, {Name: "cycle~", Module: "rnbo"}, {Name: "x", Module: "rnbo-max"}}
	kept, hidden := SplitRNBO(in)
	if len(kept) != 1 || kept[0].Module != "msp" {
		t.Fatalf("kept = %+v", kept)
	}
	if len(hidden) != 2 || hidden[0] != "rnbo" || hidden[1] != "rnbo-max" {
		t.Fatalf("hidden = %v", hidden)
	}
}
