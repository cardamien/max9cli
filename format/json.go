package format

import (
	"encoding/json"
)

// FormatJSON marshals any value to indented JSON string. A value JSON cannot encode gives a JSON
// object {"error": ...} instead of an empty string.
func FormatJSON(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		b, _ = json.MarshalIndent(map[string]string{"error": "cannot encode as JSON: " + err.Error()}, "", "  ")
	}
	return string(b)
}
