// cmd/truth_sources.go — the installed-Max sources `max9cli truth` reads: refpage XML, help
// patches and the userguide.
package cmd

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// truthC74 is the install's resource root (MAX9CLI_MAX_APP overrides the app).
func truthApp() string {
	if a := os.Getenv("MAX9CLI_MAX_APP"); a != "" {
		return a
	}
	return defaultMaxApp
}

func truthC74() string { return filepath.Join(truthApp(), "Contents", "Resources", "C74") }

// truthCacheDir holds the refpage index and userguide text, keyed by install.
func truthCacheDir() string {
	if d := os.Getenv("MAX9CLI_TRUTH_CACHE"); d != "" {
		return d
	}
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "max9cli")
}

var (
	tagRE      = regexp.MustCompile(`<[^>]+>`)
	spaceRE    = regexp.MustCompile(`\s+`)
	openParRE  = regexp.MustCompile(`([(])\s+`)
	spacePunRE = regexp.MustCompile(`\s+([.,;:)!?])`)
)

// truthNorm strips tags and entities and collapses white space. For text that may still hold markup (the
// DB's copies, and both sides of the DB comparison).
func truthNorm(t string) string {
	return truthPlain(tagRE.ReplaceAllString(t, " "))
}

// truthPlain collapses white space in text the XML decoder has already read: its markup is gone, so a "<"
// left in it is the refpage's own text. Stripping tags here removed message fields written <index> <pitch>
// and everything between two comparison operators.
func truthPlain(t string) string {
	t = html.UnescapeString(t)
	t = strings.TrimSpace(spaceRE.ReplaceAllString(t, " "))
	return spacePunRE.ReplaceAllString(openParRE.ReplaceAllString(t, "$1"), "$1")
}

// runeTail returns at most the last n runes of s.
func runeTail(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return "..." + string(r[len(r)-n:])
}

// runeCut returns at most n runes of s.
func runeCut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// splitSentences splits after . ! or ? followed by white space and a character next accepts.
func splitSentences(t string, next func(byte) bool) []string {
	var out []string
	start := 0
	for i := 0; i < len(t); i++ {
		c := t[i]
		if c != '.' && c != '!' && c != '?' {
			continue
		}
		j := i + 1
		for j < len(t) && (t[j] == ' ' || t[j] == '\t' || t[j] == '\n' || t[j] == '\r') {
			j++
		}
		if j == i+1 || j >= len(t) || !next(t[j]) {
			continue
		}
		out = append(out, t[start:i+1])
		start = j
		i = j - 1
	}
	return append(out, t[start:])
}

func upperOr(extra string) func(byte) bool {
	return func(b byte) bool { return (b >= 'A' && b <= 'Z') || strings.IndexByte(extra, b) >= 0 }
}

// ---- refpage index -------------------------------------------------------------------

type refEntry struct {
	File   string `json:"file"`
	Module string `json:"module"`
	Stem   string `json:"stem"`
}

var (
	c74objRE = regexp.MustCompile(`<c74object([^>]*)>`)
	xmlAttRE = regexp.MustCompile(`(\w+)=["']([^"']*)["']`)
)

func refpageFiles(c74 string) []string {
	var files []string
	add := func(root string) {
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".maxref.xml") {
				files = append(files, p)
			}
			return nil
		})
	}
	direct, _ := filepath.Glob(filepath.Join(c74, "docs", "refpages", "*", "*.maxref.xml"))
	files = append(files, direct...)
	pk, _ := filepath.Glob(filepath.Join(c74, "packages", "*", "docs"))
	for _, d := range pk {
		add(d)
	}
	sort.Strings(files)
	out := files[:0]
	for i, f := range files {
		if i == 0 || f != files[i-1] {
			out = append(out, f)
		}
	}
	return out
}

