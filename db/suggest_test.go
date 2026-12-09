package db

import "testing"

func TestFuzzySuggest_FindsSimilar(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	suggestions, err := FuzzySuggest(conn, "cicle~", 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, s := range suggestions {
		if s == "cycle~" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected 'cycle~' in suggestions, got %v", suggestions)
	}
}

func TestFuzzySuggest_NoResults(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	suggestions, _ := FuzzySuggest(conn, "zzzzzzz", 5)
	if len(suggestions) != 0 {
		t.Errorf("expected no suggestions, got %v", suggestions)
	}
}
