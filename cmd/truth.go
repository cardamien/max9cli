// cmd/truth.go — `max9cli truth`: what the installed Max says about an object, with source,
// version and path:line, offline.
//
// Order: installed refpage XML, help-patch boxes (runtime port types), userguide sentences;
// the knowledge DB is only a cross-check, notes in MAX9CLI_REPO/knowledge/ (optional) only a hint.
package cmd

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Cardamien/max9cli/db"
	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

var (
	truthQuestion string
	truthModule   string
	truthK        int
)

type truthEvidence struct {
	Tier string `json:"tier"`
	Ver  string `json:"ver"`
	Loc  string `json:"loc"`
	Text string `json:"text"`
}

type truthResult struct {
	Object    string          `json:"object"`
	Question  string          `json:"question"`
	Installed string          `json:"installed"`
	DB        string          `json:"db"`
	Seconds   float64         `json:"seconds"`
	Evidence  []truthEvidence `json:"evidence"`
	Flags     []string        `json:"flags"`
	Silent    bool            `json:"refpage_silent"`
	NoRefpage bool            `json:"no_refpage"`
}

var truthCmd = &cobra.Command{
	Use:   "truth [object...] [-q question]",
	Short: "What the installed Max says about an object, with source and path:line (offline)",
	Long: "Answers an object question from the Max install, not from memory: the refpage XML first, then the help patch's\n" +
		"boxes (port counts and types as Max saves them) and comments, then userguide sentences. The knowledge DB is only a\n" +
		"cross-check and notes in MAX9CLI_REPO/knowledge/ (optional) only a hint. Every line carries its tier, the Max version and path:line.\n" +
		"Flags: refpage-silent, type-placeholder, refpage-vs-help-disagree (the help patch wins), ports-vary, db-missing,\n" +
		"db-differs, refpage-name-collision. Several objects (truth gate switch -q ...) are looked up one after the other.\n" +
		"Without an object, -q searches the userguide only. Exit 0 answer, 3 refpage silent, 4 no refpage for an object.\n" +
		"Examples: max9cli truth svf~ -q \"default resonance\"   max9cli truth delay --module gen -q \"default interp\"",
	Args: cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && strings.TrimSpace(truthQuestion) == "" {
			return fmt.Errorf("give an object, a question (-q), or both")
		}
		objs := args
		if len(objs) == 0 {
			objs = []string{""}
		}
		var results []*truthResult
		for _, obj := range objs {
			results = append(results, runTruth(obj, truthQuestion, truthModule, truthK, db.ResolveDBPath(flagDB)))
		}
		if flagJSON { // the root --json: a local --json flag shadowed it
			var v any = results
			if len(results) == 1 {
				v = results[0]
			}
			out, _ := json.MarshalIndent(v, "", " ")
			fmt.Println(string(out))
		} else {
			for i, r := range results {
				if i > 0 {
					fmt.Println()
				}
				printTruth(r)
			}
		}
		allSilent := true
		for _, r := range results {
			if r.NoRefpage {
				cmd.SilenceUsage, cmd.SilenceErrors = true, true
				return &exitCodeError{4, "no installed refpage for " + r.Object + " (exit 4); any answer above comes from the userguide"}
			}
			allSilent = allSilent && r.Silent
		}
		if allSilent {
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			return &exitCodeError{3, "the refpage does not answer this (exit 3); any answer above comes from the userguide or the help patch"}
		}
		return nil
	},
}

func init() {
	truthCmd.Flags().StringVarP(&truthQuestion, "question", "q", "", "the question, in words")
	truthCmd.Flags().StringVar(&truthModule, "module", "", "pick the refpage module (max, msp, m4l, jit, gen); applies to every object named, and one without a refpage in that module keeps its usual one")
	truthCmd.Flags().IntVar(&truthK, "k", 4, "refpage facts to show beyond lists")
	rootCmd.AddCommand(truthCmd)
}

var argCueToks = []string{"default", "no argument", "if no", "not specified", "by default", "first", "second"}

