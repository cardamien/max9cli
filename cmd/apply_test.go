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

// staff-audit P1.4: characterization tests for the apply paths findings F-5, F-6, F-7, F-9, F-10, F-15 and
// F-18 will edit. A test named ...PinsFn asserts what apply does today, which finding F-n calls wrong: the
// fix for F-n changes that assertion, and only that one.

// removeOnFake makes the standalone remove_object request act on the fake's objects, as the agent does
// (the fake answers it with success and no effect otherwise).
func (r *applyRig) removeOnFake() {
	r.f.override["remove_object"] = func(p map[string]any) *transport.Response {
		if msg := r.f.apply("remove_object", p); msg != "" && p["ignore_missing"] != true {
			return fail(msg)
		}
		return ok(nil)
	}
}

func (r *applyRig) seed(name, text string) {
	r.f.objects[name], r.f.texts[name] = strings.Fields(text)[0], text
}

func indexOfAction(acts []string, want string) int {
	for i, a := range acts {
		if a == want {
			return i
		}
	}
	return -1
}

func TestApplyRelativeSpecPathFromThePatchFolder(t *testing.T) {
	r := newApplyRig(t)
	t.Chdir(r.dir)
	out, code := r.run(r.spec(`{"patcher": "probe.maxpat", "objects": [{"name": "V", "text": "cycle~ 440", "pos": [10, 10]}]}`))
	if code != 0 || r.batches() != 1 || indexOfAction(r.f.actions(), "switch_to_patcher") >= 0 {
		t.Fatalf("exit %d, actions %v\n%s", code, r.f.actions(), out)
	}
}

// F-5: a relative spec path is resolved from the working directory. An open patcher of the same name in
// another folder is not the target.
func TestApplyRelativeSpecPathNamesTheWorkingDirectoryFile(t *testing.T) {
	r := newApplyRig(t)
	other := t.TempDir() // holds another probe.maxpat; the open one is in r.dir
	os.WriteFile(filepath.Join(other, "probe.maxpat"), []byte(`{"patcher":{"boxes":[],"lines":[]}}`), 0o644)
	t.Chdir(other)
	out, code := r.run(r.spec(`{"patcher": "probe.maxpat", "objects": [{"name": "V", "text": "cycle~ 440", "pos": [10, 10]}]}`))
	if code != exitTarget || r.batches() != 0 || len(r.f.objects) != 0 {
		t.Fatalf("exit %d, want 4 and nothing sent; actions %v objects %v\n%s", code, r.f.actions(), r.f.names(), out)
	}
}

func TestSamePatcherFile(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	os.Mkdir(real, 0o755)
	file := filepath.Join(real, "p.maxpat")
	os.WriteFile(file, []byte("{}"), 0o644)
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "p.maxpat"), []byte("{}"), 0o644)
	gone := filepath.Join(dir, "unsaved.maxpat")
	for _, c := range []struct {
		fp, abs string
		want    bool
	}{
		{"Macintosh HD:" + file, file, true},
		{file, file, true},
		{"Macintosh HD:" + filepath.Join(link, "p.maxpat"), file, true}, // through a symlinked folder
		{"Macintosh HD:" + filepath.Join(dir, "p.maxpat"), file, false}, // same name, another folder
		{"Macintosh HD:" + file + "x", file, false},
		{"Macintosh HD:" + gone, gone, true}, // not on disk: compared by path
		{"p.maxpat", file, false},
		{"", file, false},
	} {
		if got := samePatcherFile(c.fp, c.abs); got != c.want {
			t.Errorf("samePatcherFile(%q, %q) = %v, want %v", c.fp, c.abs, got, c.want)
		}
	}
	if got := maxPathCandidates("Data:/a/b.maxpat"); len(got) != 2 || got[1] != "/Volumes/Data/a/b.maxpat" {
		t.Errorf("another volume: %v", got)
	}
}

