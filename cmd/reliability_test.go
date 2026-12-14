package cmd

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

// Phase 2 regression tests: each one failed before its fix.

func TestCommandAliasesAreUnique(t *testing.T) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		seen := map[string]string{}
		for _, sub := range c.Commands() {
			for _, n := range append([]string{sub.Name()}, sub.Aliases...) {
				if prev, dup := seen[n]; dup {
					t.Errorf("%s: %q names both %s and %s", c.CommandPath(), n, prev, sub.Name())
				}
				seen[n] = sub.Name()
			}
			walk(sub)
		}
	}
	walk(rootCmd)
}

func TestDocJSONSeveralObjectsIsOneArray(t *testing.T) {
	dbPath := seedCmdTestDB(t)
	out, err := runCLI(t, newFakeMax(), "--db", dbPath, "--json", "doc", "cycle~", "cycle~")
	if err != nil {
		t.Fatal(err)
	}
	var arr []map[string]any
	if err := json.Unmarshal([]byte(out), &arr); err != nil || len(arr) < 2 {
		t.Fatalf("doc a b --json is not one JSON array: %v\n%s", err, out)
	}
	out, err = runCLI(t, newFakeMax(), "--db", dbPath, "--json", "doc", "cycle~")
	var obj map[string]any
	if err != nil || json.Unmarshal([]byte(out), &obj) != nil || obj["name"] != "cycle~" {
		t.Fatalf("doc a --json is no longer one object: %v\n%s", err, out)
	}
}

func TestDocBadSectionAndNotFoundExitCodes(t *testing.T) {
	dbPath := seedCmdTestDB(t)
	if _, err := runCLI(t, newFakeMax(), "--db", dbPath, "doc", "cycle~", "--section", "inlet"); err == nil {
		t.Fatal("--section inlet accepted")
	}
	for _, argv := range [][]string{{"doc", "nosuchobject"}, {"lom", "NoSuchClass"}, {"jsapi", "NoSuchClass"}} {
		_, err := runCLI(t, newFakeMax(), append([]string{"--db", dbPath}, argv...)...)
		var ec *exitCodeError
		if !errors.As(err, &ec) || ec.code != 1 {
			t.Errorf("%v: want exit 1 as an error, got %v", argv, err)
		}
	}
}

func TestParseSpecRejectsNegativePortsAndBadNested(t *testing.T) {
	for _, spec := range []string{
		`{"patcher":"x.maxpat","objects":[{"name":"A","text":"t b b"},{"name":"B","text":"print"}],"connections":[["A",-1,"B",0]]}`,
		`{"patcher":"x.maxpat","objects":[{"name":"S","text":"p sub","patcher":{"objects":[{"name":"In","text":""}]}}]}`,
	} {
		if _, err := ParseSpec([]byte(spec)); err == nil {
			t.Errorf("spec accepted: %s", spec)
		}
	}
}

func TestOrderedMapDuplicateKey(t *testing.T) {
	var m orderedMap
	if err := json.Unmarshal([]byte(`{"a":1,"b":2,"a":3}`), &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Keys) != 2 || m.Values["a"].(json.Number).String() != "3" {
		t.Fatalf("keys %v values %v", m.Keys, m.Values)
	}
}

