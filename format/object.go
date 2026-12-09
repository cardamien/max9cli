package format

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/Cardamien/max9cli/internal"
)

// Object reference output for `doc`, in three depths:
//   brief    one line per inlet, outlet and argument (types, units, defaults)
//   standard (default) brief plus descriptions, attributes and methods, one line each
//   full     standard plus attribute and method descriptions, enums, web text, help pointer
// Placeholder text the refpages ship (TEXT_HERE, INLET_TYPE, ...) and missing names are
// never printed: an empty field is left out, a placeholder type reads "type undocumented".

var (
	// Only the markup the refpages use is stripped: prose such as "<none>", "<default>" or
	// "takes a <column row value> message" keeps its words.
	tagRE      = regexp.MustCompile(`(?i)</?(m|o|i|b|u|a|at|ar|attr|em|strong|code|tt|link|sup|sub|span|font|bar|digest|description|openfilelink)\b[^<>]*>`)
	blockTagRE = regexp.MustCompile(`(?i)</?(p|br|li|ul|ol|div|h[1-6]|table|thead|tbody|tr|td|th|pre|bluebox)\b[^<>]*>`)
	spaceRE    = regexp.MustCompile(`\s+`)
	// a tag replaced by a space can leave "word ." behind
	spaceBeforePunctRE = regexp.MustCompile(`\s+([.,;:!?)])`)
	placeholderRE      = regexp.MustCompile(`^(TEXT_HERE|[A-Z]+(_[A-Z]+)*_(TYPE|NAME|HERE)(_\d+)?|ARG_NAME_\d+)$`)
)

// IsPlaceholder reports whether s is refpage template text rather than documentation.
func IsPlaceholder(s string) bool {
	return placeholderRE.MatchString(strings.TrimSpace(s))
}

// plain strips XML tags and entities, collapses whitespace and drops placeholders.
func plain(s string) string {
	s = blockTagRE.ReplaceAllString(s, " ")                // block tags separate words
	s = html.UnescapeString(tagRE.ReplaceAllString(s, "")) // inline tags (<m>, <o>, <link>) do not
	s = strings.TrimSpace(spaceRE.ReplaceAllString(s, " "))
	s = spaceBeforePunctRE.ReplaceAllString(s, "$1")
	if s == "" || s == "<nil>" || IsPlaceholder(s) {
		return ""
	}
	return s
}

// typeOf returns a printable type, or "type undocumented" for a missing or placeholder type.
func typeOf(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || s == "<nil>" || IsPlaceholder(s) {
		return "type undocumented"
	}
	return s
}

// field reads a string-ish JSON field; nil and placeholders become "".
func field(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return plain(fmt.Sprintf("%v", v))
}

func truthy(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "1" || strings.EqualFold(t, "true")
	case float64:
		return t != 0
	}
	return false
}

// joinText joins the digest and a description that adds to it.
func joinText(digest, desc string) string {
	switch {
	case desc == "" || desc == digest:
		return digest
	case digest == "":
		return desc
	default:
		return digest + ". " + desc
	}
}

func ioLine(kind string, idx string, m map[string]any) string {
	label := kind + " " + idx
	if n := field(m, "name"); n != "" {
		label += " " + n
	}
	text := field(m, "digest")
	if text == "" {
		text = field(m, "description")
	}
	if text == "" {
		return fmt.Sprintf("  %s (%s)\n", label, typeOf(jsonStr(m, "type")))
	}
	return fmt.Sprintf("  %s (%s): %s\n", label, typeOf(jsonStr(m, "type")), text)
}

func inletLines(obj internal.ObjectResult) string {
	var b strings.Builder
	for i, in := range parseJSONArray(obj.Inlets) {
		id := jsonStr(in, "id")
		if id == "" || id == "<nil>" {
			id = fmt.Sprint(i)
		}
		b.WriteString(ioLine("in", id, in))
	}
	return b.String()
}

func outletLines(obj internal.ObjectResult) string {
	var b strings.Builder
	for i, out := range parseJSONArray(obj.Outlets) {
		b.WriteString(ioLine("out", fmt.Sprint(i), out))
	}
	return b.String()
}

