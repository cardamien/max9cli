// cmd/cordshape.go
package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

var cordShapeCmd = &cobra.Command{
	Use:     "cord-shape <lineup|route|clear|points> [<src> <outlet> <dst> <inlet> [x y ...]]",
	Aliases: []string{"cs"},
	Short:   "Align, route or clear patch cord segments (Arrange menu, per cord)",
	Long: "Shape the cord from <src> outlet to <dst> inlet, or every cord of the target patcher when no cord is named.\n" +
		"  lineup  Align Connections: straight horizontal and vertical segments (Arrange > Align Connections, Cmd-Opt-Y)\n" +
		"  route   Route Patch Cords: segments that go around boxes (Arrange > Route Patch Cords, Cmd-Shift-Y)\n" +
		"  clear   remove every segment (Arrange > Remove All Segments)\n" +
		"  points  set the segments by hand: x y pairs in patch coordinates, after the four cord arguments\n" +
		"Sent as \"script sendpatchline\" to the patcher, so it needs no external and no window focus. Objects keep\n" +
		"their positions. Auto Align (Cmd-Y) moves boxes and is not reachable this way: use move-object or the\n" +
		"organize-patch skill. Cords whose boxes have no scripting name are skipped (run assign-varnames first).",
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mode := args[0]
		payload := map[string]any{"mode": mode}
		rest := args[1:]
		if len(rest) > 0 {
			if len(rest) < 4 {
				return fmt.Errorf("name a cord with <src> <outlet> <dst> <inlet>, or none for every cord")
			}
			out, err1 := strconv.Atoi(rest[1])
			in, err2 := strconv.Atoi(rest[3])
			if err1 != nil || err2 != nil {
				return fmt.Errorf("outlet and inlet must be whole numbers")
			}
			payload["src_varname"], payload["outlet_idx"] = rest[0], out
			payload["dst_varname"], payload["inlet_idx"] = rest[2], in
			var pts []float64
			for _, a := range rest[4:] {
				v, err := strconv.ParseFloat(a, 64)
				if err != nil {
					return fmt.Errorf("points are numbers, got %q", a)
				}
				pts = append(pts, v)
			}
			if mode == "points" {
				payload["points"] = pts
			} else if len(pts) > 0 {
				return fmt.Errorf("only points takes coordinates")
			}
		} else if mode == "points" {
			return fmt.Errorf("points needs a named cord")
		}
		resp, err := sendPatch("set_cord_shape", payload)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() { rootCmd.AddCommand(cordShapeCmd) }
