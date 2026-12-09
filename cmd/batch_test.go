// cmd/batch_test.go — exit codes, cob parsing and batch --rollback, against a fake transport.
package cmd

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Cardamien/max9cli/transport"
)

// --- printResponse: failures must be errors with and without --json ---

func TestPrintResponseFailureIsErrorWithoutJSON(t *testing.T) {
	f := newFakeMax()
	f.override["get_object_connections"] = func(map[string]any) *transport.Response { return fail("Object not found: x") }
	_, err := runCLI(t, f, "cn", "x")
	if err == nil {
		t.Fatal("expected an error for success:false without --json")
	}
}

func TestPrintResponseFailureIsErrorWithJSON(t *testing.T) {
	f := newFakeMax()
	f.override["get_object_connections"] = func(map[string]any) *transport.Response { return fail("Object not found: x") }
	out, err := runCLI(t, f, "--json", "cn", "x")
	if err == nil {
		t.Fatal("expected an error for success:false under --json (exit code must be non-zero)")
	}
	var r transport.Response
	if jerr := json.Unmarshal([]byte(out), &r); jerr != nil {
		t.Fatalf("stdout must still hold the JSON response, got %q (%v)", out, jerr)
	}
	if r.Success || len(r.Errors) != 1 {
		t.Fatalf("JSON on stdout should carry the failure, got %+v", r)
	}
}

func TestPrintResponseSuccessWithJSON(t *testing.T) {
	f := newFakeMax()
	f.override["get_object_connections"] = func(map[string]any) *transport.Response { return ok(map[string]any{"inputs": []any{}}) }
	out, err := runCLI(t, f, "--json", "cn", "x")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, `"success": true`) {
		t.Fatalf("expected JSON success on stdout, got %q", out)
	}
}

// --- batch (generic) ---

const badBatch = `[
 {"action":"get_avoid_rect_position","params":{}},
 {"action":"add_object","params":{"obj_type":"cycle~","args":["440"],"position":[50,100],"varname":"osc"}},
 {"action":"connect_objects","params":{"src_varname":"osc","outlet_idx":0,"dst_varname":"missing","inlet_idx":0}},
 {"action":"add_object","params":{"obj_type":"ezdac~","position":[50,200],"varname":"dac"}}
]`

func TestBatchOperationErrorIsErrorWithoutJSON(t *testing.T) {
	f := newFakeMax()
	_, err := runCLI(t, f, "batch", "--file", writeTemp(t, "b.json", badBatch))
	if err == nil {
		t.Fatal("batch with a failing operation must return an error")
	}
	if !strings.Contains(err.Error(), "2/4") || !strings.Contains(err.Error(), "Destination not found: missing") {
		t.Fatalf("error should report completed/total and the failing op, got %v", err)
	}
}

func TestBatchOperationErrorIsErrorWithJSON(t *testing.T) {
	f := newFakeMax()
	out, err := runCLI(t, f, "--json", "batch", "--file", writeTemp(t, "b.json", badBatch))
	if err == nil {
		t.Fatal("batch --json with a failing operation must return an error")
	}
	if !strings.Contains(out, `"errors"`) || !strings.Contains(out, "missing") {
		t.Fatalf("JSON result must still be printed on stdout, got %q", out)
	}
}

func TestBatchCleanSucceeds(t *testing.T) {
	f := newFakeMax()
	good := `[{"action":"add_object","params":{"obj_type":"cycle~","position":[1,2],"varname":"osc"}}]`
	if _, err := runCLI(t, f, "batch", "--file", writeTemp(t, "g.json", good)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(f.names(), []string{"osc"}) {
		t.Fatalf("objects = %v", f.names())
	}
}

// --- batch --rollback ---

func TestBatchRollbackRemovesCreatedObjects(t *testing.T) {
	f := newFakeMax("existing_a")
	_, err := runCLI(t, f, "batch", "--rollback", "--file", writeTemp(t, "b.json", badBatch))
	if err == nil {
		t.Fatal("rollback does not turn a failed batch into success")
	}
	if !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("error should say what was rolled back, got %v", err)
	}
	if !reflect.DeepEqual(f.names(), []string{"existing_a"}) {
		t.Fatalf("created objects must be removed, existing ones kept; objects = %v", f.names())
	}
}

func TestBatchRollbackRemovesPartiallyCreatedFailingObject(t *testing.T) {
	f := newFakeMax()
	// The agent created the box and then threw (as with a jbogus check after creation).
	f.failOp = func(op map[string]any) string {
		p, _ := op["params"].(map[string]any)
		if op["action"] == "add_object" && p["varname"] == "b" {
			f.objects["b"] = "jbogus"
			return "bad object"
		}
		return ""
	}
	spec := `[{"action":"add_object","params":{"obj_type":"t","position":[0,0],"varname":"a"}},
	          {"action":"add_object","params":{"obj_type":"x","position":[0,0],"varname":"b"}}]`
	if _, err := runCLI(t, f, "batch", "--rollback", "--file", writeTemp(t, "b.json", spec)); err == nil {
		t.Fatal("expected error")
	}
	if len(f.names()) != 0 {
		t.Fatalf("both a and the half-made b must be removed; objects = %v", f.names())
	}
}

