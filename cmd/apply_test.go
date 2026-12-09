// cmd/apply_test.go — `max9cli apply` against a fake agent, a temp console log and a seeded DB (no Max).
package cmd

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Cardamien/max9cli/transport"
)

type applyRig struct {
	t       *testing.T
	f       *fakeMax
	dir     string
	patch   string // absolute path of the target file
	console string
	current bool
	noSave  bool // patcher_save answers but never writes
	dialog  bool // patcher_save answers saved: dialog
	dropOn  map[string]bool
	db      string
}

func (r *applyRig) log(line string) {
	fh, _ := os.OpenFile(r.console, os.O_APPEND|os.O_WRONLY, 0o644)
	fmt.Fprintf(fh, "[2026-11-10 12:00:00.000000 error] [1] %s\n", line)
	fh.Close()
}

func attrValue(v string) any {
	fs := strings.Fields(v)
	if len(fs) > 1 {
		var nums []any
		for _, x := range fs {
			n, err := strconv.ParseFloat(x, 64)
			if err != nil {
				return v
			}
			nums = append(nums, n)
		}
		return nums
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil {
		return n
	}
	return v
}

func (r *applyRig) writeFile() {
	var boxes []any
	var names []string
	for vn := range r.f.objects {
		names = append(names, vn)
	}
	sort.Strings(names)
	for _, vn := range names {
		typ := r.f.objects[vn]
		box := map[string]any{"varname": vn, "maxclass": "newobj", "text": r.f.texts[vn]}
		if strings.HasPrefix(typ, "live.") {
			box["maxclass"] = typ
			delete(box, "text") // live.comment text given at creation is not saved (rules/ui-faces.md)
		}
		for k, v := range r.f.attrs[vn] {
			if r.dropOn[vn+"."+k] {
				continue
			}
			box[k] = attrValue(v)
		}
		boxes = append(boxes, map[string]any{"box": box})
	}
	b, _ := json.Marshal(map[string]any{"patcher": map[string]any{"boxes": boxes, "lines": []any{}, "saved_at": time.Now().UnixNano()}})
	os.WriteFile(r.patch, b, 0o644)
}

func newApplyRig(t *testing.T) *applyRig {
	t.Helper()
	dir := t.TempDir()
	r := &applyRig{t: t, f: newFakeMax(), dir: dir, patch: filepath.Join(dir, "probe.maxpat"),
		console: filepath.Join(dir, "Max.log"), current: true, dropOn: map[string]bool{}}
	os.WriteFile(r.patch, []byte(`{"patcher":{"boxes":[],"lines":[]}}`), 0o644)
	os.WriteFile(r.console, nil, 0o644)
	oldLog, oldTO, oldPoll := applyConsolePath, applySaveTimeout, applyPollEvery
	applyConsolePath = func() string { return r.console }
	applySaveTimeout, applyPollEvery = 400*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { applyConsolePath, applySaveTimeout, applyPollEvery = oldLog, oldTO, oldPoll })

	r.f.override["list_open_patchers"] = func(map[string]any) *transport.Response {
		return ok([]any{map[string]any{"name": "bootstrap", "filepath": "/x/bootstrap.maxpat", "is_current": false},
			map[string]any{"name": "probe", "filepath": "Macintosh HD:" + r.patch, "is_current": r.current}})
	}
	r.f.override["switch_to_patcher"] = func(p map[string]any) *transport.Response {
		if p["patcher_name"] == "probe" {
			r.current = true
		}
		return ok(map[string]any{"switched": true})
	}
	r.f.override["get_objects_in_patch"] = func(map[string]any) *transport.Response {
		var boxes, lines []any
		for vn, typ := range r.f.objects {
			box := map[string]any{"varname": vn, "maxclass": "newobj", "text": r.f.texts[vn]}
			if strings.HasPrefix(typ, "live.") {
				box["maxclass"] = typ
			}
			if pos, ok := r.f.rects[vn]; ok {
				box["patching_rect"] = []any{pos[0], pos[1], 50, 22}
			}
			boxes = append(boxes, map[string]any{"box": box})
		}
		for c := range r.f.cords {
			var s, d string
			var o, i int
			parts := strings.SplitN(c, "->", 2)
			sp := strings.LastIndex(parts[0], ":")
			dp := strings.LastIndex(parts[1], ":")
			s, d = parts[0][:sp], parts[1][:dp]
			o, _ = strconv.Atoi(parts[0][sp+1:])
			i, _ = strconv.Atoi(parts[1][dp+1:])
			lines = append(lines, map[string]any{"patchline": map[string]any{"source": []any{s, o}, "destination": []any{d, i}}})
		}
		return ok(map[string]any{"boxes": boxes, "lines": lines})
	}
	r.f.override["patcher_save"] = func(map[string]any) *transport.Response {
		if r.dialog {
			return ok(map[string]any{"saved": "dialog"})
		}
		if !r.noSave {
			go func() { time.Sleep(60 * time.Millisecond); r.writeFile() }() // the file changes after the reply
		}
		return ok(map[string]any{"saved": true})
	}
	r.db = seedValidatorDB(t)
	return r
}

