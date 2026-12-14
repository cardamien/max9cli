package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveDBPathPrecedence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("MAX9CLI_DB", "")
	t.Setenv("XDG_DATA_HOME", "") // F-1: the caller's XDG_DATA_HOME made the default-path expectation fail

	wantDefault := filepath.Join(home, ".local", "share", "max9cli", "max_knowledge.db")
	if got := DefaultDBPath(); got != wantDefault {
		t.Fatalf("DefaultDBPath() = %q, want %q", got, wantDefault)
	}
	if got := ResolveDBPath(""); got != wantDefault {
		t.Fatalf("ResolveDBPath(\"\") = %q, want %q", got, wantDefault)
	}

	t.Setenv("MAX9CLI_DB", "~/custom/env.db")
	wantEnv := filepath.Join(home, "custom", "env.db")
	if got := ResolveDBPath(""); got != wantEnv {
		t.Fatalf("ResolveDBPath env = %q, want %q", got, wantEnv)
	}

	if got := ResolveDBPath("~/flag.db"); got != filepath.Join(home, "flag.db") {
		t.Fatalf("ResolveDBPath flag = %q, want %q", got, filepath.Join(home, "flag.db"))
	}
	if got := ResolveDBPath("/abs/path.db"); got != "/abs/path.db" {
		t.Fatalf("ResolveDBPath abs = %q, want /abs/path.db", got)
	}
}

func TestListObjectsFilters(t *testing.T) {
	p := seedTestDB(t)
	conn, err := OpenDB(p)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if _, err := ListObjects(conn, "", "", "", 10); err == nil {
		t.Fatal("expected error when no filters are given")
	}

	resp, err := ListObjects(conn, "", "", "UI", 10)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total != 1 || len(resp.Results) != 1 || !strings.Contains(resp.Results[0].Name, "live.dial") {
		t.Fatalf("category=UI got %+v", resp)
	}

	resp, err = ListObjects(conn, "max", "del", "Timing", 10)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total != 1 || len(resp.Results) != 1 || resp.Results[0].Name != "delay (max)" {
		t.Fatalf("combined filters got %+v", resp)
	}
}

func TestSanitizeFTSCurrentTildeContract(t *testing.T) {
	cases := map[string]string{
		"cycle~":        `"cycle~"`,
		`"cycle~"`:      `"cycle~"`,
		"osc cycle~ fm": `osc "cycle~" fm`,
		"filter":        "filter",
	}
	for in, want := range cases {
		if got := sanitizeFTS(in); got != want {
			t.Errorf("sanitizeFTS(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGuidesAndHelpEdgeCases(t *testing.T) {
	p := seedTestDB(t)
	conn, err := OpenDB(p)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Article lookup by rowid 1.
	art, err := GetGuideByID(conn, "article", 1)
	if err != nil {
		t.Fatalf("GetGuideByID(article, 1) failed: %v", err)
	}
	if art.Type != "article" || art.Title != "Working with Audio" || art.Description != "Audio fundamentals" || art.Series != "" {
		t.Fatalf("unexpected article: %+v", art)
	}
	if _, err := GetGuideByID(conn, "unknown", 1); err == nil {
		t.Fatal("expected error for unknown guide type")
	}

	// LookupHelpTab on existing and missing tabs.
	tab, err := LookupHelpTab(conn, "cycle~", "basic")
	if err != nil {
		t.Fatalf("LookupHelpTab(cycle~, basic): %v", err)
	}
	if tab == nil || len(tab.Comments) != 2 {
		t.Fatalf("expected 2 comments on basic tab, got %+v", tab)
	}
	missing, err := LookupHelpTab(conn, "cycle~", "no_such_tab")
	if err != nil {
		t.Fatalf("unexpected error on missing tab: %v", err)
	}
	if missing == nil || len(missing.Comments) != 0 || len(missing.Tabs) != 2 {
		t.Fatalf("expected tabs with 0 comments for missing tab, got %+v", missing)
	}
}

func TestJSAPIAndLOMCharacterization(t *testing.T) {
	p := seedTestDB(t, func(d *sql.DB) {
		// Seed a non-js class (e.g. n4m) to lock in category='js' exclusion.
		d.Exec(`INSERT INTO js_api_classes VALUES ('MaxAPI', 'Node for Max', NULL, 'n4m', '')`)
		// Seed a second root and an orphan-parent class in LOM.
		d.Exec(`INSERT INTO lom_classes VALUES ('Application', 'Live app', 'live_app', '', '')`)
		d.Exec(`INSERT INTO lom_classes VALUES ('Orphan', 'Orphan class', 'orphan', 'MissingParent', '')`)
	})
	conn, err := OpenDB(p)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	classes, err := ListJSAPIClasses(conn)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range classes {
		if c.Name == "MaxAPI" {
			t.Fatalf("ListJSAPIClasses should exclude non-js category, got %+v", classes)
		}
	}
	if _, err := LookupJSAPIMethod(conn, "Patcher", "does_not_exist"); err == nil {
		t.Fatal("expected error for missing JS API method")
	}

	tree, err := LOMTree(conn)
	if err != nil {
		t.Fatal(err)
	}
	rootNames := map[string]bool{}
	for _, n := range tree {
		rootNames[n.ClassName] = true
	}
	for _, want := range []string{"Song", "Application", "Orphan"} {
		if !rootNames[want] {
			t.Errorf("LOMTree missing root %q in %+v", want, tree)
		}
	}
}

func TestFuzzySuggestLimitAndFallback(t *testing.T) {
	p := seedTestDB(t, func(d *sql.DB) {
		for _, n := range []string{"cyc1", "cyc2", "cyc3", "cyc4"} {
			d.Exec(`INSERT INTO objects (name, module, category, digest, description_text) VALUES (?, 'max', 'Test', 'd', 'd')`, n)
		}
	})
	conn, err := OpenDB(p)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	got, err := FuzzySuggest(conn, "cyc", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 2 {
		t.Fatalf("FuzzySuggest exceeded limit 2: %v", got)
	}
	// Transposition fallback: "cicle~" should suggest "cycle~".
	got2, err := FuzzySuggest(conn, "cicle~", 3)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range got2 {
		if s == "cycle~" {
			found = true
		}
	}
	if !found {
		t.Fatalf("FuzzySuggest(cicle~) = %v, want cycle~", got2)
	}
	// Ensure OpenDB errors cleanly on missing file.
	if _, err := OpenDB(filepath.Join(t.TempDir(), "missing.db")); err == nil || !strings.Contains(err.Error(), "database not found") {
		t.Fatalf("OpenDB missing file err = %v", err)
	}
	// Ensure unreadable regular file (empty) fails VerifySchema.
	empty := filepath.Join(t.TempDir(), "empty.db")
	_ = os.WriteFile(empty, nil, 0o600)
	if _, err := OpenDB(empty); err == nil {
		t.Fatal("OpenDB on empty file should fail schema verification")
	}
}
