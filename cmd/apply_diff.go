// cmd/apply_diff.go — compare Max's state with a spec.
package cmd

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Mismatch is one difference between the spec and what Max holds. Warn-only kinds do not fail apply.
type Mismatch struct {
	Kind string // MISSING, TEXT, CORD, EXTRA, POSITION, FILE
	Msg  string
	Warn bool
}

func (m Mismatch) String() string {
	if m.Warn {
		return "warn  " + m.Kind + " " + m.Msg
	}
	return m.Kind + " " + m.Msg
}

// contentBoxes are box classes whose box text is their content or value, not their creation text.
var contentBoxes = setOf("message", "comment", "textedit", "number", "flonum", "toggle", "slider", "dial", "kslider",
	"multislider", "umenu", "button", "textbutton", "tab", "rslider", "nslider", "pictslider", "matrixctrl", "radiogroup",
	"incdec", "panel", "fpic", "bpatcher", "attrui", "preset", "number~", "gain~", "meter~", "scope~", "spectroscope~",
	"jit.pwindow", "jit.cellblock", "mc.number~", "mc.gain~", "swatch", "colorpicker", "playbar", "filtergraph~")

func normText(t string) string { return strings.Join(strings.Fields(t), " ") } // quotes kept: rt quoting shows

func numOf(x any) (float64, bool) {
	switch v := x.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil
	}
	if s := fmt.Sprint(x); s != "" {
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	}
	return 0, false
}

// readback is the shape of get_objects_in_patch.
type readback struct {
	boxes map[string]map[string]any
	cords map[Cord]bool
}

func parseReadback(result any) readback {
	rb := readback{boxes: map[string]map[string]any{}, cords: map[Cord]bool{}}
	m, _ := result.(map[string]any)
	bl, _ := m["boxes"].([]any)
	for _, b := range bl {
		box, _ := b.(map[string]any)["box"].(map[string]any)
		if vn, ok := box["varname"].(string); ok {
			rb.boxes[vn] = box
		}
	}
	ll, _ := m["lines"].([]any)
	for _, l := range ll {
		pl, _ := l.(map[string]any)["patchline"].(map[string]any)
		s, _ := pl["source"].([]any)
		d, _ := pl["destination"].([]any)
		if len(s) == 2 && len(d) == 2 {
			so, _ := numOf(s[1])
			di, _ := numOf(d[1])
			rb.cords[Cord{fmt.Sprint(s[0]), int(so), fmt.Sprint(d[0]), int(di)}] = true
		}
	}
	return rb
}

// DiffReadback compares the spec with an `ls` readback. Positions only warn: add_object moves a box
// that would overlap another (four false failures on clean builds when positions failed), and no task criterion
// checks positions.
//
// isUIClass: a box class that is its own maxclass and whose box text is content, not creation text.
func isUIClass(c string) bool { return strings.HasPrefix(c, "live.") || contentBoxes[c] }

// reportedAs: UI classes whose box Max reports under another maxclass (Max 9.2.1, checked live on every
// class in contentBoxes and 18 live.* classes).
var reportedAs = map[string]string{"flonum": "number", "mc.gain~": "gain~"}

// classConflict reports whether a box of maxclass mc cannot be the object the spec declares with class cls,
// when one of the two is a UI class. The box text of a UI box is its content, so the text comparison is
// skipped for it and never showed that a live.dial sat where the spec wants a live.slider. Object boxes are
// left to the text comparison: Max reports their class under its internal name ("times~" for [*~]), and a
// listing without a real class says "newobj".
func classConflict(cls, mc string) bool {
	if mc == "" || mc == cls || reportedAs[cls] == mc {
		return false
	}
	return isUIClass(mc) || (isUIClass(cls) && mc != "newobj")
}