func (r *applyRig) spec(body string) string {
	r.t.Helper()
	s := strings.ReplaceAll(body, "PATCH", r.patch)
	return writeTemp(r.t, "spec.json", s)
}

func (r *applyRig) run(args ...string) (string, int) {
	r.t.Helper()
	out, err := runCLI(r.t, r.f, append([]string{"--db", r.db, "apply"}, args...)...)
	if err == nil {
		return out, 0
	}
	var ec *exitCodeError
	if errors.As(err, &ec) {
		return out, ec.code
	}
	r.t.Fatalf("apply returned a non-exit error: %v\n%s", err, out)
	return out, -1
}

func (r *applyRig) batches() int {
	n := 0
	for _, a := range r.f.actions() {
		if a == "batch_operations" {
			n++
		}
	}
	return n
}

// seedValidatorDB builds the smallest knowledge DB the validator needs.
func seedValidatorDB(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "v.db")
	c, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io := func(n int, typ string) string {
		var l []string
		for i := 0; i < n; i++ {
			l = append(l, fmt.Sprintf(`{"id":"%d","type":"%s"}`, i, typ))
		}
		return "[" + strings.Join(l, ",") + "]"
	}
	attrs := func(names ...string) string {
		var l []string
		for _, n := range names {
			l = append(l, fmt.Sprintf(`{"name":"%s"}`, n))
		}
		return "[" + strings.Join(l, ",") + "]"
	}
	stmts := []string{
		`CREATE TABLE metadata (key TEXT PRIMARY KEY, value TEXT)`,
		`INSERT INTO metadata VALUES ('schema_version','9'),('max_version','9.2.0 (test)')`,
		`CREATE TABLE objects (name TEXT, module TEXT, inlets TEXT, outlets TEXT, arguments TEXT, attributes TEXT, methods TEXT, PRIMARY KEY(name, module))`,
		`CREATE TABLE object_aliases (alias TEXT PRIMARY KEY, canonical_name TEXT)`,
		fmt.Sprintf(`INSERT INTO objects VALUES ('cycle~','msp','%s','%s','[]','%s','[]')`, io(2, "signal/float"), io(1, "signal"), attrs("frequency", "phase")),
		fmt.Sprintf(`INSERT INTO objects VALUES ('*~','msp','%s','%s','[]','[]','[]')`, io(2, "signal/float"), io(1, "signal")),
		fmt.Sprintf(`INSERT INTO objects VALUES ('ezdac~','msp','%s','[]','[]','[]','[{"name":"start"},{"name":"stop"}]')`, io(2, "signal")),
		fmt.Sprintf(`INSERT INTO objects VALUES ('live.comment','m4l','%s','[]','[]','%s','[]')`, io(1, "INLET_TYPE"), attrs("bubble", "bubbleusescolors", "suppressinlet", "textjustification")),
		fmt.Sprintf(`INSERT INTO objects VALUES ('jbox','max','[]','[]','[]','%s','[]')`, attrs("fontsize", "patching_rect", "presentation", "presentation_rect")),
	}
	for _, s := range stmts {
		if _, err := c.Exec(s); err != nil {
			t.Fatalf("%v: %s", err, s)
		}
	}
	return p
}

