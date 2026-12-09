package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The agent rulebook is a short core (RULES.md, read every session) plus topic files in rules/.
// These checks keep the core short and the topic files reachable from it.

const rulesCoreMaxLines = 150

var rulesRefRE = regexp.MustCompile("`(?:\\.\\./)?rules/([a-z0-9-]+\\.md)`")

func TestRulesCoreStaysShort(t *testing.T) {
	data, err := os.ReadFile("RULES.md")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "\n"); n > rulesCoreMaxLines {
		t.Errorf("RULES.md has %d lines; the core is capped at %d. Move topic material to rules/<topic>.md and list it in section 8", n, rulesCoreMaxLines)
	}
}

func TestRulesTopicFilesAreLinked(t *testing.T) {
	core, err := os.ReadFile("RULES.md")
	if err != nil {
		t.Fatal(err)
	}
	named := map[string]bool{}
	for _, m := range rulesRefRE.FindAllStringSubmatch(string(core), -1) {
		named[m[1]] = true
	}
	files, _ := filepath.Glob(filepath.Join("rules", "*.md"))
	present := map[string]bool{}
	for _, f := range files {
		present[filepath.Base(f)] = true
	}
	var missing, orphans []string
	for n := range named {
		if !present[n] {
			missing = append(missing, n)
		}
	}
	for n := range present {
		if !named[n] {
			orphans = append(orphans, n)
		}
	}
	sort.Strings(missing)
	sort.Strings(orphans)
	if len(missing) > 0 {
		t.Errorf("RULES.md names topic files that do not exist: %v", missing)
	}
	if len(orphans) > 0 {
		t.Errorf("topic files not listed in RULES.md section 8 (unreachable): %v", orphans)
	}
	// Topic files may point at each other; those links must resolve too.
	for _, f := range files {
		data, _ := os.ReadFile(f)
		for _, m := range rulesRefRE.FindAllStringSubmatch(string(data), -1) {
			if !present[m[1]] {
				t.Errorf("%s names rules/%s, which does not exist", f, m[1])
			}
		}
	}
}
