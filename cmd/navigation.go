// cmd/navigation.go
package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

var switchPatcherCmd = &cobra.Command{
	Use:     "switch-patcher <name>",
	Aliases: []string{"sp"},
	Short:   "Switch to a named patcher",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		// "(unnamed)" is Max's own internal window as lp lists it: targeting it sends every edit there.
		if n := strings.TrimSpace(args[0]); n == "" || n == "(unnamed)" || n == "(unsaved)" {
			return fmt.Errorf("refused: %q is not a patcher you can target (lp lists Max's internal window that way); open a file-backed patcher and sp its name", args[0])
		}
		resp, err := sendPatch("switch_to_patcher", map[string]any{"patcher_name": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var enterSubCmd = &cobra.Command{
	Use:     "enter-sub <varname>",
	Aliases: []string{"es"},
	Short:   "Navigate into a subpatcher",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("enter_subpatcher", map[string]any{"var_name": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var exitSubCmd = &cobra.Command{
	Use:     "exit-sub",
	Aliases: []string{"xs"},
	Short:   "Navigate to parent patcher",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("exit_subpatcher", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var enterParentCmd = &cobra.Command{
	Use:     "enter-parent",
	Aliases: []string{"ep"},
	Short:   "Navigate up via parentpatcher",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("enter_parent_patcher", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var listPatchersCmd = &cobra.Command{
	Use:     "list-patchers",
	Aliases: []string{"lp"},
	Short:   "List all open patcher windows",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("list_open_patchers", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var closeDiscard bool

var closePatcherCmd = &cobra.Command{
	Use:     "close-patcher <name>",
	Aliases: []string{"clp"},
	Short:   "Close an open patcher window (refuses unsaved changes unless --discard)",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("close_patcher", map[string]any{"patcher_name": args[0], "discard": closeDiscard})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var getContextCmd = &cobra.Command{
	Use:     "get-context",
	Aliases: []string{"ctx"},
	Short:   "Show current navigation context",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("get_patcher_context", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var navVarname string

var createSubCmd = &cobra.Command{
	Use:   "create-sub <x> <y> <name>", // no alias: "cs" is cord-shape's (cobra ran cord-shape for it anyway)
	Short: "Create a subpatcher",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		x, y, err := parseCoords(args[0], args[1])
		if err != nil {
			return err
		}
		resp, err := sendPatch("create_subpatcher", map[string]any{
			"position": []float64{x, y},
			"name":     args[2],
			"var_name": navVarname,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var ioComment string

var addIOCmd = &cobra.Command{
	Use:     "add-io <x> <y> <type>",
	Aliases: []string{"aio"},
	Short:   "Add inlet/outlet to subpatcher (type: inlet or outlet; signal or message follows the cords)",
	Args:    cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		x, y, err := parseCoords(args[0], args[1])
		if err != nil {
			return err
		}
		resp, err := sendPatch("add_subpatcher_io", map[string]any{
			"position": []float64{x, y},
			"io_type":  args[2],
			"var_name": navVarname,
			"comment":  ioComment,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var agentUnlockCmd = &cobra.Command{
	Use:   "agent-unlock",
	Short: "Temporarily allow edits to protected infrastructure patchers (this session only)",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("agent_unlock", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var agentLockCmd = &cobra.Command{
	Use:   "agent-lock",
	Short: "Re-protect infrastructure patchers after editing",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("agent_lock", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	createSubCmd.Flags().StringVar(&navVarname, "varname", "", "scripting name")
	addIOCmd.Flags().StringVar(&navVarname, "varname", "", "scripting name")
	addIOCmd.Flags().StringVar(&ioComment, "comment", "", "inlet/outlet label")

	rootCmd.AddCommand(switchPatcherCmd)
	rootCmd.AddCommand(enterSubCmd)
	rootCmd.AddCommand(exitSubCmd)
	rootCmd.AddCommand(enterParentCmd)
	rootCmd.AddCommand(listPatchersCmd)
	closePatcherCmd.Flags().BoolVar(&closeDiscard, "discard", false, "Close even with unsaved changes, discarding them")
	rootCmd.AddCommand(closePatcherCmd)
	rootCmd.AddCommand(getContextCmd)
	rootCmd.AddCommand(createSubCmd)
	rootCmd.AddCommand(addIOCmd)
	rootCmd.AddCommand(agentUnlockCmd)
	rootCmd.AddCommand(agentLockCmd)
}