const t2Spec = `{
 "patcher": "PATCH",
 "objects": [
  {"name": "Osc", "text": "cycle~ 440", "pos": [30, 60]},
  {"name": "Gain", "text": "*~ 0.25", "pos": [30, 120]},
  {"name": "Out", "text": "ezdac~", "pos": [30, 180]},
  {"name": "Title", "text": "live.comment", "pos": [30, 15],
   "attrs": {"bubble": 1, "fontsize": 11},
   "msgs": ["set Sine through a fixed gain"],
   "box": {"patching_rect": [30, 15, 300, null]}}
 ],
 "connections": [["Osc", 0, "Gain", 0], ["Gain", 0, "Out", 0], ["Gain", 0, "Out", 1]]
}`

func TestApplyCleanBuildOneBatch(t *testing.T) {
	r := newApplyRig(t)
	out, code := r.run(r.spec(t2Spec), "--save")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if r.batches() != 1 {
		t.Fatalf("want exactly one batch, actions %v", r.f.actions())
	}
	if len(r.f.cords) != 3 || len(r.f.objects) != 4 {
		t.Fatalf("objects %v cords %v", r.f.names(), r.f.cords)
	}
	mustContain(t, out, "validate: 0 blocking", "batch: 12/12 ops completed", "APPLY: exit 0")
	for _, a := range r.f.actions() {
		if a == "switch_to_patcher" {
			t.Fatal("sp must be skipped when the target is already current")
		}
	}
}

func TestApplyBlockingValidatorSendsNothing(t *testing.T) {
	r := newApplyRig(t)
	spec := strings.Replace(t2Spec, `["Gain", 0, "Out", 1]`, `["Gain", 0, "Out", 5]`, 1)
	spec = strings.Replace(spec, `"text": "ezdac~"`, `"text": "ezdac~", "io": [2, 0]`, 1)
	out, code := r.run(r.spec(spec))
	if code != exitSpecInvalid {
		t.Fatalf("exit %d, want 3\n%s", code, out)
	}
	mustContain(t, out, "E-INLET", "ezdac~ has 2 inlet(s)")
	if len(r.f.calls) != 0 {
		t.Fatalf("nothing may reach Max, got %v", r.f.actions())
	}
	// an undeclared endpoint blocks too
	r2 := newApplyRig(t)
	spec = strings.Replace(t2Spec, `["Gain", 0, "Out", 1]`, `["Gain", 0, "Nope", 0]`, 1)
	if _, code := r2.run(r2.spec(spec)); code != exitSpecInvalid {
		t.Fatalf("E-CONN must block, exit %d", code)
	}
}

func TestApplyWarnOnlyFindingsDoNotBlock(t *testing.T) {
	r := newApplyRig(t)
	spec := strings.Replace(t2Spec, `"attrs": {"bubble": 1, "fontsize": 11}`, `"attrs": {"bubble": 1, "fontsize": 11, "bogusattr": 1}`, 1)
	r.f.failOp = func(op map[string]any) string {
		if p, _ := op["params"].(map[string]any); p["attr_name"] == "bogusattr" {
			r.log("") // keep file non-empty
			fh, _ := os.OpenFile(r.console, os.O_APPEND|os.O_WRONLY, 0o644)
			fmt.Fprintln(fh, "[2026-11-10 12:35:04.806056 info] [11697483] Attribute not found: bogusattr")
			fh.Close()
		}
		return ""
	}
	out, code := r.run(r.spec(spec))
	mustContain(t, out, "warn  E-ATTR", "CONSOLE Attribute not found: bogusattr")
	if code != exitConsole {
		t.Fatalf("an info-level 'Attribute not found' must fail with 7, exit %d\n%s", code, out)
	}
}

