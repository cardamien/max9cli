package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/Cardamien/max9cli/db"
	"github.com/Cardamien/max9cli/format"
	"github.com/spf13/cobra"
)

var searchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Search across all content types (objects, tutorials, articles)",
	Long:  "Unified full-text search across objects, tutorials, and articles.",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			return err
		}
		defer conn.Close()

		query := strings.Join(args, " ")
		resp, err := db.UnifiedSearch(conn, query, flagLimit)
		if err != nil {
			return err
		}
		if len(resp.Results) == 0 {
			fmt.Fprintln(os.Stderr, "No results found.")
			return nil
		}
		switch outputMode() {
		case "json":
			fmt.Println(format.FormatJSON(resp))
		default:
			fmt.Print(format.FormatSearchResponse(*resp))
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(searchCmd)
}