// loadRefIndex maps an object name (the c74object name attribute) to its refpages.
func loadRefIndex(c74, version string) map[string][]refEntry {
	files := refpageFiles(c74)
	sig := fmt.Sprintf("%s:%s:%d", c74, version, len(files)) // c74: two Max installs share one cache file
	cache := filepath.Join(truthCacheDir(), "truth-refindex.json")
	var cached struct {
		Sig   string                `json:"sig"`
		Index map[string][]refEntry `json:"index"`
	}
	if data, err := os.ReadFile(cache); err == nil && json.Unmarshal(data, &cached) == nil && cached.Sig == sig {
		return cached.Index
	}
	idx := map[string][]refEntry{}
	buf := make([]byte, 1500)
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		n, _ := io.ReadFull(fh, buf)
		fh.Close()
		m := c74objRE.FindSubmatch(buf[:n])
		if m == nil {
			continue
		}
		at := map[string]string{}
		for _, a := range xmlAttRE.FindAllSubmatch(m[1], -1) {
			at[string(a[1])] = string(a[2])
		}
		name := html.UnescapeString(at["name"])
		stem := strings.SplitN(filepath.Base(f), ".maxref", 2)[0]
		idx[name] = append(idx[name], refEntry{f, at["module"], stem})
	}
	cached.Sig, cached.Index = sig, idx
	if data, err := json.Marshal(cached); err == nil {
		writeCacheFile(cache, data)
	}
	return idx
}

// resolveRefpage picks the refpage for obj (module filter, RNBO last, file stem wins a name collision).
func resolveRefpage(obj, module string, idx map[string][]refEntry, c74 string) ([]refEntry, []string) {
	cands := append([]refEntry(nil), idx[obj]...)
	names := make([]string, 0, len(idx))
	for n := range idx {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for _, c := range idx[n] {
			if c.Stem == obj && !containsEntry(cands, c) {
				cands = append(cands, c)
			}
		}
	}
	var flags []string
	if module != "" {
		var mm []refEntry
		for _, c := range cands {
			if strings.Contains(c.Module, module) || strings.Contains(c.File, module) {
				mm = append(mm, c)
			}
		}
		if len(mm) > 0 {
			cands = mm
		}
	}
	if !strings.Contains(module, "rnbo") {
		var keep []refEntry
		for _, c := range cands {
			if c.Module != "rnbo" && !strings.Contains(strings.ToLower(c.File), "/rnbo") {
				keep = append(keep, c)
			}
		}
		if len(keep) > 0 {
			cands = keep
		}
	}
	var stem []refEntry
	for _, c := range cands {
		if c.Stem == obj {
			stem = append(stem, c)
		}
	}
	if len(cands) > 1 && len(stem) > 0 {
		if len(stem) < len(cands) {
			var others []string
			for _, c := range cands {
				if c != stem[0] {
					rel, _ := filepath.Rel(c74, c.File)
					others = append(others, rel)
				}
			}
			flags = append(flags, fmt.Sprintf("refpage-name-collision: %d refpages claim name \"%s\" (%s); using %s", len(cands), obj, strings.Join(others, ", "), stem[0].Stem))
		}
		cands = stem
	}
	if module == "" && len(cands) > 1 {
		order := map[string]int{"max": 0, "msp": 1, "m4l": 2, "jit": 3}
		rank := func(m string) int {
			if r, ok := order[m]; ok {
				return r
			}
			return 9
		}
		sort.SliceStable(cands, func(i, j int) bool { return rank(cands[i].Module) < rank(cands[j].Module) })
	}
	return cands, flags
}

func containsEntry(l []refEntry, e refEntry) bool {
	for _, x := range l {
		if x == e {
			return true
		}
	}
	return false
}

// ---- refpage facts -------------------------------------------------------------------

// xnode is a generic XML element with its children and text in document order.
type xnode struct {
	name  string
	attrs map[string]string
	items []any // *xnode or string
}

func (n *xnode) text() string {
	var b strings.Builder
	var walk func(*xnode)
	walk = func(x *xnode) {
		for _, it := range x.items {
			switch v := it.(type) {
			case string:
				b.WriteString(v)
			case *xnode:
				walk(v)
			}
		}
	}
	if n != nil {
		walk(n)
	}
	return b.String()
}

