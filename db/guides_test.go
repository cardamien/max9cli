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

// F-21: Total is the number of matches, whatever the limit. Two tutorials match "Tutorial".
func TestSearchGuides_TotalCountsEveryMatch(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	for limit, want := range map[int][2]int{0: {0, 2}, 1: {1, 2}, 2: {2, 2}, 20: {2, 2}} {
		resp, err := SearchGuides(conn, "Tutorial", limit)
		if err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		if len(resp.Results) != want[0] || resp.Total != want[1] {
			t.Errorf("limit %d: %d result(s), total %d, want %d and %d", limit, len(resp.Results), resp.Total, want[0], want[1])
		}
	}
}

func TestSearchGuides_TutorialsBeforeArticles(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	resp, err := SearchGuides(conn, "cycle~", 20) // one tutorial and one article mention cycle~
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) != 2 || resp.Results[0].SourceType != "tutorial" || resp.Results[1].SourceType != "article" {
		t.Fatalf("results %+v", resp.Results)
	}
}
