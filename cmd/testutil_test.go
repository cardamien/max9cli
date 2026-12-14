// cmd/testutil_test.go — fake transport and CLI runner for cmd tests (no Max needed).
package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// fakeCall records one request sent through sendFunc.
type fakeCall struct {
	Action string
	Params map[string]any
}

// fakeMax is a small in-memory model of the agent: named objects and cords,
// with batch_operations following the dispatcher's semantics (stop at the first
// throwing operation, report {completed,total,results,errors}, success true).
type fakeMax struct {
	objects map[string]string            // varname -> obj_type
	cords   map[string]bool              // "src:out->dst:in"
	texts   map[string]string            // varname -> box text
	rects   map[string][]float64         // varname -> position
	attrs   map[string]map[string]string // varname -> attribute -> value as sent
	calls   []fakeCall
	// override answers a whole action (non-batch) when set.
	override map[string]func(params map[string]any) *transport.Response
	// failOp makes a batch operation throw with this message when it returns non-empty.
	failOp func(op map[string]any) string
}

func newFakeMax(existing ...string) *fakeMax {
	f := &fakeMax{objects: map[string]string{}, cords: map[string]bool{}, texts: map[string]string{},
		rects: map[string][]float64{}, attrs: map[string]map[string]string{},
		override: map[string]func(map[string]any) *transport.Response{}}
	for _, v := range existing {
		f.objects[v] = "existing"
	}
	return f
}

// ok builds a success response; the result goes through JSON so numbers are
// float64, as the real transport delivers them.
func ok(result any) *transport.Response {
	b, _ := json.Marshal(result)
	var r any
	_ = json.Unmarshal(b, &r)
	return &transport.Response{Success: true, Result: r}
}
func fail(msg string) *transport.Response {
	return &transport.Response{Success: false, Errors: []string{msg}}
}

// toParams round-trips through JSON so the fake sees what the agent would see.
func toParams(v any) map[string]any {
	b, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

func (f *fakeMax) send(_ string, _ string, action string, params map[string]any) (*transport.Response, error) {
	p := toParams(params)
	f.calls = append(f.calls, fakeCall{Action: action, Params: p})
	if h, okh := f.override[action]; okh {
		return h(p), nil
	}
	switch action {
	case "batch_operations":
		return f.batch(p), nil
	case "get_objects_in_patch":
		// Same shape as the agent's listing: named boxes only (the fake has no unnamed ones).
		var boxes []any
		for _, v := range f.names() {
			boxes = append(boxes, map[string]any{"box": map[string]any{"varname": v, "unnamed": false, "text": f.objects[v]}})
		}
		return ok(map[string]any{"boxes": boxes, "lines": []any{}}), nil
	case "get_boxtext":
		v, _ := p["varname"].(string)
		if _, exists := f.objects[v]; !exists {
			return fail("Object not found: " + v), nil
		}
		return ok(map[string]any{"varname": v, "text": f.objects[v]}), nil
	}
	return ok(nil), nil
}

func (f *fakeMax) batch(p map[string]any) *transport.Response {
	ops, _ := p["operations"].([]any)
	stop, _ := p["stop_on_error"].(bool)
	var results []any
	var errs []any
	completed := 0
	for i, raw := range ops {
		op, _ := raw.(map[string]any)
		action, _ := op["action"].(string)
		params, _ := op["params"].(map[string]any)
		if params == nil {
			params = map[string]any{}
		}
		msg := ""
		if f.failOp != nil {
			msg = f.failOp(op)
		}
		if msg == "" {
			msg = f.apply(action, params)
		}
		if msg != "" {
			errs = append(errs, map[string]any{"index": i, "action": action, "error": msg})
			results = append(results, nil)
			if stop {
				break
			}
			continue
		}
		results = append(results, map[string]any{"ok": true})
		completed++
	}
	return ok(map[string]any{"completed": completed, "total": len(ops), "results": results, "errors": errs})
}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }
func num(m map[string]any, k string) int    { n, _ := m[k].(float64); return int(n) }

