// cmd/properties.go
package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

var setAttrCmd = &cobra.Command{
	Use:     "set-attr <varname> <attr> <value>",
	Aliases: []string{"sa"},
	Short:   "Set an object attribute",
	Args:    cobra.MinimumNArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		value := strings.Join(args[2:], " ")
		resp, err := sendPatch("set_object_attribute", map[string]any{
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

var getAttrsCmd = &cobra.Command{
	Use:     "get-attrs <varname> [attr]",
	Aliases: []string{"ga"},
	Short:   "Get all object attributes, or one",
	Args:    cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_object_attributes", map[string]any{
			"var_name": args[0],
		})
		if err != nil {
			return err
		}
		if len(args) == 2 && resp.Success {
			m, _ := resp.Result.(map[string]any)
			v, ok := m[args[1]]
			if !ok {
				return fmt.Errorf("%s has no attribute %q (run ga %s for the list)", args[0], args[1], args[0])
			}
			resp.Result = map[string]any{args[1]: v}
		}
		return printResponse(resp)
	},
}

var setMessageCmd = &cobra.Command{
	Use:     "set-message <varname> <text>",
	Aliases: []string{"sm"},
	Short:   "Set message box text",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		text := strings.Join(args[1:], " ")
		resp, err := sendPatch("set_message_text", map[string]any{
			"varname":  args[0],
			"new_text": text,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var sendMessageCmd = &cobra.Command{
	Use:     "send-message <varname> <message> [args...]",
	Aliases: []string{"msg"},
	Short:   "Send a message to an object (inlet 0, or --inlet N)",
	Long: "Send a message to an object's inlet 0. Message is split into selector + typed args.\n" +
		"--inlet N reaches another inlet: the agent cords a temporary message box to that inlet, sends through it and\n" +
		"removes it, leaving the patch's dirty state as it was.",
	Args: cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		message := strings.Join(args[1:], " ")
		params := map[string]any{"varname": args[0], "message": message}
		if n, _ := cmd.Flags().GetInt("inlet"); n > 0 {
			params["inlet"] = n
		}
		resp, err := sendPatch("send_message_to_object", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var sendBangCmd = &cobra.Command{
	Use:     "send-bang <varname>",
	Aliases: []string{"bang"},
	Short:   "Send bang to an object",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("send_bang_to_object", map[string]any{
			"varname": args[0],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var setNumberCmd = &cobra.Command{
	Use:     "set-number <varname> <value>",
	Aliases: []string{"num"},
	Short:   "Set number/dial value",
	Args:    cobra.MatchAll(cobra.ExactArgs(2), floatArgs(1)),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("set_number", map[string]any{
			"varname": args[0],
			"num":     parseFloat(args[1]),
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	rootCmd.AddCommand(setAttrCmd)
	rootCmd.AddCommand(getAttrsCmd)
	rootCmd.AddCommand(setMessageCmd)
	sendMessageCmd.Flags().Int("inlet", 0, "inlet to send to (0 = left)")
	rootCmd.AddCommand(sendMessageCmd)
	rootCmd.AddCommand(sendBangCmd)
	rootCmd.AddCommand(setNumberCmd)
}