func (n *xnode) find(name string) *xnode {
	if n == nil {
		return nil
	}
	for _, it := range n.items {
		if c, ok := it.(*xnode); ok && c.name == name {
			return c
		}
	}
	return nil
}

// iter returns the elements at a slash path of child names below n.
func (n *xnode) iter(path string) []*xnode {
	cur := []*xnode{n}
	for _, part := range strings.Split(path, "/") {
		var next []*xnode
		for _, x := range cur {
			for _, it := range x.items {
				if c, ok := it.(*xnode); ok && c.name == part {
					next = append(next, c)
				}
			}
		}
		cur = next
	}
	return cur
}

func parseXMLTree(raw string) (*xnode, error) {
	d := xml.NewDecoder(strings.NewReader(raw))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	root := &xnode{name: "#doc"}
	stack := []*xnode{root}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		top := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			n := &xnode{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			top.items = append(top.items, n)
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			top.items = append(top.items, string(t))
		}
	}
	for _, it := range root.items {
		if c, ok := it.(*xnode); ok {
			return c, nil
		}
	}
	return nil, fmt.Errorf("no root element")
}

type kv struct{ k, v string }

type refFact struct {
	Kind, Label, Text string
	Line              int
	Meta              []kv
	Enums             []string
	Type              string
	API               bool
	HasType           bool
}

func (f *refFact) meta(k string) (string, bool) {
	for _, x := range f.Meta {
		if x.k == k {
			return x.v, true
		}
	}
	return "", false
}

// metaString renders meta as {k=v ...}.
func (f *refFact) metaValues() string {
	var s []string
	for _, x := range f.Meta {
		s = append(s, x.v)
	}
	s = append(s, f.Enums...)
	if f.HasType {
		s = append(s, f.Type)
	}
	return strings.Join(s, " ")
}

func lineOf(lines []string, needles ...string) int {
	for _, n := range needles {
		if n == "" {
			continue
		}
		for i, l := range lines {
			if strings.Contains(l, n) {
				return i + 1
			}
		}
	}
	return 0
}

func digestDesc(el *xnode) string {
	return truthPlain(el.find("digest").text()) + " | " + truthPlain(el.find("description").text())
}

// refpageFacts reads one refpage into facts: object, inlets, outlets, objargs, attributes, methods.
func refpageFacts(path string) ([]*refFact, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw := string(data)
	lines := strings.Split(raw, "\n")
	root, err := parseXMLTree(strings.ReplaceAll(raw, "&nbsp;", " "))
	if err != nil {
		return nil, fmt.Errorf("xml-parse-failed: %v", err)
	}
	var F []*refFact
	F = append(F, &refFact{Kind: "object", Label: root.attrs["name"], Text: truthPlain(root.find("digest").text()) + " | " + truthPlain(root.find("description").text()), Line: lineOf(lines, "<digest>")})
	for _, l := range [][2]string{{"inletlist", "inlet"}, {"outletlist", "outlet"}, {"apiinletlist", "inlet"}, {"apioutletlist", "outlet"}} {
		for _, el := range root.iter(l[0] + "/" + l[1]) {
			id := el.attrs["id"]
			typ, has := el.attrs["type"]
			F = append(F, &refFact{Kind: l[1], Label: id, Text: digestDesc(el),
				Line: lineOf(lines, fmt.Sprintf(`<%s id="%s"`, l[1], id), fmt.Sprintf(`<%s id='%s'`, l[1], id)),
				Type: typ, HasType: has, API: strings.HasPrefix(l[0], "api")})
		}
	}
	for _, el := range root.iter("objarglist/objarg") {
		f := &refFact{Kind: "objarg", Label: el.attrs["name"], Text: digestDesc(el), Line: lineOf(lines, fmt.Sprintf(`<objarg name="%s"`, el.attrs["name"]))}
		for _, k := range []string{"type", "optional", "default", "units"} {
			if v, ok := el.attrs[k]; ok {
				f.Meta = append(f.Meta, kv{k, v})
			}
		}
		F = append(F, f)
	}
	want := setOf("default", "introduced", "label", "legacydefault", "units", "min", "max")
	for _, el := range root.iter("attributelist/attribute") {
		f := &refFact{Kind: "attribute", Label: el.attrs["name"], Text: digestDesc(el),
			Line: lineOf(lines, fmt.Sprintf(`<attribute name='%s'`, el.attrs["name"]), fmt.Sprintf(`<attribute name="%s"`, el.attrs["name"]))}
		for _, a := range el.iter("attributelist/attribute") {
			if want[a.attrs["name"]] {
				f.Meta = append(f.Meta, kv{a.attrs["name"], a.attrs["value"]})
			}
		}
		for _, e := range el.iter("attributelist/attribute/enumlist/enum") {
			f.Enums = append(f.Enums, e.attrs["name"])
		}
		f.Type, f.HasType = el.attrs["type"], true
		F = append(F, f)
	}
	for _, el := range root.iter("methodlist/method") {
		F = append(F, &refFact{Kind: "method", Label: el.attrs["name"], Text: digestDesc(el),
			Line: lineOf(lines, fmt.Sprintf(`<method name="%s"`, el.attrs["name"]), fmt.Sprintf(`<method name='%s'`, el.attrs["name"]))})
	}
	return F, nil
}

