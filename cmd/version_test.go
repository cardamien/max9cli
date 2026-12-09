package cmd

import (
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Cardamien/max9cli/db"
)

func fakeMaxApp(t *testing.T, version string) string {
	t.Helper()
	app := filepath.Join(t.TempDir(), "Max.app")
	os.MkdirAll(filepath.Join(app, "Contents"), 0o755)
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
	<key>CFBundleName</key>
	<string>Max</string>
	<key>CFBundleShortVersionString</key>
	<string>` + version + `</string>
</dict></plist>`
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	return app
}

func fakeDB(t *testing.T, maxVersion string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "k.db")
	c, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, q := range []string{
		`CREATE TABLE metadata (key TEXT PRIMARY KEY, value TEXT)`,
		`INSERT INTO metadata VALUES ('schema_version', '` + itoa(db.ExpectedSchemaVersion) + `')`,
		`INSERT INTO metadata VALUES ('max_version', '` + maxVersion + `')`,
		`INSERT INTO metadata VALUES ('build_date', '2026-11-10')`,
	} {
		if _, err := c.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestVersionReportsMatchingDB(t *testing.T) {
	t.Setenv("MAX9CLI_MAX_APP", fakeMaxApp(t, "9.2.0 (e9c80e453de)"))
	out, err := runCLI(t, newFakeMax(), "--db", fakeDB(t, "9.2.0 (e9c80e453de)"), "version", "--check")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	mustContain(t, out, "Max installed: 9.2.0 (e9c80e453de)", "built from Max 9.2.0 (e9c80e453de) on 2026-11-10", "Database status: OK")
}

func TestVersionReportsStaleDB(t *testing.T) {
	t.Setenv("MAX9CLI_MAX_APP", fakeMaxApp(t, "9.2.0 (e9c80e453de)"))
	dbp := fakeDB(t, "9.1.3 (09eb4abc8a7)")
	out, err := runCLI(t, newFakeMax(), "--db", dbp, "version")
	if err != nil {
		t.Fatalf("without --check a stale DB is reported, not an error: %v", err)
	}
	mustContain(t, out, "Database status: STALE (built from 9.1.3 (09eb4abc8a7), installed 9.2.0 (e9c80e453de))")
	if _, err := runCLI(t, newFakeMax(), "--db", dbp, "version", "--check"); err == nil {
		t.Fatal("--check must fail on a stale DB")
	}
}

func TestVersionMissingMaxOrDB(t *testing.T) {
	t.Setenv("MAX9CLI_MAX_APP", filepath.Join(t.TempDir(), "NoMax.app"))
	out, err := runCLI(t, newFakeMax(), "--db", filepath.Join(t.TempDir(), "none.db"), "version", "--check")
	if err == nil {
		t.Fatal("--check must fail when neither Max nor the DB can be read")
	}
	mustContain(t, out, "Max installed: unknown", "Database: unavailable")
}

func TestVersionDoesNotContactMax(t *testing.T) {
	f := newFakeMax()
	t.Setenv("MAX9CLI_MAX_APP", fakeMaxApp(t, "9.2.0 (x)"))
	runCLI(t, f, "--db", fakeDB(t, "9.2.0 (x)"), "version")
	if len(f.calls) != 0 {
		t.Fatalf("version must stay offline, sent %v", f.actions())
	}
}

func mustContain(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in:\n%s", w, out)
		}
	}
}

func TestAgentCodeHashMatchesEmbeddedSource(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "agent", "dispatcher.js"))
	if err != nil {
		t.Fatal(err)
	}
	comp, written, ok := AgentCodeHash(b)
	if !ok {
		t.Fatal("dispatcher.js has no AGENT_CODE_HASH line")
	}
	if comp != written {
		t.Fatalf("AGENT_CODE_HASH is %q, the file hashes to %q: run python3 agent/embed_dispatcher.py --write", written, comp)
	}
	edited := strings.Replace(string(b), "inlets = 1;", "inlets = 1; ", 1)
	if c2, _, _ := AgentCodeHash([]byte(edited)); c2 == comp {
		t.Fatal("an edit did not change the hash")
	}
}
