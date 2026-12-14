// cmd/dictcmd.go
package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

var dictCmd = &cobra.Command{
	Use:   "dict",
	Short: "Dictionary operations",
}

var dictGetCmd = &cobra.Command{
	Use:   "get <name> <key>",
	Short: "Read a dict key",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("dict_get", map[string]any{"name": args[0], "key": args[1]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var dictSetCmd = &cobra.Command{
	Use:   "set <name> <key> <value>",
	Short: "Write a dict key",
	Args:  cobra.MinimumNArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		value := strings.Join(args[2:], " ")
		resp, err := sendPatch("dict_set", map[string]any{
			"name": args[0], "key": args[1], "value": value,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var dictKeysCmd = &cobra.Command{
	Use:   "keys <name>",
	Short: "List dict keys",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("dict_keys", map[string]any{"name": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var dictExportCmd = &cobra.Command{
	Use:   "export <name>",
	Short: "Print the dict's contents as JSON (redirect to a file; dict import --file reads it back)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("dict_export", map[string]any{"name": args[0]})
		if err != nil {
			return err
		}
		if flagJSON || !resp.Success {
			return printResponse(resp)
		}
		// The agent returns {name, data: <stringified dict>}: print only the data, so the output
		// is the JSON that dict import reads (it used to print the formatted response).
		res, _ := resp.Result.(map[string]any)
		data, ok := res["data"].(string)
		if !ok {
			return fmt.Errorf("dict export: no data in the agent's reply")
		}
		fmt.Println(data)
		return nil
	},
}

var dictImportCmd = &cobra.Command{
	Use:   "import <name>",
	Short: "Load JSON into dict",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		file, _ := cmd.Flags().GetString("file")
		if file == "" {
			return fmt.Errorf("provide --file")
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		var parsed any
		if err := json.Unmarshal(data, &parsed); err != nil {
			return fmt.Errorf("invalid JSON: %w", err)
		}
		resp, err := sendPatch("dict_import", map[string]any{"name": args[0], "data": parsed})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var dictClearCmd = &cobra.Command{
	Use:   "clear <name>",
	Short: "Clear all dict entries",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("dict_clear", map[string]any{"name": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	dictImportCmd.Flags().String("file", "", "JSON file to import")

	dictCmd.AddCommand(dictGetCmd)
	dictCmd.AddCommand(dictSetCmd)
	dictCmd.AddCommand(dictKeysCmd)
	dictCmd.AddCommand(dictExportCmd)
	dictCmd.AddCommand(dictImportCmd)
	dictCmd.AddCommand(dictClearCmd)
	rootCmd.AddCommand(dictCmd)
}