func TestBatchRollbackNotNeededOnSuccess(t *testing.T) {
	f := newFakeMax()
	good := `[{"action":"add_object","params":{"obj_type":"cycle~","position":[1,2],"varname":"osc"}}]`
	if _, err := runCLI(t, f, "batch", "--rollback", "--file", writeTemp(t, "g.json", good)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, c := range f.calls {
		if c.Action == "batch_operations" {
			ops, _ := c.Params["operations"].([]any)
			for _, o := range ops {
				if o.(map[string]any)["action"] == "remove_object" {
					t.Fatal("no remove_object may be sent when the batch succeeds")
				}
			}
		}
	}
	if !reflect.DeepEqual(f.names(), []string{"osc"}) {
		t.Fatalf("objects = %v", f.names())
	}
}

func TestBatchRollbackRefusesUndoableOps(t *testing.T) {
	cases := map[string]string{
		"remove":          `[{"action":"remove_object","params":{"varname":"existing_a"}}]`,
		"disconnect":      `[{"action":"disconnect_objects","params":{"src_varname":"existing_a","outlet_idx":0,"dst_varname":"existing_b","inlet_idx":0}}]`,
		"patcher attr":    `[{"action":"patcher_setattr","params":{"attr_name":"title","attr_value":"x"}}]`,
		"attr on old obj": `[{"action":"set_object_attribute","params":{"varname":"existing_a","attr_name":"x","attr_value":"1"}}]`,
		"cord old to old": `[{"action":"connect_objects","params":{"src_varname":"existing_a","outlet_idx":0,"dst_varname":"existing_b","inlet_idx":0}}]`,
		"no varname":      `[{"action":"add_object","params":{"obj_type":"t","position":[0,0]}}]`,
		"dup varname":     `[{"action":"add_object","params":{"obj_type":"t","position":[0,0],"varname":"n"}},{"action":"add_object","params":{"obj_type":"t","position":[0,0],"varname":"n"}}]`,
	}
	for name, spec := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFakeMax("existing_a", "existing_b")
			_, err := runCLI(t, f, "batch", "--rollback", "--file", writeTemp(t, "r.json", spec))
			if err == nil || !strings.Contains(err.Error(), "--rollback refused") {
				t.Fatalf("expected a --rollback refusal, got %v", err)
			}
			for _, a := range f.actions() {
				if a == "batch_operations" {
					t.Fatal("nothing may be sent to Max when --rollback is refused")
				}
			}
		})
	}
}

func TestBatchRollbackRefusesExistingVarname(t *testing.T) {
	f := newFakeMax("osc")
	spec := `[{"action":"add_object","params":{"obj_type":"cycle~","position":[1,2],"varname":"osc"}}]`
	_, err := runCLI(t, f, "batch", "--rollback", "--file", writeTemp(t, "r.json", spec))
	if err == nil || !strings.Contains(err.Error(), "--rollback refused") || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected refusal for a varname that already exists, got %v", err)
	}
	if f.objects["osc"] != "existing" {
		t.Fatal("the existing object must be untouched")
	}
}

func TestBatchRollbackAllowsCordsAndAttrsOnCreatedObjects(t *testing.T) {
	f := newFakeMax("existing_a")
	spec := `[{"action":"add_object","params":{"obj_type":"t","position":[0,0],"varname":"n"}},
	 {"action":"set_object_attribute","params":{"varname":"n","attr_name":"x","attr_value":"1"}},
	 {"action":"connect_objects","params":{"src_varname":"existing_a","outlet_idx":0,"dst_varname":"n","inlet_idx":0}},
	 {"action":"connect_objects","params":{"src_varname":"n","outlet_idx":0,"dst_varname":"nope","inlet_idx":0}}]`
	_, err := runCLI(t, f, "batch", "--rollback", "--file", writeTemp(t, "r.json", spec))
	if err == nil {
		t.Fatal("expected error from the bad cord")
	}
	if !reflect.DeepEqual(f.names(), []string{"existing_a"}) || len(f.cords) != 0 {
		t.Fatalf("rollback must leave only the pre-existing object and no cords; objects=%v cords=%v", f.names(), f.cords)
	}
}

// --- set-attrs-batch (sab) ---

func TestSetAttrsBatchOperationErrorIsError(t *testing.T) {
	for _, js := range []bool{false, true} {
		f := newFakeMax() // object "d" does not exist -> every set fails
		args := []string{"sab", "d", "a=1", "b=2"}
		if js {
			args = append([]string{"--json"}, args...)
		}
		out, err := runCLI(t, f, args...)
		if err == nil {
			t.Fatalf("sab on a missing object must fail (json=%v)", js)
		}
		if js && !strings.Contains(out, "Object not found") {
			t.Fatalf("JSON must be printed under --json, got %q", out)
		}
		if !js && strings.Contains(out, "attrs set") {
			t.Fatalf("must not print the success line, got %q", out)
		}
	}
}

