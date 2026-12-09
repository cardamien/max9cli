// cmd/validate.go — Object validation traits
package cmd

import (
	"fmt"
	"strings"
)

// Trait: objects where integer args cause silent truncation bugs
var floatArgObjects = map[string]bool{
	"+": true, "-": true, "*": true, "/": true,
	"!+": true, "!-": true, "!*": true, "!/": true,
	"%": true, "pow": true, "scale": true,
	"pack": true, "pak": true, "unpack": true,
}

// Trait: objects that don't exist, with their correct alternative
var rejectedObjects = map[string]string{
	"times~": "*~",
	"max":    "maximum",
}

// Trait: the old JavaScript objects and their v8 replacements (rules/object-gotchas.md).
var legacyJS = map[string]string{
	"js":   "v8",
	"jsui": "v8ui",
}

// Trait: objects that need @embed 1
var embedRequired = map[string]bool{
	"coll": true,
}

// Trait: trigger/t fire right-to-left
var rtlOutletObjects = map[string]bool{
	"trigger": true,
	"t":       true,
}

// Trait: live.* UI objects that need parameter setup after creation
var liveParameterObjects = map[string]bool{
	"live.dial":   true,
	"live.slider": true,
	"live.numbox": true,
	"live.toggle": true,
	"live.text":   true,
	"live.button": true,
	"live.tab":    true,
	"live.menu":   true,
	"live.grid":   true,
	"live.step":   true,
	"live.gain~":  true,
	"live.meter~": true,
	"live.param~": true,
}

// Trait: minimum required args — objects that break or are useless without them
type requiredArgs struct {
	min   int
	usage string
}

var minRequiredArgs = map[string]requiredArgs{
	// 5 coefficients — defaults to zeros = silence
	"biquad~":    {5, "biquad~ 1. 0. 0. 0. 0."},
	"mc.biquad~": {5, "mc.biquad~ 1. 0. 0. 0. 0."},
	// 4 range values — no range = no scaling
	"scale~":    {4, "scale~ 0. 1. 0. 127."},
	"mc.scale~": {4, "mc.scale~ 0. 1. 0. 127."},
	"zmap":      {4, "zmap 0 127 0. 1."},
	// 4 params — broken without config
	"stutter~":    {4, "stutter~ 1000 100 1 512"},
	"mc.stutter~": {4, "mc.stutter~ 1000 100 1 512"},
	// Needs inlet/outlet count
	"matrix~":     {2, "matrix~ 2 2"},
	"mc.matrix~":  {2, "mc.matrix~ 2 2"},
	"mcs.matrix~": {2, "mcs.matrix~ 2 2"},
	"router":      {2, "router 4 4"},
	// Needs min/max range
	"split":   {2, "split 0 127"},
	"thresh~": {2, "thresh~ 0.5 0.3"},
	// Needs host + port
	"udpsend": {2, "udpsend 127.0.0.1 7000"},
	// Needs patcher/subpatch name
	"poly~":    {1, "poly~ mypatch 4"},
	"mc.poly~": {1, "mc.poly~ mypatch 4"},
	"pfft~":    {1, "pfft~ myprocess 1024"},
	"mc.pfft~": {1, "mc.pfft~ myprocess 1024"},
	// Buffer name required — objects that reference a buffer~
	"buffer~":      {1, "buffer~ mybuf"},
	"polybuffer~":  {1, "polybuffer~ mypolybuf"},
	"groove~":      {1, "groove~ mybuf"},
	"play~":        {1, "play~ mybuf"},
	"wave~":        {1, "wave~ mybuf"},
	"record~":      {1, "record~ mybuf"},
	"index~":       {1, "index~ mybuf"},
	"peek~":        {1, "peek~ mybuf"},
	"poke~":        {1, "poke~ mybuf"},
	"lookup~":      {1, "lookup~ mybuf"},
	"2d.wave~":     {1, "2d.wave~ mybuf"},
	"buffir~":      {1, "buffir~ mybuf"},
	"stretch~":     {1, "stretch~ mybuf"},
	"mc.groove~":   {1, "mc.groove~ mybuf"},
	"mc.play~":     {1, "mc.play~ mybuf"},
	"mc.wave~":     {1, "mc.wave~ mybuf"},
	"mc.record~":   {1, "mc.record~ mybuf"},
	"mc.index~":    {1, "mc.index~ mybuf"},
	"mc.peek~":     {1, "mc.peek~ mybuf"},
	"mc.lookup~":   {1, "mc.lookup~ mybuf"},
	"mc.buffir~":   {1, "mc.buffir~ mybuf"},
	"mc.2d.wave~":  {1, "mc.2d.wave~ mybuf"},
	"mcs.groove~":  {1, "mcs.groove~ mybuf"},
	"mcs.play~":    {1, "mcs.play~ mybuf"},
	"mcs.wave~":    {1, "mcs.wave~ mybuf"},
	"mcs.2d.wave~": {1, "mcs.2d.wave~ mybuf"},
	// Send/receive need names
	"send~":    {1, "send~ mybus"},
	"receive~": {1, "receive~ mybus"},
}

