// cmd/extended_api.go — CLI commands for extended JS API coverage
package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// --- Maxobj box attributes ---

var getBoxAttrCmd = &cobra.Command{
	Use:     "get-boxattr <varname> <attr>",
	Aliases: []string{"gba"},
	Short:   "Get a box attribute value",
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("getboxattr", map[string]any{
			"varname":   args[0],
			"attr_name": args[1],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var setBoxAttrCmd = &cobra.Command{
	Use:     "set-boxattr <varname> <attr> <value>",
	Aliases: []string{"sba"},
	Short:   "Set a box attribute value",
	Args:    cobra.MinimumNArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		value := strings.Join(args[2:], " ")
		resp, err := sendPatch("setboxattr", map[string]any{
			"varname":    args[0],
			"attr_name":  args[1],
			"attr_value": value,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var getBoxAttrNamesCmd = &cobra.Command{
	Use:     "get-boxattrnames <varname>",
	Aliases: []string{"gban"},
	Short:   "List all box attribute names",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("getboxattrnames", map[string]any{
			"varname": args[0],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Object property access ---

var getObjPropCmd = &cobra.Command{
	Use:     "get-prop <varname> <property>",
	Aliases: []string{"gp"},
	Short:   "Get a Maxobj property (background, hidden, rect, selected, etc)",
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_obj_property", map[string]any{
			"varname":  args[0],
			"property": args[1],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var setObjPropCmd = &cobra.Command{
	Use:     "set-prop <varname> <property> <value>",
	Aliases: []string{"spr"},
	Short:   "Set a Maxobj property (background, ignoreclick, etc)",
	Args:    cobra.MinimumNArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		value := strings.Join(args[2:], " ")
		resp, err := sendPatch("set_obj_property", map[string]any{
			"varname":  args[0],
			"property": args[1],
			"value":    value,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Patcher layer ordering ---

var bringToFrontCmd = &cobra.Command{
	Use:   "bring-front <varname>",
	Short: "Bring object to front of its layer",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("patcher_bringtofront", map[string]any{"varname": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var sendToBackCmd = &cobra.Command{
	Use:   "send-back <varname>",
	Short: "Send object to back of its layer",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("patcher_sendtoback", map[string]any{"varname": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- setvalueof / getvalueof ---

var setValueOfCmd = &cobra.Command{
	Use:   "setval <varname> <value>",
	Short: "Set value using setvalueof() — triggers parameter notifications",
	Long:  "Uses the JS API setvalueof() which properly triggers parameter\nnotifications, automation recording, and pattr storage.",
	Args:  cobra.MatchAll(cobra.ExactArgs(2), floatArgs(1)),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("setvalueof", map[string]any{
			"varname": args[0],
			"value":   parseFloat(args[1]),
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Wind (window) ---

var windInfoCmd = &cobra.Command{
	Use:     "wind",
	Aliases: []string{"wi"},
	Short:   "Show current patcher window info",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("wind_get_all", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var windFrontCmd = &cobra.Command{
	Use:   "wind-front",
	Short: "Bring patcher window to front",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("wind_bringtofront", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var windSetLocCmd = &cobra.Command{
	Use:   "wind-setloc <left> <top> <right> <bottom>",
	Short: "Set patcher window location",
	Args:  cobra.MatchAll(cobra.ExactArgs(4), floatArgs(0, 1, 2, 3)),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("wind_setlocation", map[string]any{
			"left": parseFloat(args[0]), "top": parseFloat(args[1]),
			"right": parseFloat(args[2]), "bottom": parseFloat(args[3]),
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var windSetPropCmd = &cobra.Command{
	Use:   "wind-set <property> <value>",
	Short: "Set a window property (title, visible, dirty, etc)",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("wind_set_property", map[string]any{
			"property": args[0],
			"value":    args[1],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Max singleton ---

var maxInfoCmd = &cobra.Command{
	Use:   "max-info",
	Short: "Show Max environment info (version, OS, paths)",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("max_get_all", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var maxMsgCmd = &cobra.Command{
	Use:   "max-msg <message>",
	Short: "Send a message to the Max application",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		message := strings.Join(args, " ")
		resp, err := sendPatch("max_message", map[string]any{"message": message})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Patcher property access ---

var patcherPropCmd = &cobra.Command{
	Use:   "patch-prop <property>",
	Short: "Get a patcher property (filepath, count, name, locked, wind, etc)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_patcher_property", map[string]any{
			"property": args[0],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Help ---

var helpObjectCmd = &cobra.Command{
	Use:   "help-obj <varname>",
	Short: "Open help patcher for an object",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("help_object", map[string]any{"varname": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Listeners ---

var listenerCreateCmd = &cobra.Command{
	Use:   "listen <varname> [attr_name]",
	Short: "Create a MaxobjListener on an object (optionally on a specific attribute)",
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{"varname": args[0]}
		if len(args) > 1 {
			params["attr_name"] = args[1]
		}
		resp, err := sendPatch("listener_create", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var listenerDestroyCmd = &cobra.Command{
	Use:   "unlisten <listener_id>",
	Short: "Destroy a MaxobjListener",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("listener_destroy", map[string]any{"listener_id": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- ParameterInfoProvider ---

var paramNamesCmd = &cobra.Command{
	Use:   "param-names",
	Short: "List all parameter names in current patcher hierarchy",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("param_info_getnames", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var paramInfoExtCmd = &cobra.Command{
	Use:   "param-detail <param_name>",
	Short: "Get detailed info about a named parameter",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("param_info_getinfo", map[string]any{"param_name": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- PolyBuffer ---

var polybufInfoCmd = &cobra.Command{
	Use:   "polybuf-info <name>",
	Short: "Get polybuffer~ info",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("polybuffer_info", map[string]any{"name": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var polybufDumpCmd = &cobra.Command{
	Use:   "polybuf-dump <name>",
	Short: "Dump all polybuffer~ contents",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("polybuffer_dump", map[string]any{"name": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Dict extended ---

var dictContainsCmd = &cobra.Command{
	Use:   "dict-contains <name> <key>",
	Short: "Check if dict contains a key",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("dict_contains", map[string]any{
			"name": args[0], "key": args[1],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var dictRemoveCmd = &cobra.Command{
	Use:   "dict-remove <name> <key>",
	Short: "Remove a key from dict",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("dict_remove", map[string]any{
			"name": args[0], "key": args[1],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var dictStringifyCmd = &cobra.Command{
	Use:   "dict-json <name>",
	Short: "Get dict contents as JSON string",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("dict_stringify", map[string]any{"name": args[0]})
		if err != nil {
			return err
		}
		if !flagJSON {
			if result, ok := resp.Result.(map[string]any); ok {
				if jsonStr, ok := result["json"].(string); ok {
					fmt.Println(jsonStr)
					return nil
				}
			}
		}
		return printResponse(resp)
	},
}

var dictNamesCmd = &cobra.Command{
	Use:   "dict-names",
	Short: "List all named dicts",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("dict_getnames", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var dictCloneCmd = &cobra.Command{
	Use:   "dict-clone <name> <newname>",
	Short: "Clone a dict",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("dict_clone", map[string]any{
			"name": args[0], "newname": args[1],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	// Maxobj box attrs
	rootCmd.AddCommand(getBoxAttrCmd)
	rootCmd.AddCommand(setBoxAttrCmd)
	rootCmd.AddCommand(getBoxAttrNamesCmd)

	// Object properties
	rootCmd.AddCommand(getObjPropCmd)
	rootCmd.AddCommand(setObjPropCmd)

	// Layer ordering
	rootCmd.AddCommand(bringToFrontCmd)
	rootCmd.AddCommand(sendToBackCmd)

	// setvalueof
	rootCmd.AddCommand(setValueOfCmd)

	// Wind
	rootCmd.AddCommand(windInfoCmd)
	rootCmd.AddCommand(windFrontCmd)
	rootCmd.AddCommand(windSetLocCmd)
	rootCmd.AddCommand(windSetPropCmd)

	// Max singleton
	rootCmd.AddCommand(maxInfoCmd)
	rootCmd.AddCommand(maxMsgCmd)

	// Patcher properties
	rootCmd.AddCommand(patcherPropCmd)

	// Help
	rootCmd.AddCommand(helpObjectCmd)

	// Listeners
	rootCmd.AddCommand(listenerCreateCmd)
	rootCmd.AddCommand(listenerDestroyCmd)

	// Parameter info
	rootCmd.AddCommand(paramNamesCmd)
	rootCmd.AddCommand(paramInfoExtCmd)

	// PolyBuffer
	rootCmd.AddCommand(polybufInfoCmd)
	rootCmd.AddCommand(polybufDumpCmd)

	// Dict extended
	rootCmd.AddCommand(dictContainsCmd)
	rootCmd.AddCommand(dictRemoveCmd)
	rootCmd.AddCommand(dictStringifyCmd)
	rootCmd.AddCommand(dictNamesCmd)
	rootCmd.AddCommand(dictCloneCmd)
}