// --- connect-batch (cob) ---

func cordParams(f *fakeMax) [][4]any {
	var got [][4]any
	for _, c := range f.calls {
		if c.Action != "batch_operations" {
			continue
		}
		ops, _ := c.Params["operations"].([]any)
		for _, o := range ops {
			om := o.(map[string]any)
			if om["action"] != "connect_objects" {
				continue
			}
			p := om["params"].(map[string]any)
			got = append(got, [4]any{p["src_varname"], int(p["outlet_idx"].(float64)), p["dst_varname"], int(p["inlet_idx"].(float64))})
		}
	}
	return got
}

func TestConnectBatchBadEndpointIsError(t *testing.T) {
	for _, js := range []bool{false, true} {
		f := newFakeMax("a", "b", "c")
		args := []string{"cob", "a:0-b:0", "b:0-nope:0", "b:0-c:0"}
		if js {
			args = append([]string{"--json"}, args...)
		}
		out, err := runCLI(t, f, args...)
		if err == nil {
			t.Fatalf("cob with a bad endpoint must fail (json=%v)", js)
		}
		if !strings.Contains(err.Error(), "1/3") {
			t.Fatalf("error must report cords made (1/3), got %v", err)
		}
		if !js && strings.Contains(out, "b:0-c:0") {
			t.Fatalf("must not list unmade cords as made, got %q", out)
		}
	}
}

func TestConnectBatchHyphenatedVarnames(t *testing.T) {
	f := newFakeMax("obj-9", "my-dac", "B", "x-1")
	if _, err := runCLI(t, f, "cob", "obj-9:0-B:0", "x-1:2-my-dac:1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := [][4]any{{"obj-9", 0, "B", 0}, {"x-1", 2, "my-dac", 1}}
	if got := cordParams(f); !reflect.DeepEqual(got, want) {
		t.Fatalf("parsed cords = %v, want %v", got, want)
	}
}

func TestConnectBatchDashedBusNames(t *testing.T) {
	f := newFakeMax("---afill", "---step3")
	if _, err := runCLI(t, f, "cob", "--", "---afill:0----step3:1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := [][4]any{{"---afill", 0, "---step3", 1}}
	if got := cordParams(f); !reflect.DeepEqual(got, want) {
		t.Fatalf("parsed cords = %v, want %v", got, want)
	}
}

func TestConnectBatchInvalidSpecs(t *testing.T) {
	for _, spec := range []string{"a0-b0", "a:x-b:0", "a:0-b:y", "a:0b:0", ":0-b:0", "a:0-:0", "a:0-b:0-c:0"} {
		t.Run(spec, func(t *testing.T) {
			f := newFakeMax("a", "b", "c")
			_, err := runCLI(t, f, "cob", spec)
			if err == nil {
				t.Fatalf("spec %q must be rejected", spec)
			}
			for _, a := range f.actions() {
				if a == "batch_operations" {
					t.Fatalf("nothing may be sent for invalid spec %q", spec)
				}
			}
		})
	}
}

// --- composites keep their errors and print JSON under --json ---

func TestAddConfiguredJSONPrintsAndFails(t *testing.T) {
	f := newFakeMax()
	out, err := runCLI(t, f, "--json", "ac", "bogus", "1", "2", "--varname", "q")
	if err == nil {
		t.Fatal("ac with a failing add must return an error")
	}
	if !strings.Contains(out, "not a valid Max object") {
		t.Fatalf("JSON must be printed under --json, got %q", out)
	}
}

func TestAddChainAndManyFailWithoutJSON(t *testing.T) {
	f := newFakeMax()
	if _, err := runCLI(t, f, "chain", "cycle~", "bogus", "--varnames", "a,b"); err == nil {
		t.Fatal("chain with a failing add must return an error")
	}
	f = newFakeMax()
	if _, err := runCLI(t, f, "am", "--spec", "bogus 1 2 --varname z"); err == nil {
		t.Fatal("am with a failing add must return an error")
	}
}

// --rollback checks existence with one listing per phase, not one get_boxtext per name (3N+2 round trips).
func TestBatchRollbackRoundTrips(t *testing.T) {
	f := newFakeMax("existing_a")
	var ops []string
	for i := 0; i < 10; i++ {
		ops = append(ops, fmt.Sprintf(`{"action":"add_object","params":{"obj_type":"t","position":[0,0],"varname":"n%d"}}`, i))
	}
	ops = append(ops, `{"action":"add_object","params":{"obj_type":"bogus","position":[0,0],"varname":"bad"}}`)
	if _, err := runCLI(t, f, "batch", "--rollback", "--file", writeTemp(t, "r.json", "["+strings.Join(ops, ",")+"]")); err == nil {
		t.Fatal("expected the failed batch to report an error")
	}
	if !reflect.DeepEqual(f.names(), []string{"existing_a"}) {
		t.Fatalf("created objects must be removed; objects = %v", f.names())
	}
	if n := len(f.actions()); n > 5 {
		t.Fatalf("%d round trips for 11 planned objects, want at most 5: %v", n, f.actions())
	}
}
