package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeInstall writes a minimal Max.app with one refpage, one help patch and one userguide page.
func fakeInstall(t *testing.T) {
	t.Helper()
	app := filepath.Join(t.TempDir(), "Max.app")
	c74 := filepath.Join(app, "Contents", "Resources", "C74")
	write := func(rel, body string) {
		p := filepath.Join(c74, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(app, "Contents"), 0o755)
	os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(`<plist><dict><key>CFBundleShortVersionString</key><string>9.2.0 (test)</string></dict></plist>`), 0o644)
	write("docs/refpages/msp-ref/blip~.maxref.xml", `<?xml version="1.0" encoding="utf-8" standalone="yes"?>
<c74object name="blip~" module="msp" category="MSP">
	<digest>Make a blip</digest>
	<description>Makes a blip. Uses the <link type="userguide" name="x">time format</link> syntax&nbsp;too.</description>
	<inletlist>
		<inlet id="0" type="signal/float"><digest>Rate</digest><description>TEXT_HERE</description></inlet>
	</inletlist>
	<outletlist>
		<outlet id="0" type="signal"><digest>Blip output</digest><description>TEXT_HERE</description></outlet>
		<outlet id="1" type="signal"><digest>Bang when done</digest><description>TEXT_HERE</description></outlet>
	</outletlist>
	<objarglist>
		<objarg name="rate" optional="1" type="float" units="hz" default="2.">
			<digest>Initial rate</digest><description>Sets the initial rate. The default value is 2.</description>
		</objarg>
	</objarglist>
	<methodlist>
		<method name="int"><digest>Set the rate</digest><description>Converted to float.</description></method>
		<method name="float"><digest>Set the rate (float)</digest><description>Sets the rate.</description></method>
	</methodlist>
	<attributelist>
		<attribute name="width" get="1" set="1" type="float" size="1">
			<digest>Blip width</digest><description>TEXT_HERE</description>
			<attributelist>
				<attribute name="default" get="1" set="1" type="atom" size="1" value="0.5" />
				<attribute name="introduced" get="1" set="1" type="atom" size="1" value="9.2.0" />
			</attributelist>
		</attribute>
	</attributelist>
</c74object>
`)
	help, _ := json.Marshal(map[string]any{"patcher": map[string]any{"boxes": []any{
		map[string]any{"box": map[string]any{"id": "obj-1", "maxclass": "newobj", "text": "blip~ 4", "numinlets": 1, "numoutlets": 2, "outlettype": []any{"signal", "bang"}}},
		map[string]any{"box": map[string]any{"id": "obj-2", "maxclass": "comment", "text": "the width of a blip resets when the rate changes"}},
		map[string]any{"box": map[string]any{"id": "obj-3", "maxclass": "comment", "text": "width"}},
	}}})
	write("help/msp/blip~.maxhelp", string(help))
	// need~: the refpage says both arguments are required; the help patch creates it bare.
	write("docs/refpages/msp-ref/need~.maxref.xml", `<c74object name="need~" module="msp">
	<digest>Needs</digest><description>Needs arguments.</description>
	<outletlist><outlet id="0" type="signal"><digest>Out</digest><description>TEXT_HERE</description></outlet></outletlist>
	<objarglist>
		<objarg name="a" optional="0" type="float"><digest>A</digest><description>First.</description></objarg>
		<objarg name="b" optional="0" type="float"><digest>B</digest><description>Second.</description></objarg>
	</objarglist>
</c74object>`)
	write("help/msp/need~.maxhelp", `{"patcher":{"boxes":[{"box":{"id":"obj-7","maxclass":"newobj","text":"need~","numinlets":1,"numoutlets":3,"outlettype":["signal","signal","signal"]}},{"box":{"id":"obj-8","maxclass":"comment","text":"arguments a and b both default to 0 when need~ is created bare"}}]}}`)
	// blop: a gen~ operator; Max's own help/max/blop.maxhelp describes another object.
	write("packages/Gen/docs/refpages/dsp/gen_dsp_blop.maxref.xml", `<c74object name="blop" module="gen-dsp"><digest>Gen blop</digest><description>Blops.</description>
	<outletlist><outlet id="0" type="signal"><digest>Out</digest><description>TEXT_HERE</description></outlet></outletlist></c74object>`)
	write("help/max/blop.maxhelp", `{"patcher":{"boxes":[{"box":{"id":"obj-5","maxclass":"newobj","text":"blop","numinlets":2,"numoutlets":4,"outlettype":["int","","","int"]}}]}}`)
	// A second help patch whose name a glob "blip~" pattern would not match, but "*~" would.
	write("help/msp/other~.maxhelp", `{"patcher":{"boxes":[{"box":{"id":"obj-9","maxclass":"newobj","text":"*~ 2","numinlets":2,"numoutlets":1,"outlettype":["signal"]}}]}}`)
	ug, _ := json.Marshal(map[string]any{"title": "Blips", "content": `children: "Blip basics are simple to learn for everyone here." children: "All blips are 64-bit wide values in this engine." children: "Floating point blips are also 64-bit (double precision)." children: "Unrelated text about patch cords and other things nobody asks about."`})
	write("docs/userguide/content/blips.json", string(ug))
	t.Setenv("MAX9CLI_MAX_APP", app)
	t.Setenv("MAX9CLI_TRUTH_CACHE", t.TempDir())
	t.Setenv("MAX9CLI_REPO", filepath.Join(t.TempDir(), "none"))
}

