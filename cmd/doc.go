package cmd

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/Cardamien/max9cli/db"
	"github.com/Cardamien/max9cli/format"
	"github.com/spf13/cobra"
)

var (
	docModule   string
	docSection  string
	docPrefix   string
	docCategory string
	docRNBO     bool
)

var docCmd = &cobra.Command{
	Use:   "doc <name> [name...]",
	Short: "Look up Max object reference",
	Long: "Look up one or more Max/MSP objects by exact name. Use --module to disambiguate (e.g., delay exists in max and gen-dsp).\n" +
		"Default output: inlets, outlets, arguments (type, units, optional, default, description), attributes and methods, one line each.\n" +
		"--brief: inlets, outlets and arguments only. --full: adds attribute and method descriptions, enum values, web text. RNBO entries are hidden unless --rnbo.",
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			return err
		}
		defer conn.Close()

		if docSection != "" && !slices.Contains(format.ObjectSections, docSection) {
			return fmt.Errorf("invalid argument %q for --section: use one of %s", docSection, strings.Join(format.ObjectSections, ", "))
		}
		anyFound := false
		var jsonObjs []any // --json: one object prints as itself, several as one JSON array
		for i, name := range args {
			if i > 0 && !flagJSON {
				fmt.Println()
			}
			results, err := db.LookupObject(conn, name, docModule)
			if err != nil {
				return err
			}
			// RNBO rows describe the RNBO object set, not Max objects: hide them
			// unless asked for (--rnbo, or --module rnbo / rnbo-max).
			var hidden []string
			if !docRNBO && docModule == "" {
				results, hidden = db.SplitRNBO(results)
			}
			if len(results) == 0 && len(hidden) > 0 {
				fmt.Fprintf(os.Stderr, "[rnbo only] %s exists only as an RNBO object (%s); pass --rnbo to show it\n", name, strings.Join(hidden, ", "))
				continue
			}
			if len(hidden) > 0 && outputMode() != "json" {
				fmt.Fprintf(os.Stderr, "[also in %s] %s: pass --rnbo to show\n", strings.Join(hidden, ", "), name)
			}
			if len(results) == 0 {
				suggestions, _ := db.FuzzySuggest(conn, name, 5)
				if len(suggestions) > 0 {
					fmt.Fprintf(os.Stderr, "[not found] %s — similar: %s\n", name, strings.Join(suggestions, ", "))
				} else {
					fmt.Fprintf(os.Stderr, "[not found] %s\n", name)
				}
				continue
			}
			anyFound = true
			for j, obj := range results {
				if j > 0 && !flagJSON {
					fmt.Println()
				}
				switch {
				case flagJSON:
					jsonObjs = append(jsonObjs, format.ScrubObject(obj))
				case docSection != "":
					fmt.Print(format.FormatObjectSection(obj, docSection))
				case flagFull:
					fmt.Print(format.FormatObjectFull(obj))
				case flagBrief:
					fmt.Print(format.FormatObjectBrief(obj))
				default:
					fmt.Print(format.FormatObjectStandard(obj))
				}
			}
		}
		switch {
		case len(jsonObjs) == 1:
			fmt.Println(format.FormatJSON(jsonObjs[0]))
		case len(jsonObjs) > 1:
			fmt.Println(format.FormatJSON(jsonObjs))
		}
		if !anyFound {
			return &exitCodeError{code: 1, msg: "no object found"}
		}
		return nil
	},
}

var docSearchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Search objects by keyword",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			return err
		}
		defer conn.Close()

		query := strings.Join(args, " ")
		resp, err := db.SearchObjects(conn, query, flagLimit)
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

var docListCmd = &cobra.Command{
	Use:   "list",
	Short: "List objects by module, prefix, or category",
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			return err
		}
		defer conn.Close()

		resp, err := db.ListObjects(conn, docModule, docPrefix, docCategory, flagLimit)
		if err != nil {
			return err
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
	docCmd.Flags().StringVar(&docModule, "module", "", "filter by module (max, msp, jit, gen-dsp, etc.)")
	docCmd.Flags().StringVar(&docSection, "section", "", "show specific section (inlets,outlets,attributes,methods,arguments,seealso)")
	docCmd.Flags().BoolVar(&docRNBO, "rnbo", false, "also show RNBO entries (hidden by default)")

	docListCmd.Flags().StringVar(&docModule, "module", "", "filter by module")
	docListCmd.Flags().StringVar(&docPrefix, "prefix", "", "filter by name prefix (e.g., live.)")
	docListCmd.Flags().StringVar(&docCategory, "category", "", "filter by category")

	docCmd.AddCommand(docSearchCmd)
	docCmd.AddCommand(docListCmd)
	rootCmd.AddCommand(docCmd)
}