// ---- question parsing and ranking ------------------------------------------------------

var (
	truthStop  = setOf(strings.Fields("a an the of in on to is are was be what which who how when does do did for with and or not no it its this that by as at from into than then if can will out up whose each any all one two per only also have has been default")...)
	qTokRE     = regexp.MustCompile(`[@a-z0-9_.~*+/-]+`)
	stemRE     = regexp.MustCompile(`(ing|es|s)$`)
	wordRE     = regexp.MustCompile(`[a-z0-9_.~*+]+`)
	placeholdR = regexp.MustCompile(`^\s*\|?\s*(TEXT_HERE)?\s*\|?\s*(TEXT_HERE)?\s*$`)
	recvNumRE  = regexp.MustCompile(`receiv\w* \d+(\.\d+)?`)
)

func truthStem(w string) string {
	if len(w) > 4 {
		return stemRE.ReplaceAllString(w, "")
	}
	// Four-letter plurals too (bits, args, ints), not "less", "plus", "axis".
	if len(w) == 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && !strings.HasSuffix(w, "us") && !strings.HasSuffix(w, "is") {
		return w[:3]
	}
	return w
}

func qTokens(q, obj string) []string {
	var out []string
	for _, t := range qTokRE.FindAllString(strings.ToLower(q), -1) {
		t = strings.Trim(t, ".-")
		if t == "" || truthStop[t] || (obj != "" && t == strings.ToLower(obj)) {
			continue
		}
		out = append(out, strings.TrimLeft(t, "@"))
	}
	return out
}

type qIntent struct{ outlet, inlet, arg, attr, msg, deflt, version bool }

var (
	intOutRE  = regexp.MustCompile(`\boutlets?\b|\bleft outlet|right outlet|output`)
	intInRE   = regexp.MustCompile(`\binlets?\b`)
	intArgRE  = regexp.MustCompile(`\barguments?\b|creation|no argument|no filename|no buffer|\[[^\]]+ [^\]]+\]`)
	intAttrRE = regexp.MustCompile(`@|attribute`)
	intMsgRE  = regexp.MustCompile(`message|receives|received|"set"|set\b`)
	intVerRE  = regexp.MustCompile(`version|introduced|which max|in which`)
)

func questionIntent(q string) qIntent {
	l := strings.ToLower(q)
	return qIntent{intOutRE.MatchString(l), intInRE.MatchString(l), intArgRE.MatchString(l), intAttrRE.MatchString(l),
		intMsgRE.MatchString(l), strings.Contains(l, "default"), intVerRE.MatchString(l)}
}