// argMeta renders "(type, units, optional, default X)".
func argMeta(a map[string]any) string {
	parts := []string{typeOf(jsonStr(a, "type"))}
	if u := field(a, "units"); u != "" {
		parts = append(parts, u)
	}
	if truthy(a["optional"]) {
		parts = append(parts, "optional")
	} else {
		parts = append(parts, "required")
	}
	if d := field(a, "default"); d != "" {
		parts = append(parts, "default "+d)
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

func argName(a map[string]any, i int) string {
	if n := field(a, "name"); n != "" {
		return n
	}
	return fmt.Sprintf("arg%d", i)
}

func argLines(obj internal.ObjectResult, withDesc bool) string {
	var b strings.Builder
	for i, a := range parseJSONArray(obj.Arguments) {
		text := field(a, "digest")
		if withDesc {
			text = joinText(text, field(a, "description"))
		}
		line := fmt.Sprintf("  arg %d %s %s", i, argName(a, i), argMeta(a))
		if text != "" {
			line += ": " + text
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func attrMeta(a map[string]any) string {
	parts := []string{typeOf(jsonStr(a, "type"))}
	if u := field(a, "units"); u != "" {
		parts = append(parts, u)
	}
	if d := field(a, "default"); d != "" {
		parts = append(parts, "default "+d)
	}
	if lo, hi := field(a, "min"), field(a, "max"); lo != "" || hi != "" {
		parts = append(parts, fmt.Sprintf("range %s..%s", lo, hi))
	}
	if g, s := field(a, "get"), field(a, "set"); g == "1" && s == "0" {
		parts = append(parts, "read-only")
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

func attrLines(obj internal.ObjectResult, full bool) string {
	var b strings.Builder
	for _, a := range parseJSONArray(obj.Attributes) {
		text := field(a, "digest")
		if full {
			text = joinText(text, field(a, "description"))
		}
		line := fmt.Sprintf("  @%s %s", field(a, "name"), attrMeta(a))
		if text != "" {
			line += ": " + text
		}
		b.WriteString(line + "\n")
		if full {
			if ev, ok := a["enumvals"].([]any); ok && len(ev) > 0 {
				var vals []string
				for _, e := range ev {
					switch x := e.(type) {
					case map[string]any:
						vals = append(vals, field(x, "name"))
					default:
						vals = append(vals, plain(fmt.Sprint(x)))
					}
				}
				fmt.Fprintf(&b, "      values: %s\n", strings.Join(vals, " | "))
			}
		}
	}
	return b.String()
}

func methodLines(obj internal.ObjectResult, full bool) string {
	var b strings.Builder
	for _, m := range parseJSONArray(obj.Methods) {
		sig := field(m, "name")
		if al, ok := m["arglist"].([]any); ok && len(al) > 0 {
			var args []string
			for _, x := range al {
				if am, ok := x.(map[string]any); ok {
					n := field(am, "name")
					t := field(am, "type")
					switch {
					case n != "" && t != "":
						args = append(args, n+":"+t)
					case n != "":
						args = append(args, n)
					case t != "":
						args = append(args, t)
					}
				}
			}
			sig += " " + strings.Join(args, " ")
		}
		text := field(m, "digest")
		if full {
			text = joinText(text, field(m, "description"))
		}
		if text != "" {
			fmt.Fprintf(&b, "  %s: %s\n", strings.TrimSpace(sig), text)
		} else {
			fmt.Fprintf(&b, "  %s\n", strings.TrimSpace(sig))
		}
	}
	return b.String()
}

func seeAlsoLine(obj internal.ObjectResult) string {
	var names []string
	for _, s := range parseJSONArray(obj.SeeAlso) {
		if n := field(s, "name"); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "  seealso: " + strings.Join(names, ", ") + "\n"
}

func header(obj internal.ObjectResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s (%s)\n", obj.Name, obj.Module)
	if d := plain(obj.Digest); d != "" {
		b.WriteString(d + "\n")
	}
	return b.String()
}

func section(b *strings.Builder, title, body string) {
	if body != "" {
		fmt.Fprintf(b, "\n%s:\n%s", title, body)
	}
}

// FormatObjectBrief renders a compact object reference.
func FormatObjectBrief(obj internal.ObjectResult) string {
	var b strings.Builder
	b.WriteString(header(obj))
	b.WriteString("\n")
	b.WriteString(inletLines(obj))
	b.WriteString(outletLines(obj))
	b.WriteString(argLines(obj, false))
	b.WriteString(seeAlsoLine(obj))
	return b.String()
}

// FormatObjectStandard is the default `doc` output: everything needed to create,
// connect and configure the object, one line per item.
func FormatObjectStandard(obj internal.ObjectResult) string {
	return formatObject(obj, false)
}

// FormatObjectFull renders a complete object reference.
func FormatObjectFull(obj internal.ObjectResult) string {
	return formatObject(obj, true)
}

func formatObject(obj internal.ObjectResult, full bool) string {
	var b strings.Builder
	b.WriteString(header(obj))
	if d := plain(obj.DescriptionText); d != "" && d != plain(obj.Digest) {
		b.WriteString(d + "\n")
	}
	section(&b, "Inlets", inletLines(obj))
	section(&b, "Outlets", outletLines(obj))
	section(&b, "Arguments", argLines(obj, true))
	section(&b, "Attributes", attrLines(obj, full))
	section(&b, "Methods", methodLines(obj, full))
	if s := seeAlsoLine(obj); s != "" {
		b.WriteString("\n" + s)
	}
	if full {
		if w := plain(obj.WebDescription); w != "" && w != plain(obj.DescriptionText) {
			fmt.Fprintf(&b, "\nWeb description:\n%s\n", w)
		}
		if obj.WebURL != "" {
			fmt.Fprintf(&b, "\nURL: %s\n", obj.WebURL)
		}
	}
	if obj.HelpTabCount > 0 {
		fmt.Fprintf(&b, "\nHelp: %d tabs, %d comments (run: max9cli help %s)\n", obj.HelpTabCount, obj.HelpCommentCount, obj.Name)
	}
	return b.String()
}

// FormatObjectSection renders a single section of an object.
func FormatObjectSection(obj internal.ObjectResult, sec string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s (%s): %s\n", obj.Name, obj.Module, sec)
	switch sec {
	case "inlets":
		b.WriteString(inletLines(obj))
	case "outlets":
		b.WriteString(outletLines(obj))
	case "arguments":
		b.WriteString(argLines(obj, true))
	case "attributes":
		b.WriteString(attrLines(obj, true))
	case "methods":
		b.WriteString(methodLines(obj, true))
	case "seealso":
		b.WriteString(seeAlsoLine(obj))
	default:
		fmt.Fprintf(&b, "  unknown section; use one of: %s\n", strings.Join(ObjectSections, ", "))
	}
	return b.String()
}

// ObjectSections are the sections FormatObjectSection renders.
var ObjectSections = []string{"inlets", "outlets", "arguments", "attributes", "methods", "seealso"}

// placeholderJSONRE matches a JSON string value that is only refpage template text. The opening quote
// must not be escaped (\"), or text inside a longer string would be cut and the JSON broken.
var placeholderJSONRE = regexp.MustCompile(`(^|[^\\])"\s*TEXT_HERE\s*"`)

// ScrubObject removes TEXT_HERE template text from an object's fields for JSON output,
// keeping its shape. Placeholder types (INLET_TYPE, ...) are kept: they record that the
// refpage leaves the type undocumented.
func ScrubObject(obj internal.ObjectResult) internal.ObjectResult {
	for _, p := range []*string{&obj.Inlets, &obj.Outlets, &obj.Arguments, &obj.Attributes, &obj.Methods, &obj.OutputDesc} {
		*p = placeholderJSONRE.ReplaceAllString(*p, `$1""`)
	}
	for _, p := range []*string{&obj.Digest, &obj.DescriptionText, &obj.WebDescription, &obj.WebOutputDesc} {
		if IsPlaceholder(*p) {
			*p = ""
		}
	}
	return obj
}
