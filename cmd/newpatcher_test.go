package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Max opens a .maxpat under 256 bytes as text (rules/setup-recovery.md); the template must stay above it
// and stay valid JSON with an empty patcher.
func TestEmptyPatcherTemplate(t *testing.T) {
	body := emptyPatcherJSON(9, 2, 1)
	if len(body) < minPatcherBytes {
		t.Fatalf("template is %d bytes, under %d", len(body), minPatcherBytes)
	}
	var doc struct {
		Patcher struct {
			Fileversion int            `json:"fileversion"`
			Appversion  map[string]any `json:"appversion"`
			Boxes       []any          `json:"boxes"`
			Lines       []any          `json:"lines"`
		} `json:"patcher"`
	}
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("template is not JSON: %v", err)
	}
	if doc.Patcher.Fileversion != 1 || doc.Patcher.Appversion["minor"] != float64(2) {
		t.Fatalf("unexpected header: %+v", doc.Patcher)
	}
	if doc.Patcher.Boxes == nil || len(doc.Patcher.Boxes) != 0 || doc.Patcher.Lines == nil {
		t.Fatalf("boxes/lines missing or not empty")
	}
}

// A dangling symlink at the path is refused, not followed: the file it points to is never created.
func TestNewPatcherRefusesDanglingSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "elsewhere.txt")
	link := filepath.Join(dir, "p.maxpat")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	_, err := runCLI(t, &fakeMax{}, "new-patcher", "--no-open", link)
	if err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("the symlink target was created (%v)", err)
	}
}