// F-6: a build that failed is not saved; the first exit code stands.
func TestApplyDoesNotSaveAFailedBuild(t *testing.T) {
	twoBoxes := `{"patcher": "PATCH", "objects": [
	 {"name": "A", "text": "cycle~ 440", "pos": [10, 10]}, {"name": "B", "text": "cycle~ 220", "pos": [10, 60]}]}`
	notSaved := func(r *applyRig, out string, code, want int) {
		t.Helper()
		if code != want {
			t.Fatalf("exit %d, want %d\n%s", code, want, out)
		}
		if indexOfAction(r.f.actions(), "patcher_save") >= 0 {
			t.Fatalf("patcher_save was sent: %v\n%s", r.f.actions(), out)
		}
		if saved, _ := os.ReadFile(r.patch); string(saved) != `{"patcher":{"boxes":[],"lines":[]}}` {
			t.Fatalf("the file changed: %s", saved)
		}
		mustContain(t, out, "APPLY: not saved, the build failed")
	}

	r := newApplyRig(t) // batch error
	r.f.failOp = func(op map[string]any) string {
		if p, _ := op["params"].(map[string]any); op["action"] == "add_object" && p["varname"] == "B" {
			return "refused"
		}
		return ""
	}
	out, code := r.run(r.spec(twoBoxes), "--save")
	notSaved(r, out, code, exitBatch)

	r = newApplyRig(t) // readback mismatch
	r.seed("Stray", "print")
	out, code = r.run(r.spec(twoBoxes), "--save", "--full")
	notSaved(r, out, code, exitMismatch)

	r = newApplyRig(t) // console error
	r.f.failOp = func(op map[string]any) string {
		if op["action"] == "add_object" {
			r.log("cycle~: doesn't understand \"bogus\"")
		}
		return ""
	}
	out, code = r.run(r.spec(twoBoxes), "--save")
	notSaved(r, out, code, exitConsole)

	r = newApplyRig(t) // a clean build is still saved
	if out, code := r.run(r.spec(twoBoxes), "--save"); code != 0 || indexOfAction(r.f.actions(), "patcher_save") < 0 {
		t.Fatalf("exit %d, actions %v\n%s", code, r.f.actions(), out)
	}
}

