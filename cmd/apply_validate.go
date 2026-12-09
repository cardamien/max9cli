// cmd/apply_validate.go — offline spec validator.
//
// It reads the knowledge DB only. Findings carry a code; in `apply` only E-INLET, E-OUTLET and
// E-CONN block (exit 3), every other code is a warning, because the DB's attribute and class
// coverage still flags about 2 percent of objects on working devices.
// E-INLET / E-OUTLET fire only on port counts from a trusted source (see computeIO); the readback
// catches the cords left to W-UNCHECKED.
package cmd

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Finding is one validator result.
type Finding struct {
	Code  string `json:"code"`
	Where string `json:"where"`
	Msg   string `json:"msg"`
}

// blockingCodes stop `apply` before anything is sent.
var blockingCodes = map[string]bool{"E-INLET": true, "E-OUTLET": true, "E-CONN": true}

var (
	vLegacy  = map[string]string{"js": "v8", "jsui": "v8ui", "codebox": "v8.codebox"}
	vMinArgs = map[string]int{"biquad~": 5, "mc.biquad~": 5, "scale~": 4, "mc.scale~": 4, "zmap": 4, "stutter~": 4,
		"mc.stutter~": 4, "matrix~": 2, "mc.matrix~": 2, "mcs.matrix~": 2, "router": 2, "split": 2,
		"thresh~": 2, "udpsend": 2, "poly~": 1, "mc.poly~": 1, "pfft~": 1, "mc.pfft~": 1, "buffer~": 1,
		"polybuffer~": 1, "groove~": 1, "play~": 1, "wave~": 1, "record~": 1, "index~": 1, "peek~": 1,
		"poke~": 1, "lookup~": 1, "2d.wave~": 1, "buffir~": 1, "stretch~": 1, "send~": 1, "receive~": 1}
	vLiveParam = setOf("live.dial", "live.slider", "live.numbox", "live.toggle", "live.text", "live.button", "live.tab",
		"live.menu", "live.grid", "live.step", "live.gain~", "live.meter~", "live.param~")
	vAbbrev = map[string]string{"t": "trigger", "b": "bangbang", "sel": "select", "i": "int", "f": "float", "s": "send",
		"r": "receive", "v": "value", "p": "patcher", "del": "delay"}
	// _parameter_* names are not in the DB; taken from the valueof keys of saved patches.
	vParamAttrs = func() map[string]bool {
		m := map[string]bool{}
		for _, k := range strings.Fields("annotation_name button_mode defer enum enum_icons exponent info initial initial_enable invisible linknames longname mapping_index mmax mmin modmax modmin modmode order osc_name range shortname speedlim steps type units unitstyle visible_undoable") {
			m["_parameter_"+k] = true
		}
		return m
	}()
	vStructKeys = setOf("id", "maxclass", "text", "numinlets", "numoutlets", "outlettype", "patching_rect", "patcher",
		"saved_attribute_attributes", "saved_object_attributes", "parameter_enable", "parameter_mappable",
		"presentation_linecount", "linecount", "fontsize", "fontname", "fontface", "style", "varname",
		"presentation", "presentation_rect", "hint", "hidden", "background", "ignoreclick",
		"jspainterfile", "textjustification", "textcolor", "color", "bgcolor")
	vGenIOAttrs = setOf("comment", "min", "max", "default", "index", "chans")
	vGenAlias   = map[string]string{"+": "add", "-": "sub", "*": "mul", "/": "div", "!-": "rsub", "!/": "rdiv", "%": "mod", ">": "gt",
		"<": "lt", "==": "eq", "!=": "neq", ">=": "gte", "<=": "lte", "&&": "and", "||": "or"}
	vAnyContext   = setOf("comment", "message", "panel", "live.comment", "fpic", "inlet", "outlet")
	vFixedIO      = map[string][2]int{"inlet": {0, 1}, "outlet": {1, 0}, "inlet~": {0, 1}, "outlet~": {1, 0}}
	vParamCapable = setOf("number", "flonum", "dial", "slider", "umenu", "toggle", "multislider", "kslider", "rslider",
		"pictslider", "textbutton", "tab", "matrixctrl", "nslider", "gain~", "pictctrl", "radiogroup",
		"incdec", "button", "mc.gain~", "live.comment")
	vGenericMsgs = setOf("bang", "int", "float", "list", "anything", "set", "signal", "loadbang", "dictionary")
	vSignalT     = regexp.MustCompile(`(?i)^\s*(multi-channel )?signal\s*$`)
	vMsgOnlyT    = setOf("float", "int", "list", "anything", "message", "bang/int", "symbol", "int/float", "int, list",
		"bang", "dictionary", "dict")
	vNumberRE = regexp.MustCompile(`^-?[0-9.]+$`)
)

