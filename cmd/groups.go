// cmd/groups.go — command groups for `max9cli --help` (it was 162 flat lines).
package cmd

import (
	"strings"

	"github.com/spf13/cobra"
)

var commandGroups = []*cobra.Group{
	{ID: "target", Title: "Targets and sessions:"},
	{ID: "build", Title: "Build and edit patches:"},
	{ID: "read", Title: "Read patches:"},
	{ID: "message", Title: "Messages, values and parameters:"},
	{ID: "data", Title: "Data, files, Jitter, drawing and Live:"},
	{ID: "knowledge", Title: "Offline knowledge (database):"},
	{ID: "system", Title: "Console and system:"},
}

// groupOf names the group of a top-level command; first matching prefix wins.
var groupRules = []struct{ group, prefixes string }{
	{"read", "list-objects list-selected get- io text patchlines find check-signals understands patch-prop params param-"},
	{"target", "list-patchers switch-patcher close-patcher new-patcher enter-sub exit-sub enter-parent session patch agent-"},
	{"build", "add- apply assign-varnames autofit batch connect disconnect cord-color cord-shape create-sub encapsulate hide unhide move-object recreate remove-object replace-text set- hco bring-front send-back redraw"},
	{"message", "send- setval val max-msg max-info snap help-obj js-"},
	{"data", "buf dict file- folder- global- polybuf sqlite- task- xhr jit- jmat- mg- sk- wind listen unlisten lapi"},
	{"knowledge", "doc search guide help jsapi lom truth db"},
	{"system", "console health restart version broker serve raw completion"},
}

var groupsDone bool

// setupGroups puts every top-level command in a group. Called from Execute, after every init has
// registered its commands; a command no rule names stays under "Additional Commands".
func setupGroups() {
	if groupsDone {
		return
	}
	groupsDone = true
	rootCmd.AddGroup(commandGroups...)
	rootCmd.SetHelpCommandGroupID("knowledge")
	rootCmd.SetCompletionCommandGroupID("system")
	for _, c := range rootCmd.Commands() {
		if g := groupFor(c.Name()); g != "" {
			c.GroupID = g
		}
	}
}

func groupFor(name string) string {
	for _, r := range groupRules {
		for _, p := range strings.Fields(r.prefixes) {
			if name == p || (strings.HasSuffix(p, "-") && strings.HasPrefix(name, p)) || (!strings.Contains(p, "-") && strings.HasPrefix(name, p+"-")) {
				return r.group
			}
		}
	}
	return ""
}