type scoredFact struct {
	s float64
	f *refFact
}

func rankFacts(F []*refFact, q, obj string) ([]scoredFact, qIntent) {
	var toks []string
	for _, t := range qTokens(q, obj) {
		toks = append(toks, truthStem(t))
	}
	it := questionIntent(q)
	// "receives 2.7" points at the float method, "receives 64" at int; "64." (a sentence end) at neither.
	var recv []string
	if loc := recvNumRE.FindStringSubmatchIndex(q); loc != nil {
		recv = []string{q[loc[0]:loc[1]], ""}
		if loc[2] >= 0 {
			recv[1] = q[loc[2]:loc[3]]
		} else if loc[1] < len(q) && q[loc[1]] == '.' {
			recv = nil
		}
	}
	var out []scoredFact
	for _, f := range F {
		low := strings.ToLower(f.Label) + " " + strings.ToLower(f.Text) + " " + strings.ToLower(f.metaValues())
		words := map[string]bool{}
		for _, w := range wordRE.FindAllString(low, -1) {
			words[truthStem(w)] = true
		}
		s := 0.0
		for _, t := range toks {
			if words[t] || strings.Contains(low, t) {
				s++
			}
			if f.Label != "" && t == truthStem(strings.ToLower(f.Label)) {
				s += 3
			}
		}
		switch f.Kind {
		case "outlet":
			if it.outlet {
				s += 2.5
			}
		case "inlet":
			if it.inlet {
				s += 2.5
			}
		case "objarg":
			if it.arg {
				s += 2.5
			}
		case "attribute":
			if it.attr {
				s += 1.5
			}
		case "method":
			if it.msg {
				s++
			}
		case "object":
			s += 0.5
		}
		_, hasDefault := f.meta("default")
		if it.deflt && (hasDefault || strings.Contains(strings.ToLower(f.Text), "default")) {
			s++
		}
		if _, ok := f.meta("introduced"); it.version && ok {
			s += 1.5
		}
		if f.Kind == "method" && recv != nil {
			if recv[1] != "" && f.Label == "float" {
				s += 3
			}
			if recv[1] == "" && f.Label == "int" {
				s += 3
			}
		}
		if placeholdR.MatchString(f.Text) {
			s -= 3
		}
		out = append(out, scoredFact{s, f})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].s > out[j].s })
	return out, it
}

// snippet keeps the head (digest) and the body sentences that hold the most question words.
func snippet(text string, toks []string, maxlen int) string {
	head, body, _ := strings.Cut(text, " | ")
	sents := splitSentences(body, upperOr("("))
	set := map[string]bool{}
	for _, t := range toks {
		set[t] = true
	}
	type sc struct{ h, i int }
	var pick []sc
	for i, t := range sents {
		low := strings.ToLower(t)
		h := 0
		for k := range set {
			if k != "" && strings.Contains(low, k) {
				h++
			}
		}
		if h > 0 {
			pick = append(pick, sc{h, i})
		}
	}
	sort.SliceStable(pick, func(a, b int) bool {
		if pick[a].h != pick[b].h {
			return pick[a].h > pick[b].h
		}
		return pick[a].i < pick[b].i
	})
	var chosen []int
	n := 0
	for _, p := range pick {
		l := len([]rune(sents[p.i]))
		if n+l > maxlen && len(chosen) > 0 {
			break
		}
		chosen = append(chosen, p.i)
		n += l
	}
	if len(chosen) == 0 && len(sents) > 0 && sents[0] != "" {
		chosen = []int{0}
	}
	sort.Ints(chosen)
	var parts []string
	for _, i := range chosen {
		parts = append(parts, sents[i])
	}
	out := runeCut(strings.Join(parts, " ... "), maxlen+80)
	if head != "" {
		return head + " | " + out
	}
	return out
}

// ---- help patches ----------------------------------------------------------------------

type helpBox struct {
	File, ID, Text string
	Chain          []string
	NumIn, NumOut  any
	OutletType     any
}

