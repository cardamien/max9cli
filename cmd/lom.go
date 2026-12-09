package cmd

import (
	"errors"
	"fmt"

	"github.com/Cardamien/max9cli/db"
	"github.com/Cardamien/max9cli/format"
	"github.com/spf13/cobra"
)

var lomCmd = &cobra.Command{
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return requireTable("lom_classes", "Live Object Model reference")
	},
	Use:   "lom <class>",
	Short: "Look up Live Object Model class",
	Long:  "Show properties and functions for a LOM class (e.g., Song, Track, ClipSlot).",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			return err
		}
		defer conn.Close()

		className := args[0]
		c, err := db.LookupLOMClass(conn, className)
		if errors.Is(err, db.ErrNotFound) {
			return &exitCodeError{code: 1, msg: "[not found] " + className}
		} else if err != nil {
			return err
		}
		switch outputMode() {
		case "json":
			fmt.Println(format.FormatJSON(c))
		default:
			fmt.Print(format.FormatLOMBrief(*c))
		}
		return nil
	},
}

var lomListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all LOM classes",
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			return err
		}
		defer conn.Close()

		classes, err := db.ListLOMClasses(conn)
		if err != nil {
			return err
		}
		switch outputMode() {
		case "json":
			fmt.Println(format.FormatJSON(classes))
		default:
			fmt.Print(format.FormatLOMList(classes))
		}
		return nil
	},
}

var lomTreeCmd = &cobra.Command{
	Use:   "tree",
	Short: "Show LOM class hierarchy",
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			return err
		}
		defer conn.Close()

		tree, err := db.LOMTree(conn)
		if err != nil {
			return err
		}
		switch outputMode() {
		case "json":
			fmt.Println(format.FormatJSON(tree))
		default:
			fmt.Print(format.FormatLOMTree(tree))
		}
		return nil
	},
}

func init() {
	lomCmd.AddCommand(lomListCmd)
	lomCmd.AddCommand(lomTreeCmd)
	rootCmd.AddCommand(lomCmd)
}
