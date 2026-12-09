package format

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Cardamien/max9cli/internal"
)

// FormatSearchResponse renders search results as a list.
func FormatSearchResponse(resp internal.SearchResponse) string {
	var b strings.Builder
	for _, r := range resp.Results {
		tag := r.SourceType
		if r.ID > 0 {
			tag = fmt.Sprintf("%s:%d", r.SourceType, r.ID)
		}
		fmt.Fprintf(&b, "[%s] %s — %s\n", tag, r.Name, r.Content)
	}
	if resp.Total > len(resp.Results) {
		fmt.Fprintf(&b, "\nShowing %d of %d results (use --limit to see more)\n", len(resp.Results), resp.Total)
	}
	return b.String()
}

// FormatHelpBrief renders help tab overview.
func FormatHelpBrief(result internal.HelpResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s — Help Patches\n", result.ObjectName)
	for _, tab := range result.Tabs {
		fmt.Fprintf(&b, "  [%d] %s — %s (%d comments)\n", tab.TabIndex, tab.TabName, tab.Digest, tab.CommentCount)
	}
	return b.String()
}

// FormatHelpFull renders help with all comments. Comments tagged with a tab are grouped under a
// heading per tab.
func FormatHelpFull(result internal.HelpResult) string {
	var b strings.Builder
	b.WriteString(FormatHelpBrief(result))
	if len(result.Comments) > 0 {
		tab := "\x00"
		for i, c := range result.Comments {
			if i == 0 && c.Tab == "" {
				b.WriteString("\n### Comments\n")
			}
			if c.Tab != "" && c.Tab != tab {
				fmt.Fprintf(&b, "\n### %s\n", c.Tab)
			}
			tab = c.Tab
			prefix := " "
			if c.IsBubble {
				prefix = ">"
			}
			fmt.Fprintf(&b, "  %s %s\n", prefix, c.Text)
		}
	}
	return b.String()
}

// FormatGuideBrief renders a guide overview.
func FormatGuideBrief(g internal.GuideResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## [%s:%d] %s\n", g.Type, g.ID, g.Title)
	if g.Series != "" {
		fmt.Fprintf(&b, "Series: %s\n", g.Series)
	}
	if g.Description != "" {
		fmt.Fprintf(&b, "%s\n", g.Description)
	}
	return b.String()
}

// FormatGuideFull renders guide with content.
func FormatGuideFull(g internal.GuideResult) string {
	var b strings.Builder
	b.WriteString(FormatGuideBrief(g))
	if g.Content != "" {
		fmt.Fprintf(&b, "\n%s\n", g.Content)
	}
	return b.String()
}

// FormatJSAPIBrief renders a JS API class overview.
func FormatJSAPIBrief(c internal.JSAPIClass) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n", c.Name)
	if c.Description != "" {
		fmt.Fprintf(&b, "%s\n", c.Description)
	}
	if c.ParentClass != "" {
		fmt.Fprintf(&b, "Extends: %s\n", c.ParentClass)
	}
	b.WriteString("\n")
	if len(c.Methods) > 0 {
		b.WriteString("Methods:\n")
		for _, m := range c.Methods {
			fmt.Fprintf(&b, "  %s — %s\n", m.Signature, m.Description)
		}
	}
	if len(c.Properties) > 0 {
		b.WriteString("Properties:\n")
		for _, p := range c.Properties {
			fmt.Fprintf(&b, "  %s (%s, %s) — %s\n", p.Name, p.Type, p.Access, p.Description)
		}
	}
	return b.String()
}

// FormatJSAPIFull is the same as brief for now (class already includes everything).
func FormatJSAPIFull(c internal.JSAPIClass) string {
	return FormatJSAPIBrief(c)
}

// FormatJSAPIList renders the JS API class list.
func FormatJSAPIList(items []internal.JSAPIListItem) string {
	var b strings.Builder
	b.WriteString("## JS API Classes\n")
	for _, item := range items {
		fmt.Fprintf(&b, "  %s — %d methods, %d properties\n", item.Name, item.MethodCount, item.PropertyCount)
	}
	return b.String()
}

// FormatLOMBrief renders a LOM class overview.
func FormatLOMBrief(c internal.LOMClass) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n", c.Name)
	if c.Description != "" {
		fmt.Fprintf(&b, "%s\n", c.Description)
	}
	if c.CanonicalPath != "" {
		fmt.Fprintf(&b, "Path: %s\n", c.CanonicalPath)
	}
	if c.ParentClass != "" {
		fmt.Fprintf(&b, "Parent: %s\n", c.ParentClass)
	}
	b.WriteString("\n")
	if len(c.Properties) > 0 {
		b.WriteString("Properties:\n")
		for _, p := range c.Properties {
			fmt.Fprintf(&b, "  %s (%s, %s) — %s\n", p.Name, p.Type, p.Access, p.Description)
		}
	}
	if len(c.Functions) > 0 {
		b.WriteString("Functions:\n")
		for _, f := range c.Functions {
			fmt.Fprintf(&b, "  %s — %s\n", f.Signature, f.Description)
		}
	}
	return b.String()
}

// FormatLOMFull is the same as brief for LOM classes.
func FormatLOMFull(c internal.LOMClass) string {
	return FormatLOMBrief(c)
}

// FormatLOMList renders all LOM classes.
func FormatLOMList(classes []internal.LOMClass) string {
	var b strings.Builder
	b.WriteString("## LOM Classes\n")
	for _, c := range classes {
		parent := ""
		if c.ParentClass != "" {
			parent = fmt.Sprintf(" (parent: %s)", c.ParentClass)
		}
		fmt.Fprintf(&b, "  %s%s — %s\n", c.Name, parent, c.CanonicalPath)
	}
	return b.String()
}

// FormatLOMTree renders the LOM hierarchy as an indented tree.
func FormatLOMTree(nodes []internal.LOMTreeNode) string {
	var b strings.Builder
	b.WriteString("## LOM Hierarchy\n")
	for _, node := range nodes {
		formatTreeNode(&b, node, 0)
	}
	return b.String()
}

func formatTreeNode(b *strings.Builder, node internal.LOMTreeNode, depth int) {
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(b, "%s%s\n", indent, node.ClassName)
	for _, child := range node.Children {
		formatTreeNode(b, child, depth+1)
	}
}

// --- JSON helpers ---

func parseJSONArray(s string) []map[string]any {
	if s == "" || s == "[]" || s == "null" {
		return nil
	}
	var result []map[string]any
	json.Unmarshal([]byte(s), &result)
	return result
}

func jsonStr(m map[string]any, key string) string {
	if v, ok := m[key]; ok && v != nil { // JSON null is no value, not the text "<nil>"
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprintf("%v", v)
	}
	return ""
}