func TestNumericArgumentsAreChecked(t *testing.T) {
	f := newFakeMax()
	for _, argv := range [][]string{{"connect", "a", "x", "b", "0"}, {"connect", "a", "-1", "b", "0"}, {"set-number", "n", "abc"}, {"buf", "peek", "b", "0", "1.5"}} {
		if _, err := runCLI(t, f, argv...); err == nil {
			t.Errorf("%v accepted", argv)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("a bad number reached the agent: %+v", f.calls)
	}
}

// Was TestPathEndsWithBoundary. Its second assertion pinned the suffix match F-5 removed ("p/x.maxpat"
// matched any open /…/p/x.maxpat): the target is now compared as a whole path.
func TestPatcherPathBoundary(t *testing.T) {
	if samePatcherFile("Macintosh HD:/p/abcx.maxpat", "/p/x.maxpat") {
		t.Error("x.maxpat matched abcx.maxpat")
	}
	if !samePatcherFile("Macintosh HD:/p/x.maxpat", "/p/x.maxpat") {
		t.Error("the same path was not matched")
	}
	if samePatcherFile("Macintosh HD:/q/p/x.maxpat", "/p/x.maxpat") {
		t.Error("a path that only ends with the wanted one matched")
	}
}

func TestLapiCallDashSeparatesArgs(t *testing.T) {
	f := newFakeMax()
	if _, err := runCLI(t, f, "lapi", "call", "live_set", "tracks", "0", "--", "get_value", "5"); err != nil {
		t.Fatal(err)
	}
	p := f.calls[len(f.calls)-1].Params
	if p["path"] != "live_set tracks 0" || p["function"] != "get_value" || len(p["args"].([]any)) != 1 {
		t.Fatalf("lapi call params %v", p)
	}
}

func TestSendBatchChunkedFailedChunkReportsTotal(t *testing.T) {
	oldBudget, oldSend := chunkBudget, sendFunc
	chunkBudget = 2
	defer func() { chunkBudget, sendFunc = oldBudget, oldSend }()
	ops := []batchOp{{Action: "get_avoid_rect_position", Params: map[string]any{}}}
	for _, v := range []string{"a", "b", "c", "d"} {
		ops = append(ops, batchOp{Action: "add_object", Params: map[string]any{"obj_type": "cycle~", "varname": v}})
	}
	n := 0
	sendFunc = func(_, _, _ string, _ map[string]any) (*transport.Response, error) {
		n++
		if n == 2 {
			return &transport.Response{Success: false, Errors: []string{"boom"}, Result: map[string]any{"completed": float64(1)}}, nil
		}
		return ok(map[string]any{"completed": 3}), nil
	}
	resp, _, err := sendBatchChunked(ops)
	if err != nil || resp.Success || batchCompleted(resp) != 3 {
		t.Fatalf("failed chunk 2: resp %+v err %v, want success false and completed 3 (first chunk)", resp, err)
	}
}

func TestDBInstallRefusesOtherSchema(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	src := seedCmdTestDB(t)
	d, err := sql.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	d.Exec(`UPDATE metadata SET value = '1' WHERE key = 'schema_version'`)
	d.Close()
	if _, err := runCLI(t, newFakeMax(), "db", "install", src); err == nil {
		t.Fatal("installed a database of another schema version")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".local/share/max9cli/max_knowledge.db")); err == nil {
		t.Fatal("the database was written")
	}
}

func TestVersionCheckExitsOne(t *testing.T) {
	t.Setenv("MAX9CLI_MAX_APP", filepath.Join(t.TempDir(), "NoMax.app"))
	_, err := runCLI(t, newFakeMax(), "--db", filepath.Join(t.TempDir(), "none.db"), "version", "--offline", "--check")
	var ec *exitCodeError
	if err == nil || !errors.As(err, &ec) || ec.code != 1 {
		t.Fatalf("version --check on a stale setup: want exit 1, got %v", err)
	}
}

func TestConsoleStateResetAfterCommand(t *testing.T) {
	autoConsole.off = true
	autoConsole.active = true
	finishConsoleCheck(new(strings.Builder))
	if autoConsole.off || autoConsole.active || autoConsole.tokens != nil {
		t.Fatalf("console state left over: %+v", autoConsole)
	}
}

// staff-audit P1.6: lookup commands, for findings F-11 and F-23.

func TestSearchCommandsJSONWithResults(t *testing.T) {
	dbPath := seedCmdTestDB(t)
	for _, argv := range [][]string{
		{"search", "cycle~"}, {"doc", "search", "cycle~"}, {"help", "search", "frequency"}, {"guide", "cycle~"},
	} {
		out, err := runCLI(t, newFakeMax(), append([]string{"--db", dbPath, "--json"}, argv...)...)
		var v struct {
			Results []map[string]any `json:"results"`
		}
		if err != nil || json.Unmarshal([]byte(out), &v) != nil || len(v.Results) == 0 {
			t.Errorf("%v: want JSON with results, err=%v out=%q", argv, err, out)
		}
	}
}

// F-23: with --json, a search without results prints the usual object with an empty list.
func TestSearchCommandsEmptyJSON(t *testing.T) {
	dbPath := seedCmdTestDB(t)
	for _, argv := range [][]string{
		{"search", "unmatchedword"}, {"doc", "search", "unmatchedword"}, {"help", "search", "unmatchedword"},
		{"guide", "unmatchedword"},
	} {
		out, err := runCLI(t, newFakeMax(), append([]string{"--db", dbPath, "--json"}, argv...)...)
		var v struct {
			Results *[]map[string]any `json:"results"`
			Total   *int              `json:"total"`
			Limit   *int              `json:"limit"`
		}
		if err != nil || json.Unmarshal([]byte(out), &v) != nil || v.Results == nil || len(*v.Results) != 0 || v.Total == nil || *v.Total != 0 || v.Limit == nil {
			t.Errorf("%v: err=%v stdout=%q, want {results: [], total: 0, limit: N}", argv, err, out)
		}
		// Plain output is unchanged: nothing on stdout.
		if out, err := runCLI(t, newFakeMax(), append([]string{"--db", dbPath}, argv...)...); err != nil || out != "" {
			t.Errorf("%v plain: err=%v stdout=%q, want empty stdout", argv, err, out)
		}
	}
}

