// cmd/apply_spec.go — declarative patch spec for `max9cli apply`, and its translation into one batch.
//
// Spec (JSON):
//
//	{
//	  "patcher": "patches/x.maxpat",          // file of the target patcher (relative to the working directory or absolute)
//	  "context": "max" | "gen",               // gen = the spec describes the inside of a gen~ (validator only)
//	  "search_dirs": ["patches/lib"],         // extra folders for abstractions, .gendsp and poly~ voices
//	  "patcher_attrs": {"openinpresentation": 1},
//	  "remove": ["obj-2"],                     // boxes to delete first (template boxes)
//	  "box_via": "sba",                        // optional: send box attributes with setboxattr instead of the batch
//	  "objects": [
//	    {"name": "Osc", "text": "cycle~ 440", "pos": [50, 100],
//	     "attrs": {"_parameter_longname": "Rate"},              // object attributes (sa)
//	     "box":   {"presentation": 1, "presentation_rect": [15, 24, 41, 48]},  // box attributes; null = Max decides
//	     "msgs":  ["set Title"],                                 // messages sent after creation
//	     "existing": true,                                       // already in the patcher: not created, still checked
//	     "io": [2, 1], "expose": true, "code": "...",            // validator hints
//	     "patcher": {...nested spec...}}                         // embedded subpatcher contents (validator only)
//	  ],
//	  "connections": [["Osc", 0, "Gain", 0]]
//	}
package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// SpecObject is one box of a spec.
type SpecObject struct {
	Name     string          `json:"name"`
	Text     json.RawMessage `json:"text"`
	Pos      []float64       `json:"pos,omitempty"`
	Attrs    orderedMap      `json:"attrs,omitempty"`
	Box      orderedMap      `json:"box,omitempty"`
	Msgs     []any           `json:"msgs,omitempty"`
	Existing bool            `json:"existing,omitempty"`
	IO       []int           `json:"io,omitempty"`
	Expose   *bool           `json:"expose,omitempty"`
	Code     string          `json:"code,omitempty"`
	Patcher  *Spec           `json:"patcher,omitempty"`
}

// Spec is a whole patch (or nested subpatcher) description.
type Spec struct {
	Patcher      string       `json:"patcher"`
	Context      string       `json:"context,omitempty"`
	SearchDirs   []string     `json:"search_dirs,omitempty"`
	PatcherAttrs orderedMap   `json:"patcher_attrs,omitempty"`
	Remove       []string     `json:"remove,omitempty"`
	BoxVia       string       `json:"box_via,omitempty"`
	Objects      []SpecObject `json:"objects"`
	Connections  [][]any      `json:"connections,omitempty"`
}

// Cord is a parsed connection.
type Cord struct {
	Src    string
	Outlet int
	Dst    string
	Inlet  int
}

func (c Cord) String() string { return fmt.Sprintf("%s:%d -> %s:%d", c.Src, c.Outlet, c.Dst, c.Inlet) }

// orderedMap keeps JSON key order so batch operations follow the spec's order.
type orderedMap struct {
	Keys   []string
	Values map[string]any
}

func (m *orderedMap) UnmarshalJSON(b []byte) error {
	m.Values = map[string]any{}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	t, err := dec.Token()
	if err != nil {
		return err
	}
	if t == nil {
		return nil
	}
	if d, ok := t.(json.Delim); !ok || d != '{' {
		return fmt.Errorf("expected an object")
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return err
		}
		k := kt.(string)
		var v any
		if err := dec.Decode(&v); err != nil {
			return err
		}
		if _, dup := m.Values[k]; !dup { // a repeated key keeps its first place and the last value, as in JSON
			m.Keys = append(m.Keys, k)
		}
		m.Values[k] = v
	}
	_, err = dec.Token()
	return err
}

func (m orderedMap) MarshalJSON() ([]byte, error) { return json.Marshal(m.Values) }

