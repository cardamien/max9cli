package db

import (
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
