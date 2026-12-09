// cmd/queries.go
package cmd

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

var listObjectsCmd = &cobra.Command{
	Use:     "list-objects",
	Aliases: []string{"ls"},
	Short:   "List all objects and connections in current patcher",
	Long: `List the target patcher's objects and cords.
  --names     one scripting name per line (the smallest answer)
  --class C   only objects whose class is C (maxclass or first word of the box text; repeatable)
  --compact   with --json: one line of JSON holding name, text, class and position per object, and each
              cord as [src, outlet, dst, inlet] (about a fifth of the full --json)`,
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_objects_in_patch", nil)
		if err != nil {
			return err
		}
		names, _ := cmd.Flags().GetBool("names")
		compact, _ := cmd.Flags().GetBool("compact")
		classes, _ := cmd.Flags().GetStringArray("class")
		if resp.Success && (names || compact || len(classes) > 0) {
			return printListingView(resp, names, compact, classes)
		}
		if !flagJSON && resp.Success {
			return formatPatchListing(resp)
		}
		return printResponse(resp)
	},
}

// lsBox is one object of a compact listing.
type lsBox struct {
	Name  string    `json:"name"`
	Class string    `json:"class"`
	Text  string    `json:"text,omitempty"`
	Pos   []float64 `json:"pos,omitempty"`
}

// printListingView prints the --names, --class and --compact forms of ls (a full ls --json of 210
// objects was 55.6 KB).
func printListingView(resp *transport.Response, names, compact bool, classes []string) error {
	result, _ := resp.Result.(map[string]any)
	want := map[string]bool{}
	for _, c := range classes {
		want[c] = true
	}
	boxes := []lsBox{}
	keep := map[string]bool{}
	bl, _ := result["boxes"].([]any)
	for _, item := range bl {
		m, _ := item.(map[string]any)
		box, _ := m["box"].(map[string]any)
		if box == nil {
			continue
		}
		b := lsBox{}
		b.Name, _ = box["varname"].(string)
		b.Class, _ = box["maxclass"].(string)
		b.Text, _ = box["text"].(string)
		first := ""
		if f := strings.Fields(b.Text); len(f) > 0 {
			first = f[0]
		}
		if len(want) > 0 && !want[b.Class] && !want[first] {
			continue
		}
		if r, _ := box["patching_rect"].([]any); len(r) >= 2 {
			x, _ := r[0].(float64)
			y, _ := r[1].(float64)
			b.Pos = []float64{x, y}
		}
		boxes = append(boxes, b)
		keep[b.Name] = true
	}
	if names && !compact {
		for _, b := range boxes {
			fmt.Println(b.Name)
		}
		return nil
	}
	cords := [][]any{}
	ll, _ := result["lines"].([]any)
	for _, item := range ll {
		m, _ := item.(map[string]any)
		pl, _ := m["patchline"].(map[string]any)
		src, _ := pl["source"].([]any)
		dst, _ := pl["destination"].([]any)
		if len(src) < 2 || len(dst) < 2 {
			continue
		}
		s, _ := src[0].(string)
		d, _ := dst[0].(string)
		if len(want) > 0 && !keep[s] && !keep[d] {
			continue
		}
		cords = append(cords, []any{s, src[1], d, dst[1]})
	}
	if compact || flagJSON {
		out := map[string]any{"objects": boxes, "cords": cords}
		if names {
			var n []string
			for _, b := range boxes {
				n = append(n, b.Name)
			}
			out = map[string]any{"names": n}
		}
		b, err := json.Marshal(out)
		if err != nil {
			return err
		}
		fmt.Println(string(b))
		return nil
	}
	fmt.Printf("Objects (%d):\n", len(boxes))
	for _, b := range boxes {
		text := b.Text
		if text == "" {
			text = b.Class
		}
		pos := ""
		if len(b.Pos) == 2 {
			pos = fmt.Sprintf("[%.0f, %.0f]", b.Pos[0], b.Pos[1])
		}
		fmt.Printf("  %-14s %-20s %s\n", b.Name, text, pos)
	}
	if len(cords) > 0 {
		fmt.Printf("\nConnections (%d):\n", len(cords))
		for _, c := range cords {
			fmt.Printf("  %v.%v -> %v.%v\n", c[0], c[1], c[2], c[3])
		}
	}
	return nil
}

var listSelectedCmd = &cobra.Command{
	Use:     "list-selected",
	Aliases: []string{"sel"},
	Short:   "List selected objects",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_objects_in_selected", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var getConnectionsCmd = &cobra.Command{
	Use:     "get-connections <varname>",
	Aliases: []string{"cn"},
	Short:   "Get connections for an object",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_object_connections", map[string]any{
			"var_name": args[0],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var getPositionCmd = &cobra.Command{
	Use:     "get-position",
	Aliases: []string{"pos"},
	Short:   "Get bounding box of all objects",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_avoid_rect_position", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var checkSignalsCmd = &cobra.Command{
	Use:     "check-signals",
	Aliases: []string{"chk"},
	Short:   "Check for signal safety issues",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("check_signal_safety", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// formatPatchListing renders the ls output as a readable table.
func formatPatchListing(resp *transport.Response) error {
	result, ok := resp.Result.(map[string]any)
	if !ok {
		return printResponse(resp)
	}

	// Response format: {boxes: [{box: {...}}, ...], lines: [{patchline: {...}}, ...]}
	var objects []map[string]any
	var connections []map[string]any

	if boxes, ok := result["boxes"].([]any); ok {
		for _, item := range boxes {
			if m, ok := item.(map[string]any); ok {
				if box, ok := m["box"].(map[string]any); ok {
					objects = append(objects, box)
				}
			}
		}
	}
	if lines, ok := result["lines"].([]any); ok {
		for _, item := range lines {
			if m, ok := item.(map[string]any); ok {
				if line, ok := m["patchline"].(map[string]any); ok {
					connections = append(connections, line)
				}
			}
		}
	}

	if len(objects) > 0 {
		fmt.Printf("Objects (%d):\n", len(objects))
		for _, obj := range objects {
			varname, _ := obj["varname"].(string)
			maxclass, _ := obj["maxclass"].(string)
			text, _ := obj["text"].(string)
			if text == "" {
				text = maxclass
			}
			rect, _ := obj["patching_rect"].([]any)
			pos := ""
			if len(rect) >= 2 {
				pos = fmt.Sprintf("[%.0f, %.0f]", rect[0], rect[1])
			}
			fmt.Printf("  %-14s %-20s %s\n", varname, text, pos)
		}
	}

	if len(connections) > 0 {
		fmt.Printf("\nConnections (%d):\n", len(connections))
		for _, conn := range connections {
			src, _ := conn["source"].([]any)
			dst, _ := conn["destination"].([]any)
			if len(src) >= 2 && len(dst) >= 2 {
				fmt.Printf("  %s.%v -> %s.%v\n", src[0], src[1], dst[0], dst[1])
			}
		}
	}

	return nil
}

func init() {
	listObjectsCmd.Flags().Bool("names", false, "print one scripting name per line")
	listObjectsCmd.Flags().StringArray("class", nil, "only objects of this class (repeatable)")
	listObjectsCmd.Flags().Bool("compact", false, "one line of JSON: name, class, text, position; cords as [src, outlet, dst, inlet]")
	rootCmd.AddCommand(listObjectsCmd)
	rootCmd.AddCommand(listSelectedCmd)
	rootCmd.AddCommand(getConnectionsCmd)
	rootCmd.AddCommand(getPositionCmd)
	rootCmd.AddCommand(checkSignalsCmd)
}