func TestTruthRefpageWithLinkAndPlaceholderFlags(t *testing.T) {
	fakeInstall(t)
	r := runTruth("blip~", "What does the right outlet output?", "", 4, "")
	all := evidenceText(r)
	for _, want := range []string{"outlets: out0 [signal] Blip output; out1 [signal] Bang when done", "docs/refpages/msp-ref/blip~.maxref.xml:", "outlettype=[\"signal\",\"bang\"]"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
	if !hasFlag(r, "refpage-vs-help-disagree: outlet 1") {
		t.Errorf("refpage signal vs help bang not flagged: %v", r.Flags)
	}
	for _, f := range r.Flags {
		if strings.HasPrefix(f, "xml-parse-failed") {
			t.Fatalf("refpage with <link> and &nbsp; must parse: %s", f)
		}
	}
	if strings.Contains(all, "other~.maxhelp") {
		t.Errorf("help glob must match the object name literally:\n%s", all)
	}
}

func TestTruthArgumentsAndAttributeMeta(t *testing.T) {
	fakeInstall(t)
	r := runTruth("blip~", "What are the creation arguments and the default rate?", "", 4, "")
	if !strings.Contains(evidenceText(r), "1) rate{optional=1,type=float,units=hz,default=2.}") && !strings.Contains(evidenceText(r), "1) rate{type=float,optional=1,default=2.,units=hz}") {
		t.Errorf("objarg meta missing:\n%s", evidenceText(r))
	}
	r = runTruth("blip~", "What is the default of the @width attribute and which version introduced it?", "", 4, "")
	if !strings.Contains(evidenceText(r), "attribute width {default=0.5 introduced=9.2.0 type=float}") {
		t.Errorf("attribute meta missing:\n%s", evidenceText(r))
	}
	if !hasFlag(r, "refpage-silent: attribute @width has default/introduced only;") {
		t.Errorf("TEXT_HERE attribute not flagged: %v", r.Flags)
	}
}

func TestTruthReceiveNumberPicksMethod(t *testing.T) {
	F := []*refFact{{Kind: "method", Label: "int", Text: "x | y"}, {Kind: "method", Label: "float", Text: "x | y"}}
	top := func(q string) string {
		s, _ := rankFacts(F, q, "blip~")
		if s[0].s == s[1].s {
			return "tie"
		}
		return s[0].f.Label
	}
	if got := top("blip~ receives 2.7 in its inlet"); got != "float" {
		t.Errorf("2.7: got %s", got)
	}
	if got := top("blip~ receives 64 in its inlet"); got != "int" {
		t.Errorf("64: got %s", got)
	}
	if got := top("blip~ receives 64. What comes out?"); got != "tie" {
		t.Errorf("64 at a sentence end must not pick int: got %s", got)
	}
}

func TestTruthUserguideContextAndStem(t *testing.T) {
	fakeInstall(t)
	if truthStem("bits") != "bit" || truthStem("less") != "less" || truthStem("plus") != "plus" || truthStem("axis") != "axis" {
		t.Errorf("stem: bits=%s less=%s plus=%s axis=%s", truthStem("bits"), truthStem("less"), truthStem("plus"), truthStem("axis"))
	}
	hits := userguideHits(loadUserguide(truthC74()), "How many bits wide is a blip value?", "", 3)
	if len(hits) == 0 || !strings.Contains(hits[0].Sentence, "All blips are 64-bit") {
		t.Fatalf("top hit: %+v", hits)
	}
	if !strings.Contains(hits[0].Sentence, "(after) Floating point blips are also 64-bit") {
		t.Errorf("following sentence not shown: %s", hits[0].Sentence)
	}
}

func TestTruthExitCodes(t *testing.T) {
	fakeInstall(t)
	if r := runTruth("nosuch~", "anything", "", 4, ""); !r.NoRefpage || !r.Silent {
		t.Errorf("unknown object: NoRefpage %v Silent %v", r.NoRefpage, r.Silent)
	}
	code := func(err error) int {
		if err == nil {
			return 0
		}
		if ec, ok := err.(*exitCodeError); ok {
			return ec.code
		}
		return 2
	}
	f := newFakeMax()
	out, err := runCLI(t, f, "truth", "nosuch~", "-q", "what")
	if code(err) != 4 {
		t.Errorf("exit %d, want 4\n%s", code(err), out)
	}
	out, err = runCLI(t, f, "truth", "blip~", "-q", "What does the right outlet output?")
	if code(err) != 0 {
		t.Errorf("exit %d, want 0 (%v)\n%s", code(err), err, out)
	}
	if len(f.calls) != 0 {
		t.Errorf("truth must not contact Max: %v", f.actions())
	}
}

func TestTruthHelpPatchCorrectsRefpage(t *testing.T) {
	fakeInstall(t)
	r := runTruth("need~", "Must need~ be given its arguments, and what outlets does it have?", "", 4, "")
	if !hasFlag(r, "refpage-vs-help-disagree: the refpage marks 2 argument(s) required") {
		t.Errorf("required-argument disagreement not flagged: %v", r.Flags)
	}
	if !hasFlag(r, "ports-vary: the refpage lists 1 outlets but help boxes differ ([need~] has 3 (help/msp/need~.maxhelp patcher (top) box obj-7))") {
		t.Errorf("port count difference not flagged: %v", r.Flags)
	}
	if !strings.Contains(evidenceText(r), "arguments a and b both default to 0") {
		t.Errorf("help comment with the default not shown:\n%s", evidenceText(r))
	}
	r = runTruth("blip~", "What happens to the width when the rate changes?", "", 4, "")
	all := evidenceText(r)
	if !strings.Contains(all, "the width of a blip resets") || strings.Contains(all, "\nwidth\n") {
		t.Errorf("help comments: want the long one, not the bare label:\n%s", all)
	}
}

func TestTruthGenOperatorSkipsMaxHelp(t *testing.T) {
	fakeInstall(t)
	r := runTruth("blop", "How many outlets does the blop operator have?", "gen", 4, "")
	if strings.Contains(evidenceText(r), "help/max/blop.maxhelp") {
		t.Errorf("gen operator listed Max's help patch:\n%s", evidenceText(r))
	}
	if !strings.Contains(evidenceText(r), "gen_dsp_blop.maxref.xml") {
		t.Errorf("gen refpage not used:\n%s", evidenceText(r))
	}
}

func TestTruthSeveralObjects(t *testing.T) {
	fakeInstall(t)
	out, err := runCLI(t, newFakeMax(), "truth", "blip~", "need~", "-q", "What outlets do they have?")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "truth blip~ |") || !strings.Contains(out, "truth need~ |") {
		t.Errorf("both objects must be looked up:\n%s", out)
	}
}

