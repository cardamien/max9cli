package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/Cardamien/max9cli/db"
	"github.com/Cardamien/max9cli/format"
	"github.com/Cardamien/max9cli/internal"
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
		if emptySearch(resp, "No results found.") {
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

// emptySearch reports a search without results and returns true for one: the note on stderr and, with
// --json, the usual object with an empty list on stdout. Nothing was printed on stdout before, so a JSON
// caller had nothing to parse after a successful search.
func emptySearch(resp *internal.SearchResponse, note string) bool {
	if len(resp.Results) > 0 {
		return false
	}
	fmt.Fprintln(os.Stderr, note)
	if outputMode() == "json" {
		resp.Results = []internal.SearchResult{}
		fmt.Println(format.FormatJSON(resp))
	}
	return true
}
