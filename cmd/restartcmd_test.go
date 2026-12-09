// cmd/restartcmd_test.go
package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cardamien/max9cli/transport"
)

// restartRig fakes a Max process: quit stops it, open starts it. It returns the socket flag value.
func restartRig(t *testing.T, f *fakeMax, patchers []map[string]any, quits bool) (string, *[]string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "agent"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agent", "bootstrap.maxpat"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	running := true
	var opened []string
	oldRun, oldOpen, oldQ, oldL, oldP := maxRunning, openMaxFile, restartQuitWait, restartLaunchWait, restartPoll
	maxRunning = func() bool { return running }
	openMaxFile = func(app, path string) error { running = true; opened = append(opened, path); return nil }
	restartQuitWait, restartLaunchWait, restartPoll = 50*time.Millisecond, 50*time.Millisecond, time.Millisecond
	t.Cleanup(func() {
		maxRunning, openMaxFile, restartQuitWait, restartLaunchWait, restartPoll = oldRun, oldOpen, oldQ, oldL, oldP
	})
	f.override["list_open_patchers"] = func(map[string]any) *transport.Response { return ok(patchers) }
	f.override["max_message"] = func(p map[string]any) *transport.Response {
		if p["message"] == "quit" && quits {
			running = false
		}
		return ok(nil)
	}
	return filepath.Join(dir, "max.sock"), &opened
}

var bootstrapOnly = []map[string]any{
	{"name": "(unnamed)", "filepath": "(unsaved)"},
	{"name": "bootstrap", "filepath": "Macintosh HD:/x/agent/bootstrap.maxpat"},
}

func TestRestartRefusesWhileAnotherPatcherIsOpen(t *testing.T) {
	f := newFakeMax()
	open := append([]map[string]any{{"name": "MatrixProbe", "filepath": "Macintosh HD:/w/MatrixProbe.amxd"}}, bootstrapOnly...)
	sock, opened := restartRig(t, f, open, true)
	_, err := runCLI(t, f, "--socket", sock, "restart")
	if exitCode(err) != 2 || !strings.Contains(err.Error(), "MatrixProbe") {
		t.Fatalf("want exit 2 naming MatrixProbe, got %v", err)
	}
	for _, a := range f.actions() {
		if a == "max_message" {
			t.Fatal("quit was sent despite the refusal")
		}
	}
	if len(*opened) != 0 {
		t.Fatal("Max was relaunched despite the refusal")
	}
}

func TestRestartForceQuitsAnyway(t *testing.T) {
	f := newFakeMax()
	open := append([]map[string]any{{"name": "MatrixProbe", "filepath": "Macintosh HD:/w/MatrixProbe.amxd"}}, bootstrapOnly...)
	sock, opened := restartRig(t, f, open, true)
	if _, err := runCLI(t, f, "--socket", sock, "restart", "--force"); err != nil {
		t.Fatal(err)
	}
	if len(*opened) != 1 || !strings.HasSuffix((*opened)[0], filepath.Join("agent", "bootstrap.maxpat")) {
		t.Fatalf("bootstrap not reopened: %v", *opened)
	}
}

func TestRestartWithBootstrapOnly(t *testing.T) {
	f := newFakeMax()
	sock, opened := restartRig(t, f, bootstrapOnly, true)
	out, err := runCLI(t, f, "--socket", sock, "restart")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "restarted:") || len(*opened) != 1 {
		t.Fatalf("out %q, opened %v", out, *opened)
	}
}

func TestRestartStopsWhenMaxDoesNotQuit(t *testing.T) {
	f := newFakeMax()
	sock, opened := restartRig(t, f, bootstrapOnly, false)
	_, err := runCLI(t, f, "--socket", sock, "restart")
	if exitCode(err) != 1 || !strings.Contains(err.Error(), "did not quit") {
		t.Fatalf("want exit 1 'did not quit', got %v", err)
	}
	if len(*opened) != 0 {
		t.Fatal("relaunched while the old Max still runs")
	}
}

func TestRestartBlockersKeepsUnsavedNamedPatchers(t *testing.T) {
	b := restartBlockers([]any{
		map[string]any{"name": "(unnamed)", "filepath": "(unsaved)"},
		map[string]any{"name": "Untitled1", "filepath": "(unsaved)"},
		map[string]any{"name": "bootstrap", "filepath": "x"},
	})
	if len(b) != 1 || !strings.HasPrefix(b[0], "Untitled1") {
		t.Fatalf("blockers %v", b)
	}
}