func DiffReadback(s *Spec, result any, full bool) []Mismatch {
	rb := parseReadback(result)
	var out []Mismatch
	inSpec := map[string]bool{}
	for _, o := range s.Objects {
		inSpec[o.Name] = true
		b, ok := rb.boxes[o.Name]
		if !ok {
			out = append(out, Mismatch{Kind: "MISSING", Msg: fmt.Sprintf("object %s (%s)", o.Name, o.TextString())})
			continue
		}
		want := normText(o.TextString())
		got := normText(fmt.Sprint(b["text"]))
		mc, _ := b["maxclass"].(string)
		cls := o.TextTokens()[0]
		textual := b["text"] != nil && got != "" && got != "<nil>"
		// UI boxes report their content as box text (a number box reads "0", a comment its words)
		skip := strings.HasPrefix(mc, "live.") || contentBoxes[mc] || contentBoxes[cls]
		if classConflict(cls, mc) {
			out = append(out, Mismatch{Kind: "CLASS", Msg: fmt.Sprintf("%s: spec %s, Max %s", o.Name, cls, mc)})
		} else if textual && !skip && want != got {
			out = append(out, Mismatch{Kind: "TEXT", Msg: fmt.Sprintf("%s: spec %q, Max %q", o.Name, want, got)})
		}
		if o.Pos != nil && !o.Existing {
			pr, _ := b["patching_rect"].([]any)
			if len(pr) >= 2 {
				x, _ := numOf(pr[0])
				y, _ := numOf(pr[1])
				if math.Round(x) != math.Round(o.Pos[0]) || math.Round(y) != math.Round(o.Pos[1]) {
					out = append(out, Mismatch{Kind: "POSITION", Msg: fmt.Sprintf("%s: spec [%g %g], Max [%g %g] (moved to avoid an overlap?)", o.Name, o.Pos[0], o.Pos[1], x, y), Warn: true})
				}
			}
		}
	}
	cords, _ := s.Cords()
	want := map[Cord]bool{}
	for _, c := range cords {
		want[c] = true
		if !rb.cords[c] {
			out = append(out, Mismatch{Kind: "CORD", Msg: "missing " + c.String()})
		}
	}
	for _, vn := range s.Remove {
		if _, still := rb.boxes[vn]; still {
			out = append(out, Mismatch{Kind: "EXTRA", Msg: fmt.Sprintf("object %s was to be removed", vn)})
		}
	}
	if full {
		var extra []string
		for vn := range rb.boxes {
			if !inSpec[vn] {
				extra = append(extra, "object "+vn)
			}
		}
		for c := range rb.cords {
			if !want[c] {
				extra = append(extra, "cord "+c.String())
			}
		}
		sort.Strings(extra)
		for _, e := range extra {
			out = append(out, Mismatch{Kind: "EXTRA", Msg: e})
		}
	}
	return out
}

func valueTokens(v any) []string {
	if l, ok := v.([]any); ok {
		var t []string
		for _, x := range l {
			t = append(t, strings.Fields(specScalar(x))...)
		}
		return t
	}
	return strings.Fields(specScalar(v))
}

// sameScalar compares one saved item with one spec item. A number in the spec saved as a string is a
// symbol in Max ("16" for _parameter_initial 16): that is a mismatch.
func sameScalar(got, want any) bool {
	_, wantNum := want.(json.Number)
	if _, f := want.(float64); f {
		wantNum = true
	}
	if _, gotStr := got.(string); gotStr && wantNum {
		return false
	}
	if fmt.Sprint(got) == specScalar(want) {
		return true
	}
	a, ok1 := numOf(got)
	b, ok2 := numOf(specScalar(want))
	return ok1 && ok2 && math.Abs(a-b) <= 1e-4*math.Max(1, math.Abs(b))
}

func sameValue(got, want any) bool {
	gl, gList := got.([]any)
	wl, wList := want.([]any)
	if gList && !wList && len(gl) == 1 {
		return sameScalar(gl[0], want)
	}
	if gList && wList { // item by item: an item may hold spaces ("Osc 1 Shape")
		if len(gl) != len(wl) {
			return false
		}
		for i := range gl {
			if !sameScalar(gl[i], wl[i]) {
				return false
			}
		}
		return true
	}
	if !gList && !wList {
		if _, s := got.(string); !s || !strings.ContainsAny(fmt.Sprint(got), " \t") {
			return sameScalar(got, want)
		}
	}
	g, w := valueTokens(got), valueTokens(want)
	if strings.Join(g, " ") == strings.Join(w, " ") {
		return true
	}
	if len(g) != len(w) {
		return false
	}
	for i := range g {
		a, ok1 := numOf(g[i])
		b, ok2 := numOf(w[i])
		if !ok1 || !ok2 || math.Abs(a-b) > 1e-4*math.Max(1, math.Abs(b)) {
			return false
		}
	}
	return true
}