func TestApplyBatchErrorAndReadbackBothReported(t *testing.T) {
	r := newApplyRig(t)
	r.f.failOp = func(op map[string]any) string {
		if p, _ := op["params"].(map[string]any); op["action"] == "connect_objects" && p["dst_varname"] == "Out" && p["inlet_idx"] == 1.0 {
			return "Destination not found: Out"
		}
		return ""
	}
	out, code := r.run(r.spec(t2Spec))
	if code != exitBatch {
		t.Fatalf("exit %d, want 5\n%s", code, out)
	}
	mustContain(t, out, "BATCH ERROR", "CORD missing Gain:0 -> Out:1")
}

func TestApplyConsoleAttribution(t *testing.T) {
	cases := []struct {
		line string
		want int
	}{
		{"foo~: No such object", 0},                             // names a class this spec does not use: other session
		{"patchcord inlet out of range: deleting patchcord", 7}, // names nothing: kept
		{"cycle~: doesn't understand \"bogus\"", 7},             // names a class of the spec
		{"gen~: could not find gen patcher \"lev07_trem @title X\"", 0},
	}
	for _, c := range cases {
		r := newApplyRig(t)
		r.f.failOp = func(op map[string]any) string {
			if op["action"] == "connect_objects" {
				r.log(c.line)
				r.f.failOp = nil
			}
			return ""
		}
		out, code := r.run(r.spec(t2Spec))
		if code != c.want {
			t.Errorf("%q: exit %d, want %d\n%s", c.line, code, c.want, out)
		}
	}
}

func TestApplySkipBatchCatchesLaterEdits(t *testing.T) {
	r := newApplyRig(t)
	if out, code := r.run(r.spec(t2Spec)); code != 0 {
		t.Fatalf("build failed %d\n%s", code, out)
	}
	before := r.batches()
	// rt Osc "220 0.5": one quoted symbol before 2026-11-10 (rules/ui-faces.md); Osc moved to Gain's right inlet
	r.f.texts["Osc"] = `cycle~ "220 0.5"`
	delete(r.f.cords, "Osc:0->Gain:0")
	r.f.cords["Osc:0->Gain:1"] = true
	out, code := r.run(r.spec(t2Spec), "--skip-batch", "--full")
	if code != exitMismatch {
		t.Fatalf("exit %d, want 6\n%s", code, out)
	}
	mustContain(t, out, `TEXT Osc: spec "cycle~ 440", Max "cycle~ \"220 0.5\""`, "CORD missing Osc:0 -> Gain:0", "EXTRA cord Osc:0 -> Gain:1")
	if r.batches() != before {
		t.Fatal("--skip-batch must not send a batch")
	}
	// renamed object (sba Out varname Dac)
	r.f.objects["Dac"], r.f.texts["Dac"] = r.f.objects["Out"], r.f.texts["Out"]
	delete(r.f.objects, "Out")
	out, code = r.run(r.spec(t2Spec), "--skip-batch")
	if code != exitMismatch || !strings.Contains(out, "MISSING object Out") {
		t.Fatalf("rename must show as a missing object, exit %d\n%s", code, out)
	}
}

func TestApplyPositionDriftOnlyWarns(t *testing.T) {
	r := newApplyRig(t)
	r.f.failOp = func(op map[string]any) string {
		if p, _ := op["params"].(map[string]any); op["action"] == "add_object" && p["varname"] == "Out" {
			p["position"] = []any{44.0, 180.0} // the agent moved it to avoid an overlap
		}
		return ""
	}
	out, code := r.run(r.spec(t2Spec))
	if code != 0 {
		t.Fatalf("position drift must not fail, exit %d\n%s", code, out)
	}
	mustContain(t, out, "warn  POSITION Out")
}

