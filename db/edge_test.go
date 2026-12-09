package db

import (
	"testing"
)

func TestSearchObjects_TildeQuery(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	// cycle~ should be searchable via FTS with tilde
	resp, err := SearchObjects(conn, "cycle~", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) == 0 {
		t.Fatal("expected results for 'cycle~'")
	}
}

func TestSearchObjects_EmptyResults(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	resp, err := SearchObjects(conn, "quantumcomputing", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) != 0 {
		t.Errorf("expected 0 results, got %d", len(resp.Results))
	}
}

func TestListObjects_NoFilters(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	_, err := ListObjects(conn, "", "", "", 20)
	if err == nil {
		t.Fatal("expected error when no filters provided")
	}
}

func TestLookupObject_BatchMixed(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	// Found
	results, err := LookupObject(conn, "cycle~", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 result for cycle~, got %d", len(results))
	}

	// Not found
	results, err = LookupObject(conn, "nonexistent_object", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results for nonexistent, got %d", len(results))
	}
}

func TestSanitizeFTS_Tilde(t *testing.T) {
	result := sanitizeFTS("cycle~")
	if result != `"cycle~"` {
		t.Errorf("expected quoted tilde, got: %s", result)
	}
}

func TestSanitizeFTS_AlreadyQuoted(t *testing.T) {
	result := sanitizeFTS(`"cycle~"`)
	if result != `"cycle~"` {
		t.Errorf("expected no double quoting, got: %s", result)
	}
}

func TestSanitizeFTS_MultipleWords(t *testing.T) {
	result := sanitizeFTS("cycle~ oscillator")
	if result != `"cycle~" oscillator` {
		t.Errorf("expected only tilde word quoted, got: %s", result)
	}
}

func TestLOMTree_RootChildren(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	tree, err := LOMTree(conn)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Song -> Track -> MixerDevice
	if len(tree) != 1 || tree[0].ClassName != "Song" {
		t.Fatal("expected Song as root")
	}
	if len(tree[0].Children) != 1 || tree[0].Children[0].ClassName != "Track" {
		t.Fatal("expected Track as child of Song")
	}
	if len(tree[0].Children[0].Children) != 1 || tree[0].Children[0].Children[0].ClassName != "MixerDevice" {
		t.Fatal("expected MixerDevice as child of Track")
	}
}
