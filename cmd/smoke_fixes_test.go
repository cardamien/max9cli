package cmd

import (
	"strings"
	"testing"

	"github.com/Cardamien/max9cli/transport"
)

// Fixes for problems the self-contained smoke test found (2026-11-10).

func TestEncapsulateDefaultsVarnameToName(t *testing.T) {
	f := newFakeMax("a", "b")
	var got map[string]any
	f.override["encapsulate"] = func(p map[string]any) *transport.Response { got = p; return ok(map[string]any{}) }
	if _, err := runCLI(t, f, "encapsulate", "a", "b", "--name", "grp"); err != nil {
		t.Fatal(err)
	}
	if got["subpatcher_varname"] != "grp" {
		t.Errorf("subpatcher_varname = %v, want grp (an empty one made the agent fail)", got["subpatcher_varname"])
	}
	if _, err := runCLI(t, f, "encapsulate", "a", "--name", "grp", "--varname", "G1"); err != nil {
		t.Fatal(err)
	}
	if got["subpatcher_varname"] != "G1" {
		t.Errorf("explicit --varname lost: %v", got["subpatcher_varname"])
	}
}

func TestDictExportPrintsImportableJSON(t *testing.T) {
	f := newFakeMax()
	f.override["dict_export"] = func(p map[string]any) *transport.Response {
		return ok(map[string]any{"name": p["name"], "data": `{"key1":"value1"}`})
	}
	out, err := runCLI(t, f, "dict", "export", "d")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != `{"key1":"value1"}` {
		t.Errorf("dict export printed %q, want only the dict JSON", out)
	}
}

func TestSnapSendsSnapshotCall(t *testing.T) {
	f := newFakeMax()
	f.override = map[string]func(map[string]any) *transport.Response{
		"snapshot_call": func(p map[string]any) *transport.Response {
			return &transport.Response{Success: true, Result: map[string]any{"success": true, "value": 1}}
		},
	}
	want := []string{"getnumsnapshots", "addsnapshot", "restore"}
	for _, args := range [][]string{{"snap", "list"}, {"snap", "save"}, {"snap", "restore", "0"}} {
		if _, err := runCLI(t, f, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if len(f.calls) != 3 {
		t.Fatalf("want 3 calls, got %v", f.actions())
	}
	for i, c := range f.calls {
		if c.Action != "snapshot_call" || c.Params["method"] != want[i] {
			t.Errorf("call %d: %s %v", i, c.Action, c.Params)
		}
	}
	if _, err := runCLI(t, f, "snap", "restore", "x"); err == nil {
		t.Error("a non-numeric slot was accepted")
	}
}
