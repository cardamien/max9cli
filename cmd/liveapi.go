// cmd/liveapi.go
package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

var lapiCmd = &cobra.Command{
	Use:   "lapi",
	Short: "Live Object Model access",
}

var lapiGetCmd = &cobra.Command{
	Use:   "get <path...> <property>",
	Short: "Read a LOM property",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := strings.Join(args[:len(args)-1], " ")
		prop := args[len(args)-1]
		resp, err := sendPatch("lapi_get", map[string]any{"path": path, "property": prop})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var lapiGetStringCmd = &cobra.Command{
	Use:   "getstring <path...> <property>",
	Short: "Read a LOM property as string",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := strings.Join(args[:len(args)-1], " ")
		prop := args[len(args)-1]
		resp, err := sendPatch("lapi_getstring", map[string]any{"path": path, "property": prop})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var lapiSetCmd = &cobra.Command{
	Use:   "set <path...> <property> <value>",
	Short: "Write a LOM property",
	Args:  cobra.MinimumNArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		value := args[len(args)-1]
		prop := args[len(args)-2]
		path := strings.Join(args[:len(args)-2], " ")
		resp, err := sendPatch("lapi_set", map[string]any{"path": path, "property": prop, "value": value})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var lapiCallCmd = &cobra.Command{
	Use:   "call <path...> <function> | <path...> -- <function> [args...]",
	Short: "Call a LOM function",
	Long: "Call a LOM function. Without --, the last word is the function. Use -- to separate the path from the\n" +
		"function and its arguments.\nExamples: max9cli lapi call live_set start_playing\n" +
		"          max9cli lapi call live_set tracks 0 -- get_value 5",
	Args: cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		// Heuristic: last arg that doesn't look like a number/path component is the function
		// For simplicity: second-to-last is function, rest before is path, rest after is args
		// But most calls are: path func [args...]
		// Use --func flag for disambiguation
		funcName, _ := cmd.Flags().GetString("func")
		var path string
		var callArgs []any

		// Words after -- were read as path words before: the documented separator did nothing.
		pos, after := args, []string(nil)
		if dash := cmd.ArgsLenAtDash(); dash >= 0 {
			pos, after = args[:dash], args[dash:]
		}
		switch {
		case funcName != "":
			path = strings.Join(pos, " ")
		case after != nil:
			if len(after) == 0 {
				return fmt.Errorf("invalid argument: no function after --")
			}
			path, funcName, after = strings.Join(pos, " "), after[0], after[1:]
		default:
			// Everything except the last word is the path, the last word is the function name
			funcName = pos[len(pos)-1]
			path = strings.Join(pos[:len(pos)-1], " ")
		}
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("invalid argument: no LOM path before the function %q", funcName)
		}
		for _, a := range after {
			callArgs = append(callArgs, a)
		}

		funcArgs, _ := cmd.Flags().GetStringArray("arg")
		for _, a := range funcArgs {
			callArgs = append(callArgs, a)
		}

		params := map[string]any{"path": path, "function": funcName}
		if len(callArgs) > 0 {
			params["args"] = callArgs
		}
		resp, err := sendPatch("lapi_call", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var lapiGetCountCmd = &cobra.Command{
	Use:   "getcount <path...> <child_type>",
	Short: "Count children of a type",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		childType := args[len(args)-1]
		path := strings.Join(args[:len(args)-1], " ")
		resp, err := sendPatch("lapi_getcount", map[string]any{"path": path, "child_type": childType})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var lapiChildrenCmd = &cobra.Command{
	Use:   "children <path...>",
	Short: "List child types of a LOM object",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := strings.Join(args, " ")
		resp, err := sendPatch("lapi_children", map[string]any{"path": path})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var lapiInfoCmd = &cobra.Command{
	Use:   "info <path...>",
	Short: "Introspect a LOM object",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := strings.Join(args, " ")
		resp, err := sendPatch("lapi_info", map[string]any{"path": path})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var lapiNavigateCmd = &cobra.Command{
	Use:   "navigate <path...>",
	Short: "Navigate LOM tree and show metadata",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := strings.Join(args, " ")
		resp, err := sendPatch("lapi_navigate", map[string]any{"path": path})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var paramsCmd = &cobra.Command{
	Use:   "params [device_path]",
	Short: "List all parameters of a device",
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{}
		if len(args) > 0 {
			params["device_path"] = strings.Join(args, " ")
		}
		resp, err := sendPatch("param_info", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	lapiCallCmd.Flags().String("func", "", "function name (if path is ambiguous)")
	lapiCallCmd.Flags().StringArray("arg", nil, "function argument (repeatable)")

	lapiCmd.AddCommand(lapiGetCmd)
	lapiCmd.AddCommand(lapiGetStringCmd)
	lapiCmd.AddCommand(lapiSetCmd)
	lapiCmd.AddCommand(lapiCallCmd)
	lapiCmd.AddCommand(lapiGetCountCmd)
	lapiCmd.AddCommand(lapiChildrenCmd)
	lapiCmd.AddCommand(lapiInfoCmd)
	lapiCmd.AddCommand(lapiNavigateCmd)
	rootCmd.AddCommand(lapiCmd)
	rootCmd.AddCommand(paramsCmd)
}
