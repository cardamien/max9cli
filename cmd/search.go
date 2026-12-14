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
		return printSearch(resp, "No results found.")
	},
}

func init() {
	rootCmd.AddCommand(searchCmd)
}

// printSearch prints the results of every search command (F-30). Without results it prints note on stderr
// and, with --json, the usual object with an empty list on stdout. Nothing was printed on stdout before, so
// a JSON caller had nothing to parse after a successful search.
func printSearch(resp *internal.SearchResponse, note string) error {
	if len(resp.Results) == 0 {
		fmt.Fprintln(os.Stderr, note)
		if outputMode() != "json" {
			return nil
		}
		resp.Results = []internal.SearchResult{}
	}
	if outputMode() == "json" {
		fmt.Println(format.FormatJSON(resp))
	} else {
		fmt.Print(format.FormatSearchResponse(*resp))
	}
	return nil
}
