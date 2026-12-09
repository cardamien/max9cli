package db

import "testing"

func TestSearchGuides_Tutorials(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	resp, err := SearchGuides(conn, "synthesis", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) == 0 {
		t.Fatal("expected results for 'synthesis'")
	}
}

func TestSearchGuides_Articles(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	resp, err := SearchGuides(conn, "Audio", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, r := range resp.Results {
		if r.SourceType == "article" {
			found = true
		}
	}
	if !found {
		t.Error("expected at least one article result")
	}
}

func TestGetGuideByID_Tutorial(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	g, err := GetGuideByID(conn, "tutorial", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if g.Title != "MSP Synthesis Tutorial 5" {
		t.Errorf("expected tutorial title, got: %s", g.Title)
	}
	if g.Content == "" {
		t.Error("expected content")
	}
}

func TestGetGuideByID_NotFound(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	_, err := GetGuideByID(conn, "tutorial", 999)
	if err == nil {
		t.Fatal("expected error for missing tutorial")
	}
}
