// cmd/cordcolor.go
package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

var cordColorCmd = &cobra.Command{
	Use:     "cord-color <src> <outlet> <dst> <inlet> <r> <g> <b> [a]",
	Aliases: []string{"cc"},
	Short:   "Colour a patch cord (saved with the patch; needs max9cli.server 0.3.0)",
	Long: "Set the colour of the cord from <src> outlet to <dst> inlet, components 0 to 1 (alpha defaults to 1).\n" +
		"Max 9 saves it as the patchline's \"color\". Done in C by max9cli.server 0.3.0 (the v8 API cannot reach\n" +
		"patchlines); after rebuilding the external, relaunch Max. Cord midpoints are not settable at runtime.",
	Args: cobra.RangeArgs(7, 8),
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err1 := strconv.Atoi(args[1])
		in, err2 := strconv.Atoi(args[3])
		if err1 != nil || err2 != nil {
			return fmt.Errorf("outlet and inlet must be whole numbers")
		}
		rgba := []float64{0, 0, 0, 1}
		for i, a := range args[4:] {
			v, err := strconv.ParseFloat(a, 64)
			if err != nil || v < 0 || v > 1 {
				return fmt.Errorf("colour components are numbers from 0 to 1, got %q", a)
			}
			rgba[i] = v
		}
		resp, err := sendPatch("set_cord_color", map[string]any{
			"src_varname": args[0], "outlet_idx": out, "dst_varname": args[2], "inlet_idx": in, "color": rgba,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() { rootCmd.AddCommand(cordColorCmd) }