// F-7: a name under both "remove" and "objects" is a bad spec; nothing is sent.
func TestApplyRemoveAndObjectsSameNameIsABadSpec(t *testing.T) {
	r := newApplyRig(t)
	r.seed("V", "cycle~ 440")
	for _, spec := range []string{
		`{"patcher": "PATCH", "remove": ["V"], "objects": [{"name": "V", "text": "cycle~ 440", "pos": [10, 10]}]}`,
		`{"patcher": "PATCH", "remove": ["V"], "objects": [{"name": "V", "existing": true, "text": "cycle~ 440"}]}`,
		`{"patcher": "PATCH", "objects": [{"name": "S", "text": "p sub", "patcher": {"remove": ["V"], "objects": [{"name": "V", "text": "cycle~ 440"}]}}]}`,
	} {
		out, code := r.run(r.spec(spec))
		if code != exitSpecInvalid || !strings.Contains(out, `"V" is under both "remove" and "objects"`) {
			t.Errorf("exit %d, want 3\n%s", code, out)
		}
	}
	if len(r.f.calls) != 0 || len(r.f.objects) != 1 {
		t.Fatalf("nothing may reach Max: %v, objects %v", r.f.actions(), r.f.names())
	}
	// Removing one name and declaring another is unchanged.
	if out, code := r.run(r.spec(`{"patcher": "PATCH", "remove": ["V"], "objects": [{"name": "W", "text": "cycle~ 440", "pos": [10, 10]}]}`)); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

// F-9: a listing the agent refuses is a failure, not an empty patch.
func TestApplyRefusedListing(t *testing.T) {
	refuse := func(r *applyRig) {
		r.f.override["get_objects_in_patch"] = func(map[string]any) *transport.Response { return fail("TARGET CLOSED") }
	}
	// Readback of an empty --full check.
	r := newApplyRig(t)
	refuse(r)
	out, code := r.run(r.spec(`{"patcher": "PATCH", "objects": []}`), "--skip-batch", "--full")
	if code != exitMismatch {
		t.Fatalf("exit %d, want 6\n%s", code, out)
	}
	mustContain(t, out, "READBACK refused: TARGET CLOSED")

	// Readback with objects: one line, not one MISSING per object.
	r = newApplyRig(t)
	refuse(r)
	out, code = r.run(r.spec(t2Spec), "--skip-batch")
	if code != exitMismatch || strings.Contains(out, "MISSING") {
		t.Fatalf("exit %d, want 6 and no MISSING lines\n%s", code, out)
	}
	mustContain(t, out, "READBACK refused: TARGET CLOSED")

	// The listing before the batch: nothing is built.
	r = newApplyRig(t)
	refuse(r)
	out, code = r.run(r.spec(t2Spec), "--save")
	if code != exitTarget || r.batches() != 0 || indexOfAction(r.f.actions(), "patcher_save") >= 0 {
		t.Fatalf("exit %d, want 4 and no batch or save: %v\n%s", code, r.f.actions(), out)
	}
	mustContain(t, out, "the target cannot be listed, nothing sent: TARGET CLOSED")
}

// F-10: a UI box of another class under a declared name is a mismatch; nothing is sent and nothing saved.
func TestApplyClassConflictOnUIBox(t *testing.T) {
	r := newApplyRig(t)
	r.seed("V", "live.dial")
	spec := r.spec(`{"patcher": "PATCH", "objects": [{"name": "V", "text": "live.slider", "pos": [10, 10]}]}`)
	out, code := r.run(spec, "--full", "--save", "--no-validate")
	if code != exitMismatch || r.batches() != 0 || indexOfAction(r.f.actions(), "patcher_save") >= 0 || indexOfAction(r.f.actions(), "remove_object") >= 0 {
		t.Fatalf("exit %d, want 6 with no batch, save or remove: %v\n%s", code, r.f.actions(), out)
	}
	mustContain(t, out, "CLASS V: spec live.slider, Max live.dial", "nothing sent")
	if r.f.objects["V"] != "live.dial" {
		t.Fatalf("V is now %q", r.f.objects["V"])
	}
	// The readback alone reports it too.
	out, code = r.run(spec, "--skip-batch", "--no-validate")
	if code != exitMismatch {
		t.Fatalf("--skip-batch: exit %d, want 6\n%s", code, out)
	}
	mustContain(t, out, "CLASS V: spec live.slider, Max live.dial")
}

func TestClassConflict(t *testing.T) {
	for _, c := range []struct {
		cls, mc string
		want    bool
	}{
		{"live.slider", "live.dial", true},
		{"cycle~", "live.dial", true}, // an object where a UI box is
		{"message", "cycle~", true},   // a UI box where an object is
		{"live.dial", "live.dial", false},
		{"*~", "times~", false}, // Max's internal class name for an object box
		{"t", "trigger", false},
		{"number", "newobj", false}, // a listing without a real class
		{"cycle~", "", false},
		// Max 9.2.1 reports these two UI classes under another name (checked live on all 56 UI classes).
		{"flonum", "number", false},
		{"mc.gain~", "gain~", false},
		{"flonum", "toggle", true},
	} {
		if got := classConflict(c.cls, c.mc); got != c.want {
			t.Errorf("classConflict(%q, %q) = %v, want %v", c.cls, c.mc, got, c.want)
		}
	}
}

func TestApplyClassChangeReplacesTheBox(t *testing.T) {
	r := newApplyRig(t)
	r.removeOnFake()
	r.seed("A", "cycle~ 440")
	r.seed("m9-replace-A", "print") // a box already using the spare name is left alone
	out, code := r.run(r.spec(`{"patcher": "PATCH", "objects": [{"name": "A", "text": "*~ 0.25", "pos": [10, 10]}]}`))
	if code != 0 || r.f.texts["A"] != "*~ 0.25" {
		t.Fatalf("exit %d, A is %q\n%s", code, r.f.texts["A"], out)
	}
	mustContain(t, out, "update: A changes class cycle~ -> *~, replaced")
	if names := strings.Join(r.f.names(), " "); names != "A m9-replace-A" || r.f.texts["m9-replace-A"] != "print" {
		t.Fatalf("objects %q (the spare box must be gone, the other kept)", names)
	}
	// Order: the new text is tried, then the original removed, then the batch builds.
	var seq []string
	for _, c := range r.f.calls {
		if c.Action == "remove_object" || c.Action == "batch_operations" {
			seq = append(seq, c.Action)
		}
	}
	if strings.Join(seq, " ") != "batch_operations remove_object batch_operations" {
		t.Fatalf("sequence %v", seq)
	}
}

// F-15: a class change whose new text makes no object leaves the original box and its cords.
func TestApplyFailedClassChangeKeepsTheBox(t *testing.T) {
	r := newApplyRig(t)
	r.removeOnFake()
	r.seed("A", "cycle~ 440")
	r.seed("Out", "ezdac~")
	r.f.cords["A:0->Out:0"] = true
	out, code := r.run(r.spec(`{"patcher": "PATCH", "objects": [{"name": "A", "text": "bogus", "pos": [10, 10]}]}`), "--no-validate", "--save")
	if code != exitBatch {
		t.Fatalf("exit %d, want 5\n%s", code, out)
	}
	mustContain(t, out, "BATCH ERROR replace A: 'bogus' is not a valid Max object", "the boxes in the patcher are unchanged")
	if r.f.texts["A"] != "cycle~ 440" || !r.f.cords["A:0->Out:0"] || len(r.f.objects) != 2 {
		t.Fatalf("objects %v cords %v", r.f.texts, r.f.cords)
	}
	if indexOfAction(r.f.actions(), "remove_object") >= 0 || r.batches() != 1 || indexOfAction(r.f.actions(), "patcher_save") >= 0 {
		t.Fatalf("only the trial batch may be sent: %v", r.f.actions())
	}
}

// F-18: apply names the boxes first (avn) for the suffixed label obj-N-K as it does for obj-N.
func TestApplyNamesBoxesForSuffixedLabels(t *testing.T) {
	for name, want := range map[string]bool{"obj-3": true, "obj-3-1": true, "obj-3-x": false, "myobj-3": false, "obj-": false} {
		s, err := ParseSpec([]byte(`{"patcher": "x.maxpat", "remove": ["` + name + `"]}`))
		if err != nil {
			t.Fatal(err)
		}
		if got := specUsesTemplateNames(s); got != want {
			t.Errorf("specUsesTemplateNames(remove %s) = %v, want %v", name, got, want)
		}
	}
	r := newApplyRig(t)
	r.seed("obj-3-1", "plugin~")
	out, code := r.run(r.spec(`{"patcher": "PATCH", "remove": ["obj-3-1"], "objects": []}`))
	if code != 0 || indexOfAction(r.f.actions(), "assign_varnames") < 0 || indexOfAction(r.f.actions(), "assign_varnames") > indexOfAction(r.f.actions(), "batch_operations") {
		t.Fatalf("exit %d, avn must run before the batch: %v\n%s", code, r.f.actions(), out)
	}
}

// staff-audit P1.5: box text tokens and spec documents, for findings F-8 and F-28.

func textTokensOf(t *testing.T, text string) []string {
	t.Helper()
	s, err := ParseSpec([]byte(`{"patcher": "x.maxpat", "objects": [{"name": "P", "text": ` + text + `}]}`))
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return s.Objects[0].TextTokens()
}

func TestSpecTextTokensStringsAndArrays(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{`"pack 25.0 0."`, "pack|25.0|0."},         // a string keeps every spelling
		{`"  cycle~   440 "`, "cycle~|440"},        // spaces collapse
		{`["pack", "25.0", "0."]`, "pack|25.0|0."}, // string elements keep theirs too
		{`["pack", 1, -2, 3.5]`, "pack|1|-2|3.5"},
		{`["pack", null]`, "pack|0"},
		{`["sel", "a b"]`, "sel|a b"}, // an element is one token, spaces included
	}
	for _, c := range cases {
		if got := strings.Join(textTokensOf(t, c.text), "|"); got != c.want {
			t.Errorf("%s: tokens %q, want %q", c.text, got, c.want)
		}
	}
}