func TestDBVerifyFindsDamageOutsideMetadata(t *testing.T) {
	dbPath := seedCmdTestDB(t)
	// Overwrite the root page of the objects table; the metadata table stays readable.
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var root, pageSize int64
	if err := conn.QueryRow(`SELECT rootpage FROM sqlite_master WHERE name = 'objects'`).Scan(&root); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(`PRAGMA page_size`).Scan(&pageSize); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	fh, err := os.OpenFile(dbPath, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fh.WriteAt(bytes.Repeat([]byte{0xFF}, int(pageSize)), (root-1)*pageSize); err != nil {
		t.Fatal(err)
	}
	fh.Close()

	// F-11: db verify checks the whole file, not the schema version alone.
	out, err := runCLI(t, newFakeMax(), "--db", dbPath, "db", "verify")
	if err == nil || !strings.Contains(err.Error(), "database is damaged") || strings.Contains(out, "Status: OK") {
		t.Fatalf("db verify on a damaged database: err=%v out=%q", err, out)
	}
	sound := seedCmdTestDB(t)
	if out, err := runCLI(t, newFakeMax(), "--db", sound, "db", "verify"); err != nil || !strings.Contains(out, "Integrity: ok\nStatus: OK") {
		t.Fatalf("db verify on a sound database: err=%v out=%q", err, out)
	}
	if out, err := runCLI(t, newFakeMax(), "--db", dbPath, "doc", "cycle~"); err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Fatalf("doc on the damaged database: err=%v out=%q, want a malformed-database error", err, out)
	}
}

// staff-audit P1.8: `session new` and `session show` on the shared session file, for finding F-26.

// sessionCLI runs a session subcommand with no --session flag and no session environment, under home.
func sessionCLI(t *testing.T, home, sub string) string {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv(transport.EnvSession, "")
	t.Setenv(transport.EnvSessionFrom, "")
	out, err := runCLI(t, newFakeMax(), "--session", "", "session", sub)
	if err != nil {
		t.Fatalf("session %s: %v\n%s", sub, err, out)
	}
	return strings.TrimSpace(out)
}

func TestSessionNewThenShowAgree(t *testing.T) {
	home := t.TempDir()
	first := sessionCLI(t, home, "show") // creates the file
	if again := sessionCLI(t, home, "show"); again != first || !strings.HasPrefix(first, "sess_") {
		t.Fatalf("show twice: %q then %q", first, again)
	}
	rotated := sessionCLI(t, home, "new")
	if rotated == first || !strings.HasPrefix(rotated, "sess_") {
		t.Fatalf("new: %q (was %q)", rotated, first)
	}
	if shown := sessionCLI(t, home, "show"); shown != rotated {
		t.Fatalf("show after new: %q, want %q", shown, rotated)
	}
}

func TestSessionCommandsFailWithoutAWritableFile(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".max9cli", "session"), 0o700); err != nil { // a directory at the file's path
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv(transport.EnvSession, "")
	t.Setenv(transport.EnvSessionFrom, "")
	// F-26: no command claims a session that no later command would see.
	fm := newFakeMax()
	for _, args := range [][]string{{"session", "new"}, {"session", "show"}, {"session", "list"}} {
		out, err := runCLI(t, fm, append([]string{"--session", ""}, args...)...)
		if err == nil || !strings.Contains(err.Error(), "session") || strings.Contains(out, "sess_") {
			t.Fatalf("%v: err=%v out=%q, want a session file error and no id", args, err, out)
		}
	}
	if len(fm.calls) != 0 {
		t.Fatalf("sent to Max without a session: %v", fm.calls)
	}
	// An explicit session needs no file.
	if out, err := runCLI(t, fm, "--session", "mine", "session", "show"); err != nil || strings.TrimSpace(out) != "mine" {
		t.Fatalf("--session mine: %q, %v", out, err)
	}
}