func setOf(xs ...string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

type objInfo struct {
	module  string
	inlets  []map[string]any
	outlets []map[string]any
	attrs   map[string]bool
	methods map[string]bool
	// argPorts: an argument's reference text says it sets the number of inlets or outlets.
	argPorts bool
}

// vArgPortsRE finds argument descriptions that set port counts ("number of outlets", "one for
// each inlet", "creates an inlet").
var vArgPortsRE = regexp.MustCompile(`(?i)(number of [\w -]{0,25}(inlets|outlets|outputs|inputs|channels))|(each [\w -]{0,40}(inlet|outlet))|((creates?|adds?|determines?) [\w -]{0,30}(inlets?|outlets?))`)

type validatorDB struct {
	conn    *sql.DB
	cache   map[string]*objInfo
	jbox    map[string]bool
	version string
}

func newValidatorDB(conn *sql.DB) *validatorDB {
	v := &validatorDB{conn: conn, cache: map[string]*objInfo{}, jbox: map[string]bool{}}
	if i := v.obj("jbox", "max"); i != nil {
		v.jbox = i.attrs
	}
	conn.QueryRow("SELECT value FROM metadata WHERE key='max_version'").Scan(&v.version)
	return v
}

func names(js string) map[string]bool {
	var l []map[string]any
	json.Unmarshal([]byte(js), &l)
	m := map[string]bool{}
	for _, x := range l {
		if n, ok := x["name"].(string); ok {
			m[n] = true
		}
	}
	return m
}

func (v *validatorDB) query(name string) [][6]string {
	rows, err := v.conn.Query(`SELECT module, COALESCE(inlets,'[]'), COALESCE(outlets,'[]'), COALESCE(arguments,'[]'), COALESCE(attributes,'[]'), COALESCE(methods,'[]') FROM objects WHERE name = ?`, name)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out [][6]string
	for rows.Next() {
		var r [6]string
		rows.Scan(&r[0], &r[1], &r[2], &r[3], &r[4], &r[5])
		out = append(out, r)
	}
	return out
}

// obj returns the merged DB description of a class in a context ("max" or "gen"), or nil.
func (v *validatorDB) obj(name, context string) *objInfo {
	key := name + "\x00" + context
	if i, ok := v.cache[key]; ok {
		return i
	}
	rows := v.query(name)
	if len(rows) == 0 {
		var canon string
		if v.conn.QueryRow("SELECT canonical_name FROM object_aliases WHERE alias = ?", name).Scan(&canon) == nil {
			rows = v.query(canon)
		}
	}
	gen := setOf("gen-common", "gen-dsp", "gen-jit")
	var kept [][6]string
	for _, r := range rows {
		isGen := gen[r[0]]
		if (context == "gen" && isGen) || (context != "gen" && !isGen && r[0] != "rnbo" && r[0] != "rnbo-max") {
			kept = append(kept, r)
		}
	}
	if len(kept) == 0 {
		v.cache[key] = nil
		return nil
	}
	info := &objInfo{module: kept[0][0], attrs: map[string]bool{}, methods: map[string]bool{}}
	json.Unmarshal([]byte(kept[0][1]), &info.inlets)
	json.Unmarshal([]byte(kept[0][2]), &info.outlets)
	for _, r := range kept {
		for n := range names(r[4]) {
			info.attrs[n] = true
		}
		for n := range names(r[5]) {
			info.methods[n] = true
		}
		if vArgPortsRE.MatchString(r[3]) {
			info.argPorts = true
		}
	}
	v.cache[key] = info
	return info
}

func nonAttrArgs(args []string) []string {
	var out []string
	for _, a := range args {
		if strings.HasPrefix(a, "@") {
			break
		}
		out = append(out, a)
	}
	return out
}

func atAttrs(args []string) []string {
	var out []string
	for _, a := range args {
		if strings.HasPrefix(a, "@") && len(a) > 1 {
			out = append(out, a[1:])
		}
	}
	return out
}

func findFile(name string, exts, dirs []string) string {
	for _, d := range dirs {
		for _, e := range exts {
			fn := name
			if !strings.HasSuffix(name, e) {
				fn = name + e
			}
			p := filepath.Join(d, fn)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

// loadPatchJSON reads a .maxpat, .gendsp or .amxd (the JSON starts at {"patcher" after a binary header).
func loadPatchJSON(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	loc := regexp.MustCompile(`\{\s*"patcher"`).FindIndex(data)
	start := strings.IndexByte(string(data), '{')
	if loc != nil {
		start = loc[0]
	}
	if start < 0 {
		return nil, fmt.Errorf("%s: no JSON", path)
	}
	dec := json.NewDecoder(strings.NewReader(string(data[start:])))
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

// ioFromPatcher counts inlets/outlets of a voice, gen or sub patcher ("sub" counts inlet/outlet boxes,
// "num" reads the highest number of in/out/in~/out~).
func ioFromPatcher(boxes []map[string]any, kind string) (int, int) {
	ins, outs := 0, 0
	for _, bx := range boxes {
		t := strings.Fields(fmt.Sprint(bx["text"]))
		cls, _ := bx["maxclass"].(string)
		if cls == "newobj" && len(t) > 0 {
			cls = t[0]
		}
		if kind == "sub" {
			switch cls {
			case "inlet", "inlet~":
				ins++
			case "outlet", "outlet~":
				outs++
			}
			continue
		}
		if (cls == "in" || cls == "in~" || cls == "out" || cls == "out~" || cls == "fftin~" || cls == "fftout~") && len(t) > 1 {
			n, err := strconv.Atoi(t[1])
			if err != nil {
				continue
			}
			if strings.HasPrefix(cls, "in") || cls == "fftin~" {
				ins = max(ins, n)
			} else {
				outs = max(outs, n)
			}
		}
	}
	return ins, outs
}

func boxesOf(p map[string]any) []map[string]any {
	var out []map[string]any
	if pt, ok := p["patcher"].(map[string]any); ok {
		p = pt
	}
	bl, _ := p["boxes"].([]any)
	for _, b := range bl {
		if bm, ok := b.(map[string]any); ok {
			if box, ok := bm["box"].(map[string]any); ok {
				out = append(out, box)
			}
		}
	}
	return out
}

func specBoxes(s *Spec) []map[string]any {
	var out []map[string]any
	for _, o := range s.Objects {
		out = append(out, map[string]any{"maxclass": "newobj", "text": o.TextString()})
	}
	return out
}

type ioResult struct {
	in, out int
	known   bool
	src     string
}

func computeIO(o SpecObject, cls string, args []string, info *objInfo, db *validatorDB, dirs []string, context string) ioResult {
	if len(o.IO) == 2 {
		return ioResult{o.IO[0], o.IO[1], true, "spec"}
	}
	if f, ok := vFixedIO[cls]; ok {
		return ioResult{f[0], f[1], true, "fixed"}
	}
	na := nonAttrArgs(args)
	n := len(na)
	if (cls == "receive" || cls == "receive~") && n > 0 {
		return ioResult{0, 1, true, "rule"}
	}
	switch cls {
	case "v8", "v8ui", "js", "jsui":
		return ioResult{src: "script-defined inlets/outlets"}
	}
	if context == "gen" {
		if vNumberRE.MatchString(cls) {
			return ioResult{0, 1, true, "gen-constant"}
		}
		switch cls {
		case "in":
			return ioResult{0, 1, true, "gen-rule"}
		case "out":
			return ioResult{1, 0, true, "gen-rule"}
		case "codebox":
			ni, no := 1, 1
			for _, m := range regexp.MustCompile(`\bin(\d+)\b`).FindAllStringSubmatch(o.Code, -1) {
				x, _ := strconv.Atoi(m[1])
				ni = max(ni, x)
			}
			for _, m := range regexp.MustCompile(`\bout(\d+)\b`).FindAllStringSubmatch(o.Code, -1) {
				x, _ := strconv.Atoi(m[1])
				no = max(no, x)
			}
			return ioResult{ni, no, true, "gen-code"}
		}
		if info == nil || len(info.outlets) == 0 {
			return ioResult{src: "gen operator, DB has no outlet data"}
		}
	}
	if o.Patcher != nil && (cls == "patcher" || cls == "p" || cls == "bpatcher") {
		i, ou := ioFromPatcher(specBoxes(o.Patcher), "sub")
		return ioResult{i, ou, true, "embedded"}
	}
	switch cls {
	case "gen~", "mc.gen~", "poly~", "mc.poly~", "pfft~", "gen":
		if o.Patcher != nil {
			i, ou := ioFromPatcher(specBoxes(o.Patcher), "num")
			if cls == "pfft~" {
				ou++
			}
			return ioResult{max(i, 1), ou, true, "embedded"}
		}
		if n > 0 {
			exts := []string{".maxpat"}
			if strings.Contains(cls, "gen") {
				exts = []string{".gendsp", ".maxpat"}
			}
			if p := findFile(na[0], exts, dirs); p != "" {
				if pj, err := loadPatchJSON(p); err == nil {
					i, ou := ioFromPatcher(boxesOf(pj), "num")
					return ioResult{max(i, 1), ou, true, "file:" + filepath.Base(p)}
				}
			}
		}
		return ioResult{src: "patcher file not found"}
	}
	if info == nil {
		if p := findFile(cls, []string{".maxpat"}, dirs); p != "" {
			if pj, err := loadPatchJSON(p); err == nil {
				i, ou := ioFromPatcher(boxesOf(pj), "sub")
				return ioResult{i, ou, true, "abstraction"}
			}
		}
		return ioResult{src: "unknown class"}
	}
	unknown := func(why string) ioResult { return ioResult{src: why} }
	// Arguments in quotes may hold spaces, so the argument count is not the item count.
	quoted := strings.Contains(o.TextString(), "\"")
	// count reads a first argument that is a number of ports (join 4, gate 3, spray 8).
	count, hasCount := 0, false
	if n > 0 {
		if f, err := strconv.ParseFloat(na[0], 64); err == nil && f >= 0 && f == float64(int(f)) {
			count, hasCount = int(f), true
		}
	}
	if cls == "join" {
		for i, a := range args {
			if a == "@inlets" && i+1 < len(args) {
				if f, err := strconv.Atoi(args[i+1]); err == nil && f > 0 {
					count, hasCount = f, true
				}
			}
		}
	}
	// Rules for classes whose ports follow their arguments.
	switch cls {
	case "pack", "pak":
		if quoted || n == 1 {
			return unknown("pack items in quotes or a single item")
		}
		if n > 1 {
			return ioResult{n, 1, true, "rule"}
		}
	case "unpack", "trigger":
		if quoted {
			return unknown("items in quotes")
		}
		if n > 0 {
			return ioResult{1, n, true, "rule"}
		}
	case "route", "routepass", "select":
		if quoted {
			return unknown("items in quotes")
		}
		if n > 0 {
			return ioResult{n + 1, n + 1, true, "rule"}
		}
	case "join", "funnel":
		if hasCount && count > 0 {
			return ioResult{count, 1, true, "rule"}
		}
	case "bondo", "buddy":
		if hasCount && count > 0 {
			return ioResult{count, count, true, "rule"}
		}
	case "unjoin":
		if hasCount && count > 0 {
			return ioResult{1, count + 1, true, "rule"}
		}
	case "spray":
		if hasCount && count > 0 {
			return ioResult{1, count, true, "rule"}
		}
	case "gate", "gate~":
		if hasCount {
			return ioResult{2, max(count, 1), true, "rule"}
		}
	case "switch", "selector~":
		if hasCount {
			return ioResult{count + 1, 1, true, "rule"}
		}
	case "cycle":
		if hasCount && count > 0 {
			return ioResult{1, count, true, "rule"}
		}
	case "tapout~":
		if quoted {
			return unknown("items in quotes")
		}
		if n > 0 {
			return ioResult{n, n, true, "rule"} // one inlet-outlet pair per delay time
		}
	case "bpatcher":
		return unknown("bpatcher without file")
	}
	return unknown("the port count depends on arguments or attributes the validator does not model")
}

func portType(l []map[string]any, idx int) string {
	if len(l) == 0 {
		return ""
	}
	e := l[min(idx, len(l)-1)]
	s, _ := e["type"].(string)
	return strings.TrimSpace(s)
}

func hasNonEmpty(m orderedMap, k string) bool {
	s, ok := m.Values[k].(string)
	return ok && strings.TrimSpace(s) != ""
}

// ValidateSpec runs every offline check on a spec (and its nested patchers).
func ValidateSpec(s *Spec, db *validatorDB, dirs []string) []Finding {
	ctx := s.Context
	if ctx == "" {
		ctx = "max"
	}
	var out []Finding
	validateInto(s, db, dirs, "", ctx, &out)
	return out
}

func validateInto(s *Spec, db *validatorDB, dirs []string, path, context string, out *[]Finding) {
	add := func(code, where, msg string) { *out = append(*out, Finding{code, path + where, msg}) }
	type known struct {
		cls  string
		info *objInfo
		io   ioResult
	}
	objs := map[string]known{}
	for _, o := range s.Objects {
		toks := o.TextTokens()
		raw, args := toks[0], toks[1:]
		cls := raw
		if context == "max" {
			if a, ok := vAbbrev[raw]; ok {
				cls = a
			}
		} else if a, ok := vGenAlias[raw]; ok {
			cls = a
		}
		if alt, ok := rejectedObjects[raw]; ok {
			add("E-CLASS", o.Name, fmt.Sprintf("'%s' is refused by ao; use '%s'", raw, alt))
		}
		if alt, ok := vLegacy[raw]; ok && context == "max" {
			add("W-LEGACY", o.Name, fmt.Sprintf("'%s' is legacy; use '%s'", raw, alt))
		}
		lookupCtx := context
		if vAnyContext[raw] {
			lookupCtx = "max"
		}
		info := db.obj(cls, lookupCtx)
		if context == "gen" && raw == "codebox" {
			info = &objInfo{module: "gen", attrs: map[string]bool{}, methods: map[string]bool{}}
		}
		if context == "gen" && vNumberRE.MatchString(raw) {
			info = &objInfo{module: "gen", outlets: []map[string]any{{}}, attrs: map[string]bool{}, methods: map[string]bool{}}
		}
		if _, rejected := rejectedObjects[raw]; info == nil && !rejected {
			if findFile(raw, []string{".maxpat", ".js", ".amxd"}, dirs) == "" {
				add("E-CLASS", o.Name, fmt.Sprintf("class '%s' not in DB (%s context) and no abstraction file found", raw, context))
			}
		}
		na := nonAttrArgs(args)
		if need, ok := vMinArgs[cls]; ok && len(na) < need {
			add("E-ARGS", o.Name, fmt.Sprintf("'%s' needs at least %d args", cls, need))
		}
		if context == "max" && floatArgObjects[cls] && len(na) > 0 {
			isFloat := false
			for _, a := range na {
				l := strings.ToLower(a)
				if strings.Contains(a, ".") || l == "i" || l == "f" || l == "s" {
					isFloat = true
				}
			}
			if !isFloat {
				add("E-FLOAT", o.Name, fmt.Sprintf("'%s' integer args put it in integer mode; write at least one as '5.'", cls))
			}
		}
		if embedRequired[cls] {
			has := false
			for _, a := range args {
				if a == "@embed" {
					has = true
				}
			}
			if !has {
				add("E-EMBED", o.Name, fmt.Sprintf("'%s' loses data on save without @embed 1", cls))
			}
		}
		if (cls == "poly~" || cls == "mc.poly~") && len(na) > 2 && strings.HasPrefix(na[2], "-") {
			add("E-ARGS", o.Name, "poly~ voice arguments must follow @args")
		}
		allowed := map[string]bool{}
		if info != nil {
			for k := range info.attrs {
				allowed[k] = true
			}
			for k := range db.jbox {
				allowed[k] = true
			}
		}
		pe, _ := o.Attrs.Values["parameter_enable"]
		if vLiveParam[cls] || strings.HasPrefix(cls, "live.") || vParamCapable[cls] || (pe != nil && specValue(pe) != "0") {
			for k := range vParamAttrs {
				allowed[k] = true
			}
		}
		if context == "gen" {
			for k := range vGenIOAttrs {
				allowed[k] = true
			}
		}
		if info != nil {
			for _, a := range atAttrs(args) {
				if !allowed[a] {
					add("E-ATTR", o.Name, fmt.Sprintf("@%s is not an attribute of %s", a, cls))
				}
			}
			for _, a := range o.Attrs.Keys {
				if (vStructKeys[a] && a != "annotation") || context == "gen" {
					continue
				}
				if !allowed[a] {
					add("E-ATTR", o.Name, fmt.Sprintf("attribute '%s' not in DB for %s (sa would print 'Attribute not found')", a, cls))
				}
			}
		}
		for _, a := range o.Box.Keys {
			if !db.jbox[a] && a != "presentation" && a != "presentation_rect" && a != "varname" {
				add("W-BOXATTR", o.Name, fmt.Sprintf("box attribute '%s' not in jbox list", a))
			}
		}
		for _, m := range o.Msgs {
			sel := strings.Fields(specValue(m))
			if len(sel) == 0 || info == nil {
				continue
			}
			if !info.methods[sel[0]] && !info.attrs[sel[0]] && !vGenericMsgs[sel[0]] {
				add("E-MSG", o.Name, fmt.Sprintf("%s does not list message '%s' (would print doesn't understand)", cls, sel[0]))
			}
		}
		exposed := vLiveParam[cls] && cls != "live.meter~" && cls != "live.param~"
		if o.Expose != nil {
			exposed = *o.Expose
		}
		if exposed {
			for _, need := range []string{"annotation_name", "annotation", "_parameter_longname"} {
				if !hasNonEmpty(o.Attrs, need) && !(need == "annotation_name" && hasNonEmpty(o.Attrs, "_parameter_annotation_name")) {
					add("E-INFO", o.Name, fmt.Sprintf("exposed %s lacks non-empty %s", cls, need))
				}
			}
		}
		objs[o.Name] = known{cls, info, computeIO(o, cls, args, info, db, dirs, context)}
		if o.Patcher != nil {
			sub := context
			if cls == "gen~" || cls == "gen" || cls == "mc.gen~" {
				sub = "gen"
			}
			validateInto(o.Patcher, db, dirs, path+o.Name+"/", sub, out)
		}
	}
	cords, err := s.Cords()
	if err != nil {
		// ParseSpec checks the top level; a nested patcher's connections are only seen here.
		add("E-CONN", "connections", err.Error())
	}
	for _, c := range cords {
		w := fmt.Sprintf("%s:%d->%s:%d", c.Src, c.Outlet, c.Dst, c.Inlet)
		S, sok := objs[c.Src]
		D, dok := objs[c.Dst]
		if !sok || !dok {
			miss := c.Src
			if sok {
				miss = c.Dst
			}
			add("E-CONN", w, "endpoint not declared in the spec: "+miss)
			continue
		}
		if S.io.known && c.Outlet >= S.io.out {
			add("E-OUTLET", w, fmt.Sprintf("%s has %d outlet(s) (%s)", S.cls, S.io.out, S.io.src))
		}
		if D.io.known && c.Inlet >= D.io.in {
			add("E-INLET", w, fmt.Sprintf("%s has %d inlet(s) (%s)", D.cls, D.io.in, D.io.src))
		}
		if S.info != nil && D.info != nil && context == "max" {
			st, dt := portType(S.info.outlets, c.Outlet), portType(D.info.inlets, c.Inlet)
			if vSignalT.MatchString(st) && vMsgOnlyT[strings.ToLower(dt)] {
				add("E-DOMAIN", w, fmt.Sprintf("signal outlet (%s) into message-only inlet (%s)", st, dt))
			}
		}
		if !S.io.known || !D.io.known {
			add("W-UNCHECKED", w, fmt.Sprintf("inlet/outlet count unknown (%s / %s)", S.io.src, D.io.src))
		}
	}
}

// sortFindings puts blocking findings first.
func sortFindings(f []Finding) {
	sort.SliceStable(f, func(i, j int) bool { return blockingCodes[f[i].Code] && !blockingCodes[f[j].Code] })
}