func runTruth(obj, q, module string, k int, dbPath string) *truthResult {
	t0 := time.Now()
	c74 := truthC74()
	ver, err := installedMaxVersion(truthApp())
	if err != nil {
		ver = "?"
	}
	r := &truthResult{Object: obj, Question: q, Installed: ver, Evidence: []truthEvidence{}, Flags: []string{}}
	add := func(tier, loc, text string) {
		r.Evidence = append(r.Evidence, truthEvidence{tier, ver, loc, text})
	}
	var qstem []string
	for _, t := range qTokens(q, obj) {
		qstem = append(qstem, truthStem(t))
	}
	var sel []*refFact
	var cands []refEntry
	silent := false
	if obj != "" {
		idx := loadRefIndex(c74, ver)
		var f0 []string
		cands, f0 = resolveRefpage(obj, module, idx, c74)
		r.Flags = append(r.Flags, f0...)
	}
	if obj != "" && len(cands) > 0 {
		c := cands[0]
		F, err := refpageFacts(c.File)
		if err != nil {
			r.Flags = append(r.Flags, err.Error())
		}
		scored, it := rankFacts(F, q, obj)
		rel, _ := filepath.Rel(c74, c.File)
		shown := map[*refFact]bool{}
		var lists []string
		if it.arg {
			var args []*refFact
			for _, f := range F {
				if f.Kind == "objarg" {
					args = append(args, f)
				}
			}
			if len(args) > 0 {
				var parts []string
				for i, f := range args {
					var m []string
					for _, x := range f.Meta {
						if x.v != "" {
							m = append(m, x.k+"="+x.v)
						}
					}
					parts = append(parts, fmt.Sprintf("%d) %s{%s}: %s", i+1, f.Label, strings.Join(m, ","), snippet(f.Text, append(append([]string{}, argCueToks...), qstem...), 300)))
					shown[f] = true
				}
				add("refpage", refLoc(rel, args[0].Line), "objargs in order: "+strings.Join(parts, "; "))
				sel = append(sel, args...)
			}
		}
		if it.outlet {
			lists = append(lists, "outlet")
		}
		if it.inlet {
			lists = append(lists, "inlet")
		}
		for _, kind := range lists {
			var items, all []*refFact
			for _, f := range F {
				if f.Kind == kind {
					all = append(all, f)
					if !f.API {
						items = append(items, f)
					}
				}
			}
			if len(items) == 0 {
				items = all
			}
			if len(items) == 0 {
				continue
			}
			var parts []string
			placeholder := false
			for _, f := range items {
				head := strings.TrimSpace(strings.SplitN(f.Text, "|", 2)[0])
				if head == "" {
					head = f.Text
				}
				parts = append(parts, fmt.Sprintf("%s%s [%s] %s", kind[:3], f.Label, typeOrNone(f), head))
				shown[f] = true
				if f.Type == "INLET_TYPE" || f.Type == "OUTLET_TYPE" {
					placeholder = true
				}
			}
			add("refpage", refLoc(rel, items[0].Line), kind+"s: "+strings.Join(parts, "; "))
			sel = append(sel, items...)
			if placeholder {
				r.Flags = append(r.Flags, fmt.Sprintf("type-placeholder: refpage %s types are INLET_TYPE/OUTLET_TYPE placeholders for %s; use the help-patch box types below", kind, obj))
			}
		}
		var top []scoredFact
		for _, s := range scored {
			if !shown[s.f] && s.s >= 2.0 {
				top = append(top, s)
				if len(top) >= k {
					break
				}
			}
		}
		for _, s := range top {
			f := s.f
			var m []string
			for _, x := range f.Meta {
				if x.v != "" && x.k != "type" || x.k == "type" && (f.Kind == "objarg" || f.Kind == "attribute") {
					m = append(m, x.k+"="+x.v)
				}
			}
			if len(f.Enums) > 0 {
				m = append(m, "enumvals=["+strings.Join(f.Enums, ", ")+"]")
			}
			if f.Kind == "attribute" && f.HasType {
				m = append(m, "type="+f.Type)
			}
			ms := ""
			if len(m) > 0 {
				ms = " {" + strings.Join(m, " ") + "}"
			}
			add("refpage", refLoc(rel, f.Line), fmt.Sprintf("%s %s%s: %s", f.Kind, f.Label, ms, snippet(f.Text, qstem, 560)))
			sel = append(sel, f)
		}
		real := 0
		for _, s := range top {
			if strings.Trim(strings.ReplaceAll(s.f.Text, "TEXT_HERE", ""), " |\t\n") != "" {
				real++
			}
		}
		// shown holds the list entries and arguments actually printed. The lists asked for were counted
		// here: an inlet question on a refpage without inlets printed nothing and passed for an answer.
		if real == 0 && len(shown) == 0 {
			silent = true
		}
		for _, s := range top {
			if s.f.Kind == "attribute" && strings.Contains(s.f.Text, "TEXT_HERE") && it.attr {
				var have []string
				for _, k := range []string{"label", "default", "introduced"} {
					if v, ok := s.f.meta(k); ok && v != "" {
						have = append(have, k)
					}
				}
				only := "no other field"
				if len(have) > 0 {
					only = strings.Join(have, "/") + " only"
				}
				r.Flags = append(r.Flags, fmt.Sprintf("refpage-silent: attribute @%s has %s; its description is the TEXT_HERE placeholder", s.f.Label, only))
			}
		}
		gen := strings.Contains(c.File, string(filepath.Separator)+"Gen"+string(filepath.Separator))
		hb, comments := helpPatch(c74, obj, gen)
		if len(hb) > 0 && (it.outlet || it.inlet || it.arg) {
			for i, b := range hb {
				if i >= 3 {
					break
				}
				hrel, _ := filepath.Rel(c74, b.File)
				chain := strings.Join(b.Chain, "/")
				if chain == "" {
					chain = "(top)"
				}
				ot, _ := json.Marshal(b.OutletType)
				add("help", fmt.Sprintf("%s patcher %s box %s", hrel, chain, b.ID), fmt.Sprintf("[%s] numinlets=%v numoutlets=%v outlettype=%s", b.Text, jsonNum(b.NumIn), jsonNum(b.NumOut), ot))
			}
			if it.outlet {
				var ro []*refFact
				for _, f := range F {
					if f.Kind == "outlet" && !f.API {
						ro = append(ro, f)
					}
				}
				for _, b := range hb {
					ot, _ := b.OutletType.([]any)
					if len(ot) == len(ro) && len(ro) > 0 {
						for i, f := range ro {
							rt := strings.ToLower(f.Type)
							h, _ := ot[i].(string)
							if rt != "" && rt != "outlet_type" && h != "" && !inSlash(strings.ToLower(h), rt) {
								head := strings.TrimSpace(strings.SplitN(f.Text, "|", 2)[0])
								r.Flags = append(r.Flags, fmt.Sprintf("refpage-vs-help-disagree: outlet %d refpage type=%s digest=\"%s\" but help box outlettype=%s (help patch %s) - treat the help patch as the runtime truth", i, rt, head, h, filepath.Base(b.File)))
							}
						}
						break
					}
				}
			}
			// Port counts that follow arguments: the refpage lists one shape, the help boxes others.
			for _, kind := range []string{"inlet", "outlet"} {
				if (kind == "outlet" && !it.outlet) || (kind == "inlet" && !it.inlet) {
					continue
				}
				n := 0
				for _, f := range F {
					if f.Kind == kind && !f.API {
						n++
					}
				}
				seen := map[string]bool{}
				var shapes []string
				for _, b := range hb {
					v := b.NumOut
					if kind == "inlet" {
						v = b.NumIn
					}
					if v == nil || jsonNum(v) == fmt.Sprint(n) || seen[jsonNum(v)] {
						continue
					}
					seen[jsonNum(v)] = true
					hrel, _ := filepath.Rel(c74, b.File)
					chain := strings.Join(b.Chain, "/")
					if chain == "" {
						chain = "(top)"
					}
					shapes = append(shapes, fmt.Sprintf("[%s] has %s (%s patcher %s box %s)", b.Text, jsonNum(v), hrel, chain, b.ID))
				}
				if n > 0 && len(shapes) > 0 {
					r.Flags = append(r.Flags, fmt.Sprintf("ports-vary: the refpage lists %d %ss but help boxes differ (%s); the count follows the arguments or attributes (see their text)", n, kind, strings.Join(shapes, "; ")))
				}
			}
		}
		// Help-patch comments: behaviour the refpage leaves as TEXT_HERE is often explained there.
		var ctoks []string
		for _, t := range qTokens(q, obj) {
			ctoks = append(ctoks, truthStem(t))
		}
		shownComments := rankComments(comments, ctoks, obj, 2)
		// Required arguments the help patch leaves out: the refpage's optional="0" is then wrong.
		if it.arg {
			where := "the help comments printed below may give their defaults"
			if len(shownComments) == 0 {
				where = "no help comment printed here gives their defaults"
			}
			required := 0
			for _, f := range F {
				if v, ok := f.meta("optional"); f.Kind == "objarg" && ok && v == "0" {
					required++
				}
			}
			for _, b := range hb {
				if required > 0 && boxArgs(b.Text) < required && !strings.Contains(b.Text, "@") {
					hrel, _ := filepath.Rel(c74, b.File)
					r.Flags = append(r.Flags, fmt.Sprintf("refpage-vs-help-disagree: the refpage marks %d argument(s) required (optional=0) but the help patch creates [%s] (%s box %s) with %d; the help patch is the runtime truth, so they are optional (%s)", required, b.Text, hrel, b.ID, boxArgs(b.Text), where))
					break
				}
			}
		}
		for _, cm := range shownComments {
			hrel, _ := filepath.Rel(c74, cm.File)
			chain := strings.Join(cm.Chain, "/")
			if chain == "" {
				chain = "(top)"
			}
			add("help-comment", fmt.Sprintf("%s patcher %s comment %s", hrel, chain, cm.ID), runeCut(cm.Text, 400))
		}
	} else if obj != "" {
		r.Flags = append(r.Flags, fmt.Sprintf("no-installed-refpage: nothing named %s under C74 refpages; DB/notes only", obj))
		silent, r.NoRefpage = true, true
	}
	kk := 3
	if obj != "" {
		kk = 2
	}
	var ug []ugHit
	for _, h := range userguideHits(loadUserguide(c74), q, obj, kk) {
		if h.Score >= 6.0 {
			ug = append(ug, h)
			add("userguide", fmt.Sprintf("docs/userguide (%s: %s)", h.Path, h.Title), h.Sentence)
		}
	}
	if obj != "" && len(sel) > 0 {
		mod := ""
		if len(cands) > 0 {
			fp := cands[0].File
			switch {
			case strings.Contains(fp, "/dsp/"):
				mod = "gen-dsp"
			case strings.Contains(fp, "/common/"):
				mod = "gen-common"
			default:
				mod = cands[0].Module
			}
		}
		flags, dbver := truthDBCrossCheck(obj, mod, sel, dbPath)
		r.Flags = append(r.Flags, flags...)
		r.DB = dbver
		if dbver != "" && strings.Fields(dbver)[0] != strings.Fields(ver + " ?")[0] {
			r.Flags = append(r.Flags, fmt.Sprintf("db-version: DB is %s, install is %s (fields above come from the install; the DB is only a cross-check)", dbver, ver))
		}
	}
	if silent {
		tail := ""
		if len(ug) > 0 {
			tail = "; userguide or help-patch text above is the nearest authority"
		}
		r.Flags = append(r.Flags, "refpage-silent: no refpage field answers this question"+tail)
	}
	r.Silent = silent
	for _, n := range truthNotesHint(obj, q) {
		r.Evidence = append(r.Evidence, truthEvidence{"note", "repo note (hint only, may be stale)", n[0], n[1]})
	}
	r.Seconds = float64(time.Since(t0).Milliseconds()) / 1000
	return r
}