func (f *fakeMax) apply(action string, p map[string]any) string {
	switch action {
	case "get_avoid_rect_position", "patcher_getattr", "patcher_getattrnames":
		return ""
	case "add_object", "create_subpatcher", "add_subpatcher_io":
		v := str(p, "varname")
		if str(p, "obj_type") == "bogus" {
			return "'bogus' is not a valid Max object"
		}
		f.objects[v] = str(p, "obj_type")
		text := str(p, "obj_type")
		if a, ok := p["args"].([]any); ok {
			for _, x := range a {
				text += " " + fmt.Sprint(x)
			}
		}
		f.texts[v] = text
		if pos, ok := p["position"].([]any); ok && len(pos) == 2 {
			x, _ := pos[0].(float64)
			y, _ := pos[1].(float64)
			f.rects[v] = []float64{x, y}
		}
		f.attrs[v] = map[string]string{}
		return ""
	case "remove_object":
		v := str(p, "varname")
		if _, e := f.objects[v]; !e {
			return "Object not found: " + v
		}
		delete(f.objects, v)
		delete(f.texts, v)
		for k := range f.cords {
			if strings.HasPrefix(k, v+":") || strings.Contains(k, "->"+v+":") {
				delete(f.cords, k)
			}
		}
		return ""
	case "connect_objects":
		s, d := str(p, "src_varname"), str(p, "dst_varname")
		if _, e := f.objects[s]; !e {
			return "Source not found: " + s
		}
		if _, e := f.objects[d]; !e {
			return "Destination not found: " + d
		}
		f.cords[fmt.Sprintf("%s:%d->%s:%d", s, num(p, "outlet_idx"), d, num(p, "inlet_idx"))] = true
		return ""
	case "set_object_attribute":
		v := str(p, "varname")
		if _, e := f.objects[v]; !e {
			return "Object not found: " + v
		}
		if f.attrs[v] == nil {
			f.attrs[v] = map[string]string{}
		}
		f.attrs[v][str(p, "attr_name")] = str(p, "attr_value")
		return ""
	case "set_message_text", "send_message_to_object", "send_bang_to_object", "set_number", "move_object", "autofit_existing":
		v := str(p, "varname")
		if _, e := f.objects[v]; !e {
			return "Object not found: " + v
		}
		return ""
	}
	return ""
}

func (f *fakeMax) names() []string {
	var n []string
	for k := range f.objects {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

func (f *fakeMax) actions() []string {
	var a []string
	for _, c := range f.calls {
		a = append(a, c.Action)
	}
	return a
}

// resetFlags puts every flag of every command back to its default, because
// cobra keeps flag values between Execute calls in one process.
func resetFlags(c *cobra.Command) {
	reset := func(fl *pflag.Flag) {
		if sv, isSlice := fl.Value.(pflag.SliceValue); isSlice {
			_ = sv.Replace([]string{})
		} else {
			_ = fl.Value.Set(fl.DefValue)
		}
		fl.Changed = false
	}
	c.Flags().VisitAll(reset)
	c.PersistentFlags().VisitAll(reset)
	for _, sub := range c.Commands() {
		resetFlags(sub)
	}
}

// runCLI runs the CLI with a fake transport and returns stdout and the error RunE returned.
func runCLI(t *testing.T, f *fakeMax, args ...string) (string, error) {
	t.Helper()
	resetFlags(rootCmd)
	oldSend := sendFunc
	sendFunc = f.send
	defer func() { sendFunc = oldSend }()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	var errBuf bytes.Buffer
	rootCmd.SetErr(&errBuf)
	rootCmd.SetArgs(append([]string{"--session", "test"}, args...))
	rootCmd.SilenceUsage = true
	_, err := rootCmd.ExecuteC()
	w.Close()
	os.Stdout = oldStdout
	out, _ := io.ReadAll(r)
	return string(out), err
}

// writeTemp writes content to a file in t.TempDir and returns its path.
func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	p := t.TempDir() + "/" + name
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}
