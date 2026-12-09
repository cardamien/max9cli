package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cardamien/max9cli/transport"
)

// voiceRig answers the voice filepath query and save_voice; Max writes the file before it replies.
func voiceRig(t *testing.T, path string, write bool) *fakeMax {
	f := newFakeMax()
	f.override["get_patcher_property"] = func(map[string]any) *transport.Response {
		return ok(map[string]any{"property": "filepath", "value": maxPath(path)})
	}
	f.override["save_voice"] = func(map[string]any) *transport.Response {
		if write {
			os.WriteFile(path, []byte(`{"patcher":{"v":`+time.Now().Format("150405.000000")+`}}`), 0o644)
		}
		return ok(map[string]any{"success": true, "filepath": maxPath(path), "parent": "voices", "parent_class": "poly~"})
	}
	return f
}

// The voice file is written before the reply arrives: save-voice must see the change at once,
// not wait out the whole timeout.
func TestPatchSaveVoiceFileWrittenBeforeReply(t *testing.T) {
	path := filepath.Join(t.TempDir(), "voice.maxpat")
	os.WriteFile(path, []byte(`{"patcher":{}}`), 0o644)
	oldTO := saveWaitTimeout
	saveWaitTimeout = 3 * time.Second
	defer func() { saveWaitTimeout = oldTO }()
	f := voiceRig(t, path, true)
	start := time.Now()
	if out, err := runCLI(t, f, "patch", "save-voice"); err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}
	if el := time.Since(start); el > time.Second {
		t.Fatalf("save-voice took %s; the file had already changed", el)
	}
	acts := f.actions()
	if len(acts) < 2 || acts[0] != "get_patcher_property" || acts[1] != "save_voice" {
		t.Fatalf("the voice file must be read before save_voice is sent; actions %v", acts)
	}
}

func TestPatchSaveVoiceFailsWhenFileNeverChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "voice.maxpat")
	os.WriteFile(path, []byte(`{"patcher":{}}`), 0o644)
	oldTO := saveWaitTimeout
	saveWaitTimeout = 300 * time.Millisecond
	defer func() { saveWaitTimeout = oldTO }()
	_, err := runCLI(t, voiceRig(t, path, false), "patch", "save-voice")
	if err == nil || !strings.Contains(err.Error(), "did not change") {
		t.Fatalf("expected a not-written error, got %v", err)
	}
}