func typeOrNone(f *refFact) string {
	if !f.HasType {
		return "None"
	}
	return f.Type
}

func inSlash(h, rt string) bool {
	for _, p := range strings.Split(rt, "/") {
		if p == h {
			return true
		}
	}
	return false
}

func jsonNum(v any) string {
	if v == nil {
		return "None"
	}
	if f, ok := v.(float64); ok && f == float64(int(f)) {
		return fmt.Sprint(int(f))
	}
	return fmt.Sprint(v)
}

// truthDBCrossCheck flags refpage facts missing from, or worded differently in, the knowledge DB.
func truthDBCrossCheck(obj, module string, sel []*refFact, dbPath string) ([]string, string) {
	if _, err := os.Stat(dbPath); err != nil {
		return nil, ""
	}
	// A URI built field by field keeps ?, # and % in the path part of the file name.
	c, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: dbPath, RawQuery: "mode=ro"}).String())
	if err != nil {
		return nil, ""
	}
	defer c.Close()
	var ver string
	c.QueryRow("SELECT value FROM metadata WHERE key='max_version'").Scan(&ver)
	q := "SELECT COALESCE(arguments,'[]'), COALESCE(attributes,'[]'), COALESCE(methods,'[]'), COALESCE(inlets,'[]'), COALESCE(outlets,'[]') FROM objects WHERE name = ?"
	args := []any{obj}
	if module != "" {
		q += " AND module = ?"
		args = append(args, module)
	}
	var ar, at, me, ins, outs string
	if c.QueryRow(q, args...).Scan(&ar, &at, &me, &ins, &outs) != nil {
		return []string{fmt.Sprintf("db-missing: no row for %s in DB %s", obj, ver)}, ver
	}
	dbmap := map[[2]string]string{}
	for _, l := range []struct{ kind, js, key string }{{"objarg", ar, "name"}, {"attribute", at, "name"}, {"method", me, "name"}, {"inlet", ins, "id"}, {"outlet", outs, "id"}} {
		var items []map[string]any
		json.Unmarshal([]byte(l.js), &items)
		for _, it := range items {
			d, _ := it["digest"].(string)
			ds, _ := it["description"].(string)
			dbmap[[2]string{l.kind, fmt.Sprint(it[l.key])}] = truthNorm(d + " | " + ds)
		}
	}
	var flags []string
	for _, f := range sel {
		if f.Kind == "object" {
			continue
		}
		b, ok := dbmap[[2]string{f.Kind, f.Label}]
		if !ok {
			flags = append(flags, fmt.Sprintf("db-missing (drift?): %s %s is in the installed refpage but not in DB %s", f.Kind, f.Label, ver))
			continue
		}
		a := strings.Trim(strings.ReplaceAll(truthNorm(f.Text), "TEXT_HERE", ""), " |")
		b = strings.Trim(strings.ReplaceAll(b, "TEXT_HERE", ""), " |")
		if a != "" && b != "" && a != b && runeCut(a, 60) != runeCut(b, 60) {
			flags = append(flags, fmt.Sprintf("db-differs: %s %s text differs between install and DB %s", f.Kind, f.Label, ver))
		}
	}
	return flags, ver
}

