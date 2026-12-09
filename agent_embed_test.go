package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Max runs the code embedded in agent/max-agent.maxpat, not agent/dispatcher.js. They drifted apart for 169
// days once; this keeps them equal. Fix: python3 agent/embed_dispatcher.py --write.
func TestDispatcherIsEmbedded(t *testing.T) {
	js, err := os.ReadFile("agent/dispatcher.js")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("agent/max-agent.maxpat")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var codes []string
	var walk func(p map[string]any)
	walk = func(p map[string]any) {
		boxes, _ := p["boxes"].([]any)
		for _, b := range boxes {
			box, _ := b.(map[string]any)["box"].(map[string]any)
			if box["maxclass"] == "v8.codebox" {
				if c, ok := box["code"].(string); ok {
					codes = append(codes, c)
				}
			}
			if sub, ok := box["patcher"].(map[string]any); ok {
				walk(sub)
			}
		}
	}
	walk(doc["patcher"].(map[string]any))
	if len(codes) != 1 {
		t.Fatalf("expected one v8.codebox with code, found %d", len(codes))
	}
	norm := func(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }
	if norm(codes[0]) != norm(string(js)) {
		t.Fatal("agent/max-agent.maxpat does not embed agent/dispatcher.js: run python3 agent/embed_dispatcher.py --write")
	}
}
