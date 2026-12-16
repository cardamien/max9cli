package cmd

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Cardamien/max9cli/transport"
)

// Regression tests for fixes to failed-operation output, console ownership, apply duplicates, list
// attribute values and argument quoting.

func TestAddObjectFailsOnRefusedRequest(t *testing.T) { // #1
	f := newFakeMax()
	f.override["batch_operations"] = func(map[string]any) *transport.Response {
		return fail("NO TARGET: session 'test' has no target patcher")
	}
	out, err := runCLI(t, f, "--no-console-check", "ao", "number", "50", "50")
	if err == nil {
		t.Fatal("ao exited 0 on a refused request")
	}
	if strings.Contains(out, "+ number") {
		t.Errorf("ao printed a created line on failure: %q", out)
	}
	out, err = runCLI(t, f, "--no-console-check", "--json", "ao", "number", "50", "50")
	if err == nil || !strings.Contains(out, "NO TARGET") {
		t.Errorf("ao --json: err %v, out %q; want the JSON printed and an error", err, out)
	}
}

func TestCoordinatesMustBeNumbers(t *testing.T) { // #7
	f := newFakeMax()
	for _, args := range [][]string{
		{"ao", "prepend", "note", "200", "220"},
		{"ac", "cycle~", "abc", "50"},
		{"mo", "a", "x", "10"},
		{"am", "--spec", "toggle 10 y"},
	} {
		if _, err := runCLI(t, f, append([]string{"--no-console-check"}, args...)...); err == nil {
			t.Errorf("%v: a word as a coordinate was accepted", args)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("bad coordinates still reached the agent: %v", f.actions())
	}
	if _, err := runCLI(t, f, "--no-console-check", "ao", "number", "10", "auto"); err != nil {
		t.Errorf("ao with y=auto: %v", err)
	}
}

func TestAutoVarnameHasNoSpaces(t *testing.T) { // #7
	for _, in := range []string{"cycle~ 440", "live.dial", "+", "jit.gl.render ctx"} {
		v := autoVarname(in)
		if strings.ContainsAny(v, " ~.") || strings.HasPrefix(v, "_") {
			t.Errorf("autoVarname(%q) = %q", in, v)
		}
	}
}

func TestConfiguredAndChainValidate(t *testing.T) { // #7
	f := newFakeMax()
	if _, err := runCLI(t, f, "--no-console-check", "ac", "times~", "10", "10"); err == nil {
		t.Error("ac skipped the object validator")
	}
	if _, err := runCLI(t, f, "--no-console-check", "chain", "cycle~ 440", "times~"); err == nil {
		t.Error("chain skipped the object validator")
	}
	if w := preCreateWarnings("jsui", nil); !strings.Contains(w, "v8ui") {
		t.Errorf("no legacy warning for jsui: %q", w)
	}
}

func TestTargetChangesAreNotConsoleChecked(t *testing.T) { // #2
	for _, a := range []string{"switch_to_patcher", "enter_subpatcher", "exit_subpatcher", "enter_parent_patcher",
		"agent_lock", "agent_unlock", "console_owned"} {
		if !readOnlyActions[a] {
			t.Errorf("%s pays the console wait", a)
		}
	}
	if readOnlyActions["snapshot_list"] {
		t.Error("snapshot_list was removed from the agent")
	}
}

func TestConsoleOwnership(t *testing.T) { // #2
	o := consoleOwnership{others: []string{"inlet out of range: deleting patchcord", "doesn't understand zz"}}
	if !o.otherSession(`patchcord inlet out of range: deleting patchcord`) {
		t.Error("a line caught in another session's patcher stayed ours")
	}
	if !o.otherSession(`s1: doesn't understand "zz"`) {
		t.Error("Max.log quotes were not normalised")
	}
	if o.otherSession("newobj: zzbogus: No such object") {
		t.Error("a line no filter caught was given away")
	}
	o.own = []string{"doesn't understand zz"}
	if o.otherSession(`s1: doesn't understand "zz"`) {
		t.Error("a line caught in both sessions' patchers was given away")
	}
	if !hostOnlyRE.MatchString("live.banks: could not get parameter hub for this device") {
		t.Error("parameter hub line is not host-only")
	}
}

func TestApplyUpdatesExistingObjectsInPlace(t *testing.T) { // #4
	s, err := ParseSpec([]byte(`{"patcher":"x.maxpat","remove":["gone"],"objects":[
		{"name":"A","text":"cycle~ 440","attrs":{"_parameter_range":["Osc 1 Shape","Osc 2"]}},
		{"name":"B","text":"number"}],"connections":[["A",0,"B",0]]}`))
	if err != nil {
		t.Fatal(err)
	}
	ops, _ := s.BatchOpsWith(map[string]bool{"A": true})
	adds := 0
	for _, op := range ops {
		if op.Action == "add_object" {
			adds++
			if op.Params["varname"] == "A" {
				t.Error("an object already in the patcher was added again")
			}
		}
		if op.Action == "remove_object" && op.Params["ignore_missing"] != true {
			t.Error("remove is not tolerant of a box already gone")
		}
		if op.Action == "set_object_attribute" && op.Params["attr_name"] == "_parameter_range" {
			l, ok := op.Params["attr_value"].([]any)
			if !ok || len(l) != 2 {
				t.Errorf("enum list flattened: %#v", op.Params["attr_value"])
			}
		}
	}
	if adds != 1 {
		t.Errorf("want 1 add (B), got %d", adds)
	}
}

func TestSavedFileChecksEnumsAndTypes(t *testing.T) { // #4, #5
	s, err := ParseSpec([]byte(`{"patcher":"x.maxpat","objects":[
		{"name":"m","text":"live.menu","attrs":{"_parameter_range":["Osc 1 Shape","Osc 2"],"_parameter_initial":1}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	saved := func(enum []any, initial any) map[string]any {
		var pj map[string]any
		b, _ := json.Marshal(map[string]any{"patcher": map[string]any{"boxes": []any{map[string]any{"box": map[string]any{
			"varname": "m", "maxclass": "live.menu", "saved_attribute_attributes": map[string]any{"valueof": map[string]any{
				"parameter_enum": enum, "parameter_mmax": float64(len(enum) - 1), "parameter_initial": []any{initial},
			}}}}}}})
		_ = json.Unmarshal(b, &pj)
		return pj
	}
	if m := DiffSavedFile(s, saved([]any{"Osc 1 Shape", "Osc 2"}, 1.0)); len(m) != 0 {
		t.Errorf("a correct enum save failed: %v", m)
	}
	if m := DiffSavedFile(s, saved([]any{"Osc", "1", "Shape", "Osc", "2"}, 1.0)); len(m) != 1 {
		t.Errorf("an enum split on spaces passed: %v", m)
	}
	if m := DiffSavedFile(s, saved([]any{"Osc 1 Shape", "Osc 2"}, "1")); len(m) != 1 {
		t.Errorf("a number saved as a symbol passed: %v", m)
	}
}

func TestEveryCommandHasAGroupAndOneHelp(t *testing.T) { // #10
	setupGroups()
	helps := 0
	for _, c := range rootCmd.Commands() {
		if c.Name() == "help" {
			helps++
		}
		if c.GroupID == "" && c.Name() != "help" && c.Name() != "completion" && !c.Hidden {
			t.Errorf("%s has no group", c.Name())
		}
	}
	if helps > 1 {
		t.Errorf("help is registered %d times", helps)
	}
}

func TestListViews(t *testing.T) { // #10
	f := newFakeMax()
	f.override["get_objects_in_patch"] = func(map[string]any) *transport.Response {
		return ok(map[string]any{
			"boxes": []any{
				map[string]any{"box": map[string]any{"varname": "a", "maxclass": "newobj", "text": "cycle~ 440", "patching_rect": []any{10, 20, 60, 22}}},
				map[string]any{"box": map[string]any{"varname": "b", "maxclass": "comment", "text": "hi", "patching_rect": []any{10, 60, 60, 22}}},
			},
			"lines": []any{map[string]any{"patchline": map[string]any{"source": []any{"a", 0}, "destination": []any{"b", 0}}}},
		})
	}
	out, err := runCLI(t, f, "ls", "--names")
	if err != nil || out != "a\nb\n" {
		t.Errorf("ls --names = %q, %v", out, err)
	}
	out, err = runCLI(t, f, "ls", "--class", "cycle~", "--compact")
	if err != nil || !strings.Contains(out, `"name":"a"`) || strings.Contains(out, `"name":"b"`) || !strings.Contains(out, `["a",0,"b",0]`) {
		t.Errorf("ls --class cycle~ --compact = %q, %v", out, err)
	}
}

// Max 9.2.2 saves these two in valueof as parameter_enum_names and parameter_invisible.
func TestApplyAcceptsParameterEnumNames(t *testing.T) {
	v := validatorWith(t, objRow("live.tab", "m4l", 1, 3, "[]"))
	s := &Spec{}
	if err := json.Unmarshal([]byte(`{"objects":[{"name":"T","text":"live.tab","attrs":{"_parameter_enum_names":["First","Second"],"_parameter_invisible":3}}]}`), s); err != nil {
		t.Fatal(err)
	}
	for _, f := range ValidateSpec(s, v, nil) {
		if f.Code == "E-ATTR" {
			t.Errorf("refused: %+v", f)
		}
	}
}
