package db

import "testing"

func TestUnifiedSearch_FindsObjects(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	resp, err := UnifiedSearch(conn, "oscillator", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) == 0 {
		t.Fatal("expected results for 'oscillator'")
	}
	// Should find cycle~ object
	found := false
	for _, r := range resp.Results {
		if r.SourceType == "object" {
			found = true
		}
	}
	if !found {
		t.Error("expected object result type")
	}
}

func TestUnifiedSearch_FindsTutorials(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	resp, err := UnifiedSearch(conn, "synthesis", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, r := range resp.Results {
		if r.SourceType == "tutorial" {
			found = true
		}
	}
	if !found {
		t.Error("expected tutorial result type")
	}
}

func TestUnifiedSearch_NoResults(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	resp, err := UnifiedSearch(conn, "xyznonexistent", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) != 0 {
		t.Errorf("expected 0 results, got %d", len(resp.Results))
	}
}
