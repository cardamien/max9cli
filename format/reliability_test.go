package format

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Cardamien/max9cli/internal"
)

// Phase 2 regression tests: each one failed before its fix.

func TestPlainKeepsProseAngleBrackets(t *testing.T) {
	cases := map[string]string{
		"takes a <column row value> message": "takes a <column row value> message",
		"default is <none>":                  "default is <none>",
		"a <m>bang</m> or <o>int</o>":        "a bang or int",
		"x <at>size</at> y":                  "x size y",
	}
	for in, want := range cases {
		if got := plain(in); got != want {
			t.Errorf("plain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestScrubObjectKeepsEscapedQuotes(t *testing.T) {
	obj := internal.ObjectResult{Inlets: `[{"digest":"say \"TEXT_HERE","type":"TEXT_HERE"}]`}
	got := ScrubObject(obj).Inlets
	var v []map[string]any
	if err := json.Unmarshal([]byte(got), &v); err != nil {
		t.Fatalf("scrub broke the JSON %s: %v", got, err)
	}
	if v[0]["type"] != "" || !strings.Contains(v[0]["digest"].(string), "TEXT_HERE") {
		t.Fatalf("scrub result %v", v)
	}
}

func TestFormatObjectSectionUnknown(t *testing.T) {
	out := FormatObjectSection(internal.ObjectResult{Name: "x", Module: "max"}, "inlet")
	if !strings.Contains(out, "unknown section") {
		t.Fatalf("unknown section printed only a header: %q", out)
	}
}

func TestJSONStrNull(t *testing.T) {
	if got := jsonStr(map[string]any{"type": nil}, "type"); got != "" {
		t.Fatalf("jsonStr(null) = %q, want empty", got)
	}
}

func TestFormatJSONUnencodable(t *testing.T) {
	got := FormatJSON(map[string]any{"f": func() {}})
	var v map[string]any
	if err := json.Unmarshal([]byte(got), &v); err != nil || v["error"] == nil {
		t.Fatalf("FormatJSON of an unencodable value = %q", got)
	}
}