// validateAddObject runs all trait checks before creating an object.
func validateAddObject(objType string, objArgs []string) error {
	// --- Rejected objects ---
	if correct, ok := rejectedObjects[objType]; ok {
		return fmt.Errorf("WRONG OBJECT: '%s' does not exist in Max. Use '%s' instead", objType, correct)
	}

	// Count non-attribute args (args that don't start with @)
	nonAttrArgs := countNonAttrArgs(objArgs)

	// --- Required args ---
	if req, ok := minRequiredArgs[objType]; ok {
		if nonAttrArgs < req.min {
			return fmt.Errorf("MISSING ARGS: '%s' requires at least %d args. Usage: %s",
				objType, req.min, req.usage)
		}
	}

	// --- Float args ---
	if floatArgObjects[objType] {
		if nonAttrArgs > 0 && !hasFloatArg(objArgs) {
			return fmt.Errorf("FLOAT REQUIRED: '%s' defaults to integer mode which truncates decimals. "+
				"Add a decimal point to at least one arg (e.g., '5.' not '5')", objType)
		}
	}

	// --- Embed required ---
	if embedRequired[objType] {
		if !containsArg(objArgs, "@embed", "1") {
			return fmt.Errorf("EMBED REQUIRED: '%s' data is lost on save unless you add @embed 1", objType)
		}
	}

	return nil
}

// preCreateWarnings returns non-blocking warnings to print before creation.
func preCreateWarnings(objType string, objArgs []string) string {
	if legacyJS[objType] != "" {
		return fmt.Sprintf("  LEGACY: '%s' is Max's old JavaScript engine; new work uses '%s'.", objType, legacyJS[objType])
	}
	if rtlOutletObjects[objType] && countNonAttrArgs(objArgs) > 0 {
		return fmt.Sprintf("  RTL: '%s' fires outlets RIGHT-TO-LEFT. Rightmost arg fires FIRST.", objType)
	}
	return ""
}

// postCreateWarnings returns warnings to print after a successful object creation.
func postCreateWarnings(objType string) string {
	if liveParameterObjects[objType] {
		return fmt.Sprintf("  NOTE: Set parameter names with: sa <varname> _parameter_longname \"Name\" && sa <varname> _parameter_shortname \"Name\"")
	}
	return ""
}

// countNonAttrArgs counts args that aren't attribute flags (@...)
func countNonAttrArgs(args []string) int {
	count := 0
	skipNext := false
	for _, a := range args {
		if skipNext {
			skipNext = false
			continue
		}
		if strings.HasPrefix(a, "@") {
			skipNext = true // skip @attr and its value
			continue
		}
		count++
	}
	return count
}

// hasFloatArg checks if any argument contains a decimal point (float intent).
// Also returns true if args use type specifiers (i, f, s) since those are
// intentional type declarations, not truncation-prone numeric literals.
func hasFloatArg(args []string) bool {
	for _, a := range args {
		if strings.Contains(a, ".") {
			return true
		}
		// Type specifiers for pack/pak/unpack: i=int, f=float, s=symbol
		lower := strings.ToLower(a)
		if lower == "i" || lower == "f" || lower == "s" {
			return true
		}
	}
	return false
}

// containsArg checks for a key-value pair in args (e.g., "@embed" "1")
func containsArg(args []string, key, value string) bool {
	for i, a := range args {
		if a == key && i+1 < len(args) && args[i+1] == value {
			return true
		}
	}
	return false
}