// DiffSavedFile compares the spec's attributes and box attributes with the saved patcher JSON.
func DiffSavedFile(s *Spec, pj map[string]any) []Mismatch {
	byName := map[string]map[string]any{}
	for _, b := range boxesOf(pj) {
		if vn, ok := b["varname"].(string); ok {
			byName[vn] = b
		}
	}
	var out []Mismatch
	for _, o := range s.Objects {
		b, ok := byName[o.Name]
		if !ok {
			out = append(out, Mismatch{Kind: "FILE", Msg: fmt.Sprintf("object %s not in the saved file", o.Name)})
			continue
		}
		// Box text with arguments must survive the save (a live.comment given text at creation saves none, rules/ui-faces.md).
		if toks := o.TextTokens(); len(toks) > 1 {
			mc, _ := b["maxclass"].(string)
			got, _ := b["text"].(string)
			if mc == "newobj" || mc == toks[0] {
				if mc == "newobj" && normText(got) != normText(o.TextString()) || mc != "newobj" && normText(got) != normText(strings.Join(toks[1:], " ")) {
					out = append(out, Mismatch{Kind: "FILE", Msg: fmt.Sprintf("%s text: spec %q, saved %q", o.Name, o.TextString(), got)})
				}
			}
		}
		saa, _ := b["saved_attribute_attributes"].(map[string]any)
		vo, _ := saa["valueof"].(map[string]any)
		for _, a := range o.Attrs.Keys {
			want := o.Attrs.Values[a]
			got, ok := b[a]
			if !ok || got == nil {
				key := a
				if strings.HasPrefix(a, "_parameter_") {
					key = a[1:]
				}
				got = vo[key]
			}
			if got == nil && a == "_parameter_range" {
				if en, ok := vo["parameter_enum"]; ok { // live.menu, live.tab: an enum saves its items here
					got = en
				}
			}
			if got == nil && a == "_parameter_range" {
				if mx, ok := vo["parameter_mmax"]; ok { // saved as mmin/mmax; Max omits mmin when 0
					mn := vo["parameter_mmin"]
					if mn == nil {
						mn = 0.0
					}
					got = []any{mn, mx}
				} else if vo != nil && vo["parameter_enum"] == nil {
					got = []any{0.0, 127.0} // neither saved: both are Max's defaults (live.dial, live.slider, live.numbox)
				}
			}
			if got == nil {
				out = append(out, Mismatch{Kind: "FILE", Msg: fmt.Sprintf("%s.%s not saved (spec %s)", o.Name, a, specValue(want))})
			} else if !sameValue(got, want) {
				out = append(out, Mismatch{Kind: "FILE", Msg: fmt.Sprintf("%s.%s: spec %q, saved %q", o.Name, a, specValue(want), specValue(got))})
			}
		}
		for _, a := range o.Box.Keys {
			want := o.Box.Values[a]
			got := b[a]
			wl, isList := want.([]any)
			if !isList {
				wl = []any{want}
			}
			gl, ok := got.([]any)
			if !ok {
				gl = []any{got}
			}
			bad := got == nil || len(gl) != len(wl)
			for i := 0; !bad && i < len(wl); i++ {
				if wl[i] == nil { // null = Max decides
					continue
				}
				a1, ok1 := numOf(gl[i])
				b1, ok2 := numOf(wl[i])
				if !ok1 || !ok2 || math.Abs(a1-b1) > 1e-4 {
					bad = fmt.Sprint(gl[i]) != specScalar(wl[i])
				}
			}
			if bad {
				out = append(out, Mismatch{Kind: "FILE", Msg: fmt.Sprintf("box %s.%s: spec %s, saved %v", o.Name, a, specValue(want), got)})
			}
		}
	}
	return out
}