// truthRepo is the optional notes repository named by MAX9CLI_REPO, else by `repo` in max9cli.conf
// (its knowledge/ folder gives hints). Without either no notes are read.
func truthRepo() string {
	if r := os.Getenv("MAX9CLI_REPO"); r != "" {
		return r
	}
	return transport.ConfRepo()
}

// truthNotesHint returns at most one knowledge/ line that names the object and two question words.
func truthNotesHint(obj, q string) [][2]string {
	repo := truthRepo()
	if obj == "" || repo == "" {
		return nil
	}
	var toks []string
	for _, t := range qTokens(q, obj) {
		if len(t) > 3 {
			toks = append(toks, t)
		}
		if len(toks) == 6 {
			break
		}
	}
	lobj := strings.ToLower(obj)
	type hit struct {
		s         int
		loc, text string
	}
	var hits []hit
	filepath.WalkDir(filepath.Join(repo, "knowledge"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil || !strings.Contains(strings.ToLower(string(data)), lobj) {
			return nil
		}
		rel, _ := filepath.Rel(repo, p)
		for _, line := range strings.Split(string(data), "\n") {
			low := strings.ToLower(line)
			if !strings.Contains(low, lobj) {
				continue
			}
			s := 0
			for _, t := range toks {
				if strings.Contains(low, t) {
					s++
				}
			}
			if s >= 2 {
				hits = append(hits, hit{s, rel, runeCut(strings.TrimSpace(line), 240)})
			}
		}
		return nil
	})
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].s > hits[j].s })
	if len(hits) == 0 {
		return nil
	}
	return [][2]string{{hits[0].loc, hits[0].text}}
}

var verFirstRE = regexp.MustCompile(`^\S+`)

func printTruth(r *truthResult) {
	o := r.Object
	if o == "" {
		o = "(no object)"
	}
	dbv := r.DB
	if dbv == "" {
		dbv = "n/a"
	}
	fmt.Printf("truth %s | install Max %s | DB %s\n", o, r.Installed, dbv)
	for i, e := range r.Evidence {
		v := verFirstRE.FindString(e.Ver)
		if e.Tier == "note" {
			v = "note"
		}
		fmt.Printf("%d. [%s %s] %s\n   %s\n", i+1, e.Tier, v, e.Loc, e.Text)
	}
	seen := map[string]bool{}
	for _, f := range r.Flags {
		if !seen[f] {
			seen[f] = true
			fmt.Println("FLAG", f)
		}
	}
	fmt.Printf("(%.2fs)\n", r.Seconds)
}

// refLoc is path:line, or path:? when the element's line was not found.
func refLoc(rel string, line int) string {
	if line == 0 {
		return rel + ":?"
	}
	return fmt.Sprintf("%s:%d", rel, line)
}
