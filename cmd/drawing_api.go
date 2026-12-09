// cmd/drawing_api.go — CLI commands for MGraphics, Sketch, Image, Jitter, XMLHttpRequest, jsthis
package cmd

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// --- MGraphics ---

var mgCallCmd = &cobra.Command{
	Use:   "mg-call <varname> <method> [args_json]",
	Short: "Call an MGraphics method on a v8ui object",
	Long:  "Call any MGraphics method (set_source_rgba, rectangle, fill, stroke, etc).\nArgs as JSON array: mg-call myui set_source_rgba '[1,0,0,1]'",
	Args:  cobra.RangeArgs(2, 3),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{"varname": args[0], "method": args[1]}
		if len(args) > 2 {
			var parsed []any
			if err := json.Unmarshal([]byte(args[2]), &parsed); err != nil {
				return err
			}
			params["args"] = parsed
		}
		resp, err := sendPatch("mgraphics_call", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var mgBatchCmd = &cobra.Command{
	Use:   "mg-batch <varname> <commands_json>",
	Short: "Execute multiple MGraphics commands on a v8ui",
	Long:  "Commands as JSON: [{\"method\":\"set_source_rgba\",\"args\":[1,0,0,1]},{\"method\":\"rectangle\",\"args\":[0,0,100,100]},{\"method\":\"fill\"}]",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		var commands []any
		if err := json.Unmarshal([]byte(args[1]), &commands); err != nil {
			return err
		}
		resp, err := sendPatch("mgraphics_batch", map[string]any{
			"varname": args[0], "commands": commands,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var mgRefreshCmd = &cobra.Command{
	Use:   "mg-refresh <varname>",
	Short: "Trigger redraw on a v8ui object",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("mgraphics_refresh", map[string]any{"varname": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Sketch ---

var skCallCmd = &cobra.Command{
	Use:   "sk-call <varname> <method> [args_json]",
	Short: "Call a Sketch method on a v8ui object",
	Args:  cobra.RangeArgs(2, 3),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{"varname": args[0], "method": args[1]}
		if len(args) > 2 {
			var parsed []any
			if err := json.Unmarshal([]byte(args[2]), &parsed); err != nil {
				return err
			}
			params["args"] = parsed
		}
		resp, err := sendPatch("sketch_call", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var skBatchCmd = &cobra.Command{
	Use:   "sk-batch <varname> <commands_json>",
	Short: "Execute multiple Sketch commands on a v8ui",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		var commands []any
		if err := json.Unmarshal([]byte(args[1]), &commands); err != nil {
			return err
		}
		resp, err := sendPatch("sketch_batch", map[string]any{
			"varname": args[0], "commands": commands,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- JitterObject ---

var jitCreateCmd = &cobra.Command{
	Use:   "jit-create <classname> [args...]",
	Short: "Create a JitterObject (e.g. jit.noise, jit.gl.gridshape)",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{"classname": args[0]}
		if len(args) > 1 {
			params["args"] = args[1:]
		}
		resp, err := sendPatch("jitter_object_create", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var jitCallCmd = &cobra.Command{
	Use:   "jit-call <jitter_id> <method> [args_json]",
	Short: "Call a method on a JitterObject",
	Args:  cobra.RangeArgs(2, 3),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{"jitter_id": args[0], "method": args[1]}
		if len(args) > 2 {
			var parsed []any
			if err := json.Unmarshal([]byte(args[2]), &parsed); err != nil {
				return err
			}
			params["args"] = parsed
		}
		resp, err := sendPatch("jitter_object_call", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var jitDestroyCmd = &cobra.Command{
	Use:   "jit-destroy <jitter_id>",
	Short: "Destroy a JitterObject",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("jitter_object_destroy", map[string]any{"jitter_id": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- JitterMatrix ---

var jmatCreateCmd = &cobra.Command{
	Use:   "jmat-create [name] [planecount] [type] [dim_json]",
	Short: "Create a JitterMatrix",
	Long:  "Create with name: jmat-create mymatrix\nCreate with specs: jmat-create mymatrix 4 char '[320,240]'",
	Args:  cobra.MatchAll(cobra.RangeArgs(0, 4), intArgs(1)),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{}
		if len(args) > 0 {
			params["name"] = args[0]
		}
		if len(args) > 1 {
			params["planecount"] = parseInt(args[1])
		}
		if len(args) > 2 {
			params["type"] = args[2]
		}
		if len(args) > 3 {
			var dim []any
			if err := json.Unmarshal([]byte(args[3]), &dim); err != nil {
				return err
			}
			params["dim"] = dim
		}
		resp, err := sendPatch("jitter_matrix_create", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var jmatCallCmd = &cobra.Command{
	Use:   "jmat-call <matrix_id> <method> [args_json]",
	Short: "Call a method on a JitterMatrix (op, setall, clear, etc)",
	Args:  cobra.RangeArgs(2, 3),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{"matrix_id": args[0], "method": args[1]}
		if len(args) > 2 {
			var parsed []any
			if err := json.Unmarshal([]byte(args[2]), &parsed); err != nil {
				return err
			}
			params["args"] = parsed
		}
		resp, err := sendPatch("jitter_matrix_call", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var jmatDestroyCmd = &cobra.Command{
	Use:   "jmat-destroy <matrix_id>",
	Short: "Destroy a JitterMatrix",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("jitter_matrix_destroy", map[string]any{"matrix_id": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- XMLHttpRequest ---

var xhrCmd = &cobra.Command{
	Use:   "xhr <method> <url> [body]",
	Short: "Make an HTTP request from Max (GET, POST, etc)",
	Args:  cobra.RangeArgs(2, 3),
	RunE: func(cmd *cobra.Command, args []string) error {
		// Create, open, send in one call
		createResp, err := sendPatch("xhr_create", nil)
		if err != nil {
			return err
		}
		result, ok := createResp.Result.(map[string]any)
		if !ok || !createResp.Success {
			return printResponse(createResp)
		}
		xhrID, ok := result["xhr_id"].(string)
		if !ok { // an agent reply without an id panicked here
			return fmt.Errorf("xhr_create: the agent returned no xhr_id: %v", result)
		}

		// Open
		openResp, err := sendPatch("xhr_open", map[string]any{
			"xhr_id": xhrID, "method": strings.ToUpper(args[0]), "url": args[1],
		})
		if err != nil {
			return err
		}
		if !openResp.Success { // sending on a request that did not open reported the send's error, not this one
			return printResponse(openResp)
		}

		// Send
		params := map[string]any{"xhr_id": xhrID}
		if len(args) > 2 {
			params["body"] = args[2]
		}
		resp, err := sendPatch("xhr_send", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- jsthis access ---

var jsthisCallCmd = &cobra.Command{
	Use:   "js-call <varname> <method> [args_json]",
	Short: "Call a method on a JS object's jsthis context",
	Args:  cobra.RangeArgs(2, 3),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{"varname": args[0], "method": args[1]}
		if len(args) > 2 {
			var parsed []any
			if err := json.Unmarshal([]byte(args[2]), &parsed); err != nil {
				return err
			}
			params["args"] = parsed
		}
		resp, err := sendPatch("jsthis_call", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var jsthisGetCmd = &cobra.Command{
	Use:   "js-get <varname> <property>",
	Short: "Get a property from a JS object's jsthis",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("jsthis_get", map[string]any{
			"varname": args[0], "property": args[1],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var jsthisSetCmd = &cobra.Command{
	Use:   "js-set <varname> <property> <value>",
	Short: "Set a property on a JS object's jsthis",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("jsthis_set", map[string]any{
			"varname": args[0], "property": args[1], "value": args[2],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	// MGraphics
	rootCmd.AddCommand(mgCallCmd)
	rootCmd.AddCommand(mgBatchCmd)
	rootCmd.AddCommand(mgRefreshCmd)

	// Sketch
	rootCmd.AddCommand(skCallCmd)
	rootCmd.AddCommand(skBatchCmd)

	// JitterObject
	rootCmd.AddCommand(jitCreateCmd)
	rootCmd.AddCommand(jitCallCmd)
	rootCmd.AddCommand(jitDestroyCmd)

	// JitterMatrix
	rootCmd.AddCommand(jmatCreateCmd)
	rootCmd.AddCommand(jmatCallCmd)
	rootCmd.AddCommand(jmatDestroyCmd)

	// XMLHttpRequest
	rootCmd.AddCommand(xhrCmd)

	// jsthis
	rootCmd.AddCommand(jsthisCallCmd)
	rootCmd.AddCommand(jsthisGetCmd)
	rootCmd.AddCommand(jsthisSetCmd)
}