// Console: Max.log is global to every session and carries no patcher name.
var (
	consoleErrRE = regexp.MustCompile(`(?i)error\]|warning\]|Attribute not found|doesn't understand|out of range|No such object|bad object|jbogus|no patcher|failed to compile|could not find|bad arguments`)
	// agent chatter that is never a failure
	consoleNoiseRE = regexp.MustCompile(`Entered subpatcher|Exited subpatcher|Moved .* to|Switched to patcher|Closed patcher|^\s*$`)
	// "<name>: message" — the name a Max error line is about
	consoleSubjectRE = regexp.MustCompile(`^(?:\[[^\]]*\]\s*)*([^\s:]+):\s`)
	consoleAttrRE    = regexp.MustCompile(`Attribute not found:\s*(\S+)`)
)

// ConsoleLine is a console error line and whether it can be tied to this spec.
type ConsoleLine struct {
	Text    string
	Foreign bool // names an object, class or attribute this spec does not use: another session's line
}

// specTokens collects every name a console line about this spec can mention.
func specTokens(s *Spec) map[string]bool {
	t := map[string]bool{}
	var walk func(*Spec)
	walk = func(sp *Spec) {
		for _, o := range sp.Objects {
			t[o.Name] = true
			for _, tok := range o.TextTokens() {
				t[strings.TrimPrefix(tok, "@")] = true
			}
			for _, k := range o.Attrs.Keys {
				t[k] = true
			}
			for _, k := range o.Box.Keys {
				t[k] = true
			}
			for _, m := range o.Msgs {
				if f := strings.Fields(specValue(m)); len(f) > 0 {
					t[f[0]] = true
				}
			}
			if o.Patcher != nil {
				walk(o.Patcher)
			}
		}
		for _, k := range sp.PatcherAttrs.Keys {
			t[k] = true
		}
		for _, r := range sp.Remove {
			t[r] = true
		}
	}
	walk(s)
	return t
}

// ClassifyConsole keeps error lines and marks those that name something absent from the spec as
// foreign. A line that names nothing (e.g. "patchcord inlet out of range") is kept as ours: it
// cannot be attributed, so it is not dismissed.
func ClassifyConsole(s *Spec, lines []string) []ConsoleLine {
	return ClassifyConsoleTokens(specTokens(s), lines)
}

// ClassifyConsoleTokens is ClassifyConsole against any set of names (the automatic console check
// passes the words of the command's own params).
func ClassifyConsoleTokens(toks map[string]bool, lines []string) []ConsoleLine {
	var out []ConsoleLine
	for _, l := range mergeAtomLines(lines) {
		body := stripLogPrefix(l)
		if !consoleErrRE.MatchString(l) || strings.TrimSpace(body) == "" || consoleNoiseRE.MatchString(body) {
			continue
		}
		subject := ""
		if m := consoleAttrRE.FindStringSubmatch(l); m != nil {
			subject = m[1]
		} else if m := consoleSubjectRE.FindStringSubmatch(stripLogPrefix(l)); m != nil {
			subject = m[1]
		}
		foreign := false
		if subject != "" && !toks[subject] && !genericSubject[subject] {
			foreign = true
			for t := range toks {
				if strings.Contains(l, t) && len(t) > 2 {
					foreign = false
					break
				}
			}
		}
		out = append(out, ConsoleLine{Text: strings.TrimSpace(body), Foreign: foreign})
	}
	return out
}

// subjects that name no object (they describe the event, not who posted it)
var genericSubject = setOf("patchcord", "error", "warning", "newobj", "Max")

// mergeAtomLines joins runs of log lines that each hold one word: Max logs a post of several atoms
// as one line per atom ("connecting", "outlet", "1", "to", "+", ...; Max 9.2.1, 2026-11-27).
func mergeAtomLines(lines []string) []string {
	var out []string
	run := false
	for _, l := range lines {
		body := strings.TrimSpace(stripLogPrefix(l))
		atom := body != "" && !strings.ContainsAny(body, " \t")
		if atom && run && len(out) > 0 {
			out[len(out)-1] += " " + body
			continue
		}
		out = append(out, l)
		run = atom
	}
	return out
}

var logPrefixRE = regexp.MustCompile(`^\s*(\[[^\]]*\]\s*)+`)

func stripLogPrefix(l string) string { return logPrefixRE.ReplaceAllString(l, "") }
