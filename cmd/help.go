package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Cardamien/max9cli/db"
	"github.com/Cardamien/max9cli/format"
	"github.com/Cardamien/max9cli/internal"
	"github.com/spf13/cobra"
)

var helpCmd = &cobra.Command{
	Use:   "help <object> [tab] | help <command>",
	Short: "Show help patch content for a Max object, or help for a max9cli command",
	Long: `Displays a Max object's help patch tabs from the knowledge database. Give a tab name to see that
tab's comments, or --full to see every tab's comments.

When the name is not a Max object in the database but is a max9cli command (help apply,
help patch save), prints that command's help instead.`,
	Args: cobra.RangeArgs(0, 3),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return rootCmd.Help()
		}
		if len(args) == 3 { // only a command path can have three words (help patch save-voice ...)
			if c := cliCommand(args); c != nil {
				c.SetOut(os.Stdout)
				return c.Help()
			}
		}
		return runHelp(os.Stdout, args)
	},
}

func runHelp(w io.Writer, args []string) error {
	conn, dbErr := db.OpenDB(db.ResolveDBPath(flagDB))
	if dbErr != nil {
		if c := cliCommand(args); c != nil {
			c.SetOut(w)
			return c.Help()
		}
		return dbErr
	}
	defer conn.Close()

	objectName := args[0]
	var result *internal.HelpResult
	var err error
	switch {
	case len(args) == 2:
		result, err = db.LookupHelpTab(conn, objectName, args[1])
	case flagFull:
		result, err = db.LookupHelpFull(conn, objectName)
	default:
		result, err = db.LookupHelp(conn, objectName)
	}
	if err != nil {
		return err
	}
	if result == nil {
		if c := cliCommand(args); c != nil {
			c.SetOut(w)
			return c.Help()
		}
		return &exitCodeError{code: 1, msg: fmt.Sprintf("[not found] No help for %s (neither a Max object in the database nor a max9cli command)", objectName)}
	}
	switch {
	case outputMode() == "json":
		fmt.Fprintln(w, format.FormatJSON(result))
	case len(args) == 2 || flagFull:
		fmt.Fprint(w, format.FormatHelpFull(*result))
	default:
		fmt.Fprint(w, format.FormatHelpBrief(*result))
	}
	return nil
}

// cliCommand returns the max9cli command that args name exactly (help apply, help patch save), or nil.
func cliCommand(args []string) *cobra.Command {
	c, rest, err := rootCmd.Find(args)
	if err != nil || c == nil || c == rootCmd || c.Name() == "help" || len(rest) > 0 {
		return nil
	}
	return c
}

var helpSearchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Search help patch comments",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			return err
		}
		defer conn.Close()

		query := strings.Join(args, " ")
		resp, err := db.SearchHelp(conn, query, flagLimit)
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
	helpCmd.AddCommand(helpSearchCmd)
	rootCmd.SetHelpCommand(helpCmd) // replaces Cobra's own help, which was listed twice
}