// TextTokens returns the box text as tokens ("cycle~ 440" or ["cycle~", "440"]).
func (o SpecObject) TextTokens() []string {
	var s string
	if json.Unmarshal(o.Text, &s) == nil {
		return strings.Fields(s)
	}
	var l []any
	dec := json.NewDecoder(bytes.NewReader(o.Text))
	dec.UseNumber() // 25.0 stays "25.0": as a float64 it became "25", and [pack 25.0 0.0] was built as [pack 25 0]
	if dec.Decode(&l) == nil {
		out := make([]string, 0, len(l))
		for _, x := range l {
			out = append(out, specScalar(x))
		}
		return out
	}
	return nil
}

// TextString is the box text with single spaces.
func (o SpecObject) TextString() string { return strings.Join(o.TextTokens(), " ") }

// specScalar renders a JSON value the way Max reads it in a message: json.Number keeps its
// literal ("0." stays "0." only when given as a string; numbers print as written).
func specScalar(x any) string {
	switch v := x.(type) {
	case nil:
		return "0" // null = Max decides; sent as 0 (the earlier joined-string behaviour)
	case json.Number:
		return v.String()
	case float64:
		return fmt.Sprintf("%v", v)
	case string:
		return v
	default:
		return fmt.Sprintf("%v", v)
	}
}

// specValue renders a scalar or a list as a space-separated value.
func specValue(v any) string {
	if l, ok := v.([]any); ok {
		parts := make([]string, len(l))
		for i, x := range l {
			parts[i] = specScalar(x)
		}
		return strings.Join(parts, " ")
	}
	return specScalar(v)
}

func toInt(x any) (int, bool) {
	switch v := x.(type) {
	case json.Number:
		n, err := v.Int64()
		return int(n), err == nil
	case float64:
		return int(v), v == float64(int(v))
	case int:
		return v, true
	}
	return 0, false
}

// Cords parses the connections.
func (s *Spec) Cords() ([]Cord, error) {
	var out []Cord
	for i, c := range s.Connections {
		if len(c) != 4 {
			return nil, fmt.Errorf("connection %d: want [src, outlet, dst, inlet]", i)
		}
		src, ok1 := c[0].(string)
		dst, ok2 := c[2].(string)
		o, ok3 := toInt(c[1])
		n, ok4 := toInt(c[3])
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return nil, fmt.Errorf("connection %d: want [\"src\", outlet, \"dst\", inlet], got %v", i, c)
		}
		if o < 0 || n < 0 { // a negative port passed the count checks and indexed the port list out of range
			return nil, fmt.Errorf("connection %d: outlet and inlet must be 0 or more, got %v", i, c)
		}
		out = append(out, Cord{src, o, dst, n})
	}
	return out, nil
}

// LoadSpec reads and checks the structure of a spec file.
func LoadSpec(path string) (*Spec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseSpec(data)
}

// ParseSpec parses spec JSON with numbers kept as written.
func ParseSpec(data []byte) (*Spec, error) {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.UseNumber()
	dec.DisallowUnknownFields()
	var s Spec
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("bad spec: %w", err)
	}
	// One spec per file: text after the first JSON value was ignored, a second spec included.
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("bad spec: text after the JSON object (one spec per file)")
	}
	if err := checkSpec(&s, ""); err != nil {
		return nil, err
	}
	return &s, nil
}

// checkSpec checks the structure of s and of every nested "patcher" spec; in names the nesting
// ("in Sub: ") so an error points into the right subpatcher.
func checkSpec(s *Spec, in string) error {
	seen := map[string]bool{}
	for i, o := range s.Objects {
		if o.Name == "" {
			return fmt.Errorf("bad spec: %sobject %d has no name", in, i)
		}
		if seen[o.Name] {
			return fmt.Errorf("bad spec: %sduplicate object name %q", in, o.Name)
		}
		seen[o.Name] = true
		if len(o.TextTokens()) == 0 {
			return fmt.Errorf("bad spec: %sobject %q has no text", in, o.Name)
		}
		if o.Pos != nil && len(o.Pos) != 2 {
			return fmt.Errorf("bad spec: %sobject %q pos must be [x, y]", in, o.Name)
		}
		if o.Patcher != nil {
			if err := checkSpec(o.Patcher, in+"in "+o.Name+": "); err != nil {
				return err
			}
		}
	}
	for _, r := range s.Remove {
		// Removing and declaring one name contradict each other: the box was removed, not created again
		// (apply takes a declared name that exists for an update), and the readback then missed it.
		if seen[r] {
			return fmt.Errorf("bad spec: %s%q is under both \"remove\" and \"objects\"; to replace a box, change its text", in, r)
		}
	}
	if _, err := s.Cords(); err != nil {
		return fmt.Errorf("bad spec: %s%w", in, err)
	}
	return nil
}