func TestApplyWrongTarget(t *testing.T) {
	r := newApplyRig(t)
	r.current = false
	r.f.override["switch_to_patcher"] = func(map[string]any) *transport.Response { return ok(nil) }
	out, code := r.run(r.spec(t2Spec))
	if code != exitTarget || r.batches() != 0 {
		t.Fatalf("exit %d, batches %d\n%s", code, r.batches(), out)
	}
	// sp is used when the target is not current and fixes it
	r2 := newApplyRig(t)
	r2.current = false
	if out, code := r2.run(r2.spec(t2Spec)); code != 0 {
		t.Fatalf("sp should have fixed the target, exit %d\n%s", code, out)
	}
}

func TestApplySaveProblems(t *testing.T) {
	r := newApplyRig(t)
	r.noSave = true
	out, code := r.run(r.spec(t2Spec), "--save")
	if code != exitNotSaved || !strings.Contains(out, "did not change") {
		t.Fatalf("an unchanged file after save must exit 8, got %d\n%s", code, out)
	}
	r2 := newApplyRig(t)
	r2.dialog = true
	if _, code := r2.run(r2.spec(t2Spec), "--save"); code != exitNotSaved {
		t.Fatalf("saved: dialog must exit 8, got %d", code)
	}
}

func TestApplySavedFileMismatches(t *testing.T) {
	// an attribute Max did not keep (sa textjustification on live.comment, rules/ui-faces.md)
	r := newApplyRig(t)
	spec := strings.Replace(t2Spec, `"fontsize": 11}`, `"fontsize": 11, "textjustification": 1}`, 1)
	r.dropOn["Title.textjustification"] = true
	out, code := r.run(r.spec(spec), "--save")
	if code != exitMismatch || !strings.Contains(out, "Title.textjustification not saved") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	// live.comment text given at creation is not saved
	r2 := newApplyRig(t)
	spec = strings.Replace(t2Spec, `"text": "live.comment"`, `"text": "live.comment Sine through a fixed gain"`, 1)
	out, code = r2.run(r2.spec(spec), "--save")
	if code != exitMismatch || !strings.Contains(out, "Title text") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	// a clamped box attribute
	r3 := newApplyRig(t)
	spec = strings.Replace(t2Spec, `"box": {"patching_rect": [30, 15, 300, null]}`, `"box": {"patching_rect": [30, 15, 300, 30]}`, 1)
	r3.f.failOp = func(op map[string]any) string {
		if p, _ := op["params"].(map[string]any); p["attr_name"] == "patching_rect" {
			p["attr_value"] = "30 15 300 48"
		}
		return ""
	}
	out, code = r3.run(r3.spec(spec), "--save")
	if code != exitMismatch || !strings.Contains(out, "box Title.patching_rect") {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

func TestApplyFullFlagsExtras(t *testing.T) {
	r := newApplyRig(t)
	r.f.objects["Stray"], r.f.texts["Stray"] = "print", "print"
	if out, code := r.run(r.spec(t2Spec)); code != 0 {
		t.Fatalf("without --full extras pass, exit %d\n%s", code, out)
	}
	out, code := r.run(r.spec(t2Spec), "--skip-batch", "--full")
	if code != exitMismatch || !strings.Contains(out, "EXTRA object Stray") {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

func TestApplyNamesTemplateBoxesFirst(t *testing.T) {
	r := newApplyRig(t)
	r.f.objects["obj-3"], r.f.texts["obj-3"] = "plugin~", "plugin~"
	spec := strings.Replace(t2Spec, `"objects": [`, `"remove": ["obj-3"], "objects": [`, 1)
	out, code := r.run(r.spec(spec))
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	acts := r.f.actions()
	li, bi := -1, -1
	for i, a := range acts {
		if a == "assign_varnames" && li < 0 {
			li = i
		}
		if a == "batch_operations" && bi < 0 {
			bi = i
		}
	}
	if li < 0 || li > bi {
		t.Fatalf("avn must run before the batch when the spec names obj-N boxes: %v", acts)
	}
	if _, still := r.f.objects["obj-3"]; still {
		t.Fatal("obj-3 should be removed")
	}
}

func TestApplyBadSpec(t *testing.T) {
	r := newApplyRig(t)
	for _, bad := range []string{`{"patcher": "PATCH", "objects": [{"name": "A"}]}`, `{"patcher": "PATCH", "objects": [], "connections": [["A", "x", "B", 0]]}`, `{"patcher": "PATCH", "bogus": 1, "objects": []}`, `not json`} {
		if out, code := r.run(r.spec(bad)); code != exitSpecInvalid {
			t.Errorf("%s: exit %d\n%s", bad, code, out)
		}
	}
	if len(r.f.calls) != 0 {
		t.Fatal("a bad spec sends nothing")
	}
}

func TestApplyNumberBoxTextIsItsValue(t *testing.T) {
	r := newApplyRig(t)
	spec := `{"patcher": "PATCH", "objects": [{"name": "N", "text": "number", "pos": [10, 10]}, {"name": "F", "text": "flonum", "pos": [60, 10]}]}`
	if out, code := r.run(r.spec(spec)); code != 0 {
		t.Fatalf("build exit %d\n%s", code, out)
	}
	r.f.texts["N"], r.f.texts["F"] = "0", "0.25" // Max reports a number box's value as its box text
	if out, code := r.run(r.spec(spec), "--skip-batch"); code != 0 {
		t.Fatalf("a number box's value is not a text mismatch, exit %d\n%s", code, out)
	}
}

func TestApplyDryRunSendsNothing(t *testing.T) {
	r := newApplyRig(t)
	out, code := r.run(r.spec(t2Spec), "--dry-run")
	if code != 0 || len(r.f.calls) != 0 {
		t.Fatalf("exit %d, calls %v\n%s", code, r.f.actions(), out)
	}
	mustContain(t, out, "op add_object", "dry run, 12 batch operation(s), nothing sent")
}

func TestBatchOpsKeepsSpecOrderAndFloats(t *testing.T) {
	s, err := ParseSpec([]byte(`{"patcher":"x.maxpat","patcher_attrs":{"b":1,"a":[1,2]},"remove":["obj-1"],
	 "objects":[{"name":"P","text":"pack 0. 0.","attrs":{"z":"1","y":25.0},"msgs":["set 1"],"box":{"presentation_rect":[1,2,3,null]}}],
	 "connections":[["P",0,"P",1]]}`))
	if err != nil {
		t.Fatal(err)
	}
	ops, sba := s.BatchOps()
	var got []string
	for _, o := range ops {
		b, _ := json.Marshal(o.Params)
		got = append(got, o.Action+" "+string(b))
	}
	want := []string{
		`get_avoid_rect_position {}`,
		`patcher_setattr {"attr_name":"b","attr_value":"1"}`,
		`patcher_setattr {"attr_name":"a","attr_value":"1 2"}`,
		`remove_object {"ignore_missing":true,"varname":"obj-1"}`,
		`add_object {"args":["0.","0."],"obj_type":"pack","position":[30,30],"varname":"P"}`,
		`set_object_attribute {"attr_name":"z","attr_value":"1","varname":"P"}`,
		`set_object_attribute {"attr_name":"y","attr_value":"25.0","varname":"P"}`,
		`send_message_to_object {"message":"set 1","varname":"P"}`,
		`set_object_attribute {"attr_name":"presentation_rect","attr_value":"1 2 3 0","varname":"P"}`,
		`connect_objects {"dst_varname":"P","inlet_idx":1,"outlet_idx":0,"src_varname":"P"}`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(sba) != 0 {
		t.Fatalf("ops:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