// helpComment is a comment box in a help patch, with the tab it sits in.
type helpComment struct {
	File, ID, Text string
	Chain          []string
}

// helpPatch returns the object's boxes and every comment in its help patch. A gen~ operator
// reads only the Gen package's help (Max's own delay.maxhelp describes a different object).
func helpPatch(c74, obj string, gen bool) ([]helpBox, []helpComment) {
	var files []string
	// Object names hold glob characters (*~, ?): match them literally.
	eo := strings.NewReplacer(`*`, `\*`, `?`, `\?`, `[`, `\[`, `\`, `\\`).Replace(obj)
	pats := []string{
		filepath.Join(c74, "help", "*", eo+".maxhelp"),
		filepath.Join(c74, "packages", "*", "help", eo+".maxhelp"),
	}
	if gen {
		pats = []string{filepath.Join(c74, "packages", "Gen", "help", "*", eo+".maxhelp"), filepath.Join(c74, "packages", "Gen", "help", eo+".maxhelp")}
	}
	for _, pat := range pats {
		m, _ := filepath.Glob(pat)
		for _, f := range m {
			if !gen && strings.Contains(f, string(filepath.Separator)+"Gen"+string(filepath.Separator)) {
				continue
			}
			files = append(files, f)
		}
	}
	if len(files) > 2 {
		files = files[:2]
	}
	var out []helpBox
	var comments []helpComment
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var d map[string]any
		if json.Unmarshal(data, &d) != nil {
			continue
		}
		var walk func(p map[string]any, chain []string)
		walk = func(p map[string]any, chain []string) {
			bl, _ := p["boxes"].([]any)
			for _, b := range bl {
				bm, _ := b.(map[string]any)
				bx, _ := bm["box"].(map[string]any)
				if bx == nil {
					continue
				}
				txt, _ := bx["text"].(string)
				mc, _ := bx["maxclass"].(string)
				first := strings.Fields(txt)
				id, _ := bx["id"].(string)
				if (len(first) > 0 && first[0] == obj && (mc == "newobj" || mc == "bpatcher")) || mc == obj {
					out = append(out, helpBox{f, id, txt, append([]string(nil), chain...), bx["numinlets"], bx["numoutlets"], bx["outlettype"]})
				}
				if mc == "comment" && len([]rune(strings.TrimSpace(txt))) >= 15 {
					comments = append(comments, helpComment{f, id, strings.Join(strings.Fields(txt), " "), append([]string(nil), chain...)})
				}
				if sub, ok := bx["patcher"].(map[string]any); ok {
					label := txt
					if label == "" {
						label, _ = bx["varname"].(string)
					}
					if label == "" {
						label = mc
					}
					walk(sub, append(chain, label))
				}
			}
		}
		if p, ok := d["patcher"].(map[string]any); ok {
			walk(p, nil)
		}
	}
	seen := map[string]bool{}
	var res []helpBox
	for _, b := range out {
		ot, _ := json.Marshal(b.OutletType)
		k := fmt.Sprintf("%v|%s|%s", b.NumOut, ot, b.Text)
		if seen[k] {
			continue
		}
		seen[k] = true
		res = append(res, b)
	}
	return res, comments
}

// rankComments keeps help-patch comments that hold at least two question words (or the object
// name and one), best first.
func rankComments(cs []helpComment, toks []string, obj string, k int) []helpComment {
	type sc struct {
		s float64
		c helpComment
	}
	var res []sc
	lobj := strings.ToLower(obj)
	for _, c := range cs {
		low := strings.ToLower(c.Text)
		hits := 0
		for _, t := range toks {
			if len(t) > 2 && strings.Contains(low, t) {
				hits++
			}
		}
		if strings.Contains(low, lobj) {
			hits++
		}
		if hits < 2 {
			continue
		}
		res = append(res, sc{float64(hits) / (1 + float64(len(low))/400), c})
	}
	sort.SliceStable(res, func(i, j int) bool { return res[i].s > res[j].s })
	var out []helpComment
	seen := map[string]bool{}
	for _, r := range res {
		if seen[r.c.Text] {
			continue
		}
		seen[r.c.Text] = true
		out = append(out, r.c)
		if len(out) >= k {
			break
		}
	}
	return out
}

// boxArgs is the number of arguments typed in a box before the first @attribute.
func boxArgs(text string) int {
	f := strings.Fields(text)
	n := 0
	for _, a := range f[min(1, len(f)):] {
		if strings.HasPrefix(a, "@") {
			break
		}
		n++
	}
	return n
}

// ---- userguide -------------------------------------------------------------------------

type ugPage struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

var ugStrRE = regexp.MustCompile(`(children:\s*)?"((?:[^"\\]|\\.)*)"`)