func evidenceText(r *truthResult) string {
	var b strings.Builder
	for _, e := range r.Evidence {
		b.WriteString(e.Loc + "\n" + e.Text + "\n")
	}
	return b.String()
}

func hasFlag(r *truthResult, prefix string) bool {
	for _, f := range r.Flags {
		if strings.HasPrefix(f, prefix) {
			return true
		}
	}
	return false
}

// staff-audit P1.6: truth answers, for findings F-13 and F-22.

// F-13: a question about a list the refpage does not have is not answered (refpage silent, exit 3).
func TestTruthListQuestionWithoutEntriesIsSilent(t *testing.T) {
	fakeInstall(t)
	// need~ has an outlet list and no inlet list.
	r := runTruth("need~", "inlets", "", 4, "")
	if !r.Silent || r.NoRefpage || !hasFlag(r, "refpage-silent:") {
		t.Errorf("Silent %v NoRefpage %v flags %v", r.Silent, r.NoRefpage, r.Flags)
	}
	_, err := runCLI(t, newFakeMax(), "truth", "need~", "-q", "inlets")
	if ec, ok := err.(*exitCodeError); !ok || ec.code != 3 {
		t.Errorf("exit: %v, want 3", err)
	}
	// With entries, the list is the answer.
	if r := runTruth("need~", "outlets", "", 4, ""); r.Silent || !strings.Contains(evidenceText(r), "outlets: out0 [signal] Out") {
		t.Errorf("outlets: Silent %v\n%s", r.Silent, evidenceText(r))
	}
	// Several objects: exit 3 only when every refpage is silent.
	if _, err := runCLI(t, newFakeMax(), "truth", "need~", "blip~", "-q", "inlets"); err != nil {
		t.Errorf("need~ silent, blip~ answers: %v, want exit 0", err)
	}
}

func TestTruthKeepsLiteralAngleBrackets(t *testing.T) {
	fakeInstall(t)
	p := filepath.Join(truthC74(), "docs", "refpages", "max-ref", "fld.maxref.xml")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(`<c74object name="fld" module="max"><digest>Fields</digest><description>Fields.</description>
	<methodlist>
		<method name="fetch"><digest>Fetch a step</digest><description>Sends fetch &lt;index&gt; &lt;pitch&gt; out the outlet, when a &lt; b or c &gt; d holds.</description></method>
	</methodlist>
</c74object>`), 0o644)
	r := runTruth("fld", "what does the fetch message output?", "", 4, "")
	all := evidenceText(r)
	if !strings.Contains(all, "method fetch") {
		t.Fatalf("fetch method not shown:\n%s", all)
	}
	// F-22: escaped angle brackets in refpage text are the text itself and stay.
	want := "method fetch: Fetch a step | Sends fetch <index> <pitch> out the outlet, when a < b or c > d holds."
	if !strings.Contains(all, want) {
		t.Errorf("want %q in:\n%s", want, all)
	}
	// Real markup inside a description is still read as markup, not shown.
	r = runTruth("blip~", "what is the blip description and time format?", "", 4, "")
	if all := evidenceText(r); strings.Contains(all, "<link") || strings.Contains(all, "</link>") {
		t.Errorf("markup shown:\n%s", all)
	}
}