// F-8: a number in array text keeps the spelling it has in the spec, as a number in string text does.
func TestSpecTextArrayNumbersKeepTheirSpelling(t *testing.T) {
	for text, want := range map[string]string{
		`["pack", 25.0, 0.0]`: "pack|25.0|0.0",
		`["pack", 1e3]`:       "pack|1e3",
		`["pack", 0.10]`:      "pack|0.10",
		`["pack", 7, -0.5]`:   "pack|7|-0.5",
	} {
		if got := strings.Join(textTokensOf(t, text), "|"); got != want {
			t.Errorf("%s: tokens %q, want %q", text, got, want)
		}
	}
	r := newApplyRig(t)
	out, code := r.run(r.spec(`{"patcher": "x.maxpat", "objects": [{"name": "P", "text": ["pack", 25.0, 0.0]}]}`), "--no-validate", "--dry-run")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	mustContain(t, out, `"args":["25.0","0.0"]`)
}

func TestSpecDocuments(t *testing.T) {
	good := []string{
		`{"patcher": "x.maxpat"}`,
		"  {\"patcher\": \"x.maxpat\"}\n\n", // surrounding whitespace
	}
	for _, g := range good {
		if s, err := ParseSpec([]byte(g)); err != nil || s.Patcher != "x.maxpat" {
			t.Errorf("%q: %+v, %v", g, s, err)
		}
	}
	for _, bad := range []string{``, `[]`, `{"patcher": "x.maxpat"`, `{"patcher": "x.maxpat", "nope": 1}`} {
		if _, err := ParseSpec([]byte(bad)); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

func TestSpecConcatenatedDocumentsAreRejected(t *testing.T) {
	// F-28: text after the first JSON value is an error, a second spec included.
	for _, doc := range []string{`{"patcher": "x.maxpat"}{"patcher": "y.maxpat"}`, `{"patcher": "x.maxpat"} trailing`, `{"patcher": "x.maxpat"}]`} {
		if s, err := ParseSpec([]byte(doc)); err == nil || !strings.Contains(err.Error(), "one spec per file") {
			t.Errorf("%q: %+v, %v", doc, s, err)
		}
	}
	if s, err := ParseSpec([]byte("{\"patcher\": \"x.maxpat\"} \n\t\r\n")); err != nil || s.Patcher != "x.maxpat" {
		t.Errorf("trailing whitespace: %+v, %v", s, err)
	}
	r := newApplyRig(t)
	out, code := r.run(r.spec(`{"patcher":"x.maxpat"}{"patcher":"y.maxpat"}`), "--no-validate", "--dry-run")
	if code != 3 {
		t.Fatalf("exit %d, want 3\n%s", code, out)
	}
	if len(r.f.calls) != 0 {
		t.Fatalf("sent to Max: %v", r.f.calls)
	}
}

// EXT-1: a dry run with --json lists the planned batch and box attributes, as the plain output does.
func dryRunJSON(t *testing.T, r *applyRig, body string, args ...string) (map[string]json.RawMessage, int) {
	t.Helper()
	out, code := r.run(append([]string{r.spec(body), "--json"}, args...)...)
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	return m, code
}

func TestApplyDryRunJSONListsOperations(t *testing.T) {
	r := newApplyRig(t)
	body := `{"patcher": "x.maxpat", "objects": [{"name": "Osc", "text": "cycle~ 440", "pos": [10, 20]},
	 {"name": "P", "text": ["pack", 25.0, 0.0]}], "connections": [["Osc", 0, "P", 0]]}`
	m, code := dryRunJSON(t, r, body, "--no-validate", "--dry-run")
	if code != 0 || len(r.f.calls) != 0 {
		t.Fatalf("exit %d, calls %v", code, r.f.actions())
	}
	var ops []batchOp
	if err := json.Unmarshal(m["operations"], &ops); err != nil {
		t.Fatalf("operations: %v in %s", err, m["operations"])
	}
	spec, _ := ParseSpec([]byte(body))
	want, _ := spec.BatchOps()
	got, _ := json.Marshal(ops)
	wantJSON, _ := json.Marshal(want)
	if string(got) != string(wantJSON) {
		t.Fatalf("operations\n got %s\nwant %s", got, wantJSON)
	}
	// Order and spelling as sent: preflight, adds in spec order, then cords; 25.0 keeps its spelling.
	mustContain(t, string(m["operations"]), `"get_avoid_rect_position"`, `"25.0"`, `"connect_objects"`)
	if _, ok := m["box_attributes"]; ok {
		t.Errorf("box_attributes present without box_via sba: %s", m["box_attributes"])
	}
}

func TestApplyDryRunJSONListsBoxAttributes(t *testing.T) {
	r := newApplyRig(t)
	m, code := dryRunJSON(t, r, `{"patcher": "x.maxpat", "box_via": "sba",
	 "objects": [{"name": "T", "text": "toggle", "box": {"presentation": 1, "presentation_rect": [15, 24, 41, 48]}}]}`,
		"--no-validate", "--dry-run")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var sba []map[string]string
	if err := json.Unmarshal(m["box_attributes"], &sba); err != nil {
		t.Fatalf("box_attributes: %v in %s", err, m["box_attributes"])
	}
	if len(sba) != 2 || sba[0]["varname"] != "T" || sba[0]["attr"] != "presentation" || sba[0]["value"] != "1" ||
		sba[1]["attr"] != "presentation_rect" || sba[1]["value"] != "15 24 41 48" {
		t.Fatalf("box_attributes = %v", sba)
	}
	if strings.Contains(string(m["operations"]), "presentation") {
		t.Errorf("a box attribute sent with sba is also in the batch: %s", m["operations"])
	}
}

func TestApplyJSONWithoutPlanHasNoOperations(t *testing.T) {
	r := newApplyRig(t)
	// Exit 3: nothing was planned.
	m, code := dryRunJSON(t, r, `{"patcher":"x.maxpat"}{"patcher":"y.maxpat"}`, "--no-validate", "--dry-run")
	if code != 3 {
		t.Fatalf("exit %d, want 3", code)
	}
	for _, k := range []string{"operations", "box_attributes"} {
		if _, ok := m[k]; ok {
			t.Errorf("exit 3 report has %s", k)
		}
	}
	// A run that is not a dry run keeps its report as before.
	r2 := newApplyRig(t)
	m, _ = dryRunJSON(t, r2, t2Spec)
	for _, k := range []string{"operations", "box_attributes"} {
		if _, ok := m[k]; ok {
			t.Errorf("non-dry run report has %s", k)
		}
	}
}