// loadUserguide reads the compiled userguide pages' strings (inline code kept), cached per install.
func loadUserguide(c74 string) []ugPage {
	root := filepath.Join(c74, "docs", "userguide", "content")
	var files []string
	var newest int64
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".json") {
			files = append(files, p)
			if info, e := d.Info(); e == nil && info.ModTime().Unix() > newest {
				newest = info.ModTime().Unix()
			}
		}
		return nil
	})
	sort.Strings(files)
	sig := fmt.Sprintf("%s:%d:%d", root, len(files), newest)
	cache := filepath.Join(truthCacheDir(), "truth-userguide.json")
	var cached struct {
		Sig   string   `json:"sig"`
		Pages []ugPage `json:"pages"`
	}
	if data, err := os.ReadFile(cache); err == nil && json.Unmarshal(data, &cached) == nil && cached.Sig == sig {
		return cached.Pages
	}
	var pages []ugPage
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var j map[string]any
		if json.Unmarshal(data, &j) != nil {
			continue
		}
		content, _ := j["content"].(string)
		title, _ := j["title"].(string)
		var strs []string
		for _, m := range ugStrRE.FindAllStringSubmatch(content, -1) {
			var t string
			if json.Unmarshal([]byte(`"`+m[2]+`"`), &t) != nil {
				continue
			}
			if strings.HasPrefix(t, "use strict") || strings.HasPrefix(t, "http") || strings.HasPrefix(t, "../") || strings.HasPrefix(t, "hljs") {
				continue
			}
			n := len([]rune(t))
			if m[1] != "" && n >= 1 && n < 60 && !strings.HasPrefix(t, "_") {
				if !strings.Contains(strings.TrimSpace(t), " ") {
					strs = append(strs, "`"+t+"`")
				} else {
					strs = append(strs, t)
				}
			} else if n > 12 && strings.Contains(t, " ") {
				strs = append(strs, t)
			}
		}
		rel, _ := filepath.Rel(root, f)
		pages = append(pages, ugPage{strings.TrimSuffix(rel, ".json"), title, strings.Join(strs, " ")})
	}
	cached.Sig, cached.Pages = sig, pages
	if data, err := json.Marshal(cached); err == nil {
		writeCacheFile(cache, data)
	}
	return pages
}

// writeCacheFile writes data to a temp file and renames it over path, so a truth run in parallel never
// reads a half-written cache. Best effort: a cache that cannot be written is rebuilt next time.
func writeCacheFile(path string, data []byte) {
	os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil || cerr != nil || os.Chmod(f.Name(), 0o644) != nil || os.Rename(f.Name(), path) != nil {
		os.Remove(f.Name())
	}
}

type ugHit struct {
	Score       float64
	Path, Title string
	Sentence    string
	Prev, Next  string
}

var (
	ugMustRE = regexp.MustCompile(`not (supported|possible|allowed)|cannot|must|default|only`)
)

// userguideHits ranks userguide sentences by the summed idf of the question words they hold.
// ugSkip reports page markup that leaked into the text. It replaced the regexp
// `translate\(|<svg|hljs|\.webp`: the same four literals, a fraction of the time per sentence.
func ugSkip(s string) bool {
	return strings.Contains(s, "translate(") || strings.Contains(s, "<svg") || strings.Contains(s, "hljs") ||
		strings.Contains(s, ".webp")
}

