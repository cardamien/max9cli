package format

import (
	"strings"
	"testing"

	"github.com/Cardamien/max9cli/internal"
)

func TestFormatObjectBrief(t *testing.T) {
	obj := internal.ObjectResult{
		Name:      "cycle~",
		Module:    "msp",
		Digest:    "Sinusoidal oscillator",
		Inlets:    `[{"id":"0","name":"frequency","type":"signal/float","digest":"Set frequency"}]`,
		Outlets:   `[{"name":"signal","type":"signal","digest":"Output signal"}]`,
		Arguments: `[{"name":"frequency","type":"float","optional":true}]`,
		SeeAlso:   `[{"name":"saw~"},{"name":"rect~"}]`,
	}
	out := FormatObjectBrief(obj)
	if !strings.Contains(out, "cycle~ (msp)") {
		t.Errorf("expected header, got: %s", out)
	}
	if !strings.Contains(out, "in 0 frequency (signal/float): Set frequency") {
		t.Errorf("expected inlet info, got: %s", out)
	}
	if !strings.Contains(out, "seealso:") {
		t.Errorf("expected seealso, got: %s", out)
	}
}

func TestFormatSearchResponse(t *testing.T) {
	resp := internal.SearchResponse{
		Results: []internal.SearchResult{
			{SourceType: "object", Name: "cycle~ (msp)", Content: "Sinusoidal oscillator"},
			{SourceType: "tutorial", ID: 42, Name: "FM Tutorial", Content: "FM synthesis"},
		},
		Total: 50,
		Limit: 20,
	}
	out := FormatSearchResponse(resp)
	if !strings.Contains(out, "[object]") {
		t.Error("expected [object] tag")
	}
	if !strings.Contains(out, "[tutorial:42]") {
		t.Error("expected [tutorial:42] tag")
	}
	if !strings.Contains(out, "Showing 2 of 50") {
		t.Error("expected footer")
	}
}

func TestFormatHelpBrief(t *testing.T) {
	result := internal.HelpResult{
		ObjectName: "cycle~",
		Tabs: []internal.HelpTab{
			{TabName: "basic", TabIndex: 0, Digest: "Basic usage", CommentCount: 2},
		},
	}
	out := FormatHelpBrief(result)
	if !strings.Contains(out, "cycle~") {
		t.Error("expected object name")
	}
	if !strings.Contains(out, "basic") {
		t.Error("expected tab name")
	}
}

func TestFormatLOMTree(t *testing.T) {
	nodes := []internal.LOMTreeNode{
		{
			ClassName: "Song",
			Children: []internal.LOMTreeNode{
				{ClassName: "Track", Children: nil},
			},
		},
	}
	out := FormatLOMTree(nodes)
	if !strings.Contains(out, "Song") {
		t.Error("expected Song")
	}
	if !strings.Contains(out, "  Track") {
		t.Error("expected indented Track")
	}
}

func ptrFloat(f float64) *float64 { return &f }

func TestFormatHelpFull_GroupsByTab(t *testing.T) {
	r := internal.HelpResult{ObjectName: "cycle~",
		Tabs: []internal.HelpTab{{TabName: "basic"}, {TabName: "details", TabIndex: 1}},
		Comments: []internal.HelpComment{
			{Tab: "basic", Text: "one"}, {Tab: "basic", Text: "two", IsBubble: true}, {Tab: "details", Text: "three"}}}
	out := FormatHelpFull(r)
	for _, want := range []string{"### basic\n    one\n  > two\n", "### details\n    three\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "### Comments") {
		t.Errorf("tagged comments should not use the untagged heading:\n%s", out)
	}
}
