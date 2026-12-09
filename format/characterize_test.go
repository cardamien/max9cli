package format

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Cardamien/max9cli/internal"
)

func TestFormatGuides(t *testing.T) {
	g := internal.GuideResult{
		Type:        "tutorial",
		ID:          5,
		Title:       "MSP Synthesis Tutorial 5",
		Series:      "msp-tutorials",
		Description: "Frequency Modulation",
		Content:     "Full lesson body.",
	}
	brief := FormatGuideBrief(g)
	mustHave(t, brief, "## [tutorial:5] MSP Synthesis Tutorial 5", "Series: msp-tutorials", "Frequency Modulation")
	mustNot(t, brief, "Full lesson body.")

	full := FormatGuideFull(g)
	mustHave(t, full, "## [tutorial:5] MSP Synthesis Tutorial 5", "Full lesson body.")
}

func TestFormatJSAPI(t *testing.T) {
	cls := internal.JSAPIClass{
		Name:        "Patcher",
		Description: "The Patcher object",
		ParentClass: "Maxobj",
		Methods: []internal.JSAPIMethod{
			{Signature: "getnamed(name)", Description: "Get object by scripting name"},
		},
		Properties: []internal.JSAPIProperty{
			{Name: "name", Type: "string", Access: "read", Description: "Patcher name"},
		},
	}
	brief := FormatJSAPIBrief(cls)
	mustHave(t, brief, "## Patcher", "Extends: Maxobj", "getnamed(name) — Get object by scripting name", "name (string, read) — Patcher name")
	if FormatJSAPIFull(cls) != brief {
		t.Error("FormatJSAPIFull should match FormatJSAPIBrief")
	}

	list := FormatJSAPIList([]internal.JSAPIListItem{{Name: "Patcher", MethodCount: 2, PropertyCount: 1}})
	mustHave(t, list, "## JS API Classes", "Patcher — 2 methods, 1 properties")
}

func TestFormatLOM(t *testing.T) {
	cls := internal.LOMClass{
		Name:          "Track",
		Description:   "A track in the song",
		CanonicalPath: "live_set tracks N",
		ParentClass:   "Song",
		Properties:    []internal.LOMProperty{{Name: "name", Type: "string", Access: "get/set", Description: "Track name"}},
		Functions:     []internal.LOMFunction{{Signature: "stop_all_clips()", Description: "Stop clips"}},
	}
	brief := FormatLOMBrief(cls)
	mustHave(t, brief, "## Track", "Path: live_set tracks N", "Parent: Song", "name (string, get/set) — Track name", "stop_all_clips() — Stop clips")
	if FormatLOMFull(cls) != brief {
		t.Error("FormatLOMFull should match FormatLOMBrief")
	}

	list := FormatLOMList([]internal.LOMClass{
		{Name: "Song", CanonicalPath: "live_set"},
		cls,
	})
	mustHave(t, list, "## LOM Classes", "Song — live_set", "Track (parent: Song) — live_set tracks N")
}

func TestFormatHelpFullUntaggedComments(t *testing.T) {
	out := FormatHelpFull(internal.HelpResult{
		ObjectName: "cycle~",
		Tabs:       []internal.HelpTab{{TabName: "basic", TabIndex: 0}},
		Comments:   []internal.HelpComment{{Text: "plain note"}, {Text: "bubble note", IsBubble: true}},
	})
	mustHave(t, out, "### Comments", "    plain note", "  > bubble note")
}

func TestFormatObjectSectionsAndFullMetadata(t *testing.T) {
	obj := internal.ObjectResult{
		Name:             "svf~",
		Module:           "msp",
		Digest:           "State-variable filter",
		DescriptionText:  "Multi-mode resonant filter",
		Inlets:           `[{"type":"signal","digest":"Audio in"}]`,
		Outlets:          `[{"name":"lowpass","type":"signal","digest":"LP out"}]`,
		Attributes:       `[{"name":"freq","type":"float","min":"20","max":"20000","get":"1","set":"0","digest":"Cutoff"}]`,
		Methods:          `[{"name":"clear","arglist":[{"name":"ch"},{"type":"int"}],"digest":"Reset"}]`,
		SeeAlso:          `[{"name":"lores~"}]`,
		WebDescription:   "Extended web description",
		WebURL:           "https://docs.cycling74.com/reference/svf~/",
		HelpTabCount:     2,
		HelpCommentCount: 5,
	}

	full := FormatObjectFull(obj)
	mustHave(t, full,
		"Multi-mode resonant filter",
		"in 0 (signal): Audio in",
		"out 0 lowpass (signal): LP out",
		"@freq (float, range 20..20000, read-only): Cutoff",
		"clear ch int: Reset",
		"Web description:\nExtended web description",
		"URL: https://docs.cycling74.com/reference/svf~/",
		"Help: 2 tabs, 5 comments (run: max9cli help svf~)",
	)

	for sec, want := range map[string]string{
		"outlets":    "out 0 lowpass (signal): LP out",
		"attributes": "@freq (float, range 20..20000, read-only): Cutoff",
		"methods":    "clear ch int: Reset",
		"seealso":    "seealso: lores~",
	} {
		out := FormatObjectSection(obj, sec)
		mustHave(t, out, "## svf~ (msp): "+sec, want)
	}
}

func TestFormatJSONValidPayload(t *testing.T) {
	got := FormatJSON(map[string]any{"ok": true, "n": 3})
	var parsed map[string]any
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("FormatJSON returned invalid JSON %q: %v", got, err)
	}
	if !strings.Contains(got, "\n") || parsed["ok"] != true {
		t.Fatalf("unexpected FormatJSON output: %s", got)
	}
}
