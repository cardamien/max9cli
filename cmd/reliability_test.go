package cmd

import (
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

func TestPathEndsWithBoundary(t *testing.T) {
	if pathEndsWith("Macintosh HD:/p/abcx.maxpat", "x.maxpat") {
		t.Error("x.maxpat matched abcx.maxpat")
	}
	if !pathEndsWith("Macintosh HD:/p/x.maxpat", "x.maxpat") || !pathEndsWith("Macintosh HD:/p/x.maxpat", "p/x.maxpat") {
		t.Error("real suffix not matched")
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
