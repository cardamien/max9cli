package format

import (
	"strings"
	"testing"
)

func TestFormatJSON(t *testing.T) {
	data := map[string]string{"name": "cycle~"}
	out := FormatJSON(data)
	if !strings.Contains(out, `"cycle~"`) {
		t.Errorf("expected JSON output, got: %s", out)
	}
}
