package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Cardamien/max9cli/db"
	"github.com/Cardamien/max9cli/format"
	"github.com/spf13/cobra"
)

var (
	guideID   string
	guideType string
)

var guideCmd = &cobra.Command{
	Use:   "guide <query>",
	Short: "Search tutorials and articles",
	Long:  "Search guides (tutorials + articles) by keyword, or fetch a specific guide by --type and --id.",
	Args:  cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			return err
		}
		defer conn.Close()

		// Fetch by ID
		if guideID != "" {
			id, err := strconv.ParseInt(guideID, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid --id: %s", guideID)
			}
			if guideType == "" {
				guideType = "tutorial"
			}
			g, err := db.GetGuideByID(conn, guideType, id)
			if err != nil {
				return err
			}
			switch outputMode() {
			case "json":
				fmt.Println(format.FormatJSON(g))
			case "full":
				fmt.Print(format.FormatGuideFull(*g))
			default:
				fmt.Print(format.FormatGuideBrief(*g))
			}
			return nil
		}

		// Search
		if len(args) == 0 {
			return fmt.Errorf("provide a search query or use --id to fetch a specific guide")
		}
		query := strings.Join(args, " ")
		resp, err := db.SearchGuides(conn, query, flagLimit)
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
	guideCmd.Flags().StringVar(&guideID, "id", "", "guide ID to fetch")
	guideCmd.Flags().StringVar(&guideType, "type", "tutorial", "guide type (tutorial or article)")
	rootCmd.AddCommand(guideCmd)
}
