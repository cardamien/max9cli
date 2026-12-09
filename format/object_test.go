package format

import (
	"strings"
	"testing"

	"github.com/Cardamien/max9cli/internal"
)

// Shapes copied from the 9.2.0 DB rows of delay~ and line~ (refpage placeholders included).
var delayObj = internal.ObjectResult{
	Name: "delay~", Module: "msp", Digest: "Delay a signal", DescriptionText: "TEXT_HERE",
	Inlets:  `[{"id": "0", "name": null, "type": "signal", "digest": "Input to be Delayed", "description": "TEXT_HERE"}, {"id": "1", "name": null, "type": "INLET_TYPE", "digest": "TEXT_HERE", "description": "TEXT_HERE"}]`,
	Outlets: `[{"id": "0", "name": null, "type": "signal", "digest": "Delayed Output", "description": "TEXT_HERE"}]`,
	Arguments: `[{"name": "maximum-delay-memory", "type": "int", "optional": "0", "default": "512", "units": "samples", "digest": "Maximum delay time", "description": "Set maximum delay time in <m>samples</m>. This determines the amount of memory allocated."},
	             {"name": "ramp-time", "type": "int", "optional": "1", "default": null, "units": null, "digest": "Delay ramp time", "description": "TEXT_HERE"},
	             {"name": "OBJARG_NAME", "type": "OBJARG_TYPE", "optional": "1", "digest": "TEXT_HERE", "description": ""}]`,
	Attributes: `[{"name": "delay", "type": "atom", "get": "1", "set": "1", "digest": "Delay time", "description": "The delay &amp; time.", "default": "0", "enumvals": [], "units": "time-value"},
	              {"name": "mode", "type": "int", "get": "1", "set": "1", "digest": "Mode", "description": "", "default": null, "enumvals": [{"name": "fast"}, {"name": "slow"}]}]`,
	Methods: `[{"name": "clear", "arglist": [], "digest": "Clear the delay line", "description": "TEXT_HERE"},
	           {"name": "ramp", "arglist": [{"name": "time", "type": "int", "units": null}], "digest": "Set ramp", "description": "Ramp time in ms."}]`,
	SeeAlso: `[{"name": "tapin~"}]`,
}

func mustNot(t *testing.T, out string, bad ...string) {
	t.Helper()
	for _, b := range bad {
		if strings.Contains(out, b) {
			t.Errorf("output must not contain %q:\n%s", b, out)
		}
	}
}

func mustHave(t *testing.T, out string, good ...string) {
	t.Helper()
	for _, g := range good {
		if !strings.Contains(out, g) {
			t.Errorf("output must contain %q:\n%s", g, out)
		}
	}
}

func TestNoPlaceholdersInAnyForm(t *testing.T) {
	for name, out := range map[string]string{
		"brief":    FormatObjectBrief(delayObj),
		"standard": FormatObjectStandard(delayObj),
		"full":     FormatObjectFull(delayObj),
		"section":  FormatObjectSection(delayObj, "arguments") + FormatObjectSection(delayObj, "inlets"),
	} {
		t.Run(name, func(t *testing.T) {
			mustNot(t, out, "TEXT_HERE", "<nil>", "INLET_TYPE", "OBJARG", "<m>", "&amp;")
		})
	}
}

func TestArgumentsCarryUnitsRequiredAndDefault(t *testing.T) {
	out := FormatObjectBrief(delayObj)
	mustHave(t, out,
		"in 0 (signal): Input to be Delayed",
		"in 1 (type undocumented)",
		"arg 0 maximum-delay-memory (int, samples, required, default 512): Maximum delay time",
		"arg 1 ramp-time (int, optional): Delay ramp time",
		"arg 2 arg2 (type undocumented, optional)",
	)
}

func TestStandardAddsDescriptionsAttributesMethods(t *testing.T) {
	out := FormatObjectStandard(delayObj)
	mustHave(t, out,
		"Maximum delay time. Set maximum delay time in samples. This determines the amount of memory allocated.",
		"@delay (atom, time-value, default 0): Delay time",
		"@mode (int): Mode",
		"clear: Clear the delay line",
		"ramp time:int: Set ramp",
		"seealso: tapin~",
	)
	mustNot(t, out, "values: fast", "The delay & time")
}

func TestFullAddsEnumsAndDescriptions(t *testing.T) {
	out := FormatObjectFull(delayObj)
	mustHave(t, out, "values: fast | slow", "Delay time. The delay & time.", "Set ramp. Ramp time in ms.")
}

func TestScrubObjectForJSON(t *testing.T) {
	s := ScrubObject(delayObj)
	for _, f := range []string{s.Inlets, s.Outlets, s.Arguments, s.Methods, s.DescriptionText} {
		if strings.Contains(f, "TEXT_HERE") {
			t.Fatalf("TEXT_HERE left in %s", f)
		}
	}
	if !strings.Contains(s.Inlets, "INLET_TYPE") {
		t.Error("placeholder types stay in JSON (they record an undocumented type)")
	}
	if !strings.Contains(s.Arguments, `"default": "512"`) {
		t.Error("JSON keeps other fields untouched")
	}
}

func TestIsPlaceholder(t *testing.T) {
	for _, p := range []string{"TEXT_HERE", " TEXT_HERE\n", "INLET_TYPE", "OUTLET_TYPE", "OBJARG_NAME", "OBJARG_TYPE", "ARG_NAME_0"} {
		if !IsPlaceholder(p) {
			t.Errorf("%q should be a placeholder", p)
		}
	}
	for _, p := range []string{"signal", "int/signal", "Frequency", "MIDI", "OSC_IN"} {
		if IsPlaceholder(p) {
			t.Errorf("%q is not a placeholder", p)
		}
	}
}

func TestPlainTagHandling(t *testing.T) {
	cases := map[string]string{
		"outputs <m>bang</m>s at a rate":         "outputs bangs at a rate",
		"<p>First.</p><p>Second</p>":             "First. Second",
		"see <link name=\"x\">notevalue</link>.": "see notevalue.",
		"a &amp; b<br/>c":                        "a & b c",
		"  TEXT_HERE ":                           "",
	}
	for in, want := range cases {
		if got := plain(in); got != want {
			t.Errorf("plain(%q) = %q, want %q", in, got, want)
		}
	}
}
