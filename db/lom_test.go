package db

import "testing"

func TestLookupLOMClass(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	c, err := LookupLOMClass(conn, "Song")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Name != "Song" {
		t.Errorf("expected Song, got %s", c.Name)
	}
	if len(c.Properties) != 1 {
		t.Errorf("expected 1 property, got %d", len(c.Properties))
	}
	if len(c.Functions) != 1 {
		t.Errorf("expected 1 function, got %d", len(c.Functions))
	}
}

func TestLookupLOMClass_NotFound(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	_, err := LookupLOMClass(conn, "NonExistent")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListLOMClasses(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	classes, err := ListLOMClasses(conn)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(classes) != 3 {
		t.Fatalf("expected 3 classes, got %d", len(classes))
	}
}

func TestLOMTree(t *testing.T) {
	dbPath := seedTestDB(t)
	conn, _ := OpenDB(dbPath)
	defer conn.Close()

	tree, err := LOMTree(conn)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tree) != 1 {
		t.Fatalf("expected 1 root node, got %d", len(tree))
	}
	if tree[0].ClassName != "Song" {
		t.Errorf("expected root Song, got %s", tree[0].ClassName)
	}
	if len(tree[0].Children) != 1 {
		t.Fatalf("expected 1 child of Song, got %d", len(tree[0].Children))
	}
	if tree[0].Children[0].ClassName != "Track" {
		t.Errorf("expected Track, got %s", tree[0].Children[0].ClassName)
	}
}
