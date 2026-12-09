package db

import (
	"database/sql"
	"testing"
)

func TestLookupHelp_Found(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	result, err := LookupHelp(conn, "cycle~")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected result")
	}
	if len(result.Tabs) != 2 {
		t.Fatalf("expected 2 tabs, got %d", len(result.Tabs))
	}
	if result.Tabs[0].TabName != "basic" {
		t.Errorf("expected first tab 'basic', got '%s'", result.Tabs[0].TabName)
	}
}

func TestLookupHelp_NotFound(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	result, err := LookupHelp(conn, "nonexistent~")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Fatal("expected nil result")
	}
}

func TestLookupHelpTab_WithComments(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	result, err := LookupHelpTab(conn, "cycle~", "basic")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected result")
	}
	if len(result.Comments) != 2 {
		t.Fatalf("expected 2 comments for basic tab, got %d", len(result.Comments))
	}
}

func TestSearchHelp(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	resp, err := SearchHelp(conn, "cosine", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) == 0 {
		t.Fatal("expected results for 'cosine'")
	}
}

func TestLookupHelpFull_AllTabsComments(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	result, err := LookupHelpFull(conn, "cycle~")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil || len(result.Tabs) != 2 {
		t.Fatalf("expected 2 tabs, got %+v", result)
	}
	if len(result.Comments) != 3 {
		t.Fatalf("expected 3 comments across both tabs, got %d", len(result.Comments))
	}
	if result.Comments[0].Tab != "basic" || result.Comments[2].Tab != "details" {
		t.Errorf("comments not tagged in tab order: %+v", result.Comments)
	}
}

// A tab with no digest (NULL) must still report its comment count.
func TestLookupHelp_NullDigestKeepsCount(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()
	rw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rw.Exec(`UPDATE help_patches SET digest = NULL WHERE tab_name = 'basic'`); err != nil {
		t.Fatal(err)
	}
	rw.Close()

	result, err := LookupHelp(conn, "cycle~")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Tabs[0].CommentCount != 2 {
		t.Errorf("basic tab: %d comments, want 2", result.Tabs[0].CommentCount)
	}
}
