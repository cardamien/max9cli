// cmd/cpp_reimpl.go
package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

var getHiddenCmd = &cobra.Command{
	Use:   "get-hidden <varname>",
	Short: "Check if object is hidden",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_object_hidden", map[string]any{"varname": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var hideCmd = &cobra.Command{
	Use:   "hide <varname>",
	Short: "Hide an object",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("set_object_hidden", map[string]any{"varname": args[0], "hidden": true})
		if err != nil {
			return err
		}
		if !flagJSON && resp.Success {
			fmt.Printf("hidden: %s\n", args[0])
			return nil
		}
		return printResponse(resp)
	},
}

var unhideCmd = &cobra.Command{
	Use:   "unhide <varname>",
	Short: "Show a hidden object",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("set_object_hidden", map[string]any{"varname": args[0], "hidden": false})
		if err != nil {
			return err
		}
		if !flagJSON && resp.Success {
			fmt.Printf("visible: %s\n", args[0])
			return nil
		}
		return printResponse(resp)
	},
}

var redrawCmd = &cobra.Command{
	Use:   "redraw <varname>",
	Short: "Force object redraw",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("redraw_object", map[string]any{"varname": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var ioInfoCmd = &cobra.Command{
	Use:   "io <varname>",
	Short: "Get inlet/outlet info",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_object_io_info", map[string]any{"varname": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var getValueCmd = &cobra.Command{
	Use:   "val <varname>",
	Short: "Get current value of an object",
	Long:  "Get current value of a UI object (number, flonum, dial, live.*, toggle, etc).\nSignal objects (e.g. peakamp~, cycle~) are not supported — read a downstream number/flonum instead.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_object_value", map[string]any{"varname": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var assignVarnamesCmd = &cobra.Command{
	Use:     "assign-varnames",
	Aliases: []string{"avn"},
	Short:   "Auto-assign varnames to unnamed objects",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("assign_varnames", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var replaceTextCmd = &cobra.Command{
	Use:     "replace-text <varname> <text>",
	Aliases: []string{"rt"},
	Short:   "Change object text (preserving connections)",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		text := strings.Join(args[1:], " ")
		resp, err := sendPatch("recreate_with_args", map[string]any{
			"var_name": args[0], "new_args": text,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var patchlinesCmd = &cobra.Command{
	Use:     "patchlines",
	Aliases: []string{"pl"},
	Short:   "List all patchline connections",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_patchlines", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var getBoxtextCmd = &cobra.Command{
	Use:   "text <varname>",
	Short: "Get object's creation text",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_boxtext", map[string]any{"varname": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var understandsCmd = &cobra.Command{
	Use:     "understands <varname> <message>",
	Aliases: []string{"und"},
	Short:   "Check if object responds to a message",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		msg := strings.Join(args[1:], " ")
		resp, err := sendPatch("understands", map[string]any{
			"varname": args[0], "message": msg,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var sendNamedCmd = &cobra.Command{
	Use:     "send-named <name> <message>",
	Aliases: []string{"snd"},
	Short:   "Send message to a named receiver",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		msg := strings.Join(args[1:], " ")
		resp, err := sendPatch("messnamed", map[string]any{
			"name": args[0], "message": msg,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	rootCmd.AddCommand(getHiddenCmd)
	rootCmd.AddCommand(hideCmd)
	rootCmd.AddCommand(unhideCmd)
	rootCmd.AddCommand(redrawCmd)
	rootCmd.AddCommand(ioInfoCmd)
	rootCmd.AddCommand(getValueCmd)
	rootCmd.AddCommand(assignVarnamesCmd)
	rootCmd.AddCommand(replaceTextCmd)
	rootCmd.AddCommand(patchlinesCmd)
	rootCmd.AddCommand(getBoxtextCmd)
	rootCmd.AddCommand(understandsCmd)
	rootCmd.AddCommand(sendNamedCmd)
}