func userguideHits(pages []ugPage, q, obj string, k int) []ugHit {
	var toks []string
	seen := map[string]bool{}
	add := func(t string) {
		if !seen[t] {
			seen[t] = true
			toks = append(toks, t)
		}
	}
	for _, t := range qTokens(q, "") {
		if len(t) > 2 {
			add(truthStem(t))
		}
	}
	if obj != "" {
		add(truthStem(strings.ToLower(obj)))
	}
	// all and skip are the page's sentences and their ugSkip result, so a hit's neighbours can be read
	// at the end. The regex ran up to three times per sentence (as itself and as both neighbours) and every
	// sentence built its neighbour context, though only the k hits shown use it: 89% of runTruth.
	type sent struct {
		path, title, s, low string
		all                 []string
		skip                []bool
		i                   int
	}
	var sents []sent
	for _, p := range pages {
		all := splitSentences(p.Text, upperOr("{("))
		skip := make([]bool, len(all))
		for i, s := range all {
			skip[i] = ugSkip(s)
		}
		for i, s := range all {
			n := utf8.RuneCountInString(s)
			if n < 25 || n > 700 || skip[i] {
				continue
			}
			s = strings.TrimSpace(s)
			sents = append(sents, sent{p.Path, p.Title, s, strings.ToLower(s), all, skip, i})
		}
	}
	N := float64(max(len(sents), 1))
	// BM25 length weighting (k1 1.2, b 0.75): a short sentence holding the question's words
	// outranks a long one that holds them by accident.
	avg := 0.0
	for _, x := range sents {
		avg += float64(len(x.low))
	}
	avg /= N
	idf := map[string]float64{}
	for _, t := range toks {
		c := 0
		for _, x := range sents {
			if strings.Contains(x.low, t) {
				c++
			}
		}
		idf[t] = math.Log(N / float64(1+c))
	}
	lobj := strings.ToLower(obj)
	var res []ugHit
	var at []*sent
	for xi := range sents {
		x := &sents[xi]
		var hit []string
		for _, t := range toks {
			if strings.Contains(x.low, t) {
				hit = append(hit, t)
			}
		}
		if len(hit) < 2 {
			continue
		}
		s := 0.0
		lenNorm := 2.2 / (1 + 1.2*(0.25+0.75*float64(len(x.low))/avg))
		for _, t := range hit {
			s += idf[t] * lenNorm
		}
		if obj != "" && strings.Contains(x.low, lobj) {
			s += 2
		}
		if ugMustRE.MatchString(x.low) {
			s += 0.7
		}
		res = append(res, ugHit{s, x.path, x.title, x.s, "", ""})
		at = append(at, x)
	}
	order := make([]int, len(res))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return res[order[i]].Score > res[order[j]].Score })
	var out []ugHit
	dup := map[string]bool{}
	for _, oi := range order {
		r, x := res[oi], at[oi]
		key := runeCut(r.Sentence, 50)
		if dup[key] {
			continue
		}
		dup[key] = true
		// The neighbours are shown with a hit: the answer is often the sentence before or after.
		if x.i > 0 && !x.skip[x.i-1] {
			r.Prev = runeTail(strings.TrimSpace(x.all[x.i-1]), 240)
		}
		if x.i+1 < len(x.all) && !x.skip[x.i+1] {
			r.Next = runeCut(strings.TrimSpace(x.all[x.i+1]), 240)
		}
		ctx := runeCut(r.Sentence, 480)
		if r.Prev != "" {
			ctx = "(before) " + r.Prev + " >> " + ctx
		}
		if r.Next != "" {
			ctx += " << (after) " + r.Next
		}
		out = append(out, ugHit{r.Score, "/" + r.Path, r.Title, ctx, "", ""})
		if len(out) >= k {
			break
		}
	}
	return out
}
