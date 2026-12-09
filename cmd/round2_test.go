// cmd/round2_test.go — wrapped refusals, save correctness, sp guard, ga filter, recreate args, usage hint.
package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

// The agent answers some refusals as {"results": {"success": false, "error": ...}}, which server.js
// wraps as success: true. The CLI must treat them as failures.
func TestWrappedRefusalIsFailure(t *testing.T) {
	for _, js := range []bool{false, true} {
		f := newFakeMax()
		f.override["close_patcher"] = func(map[string]any) *transport.Response {
			return ok(map[string]any{"success": false, "error": "'x' has unsaved changes: 'patch save' it first, or pass --discard"})
		}
		args := []string{"clp", "x"}
		if js {
			args = append([]string{"--json"}, args...)
		}
		out, err := runCLI(t, f, args...)
		if err == nil {
			t.Fatalf("a wrapped refusal must exit non-zero (json=%v)", js)
		}
		if !strings.Contains(err.Error()+out, "unsaved changes") {
			t.Fatalf("the agent's reason must be shown, got %v / %q", err, out)
		}
	}
}

func TestWrappedSuccessStaysSuccess(t *testing.T) {
	f := newFakeMax()
	f.override["switch_to_patcher"] = func(map[string]any) *transport.Response {
		return ok(map[string]any{"success": true, "name": "p", "filepath": "/x/p.maxpat"})
	}
	if _, err := runCLI(t, f, "sp", "p"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSpRefusesUnnamed(t *testing.T) {
	for _, name := range []string{"(unnamed)", "(unsaved)", ""} {
		f := newFakeMax()
		if _, err := runCLI(t, f, "sp", name); err == nil {
			t.Fatalf("sp %q must be refused", name)
		}
		if len(f.calls) != 0 {
			t.Fatalf("sp %q must not reach Max, got %v", name, f.actions())
		}
	}
}

// saveRig answers lp with one current patcher whose file is path ("(unsaved)" for none).
func saveRig(t *testing.T, path string, write bool, delay time.Duration) *fakeMax {
	f := newFakeMax()
	f.override["list_open_patchers"] = func(map[string]any) *transport.Response {
		return ok([]any{map[string]any{"name": "p", "filepath": maxPath(path), "is_current": true}})
	}
	f.override["patcher_save"] = func(map[string]any) *transport.Response {
		if write {
			go func() {
				time.Sleep(delay)
				os.WriteFile(path, []byte(`{"patcher":{"x":`+time.Now().Format("150405.000000")+`}}`), 0o644)
			}()
		}
		return ok(map[string]any{"saved": true, "filepath": maxPath(path), "patcher": "p"})
	}
	return f
}

func maxPath(p string) string {
	if p == "(unsaved)" {
		return p
	}
	return "Macintosh HD:" + p
}

func TestPatchSaveWaitsForTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.maxpat")
	os.WriteFile(path, []byte(`{"patcher":{}}`), 0o644)
	f := saveRig(t, path, true, 300*time.Millisecond)
	start := time.Now()
	out, err := runCLI(t, f, "patch", "save")
	if err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}
	if time.Since(start) < 250*time.Millisecond {
		t.Fatal("save must not report success before the file changed")
	}
	if !strings.Contains(out, "saved: true") {
		t.Fatalf("got %q", out)
	}
}

func TestPatchSaveFailsWhenFileNeverChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.maxpat")
	os.WriteFile(path, []byte(`{"patcher":{}}`), 0o644)
	oldTO := saveWaitTimeout
	saveWaitTimeout = 400 * time.Millisecond
	defer func() { saveWaitTimeout = oldTO }()
	f := saveRig(t, path, false, 0)
	_, err := runCLI(t, f, "patch", "save")
	if err == nil || !strings.Contains(err.Error(), "did not change") {
		t.Fatalf("expected a not-written error, got %v", err)
	}
}

func TestPatchSaveRefusesUnsavedPatcherAndPaths(t *testing.T) {
	f := saveRig(t, "(unsaved)", false, 0)
	_, err := runCLI(t, f, "patch", "save")
	if err == nil || !strings.Contains(err.Error(), "no file") {
		t.Fatalf("unsaved patcher must be refused, got %v", err)
	}
	for _, a := range f.actions() {
		if a == "patcher_save" {
			t.Fatal("nothing may be sent: write on an unsaved patcher opens a blocking Save panel")
		}
	}
	path := filepath.Join(t.TempDir(), "p.maxpat")
	os.WriteFile(path, []byte(`{}`), 0o644)
	f = saveRig(t, path, true, 0)
	_, err = runCLI(t, f, "patch", "save", "/elsewhere/q.maxpat")
	if err == nil || !strings.Contains(err.Error(), "save-as") {
		t.Fatalf("a different path must be refused, got %v", err)
	}
}

func TestGaWithAttributeFilters(t *testing.T) {
	f := newFakeMax()
	f.override["get_object_attributes"] = func(map[string]any) *transport.Response {
		return ok(map[string]any{"rate": 5, "depth": 0.5})
	}
	out, err := runCLI(t, f, "ga", "Trem", "rate")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "5") || strings.Contains(out, "depth") {
		t.Fatalf("ga <var> <attr> prints only that attribute, got %q", out)
	}
	if _, err := runCLI(t, f, "ga", "Trem", "nope"); err == nil {
		t.Fatal("an attribute the object does not have must fail")
	}
}

func TestRecreateSendsEveryArgument(t *testing.T) {
	f := newFakeMax()
	if _, err := runCLI(t, f, "rc", "Trem", "r1_trem", "@title", "Tremolo"); err != nil {
		t.Fatal(err)
	}
	if got := f.calls[0].Params["new_args"]; got != "r1_trem @title Tremolo" {
		t.Fatalf("recreate must send all argument tokens, got %v", got)
	}
}

func TestArgErrorPrintsOneUsageLine(t *testing.T) {
	var buf bytes.Buffer
	reportError(&buf, gaCmdForTest(), errString("accepts between 1 and 2 arg(s), received 3"))
	s := buf.String()
	if strings.Count(s, "\n") > 3 || !strings.Contains(s, "Usage: max9cli get-attrs <varname> [attr]") {
		t.Fatalf("want the error plus one usage line, got %q", s)
	}
	buf.Reset()
	reportError(&buf, gaCmdForTest(), errString("Object not found: x"))
	if strings.Contains(buf.String(), "Usage:") {
		t.Fatalf("a runtime error gets no usage line, got %q", buf.String())
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func gaCmdForTest() *cobra.Command { return getAttrsCmd }