// sbaOp is a box attribute sent outside the batch (box_via "sba").
type sbaOp struct {
	Varname string `json:"varname"`
	Attr    string `json:"attr"`
	Value   string `json:"value"`
}

// addOp is the add_object operation that creates o under the scripting name varname.
func (o SpecObject) addOp(varname string) batchOp {
	toks := o.TextTokens()
	pos := []float64{30, 30}
	if o.Pos != nil {
		pos = o.Pos
	}
	p := map[string]any{"obj_type": toks[0], "position": pos, "varname": varname}
	if len(toks) > 1 {
		p["args"] = toks[1:] // strings: "0." keeps its decimal (rules/object-gotchas.md, Float Enforcement)
	}
	return batchOp{"add_object", p}
}

// BatchOps translates the spec into one batch.
func (s *Spec) BatchOps() ([]batchOp, []sbaOp) { return s.BatchOpsWith(nil) }

// BatchOpsWith is BatchOps for a patcher that already holds the objects named in present: those are updated
// in place (attributes, messages, box attributes, cords) instead of added again. Re-running a spec used to
// add a duplicate box and exit 0.
func (s *Spec) BatchOpsWith(present map[string]bool) ([]batchOp, []sbaOp) {
	ops := []batchOp{{Action: "get_avoid_rect_position", Params: map[string]any{}}}
	for _, k := range s.PatcherAttrs.Keys {
		ops = append(ops, batchOp{"patcher_setattr", map[string]any{"attr_name": k, "attr_value": specValue(s.PatcherAttrs.Values[k])}})
	}
	for _, vn := range s.Remove {
		// ignore_missing: a retry after a failed apply finds some boxes already removed.
		ops = append(ops, batchOp{"remove_object", map[string]any{"varname": vn, "ignore_missing": true}})
	}
	var sba []sbaOp
	for _, o := range s.Objects {
		if o.Existing {
			continue
		}
		if !present[o.Name] {
			ops = append(ops, o.addOp(o.Name))
		}
		for _, k := range o.Attrs.Keys {
			ops = append(ops, batchOp{"set_object_attribute", map[string]any{"varname": o.Name, "attr_name": k, "attr_value": specAttrValue(o.Attrs.Values[k])}})
		}
		for _, m := range o.Msgs {
			ops = append(ops, batchOp{"send_message_to_object", map[string]any{"varname": o.Name, "message": specValue(m)}})
		}
		for _, k := range o.Box.Keys {
			if s.BoxVia == "sba" {
				sba = append(sba, sbaOp{o.Name, k, specValue(o.Box.Values[k])})
			} else { // set_object_attribute reaches box attributes the object lists (measured)
				ops = append(ops, batchOp{"set_object_attribute", map[string]any{"varname": o.Name, "attr_name": k, "attr_value": specValue(o.Box.Values[k])}})
			}
		}
	}
	cords, _ := s.Cords()
	for _, c := range cords {
		ops = append(ops, batchOp{"connect_objects", map[string]any{"src_varname": c.Src, "outlet_idx": c.Outlet, "dst_varname": c.Dst, "inlet_idx": c.Inlet}})
	}
	return ops, sba
}

// specAttrValue keeps a JSON list as a list, so each item reaches Max as one atom: ["Osc 1 Shape", "Osc 2"] is two
// enum items, where the joined string "Osc 1 Shape Osc 2" became five. Numbers keep
// their JSON type; a list holding null keeps the old joined form ("null = Max decides" is sent as 0).
func specAttrValue(v any) any {
	l, ok := v.([]any)
	if !ok {
		return specValue(v)
	}
	out := make([]any, len(l))
	for i, x := range l {
		switch y := x.(type) {
		case nil:
			return specValue(v)
		case json.Number, string, bool, float64:
			out[i] = y
		default:
			out[i] = specScalar(y)
		}
	}
	return out
}
