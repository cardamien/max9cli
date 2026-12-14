// cmd/buffercmd.go
package cmd

import (
	"github.com/spf13/cobra"
)

var bufCmd = &cobra.Command{
	Use:   "buf",
	Short: "Buffer operations",
}

var bufInfoCmd = &cobra.Command{
	Use:   "info <name>",
	Short: "Get buffer metadata",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("buffer_info", map[string]any{"name": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var bufPeekCmd = &cobra.Command{
	Use:   "peek <name> <channel> <frame>",
	Short: "Read a sample value",
	Args:  cobra.MatchAll(cobra.ExactArgs(3), intArgs(1, 2)),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("buffer_peek", map[string]any{
			"name": args[0], "channel": parseInt(args[1]), "frame": parseInt(args[2]),
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var bufPokeCmd = &cobra.Command{
	Use:   "poke <name> <channel> <frame> <value>",
	Short: "Write a sample value",
	Args:  cobra.MatchAll(cobra.ExactArgs(4), intArgs(1, 2), floatArgs(3)),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("buffer_poke", map[string]any{
			"name": args[0], "channel": parseInt(args[1]),
			"frame": parseInt(args[2]), "value": parseFloat(args[3]),
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	bufCmd.AddCommand(bufInfoCmd)
	bufCmd.AddCommand(bufPeekCmd)
	bufCmd.AddCommand(bufPokeCmd)
	rootCmd.AddCommand(bufCmd)
}
