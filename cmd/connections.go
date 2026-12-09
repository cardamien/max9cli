// cmd/connections.go
package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var connectCmd = &cobra.Command{
	Use:     "connect <src> <outlet> <dst> <inlet>",
	Aliases: []string{"co"},
	Short:   "Wire two objects",
	Args:    cobra.MatchAll(cobra.ExactArgs(4), portArgs(1, 3)),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("connect_objects", map[string]any{
			"src_varname": args[0],
			"outlet_idx":  parseInt(args[1]),
			"dst_varname": args[2],
			"inlet_idx":   parseInt(args[3]),
		})
		if err != nil {
			return err
		}
		if !flagJSON && resp.Success {
			fmt.Printf("%s.%s -> %s.%s\n", args[0], args[1], args[2], args[3])
			return nil
		}
		return printResponse(resp)
	},
}

var disconnectCmd = &cobra.Command{
	Use:     "disconnect <src> <outlet> <dst> <inlet>",
	Aliases: []string{"dc"},
	Short:   "Remove a patchcord",
	Args:    cobra.MatchAll(cobra.ExactArgs(4), portArgs(1, 3)),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("disconnect_objects", map[string]any{
			"src_varname": args[0],
			"outlet_idx":  parseInt(args[1]),
			"dst_varname": args[2],
			"inlet_idx":   parseInt(args[3]),
		})
		if err != nil {
			return err
		}
		if !flagJSON && resp.Success {
			fmt.Printf("%s.%s x %s.%s\n", args[0], args[1], args[2], args[3])
			return nil
		}
		return printResponse(resp)
	},
}

func init() {
	rootCmd.AddCommand(connectCmd)
	rootCmd.AddCommand(disconnectCmd)
}
