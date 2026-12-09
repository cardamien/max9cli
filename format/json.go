package format

import (
	"encoding/json"
)

// FormatJSON marshals any value to indented JSON string.
func FormatJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}
