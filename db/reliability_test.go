package db

import (
	"database/sql"

	"github.com/Cardamien/max9cli/internal"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func flattenLOM(nodes []internal.LOMTreeNode) []string {
	var out []string
	for _, n := range nodes {
		out = append(out, n.ClassName)
		out = append(out, flattenLOM(n.Children)...)
	}
	return out
}

// Phase 2 regression tests: each one failed before its fix.

func TestSanitizeFTSNeverASyntaxError(t *testing.T) {
	conn, err := OpenDB(seedTestDB(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, q := range []string{"live.dial", "a-b", "name:cycle", "cycle~*", "(", ")", "^x", "+x", "a/b",
		`"unclosed`, `ab"cd`, "AND", "x AND", "OR y", "NOT", "x NOT NOT y", "NEAR", "*", `""`, "   "} {
		if _, err := SearchObjects(conn, q, 5); err != nil {
			t.Errorf("SearchObjects(%q) [fts %q]: %v", q, sanitizeFTS(q), err)
		}
	}
	if got := sanitizeFTS("cyc*"); got != "cyc*" {
		t.Errorf("prefix query changed: %q", got)
	}
	if got := sanitizeFTS("osc AND fm"); got != "osc AND fm" {
		t.Errorf("AND between terms changed: %q", got)
	}
}

func TestNullColumnsDoNotFailOrMislabel(t *testing.T) {
	conn, err := OpenDB(seedTestDB(t, func(d *sql.DB) {
		d.Exec(`UPDATE objects SET category = NULL WHERE name = 'cycle~'`)
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	objs, err := LookupObject(conn, "cycle~", "")
	if err != nil || len(objs) != 1 {
		t.Fatalf("LookupObject with NULL category: %v %v", objs, err)
	}
}

func TestLOMTreeParentCycle(t *testing.T) {
	conn, err := OpenDB(seedTestDB(t, func(d *sql.DB) {
		d.Exec(`INSERT INTO lom_classes VALUES ('Loop', 'x', '', 'Loop', '')`)
		d.Exec(`INSERT INTO lom_classes VALUES ('CycA', 'x', '', 'CycB', '')`)
		d.Exec(`INSERT INTO lom_classes VALUES ('CycB', 'x', '', 'CycA', '')`)
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	tree, err := LOMTree(conn)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var names []string
	for _, n := range flattenLOM(tree) {
		seen[n] = true
		names = append(names, n)
	}
	for _, want := range []string{"Song", "Loop", "CycA", "CycB"} {
		if !seen[want] {
			t.Errorf("class %s missing from tree %v", want, names)
		}
	}
}

func TestSearchGuidesHonoursLimit(t *testing.T) {
	conn, err := OpenDB(seedTestDB(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	resp, err := SearchGuides(conn, "cycle~", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) > 1 {
		t.Fatalf("limit 1 returned %d results", len(resp.Results))
	}
}

func TestOpenDBUnreadablePath(t *testing.T) {
	dir := t.TempDir()
	locked := filepath.Join(dir, "locked")
	os.Mkdir(locked, 0o000)
	defer os.Chmod(locked, 0o700)
	_, err := OpenDB(filepath.Join(locked, "x.db"))
	if err == nil || strings.Contains(err.Error(), "schema") {
		t.Fatalf("want a read error naming the path, got %v", err)
	}
}

func TestDefaultDBPathHonoursXDG(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/xdg")
	if got := DefaultDBPath(); got != "/xdg/max9cli/max_knowledge.db" {
		t.Fatalf("DefaultDBPath = %s", got)
	}
	t.Setenv("XDG_DATA_HOME", "relative")
	if got := DefaultDBPath(); !strings.HasSuffix(got, ".local/share/max9cli/max_knowledge.db") {
		t.Fatalf("relative XDG_DATA_HOME must be ignored, got %s", got)
	}
}

// SearchObjects returns the best matches first: without ORDER BY, LIMIT kept rows in rowid order, so an object
// that only mentions the word in its body could push out the object named after it.
func TestSearchObjectsRanksNameMatchFirst(t *testing.T) {
	path := seedTestDB(t)
	w, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range []string{
		`INSERT INTO objects (rowid, name, module, digest) VALUES (1000, 'aaa.mention', 'max', 'Unrelated')`,
		`INSERT INTO objects_fts (rowid, name, digest, search_text) VALUES (1000, 'aaa.mention', 'Unrelated', 'long text that mentions a wobbler once among many other words here')`,
		`INSERT INTO objects (rowid, name, module, digest) VALUES (1001, 'wobbler', 'max', 'Wobbler')`,
		`INSERT INTO objects_fts (rowid, name, digest, search_text) VALUES (1001, 'wobbler', 'Wobbler', 'wobbler')`,
	} {
		if _, err := w.Exec(st); err != nil {
			t.Fatalf("%v: %s", err, st)
		}
	}
	w.Close()
	conn, _ := OpenDB(path)
	defer conn.Close()
	resp, err := SearchObjects(conn, "wobbler", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) != 1 || resp.Results[0].Name != "wobbler (max)" {
		t.Fatalf("limit 1 should keep the object named wobbler, got %+v", resp.Results)
	}
}
