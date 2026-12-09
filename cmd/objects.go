// cmd/objects.go
package cmd

import (
	"fmt"
	"strings"

	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

var flagVarname string

var addObjectCmd = &cobra.Command{
	Use:     "add-object <type> <x> <y|auto> [args...]",
	Aliases: []string{"ao"},
	Short:   "Create a Max object",
	Long:    "Create a Max object. Use 'auto' as y-coordinate to place below the last added object with automatic spacing.",
	Args:    cobra.MinimumNArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		autoY := strings.EqualFold(args[2], "auto")
		ys := args[2]
		if autoY {
			ys = "-1" // sentinel: v8 will compute actual y
		}
		x, y, err := parseCoords(args[1], ys)
		if err != nil {
			return fmt.Errorf("%v (syntax: ao <type> <x> <y|auto> [args...])", err)
		}

		varname := flagVarname
		if varname == "" {
			varname = autoVarname(args[0])
		}
		var objArgs []string
		if len(args) > 3 {
			objArgs = args[3:]
		}
		if err := validateAddObject(args[0], objArgs); err != nil {
			return err
		}
		// Print non-blocking pre-create warnings
		if w := preCreateWarnings(args[0], objArgs); w != "" {
			fmt.Println(w)
		}
		addParams := map[string]any{
			"obj_type": args[0],
			"position": []float64{x, y},
			"varname":  varname,
		}
		if len(objArgs) > 0 {
			addParams["args"] = objArgs
		}
		ops := []batchOp{{Action: "add_object", Params: addParams}}
		resp, err := sendBatch(preflight(ops), true)
		if err != nil {
			return err
		}
		// finishBatch fails on a refused request (SESSION EXPIRED, NO TARGET, broker down) as well as on a
		// failed operation, and prints the JSON first under --json.
		return finishBatch(resp, func() {
			if info := extractAddResult(resp); info != "" {
				fmt.Printf("+ %s %s %s\n", args[0], varname, info)
			} else if autoY {
				fmt.Printf("+ %s %s [%.0f, auto]\n", args[0], varname, x)
			} else {
				fmt.Printf("+ %s %s [%.0f, %.0f]\n", args[0], varname, x, y)
			}
			// Post-create warnings (e.g., live parameter setup)
			if w := postCreateWarnings(args[0]); w != "" {
				fmt.Println(w)
			}
		})
	},
}

// extractAddResult pulls rect/position from the batch response.
// Batch results come as {"results": [...], ...} where the add_object
// result is the second element (index 1, after preflight at index 0).
func extractAddResult(resp *transport.Response) string {
	resultMap, ok := resp.Result.(map[string]any)
	if !ok {
		return ""
	}
	results, ok := resultMap["results"].([]any)
	if !ok || len(results) < 2 {
		return ""
	}
	// Index 1 is the add_object result (index 0 is preflight)
	addResult, ok := results[1].(map[string]any)
	if !ok {
		return ""
	}
	rect, ok := addResult["rect"].([]any)
	if !ok || len(rect) < 4 {
		return ""
	}
	x, _ := rect[0].(float64)
	y, _ := rect[1].(float64)
	w, _ := rect[2].(float64)
	h, _ := rect[3].(float64)
	patcher, _ := addResult["patcher"].(string)
	if patcher != "" {
		return fmt.Sprintf("[%.0f, %.0f] %.0fx%.0f (in: %s)", x, y, w, h, patcher)
	}
	return fmt.Sprintf("[%.0f, %.0f] %.0fx%.0f", x, y, w, h)
}

var removeObjectCmd = &cobra.Command{
	Use:     "remove-object <varname>",
	Aliases: []string{"ro"},
	Short:   "Delete an object",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("remove_object", map[string]any{"varname": args[0]})
		if err != nil {
			return err
		}
		if !flagJSON && resp.Success {
			fmt.Printf("- %s\n", args[0])
			return nil
		}
		return printResponse(resp)
	},
}

var moveObjectCmd = &cobra.Command{
	Use:     "move-object <varname> <x> <y>",
	Aliases: []string{"mo"},
	Short:   "Reposition an object",
	Args:    cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		x, y, err := parseCoords(args[1], args[2])
		if err != nil {
			return err
		}
		resp, err := sendPatch("move_object", map[string]any{
			"varname": args[0], "x": x, "y": y,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var recreateCmd = &cobra.Command{
	Use:     "recreate <varname> <new_args>",
	Aliases: []string{"rc"},
	Short:   "Change creation args, preserve wiring",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("recreate_with_args", map[string]any{
			"var_name": args[0], "new_args": strings.Join(args[1:], " "),
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var autofitCmd = &cobra.Command{
	Use:     "autofit <varname>",
	Aliases: []string{"af"},
	Short:   "Auto-size object to text",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("autofit_existing", map[string]any{"var_name": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var encapsulateCmd = &cobra.Command{
	Use:     "encapsulate <varnames...> --name <subpatcher_name>",
	Aliases: []string{"enc"},
	Short:   "Move objects into a subpatcher",
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name, _ := cmd.Flags().GetString("name")
		if name == "" {
			name = "subpatch"
		}
		// The agent finds the new subpatcher again by its varname; an empty one made it fail with
		// "Subpatcher not found" (smoke test 2026-11-10). Default it to the subpatcher name.
		varname := flagVarname
		if varname == "" {
			varname = name
		}
		resp, err := sendPatch("encapsulate", map[string]any{
			"varnames":           args,
			"subpatcher_name":    name,
			"subpatcher_varname": varname,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	addObjectCmd.Flags().StringVar(&flagVarname, "varname", "", "scripting name for the object")
	encapsulateCmd.Flags().StringVar(&flagVarname, "varname", "", "scripting name for the subpatcher")
	encapsulateCmd.Flags().String("name", "subpatch", "subpatcher name")

	rootCmd.AddCommand(addObjectCmd)
	rootCmd.AddCommand(removeObjectCmd)
	rootCmd.AddCommand(moveObjectCmd)
	rootCmd.AddCommand(recreateCmd)
	rootCmd.AddCommand(autofitCmd)
	rootCmd.AddCommand(encapsulateCmd)
}
