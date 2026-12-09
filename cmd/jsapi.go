package cmd

import (
	"errors"
	"fmt"

	"github.com/Cardamien/max9cli/db"
	"github.com/Cardamien/max9cli/format"
	"github.com/spf13/cobra"
)

var jsapiMethodName string

var jsapiCmd = &cobra.Command{
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return requireTable("js_api_classes", "JavaScript API reference")
	},
	Use:   "jsapi <class>",
	Short: "Look up JS API class documentation",
	Long:  "Show methods and properties for a Max JS API class (e.g., Patcher, MaxobjListener).",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			return err
		}
		defer conn.Close()

		className := args[0]

		// Single method lookup
		if jsapiMethodName != "" {
			m, err := db.LookupJSAPIMethod(conn, className, jsapiMethodName)
			if err != nil {
				return err
			}
			switch outputMode() {
			case "json":
				fmt.Println(format.FormatJSON(m))
			default:
				fmt.Printf("%s.%s\n  %s\n  Returns: %s\n", className, m.Signature, m.Description, m.ReturnType)
			}
			return nil
		}

		// Full class
		c, err := db.LookupJSAPIClass(conn, className)
		if errors.Is(err, db.ErrNotFound) {
			return &exitCodeError{code: 1, msg: "[not found] " + className}
		} else if err != nil {
			return err
		}
		switch outputMode() {
		case "json":
			fmt.Println(format.FormatJSON(c))
		default:
			fmt.Print(format.FormatJSAPIBrief(*c))
		}
		return nil
	},
}

var jsapiListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all JS API classes",
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			return err
		}
		defer conn.Close()

		items, err := db.ListJSAPIClasses(conn)
		if err != nil {
			return err
		}
		switch outputMode() {
		case "json":
			fmt.Println(format.FormatJSON(items))
		default:
			fmt.Print(format.FormatJSAPIList(items))
		}
		return nil
	},
}

func init() {
	jsapiCmd.Flags().StringVar(&jsapiMethodName, "method", "", "look up a specific method")
	jsapiCmd.AddCommand(jsapiListCmd)
	rootCmd.AddCommand(jsapiCmd)
}
