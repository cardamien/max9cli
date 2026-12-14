// cmd/patch.go
package cmd

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

// socketPath returns the resolved UDS socket path.
func socketPath() string {
	return transport.ResolveSocketPath(flagSocket)
}

// sessionID returns the resolved session ID, or an error when the shared session file holds none and
// a new one cannot be stored (each command would then run under a different session).
func sessionID() (string, error) {
	id, _, err := transport.ResolveSessionIDStrict(flagSession, "")
	if err != nil {
		return "", fmt.Errorf("cannot store the session ID (%v); fix the file or pass --session", err)
	}
	return id, nil
}

// sendFunc is the transport used by sendPatch. Tests replace it with a fake.
var sendFunc = transport.Send

// sendPatch sends a command to Max and returns the response.
func sendPatch(action string, params map[string]any) (*transport.Response, error) {
	noteAction(action, params)
	sid, err := sessionID()
	if err != nil {
		return nil, err
	}
	resp, err := sendFunc(socketPath(), sid, action, params)
	if err == nil && resp != nil {
		normalizeRefusal(resp)
	}
	return resp, err
}

// normalizeRefusal turns a refusal the agent sent inside its result ({"success": false, "error": ...},
// e.g. clp on a dirty patcher, sp on an unknown name) into a failed response. the agent wraps such
// legacy answers as success: true, so without this the CLI exited 0 on them.
func normalizeRefusal(resp *transport.Response) {
	m, ok := resp.Result.(map[string]any)
	if !ok || !resp.Success {
		return
	}
	if s, ok := m["success"].(bool); ok && !s {
		resp.Success = false
		msg := fmt.Sprint(m["error"])
		if m["error"] == nil {
			msg = "the agent refused the command"
		}
		resp.Errors = append(resp.Errors, msg)
	}
}

// printResponse formats and prints a patch command response.
// Returns an error with appropriate exit code for failures. Under --json the
// response still goes to stdout, and a failed response still returns an error,
// so scripts can trust the exit code in both modes.
func printResponse(resp *transport.Response) error {
	if flagJSON {
		b, _ := json.MarshalIndent(resp, "", "  ")
		fmt.Println(string(b))
		if !resp.Success {
			return fmt.Errorf("command failed: %s", strings.Join(resp.Errors, "; "))
		}
		return nil
	}

	if !resp.Success {
		if len(resp.Errors) == 0 {
			return fmt.Errorf("command failed")
		}
		return fmt.Errorf("command failed: %s", strings.Join(resp.Errors, "; "))
	}

	if resp.Result == nil {
		return nil // void success — no output needed
	}

	// Format result as concise text
	switch v := resp.Result.(type) {
	case string:
		fmt.Println(v)
	case map[string]any:
		printMap(v, "")
	case []any:
		printList(v)
	default:
		fmt.Println(resp.Result)
	}
	return nil
}

// printMap prints a map as key-value pairs.
func printMap(m map[string]any, prefix string) {
	for k, v := range m {
		switch val := v.(type) {
		case map[string]any:
			fmt.Printf("%s%s:\n", prefix, k)
			printMap(val, prefix+"  ")
		case []any:
			fmt.Printf("%s%s: %s\n", prefix, k, formatSlice(val))
		default:
			_ = val
			fmt.Printf("%s%s: %v\n", prefix, k, v)
		}
	}
}

// printList prints a list of items.
func printList(items []any) {
	for _, item := range items {
		switch v := item.(type) {
		case map[string]any:
			if class, ok := v["maxclass"]; ok {
				varname, _ := v["varname"].(string)
				rect, _ := v["patching_rect"].([]any)
				fmt.Printf("  %-12s %-16s %s\n", varname, class, formatSlice(rect))
			} else {
				printMap(v, "  ")
			}
		default:
			fmt.Printf("  %v\n", v)
		}
	}
}

func formatSlice(s []any) string {
	parts := make([]string, len(s))
	for i, v := range s {
		parts[i] = fmt.Sprintf("%v", v)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// parseCoords parses x, y coordinate strings to float64.
// parseCoords parses an x and a y coordinate. A word in their place used to become 0 in silence:
// "ao prepend note 200 220" made [prepend 220] at x=0.
func parseCoords(xs, ys string) (float64, float64, error) {
	x, err := strconv.ParseFloat(xs, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid x coordinate %q: a number is expected there", xs)
	}
	y, err := strconv.ParseFloat(ys, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid y coordinate %q: a number is expected there", ys)
	}
	return x, y, nil
}

var varnameUnsafe = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// autoVarname makes a scripting name from an object type: "cycle~ 440" gives cycle_440_ab12, with no space
// to quote in later commands.
func autoVarname(objType string) string {
	base := strings.Trim(varnameUnsafe.ReplaceAllString(strings.ReplaceAll(objType, "~", ""), "_"), "_")
	if base == "" {
		base = "obj"
	}
	return base + "_" + transport.ShortID()
}

// parseInt parses a string to int, defaulting to 0. Commands check their numeric arguments first with
// intArgs, floatArgs or portArgs, so the default is never reached from the command line.
func parseInt(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// parseFloat parses a string to float64, defaulting to 0.
func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// intArgs checks that the arguments at idx (when given) are integers: parseInt read "1.5" or "x" as 0
// and sent it to Max.
func intArgs(idx ...int) cobra.PositionalArgs {
	return numArgs(idx, "an integer", func(s string) bool { _, err := strconv.Atoi(s); return err == nil })
}

// portArgs is intArgs for inlet and outlet numbers, which start at 0.
func portArgs(idx ...int) cobra.PositionalArgs {
	return numArgs(idx, "an inlet/outlet number (0 or more)", func(s string) bool { n, err := strconv.Atoi(s); return err == nil && n >= 0 })
}

// floatArgs checks that the arguments at idx (when given) are numbers.
func floatArgs(idx ...int) cobra.PositionalArgs {
	return numArgs(idx, "a number", func(s string) bool { _, err := strconv.ParseFloat(s, 64); return err == nil })
}

func numArgs(idx []int, want string, ok func(string) bool) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		for _, i := range idx {
			if i < len(args) && !ok(args[i]) {
				return fmt.Errorf("invalid argument %q (argument %d): want %s", args[i], i+1, want)
			}
		}
		return nil
	}
}
