// cmd/raw.go
package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

// raw sends any agent action with JSON params. 39 agent actions had no CLI command (smoke test,
// 2026-11-27: getvalueof, wind_get_property, dict_replace, snapshot_add, param_listener_create, ...);
// raw reaches every one, with the same target checks, refusal handling and console check as the
// named commands.
var rawCmd = &cobra.Command{
	Use:   "raw <action> ['<json params>']",
	Short: "Send any agent action with JSON params (for actions without a named command)",
	Long: "Send one agent action as-is, e.g.\n" +
		"  max9cli raw getvalueof '{\"varname\": \"Out\"}'\n" +
		"  max9cli raw dict_replace '{\"name\": \"d\", \"key\": \"a::b\", \"value\": 3}'\n" +
		"Parameter names are the agent's (agent/dispatcher.js, the action's case). The answer is printed like any\n" +
		"command's; a changing action gets the console check.",
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{}
		if len(args) == 2 && args[1] != "" {
			if err := json.Unmarshal([]byte(args[1]), &params); err != nil {
				return fmt.Errorf("params must be a JSON object: %v", err)
			}
		}
		resp, err := sendPatch(args[0], params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	rootCmd.AddCommand(rawCmd)
}
