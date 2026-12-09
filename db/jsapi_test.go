package db

import "testing"

func TestLookupJSAPIClass(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	c, err := LookupJSAPIClass(conn, "Patcher")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Name != "Patcher" {
		t.Errorf("expected Patcher, got %s", c.Name)
	}
	if len(c.Methods) != 2 {
		t.Errorf("expected 2 methods, got %d", len(c.Methods))
	}
	if len(c.Properties) != 1 {
		t.Errorf("expected 1 property, got %d", len(c.Properties))
	}
}

func TestLookupJSAPIClass_NotFound(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	_, err := LookupJSAPIClass(conn, "NonExistent")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLookupJSAPIMethod(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	m, err := LookupJSAPIMethod(conn, "Patcher", "getnamed")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.ReturnType != "Maxobj" {
		t.Errorf("expected Maxobj return type, got %s", m.ReturnType)
	}
}

func TestListJSAPIClasses(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	items, err := ListJSAPIClasses(conn)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 class, got %d", len(items))
	}
	if items[0].MethodCount != 2 {
		t.Errorf("expected 2 methods, got %d", items[0].MethodCount)
	}
}
