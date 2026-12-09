package main

import (
	"os/exec"
	"testing"
)

func TestDispatcherJSCharacterization(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping agent/dispatcher.js characterization tests")
	}
	out, err := exec.Command(node, "--test", "agent/dispatcher_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node --test agent/dispatcher_test.mjs failed: %v\n%s", err, out)
	}
}
