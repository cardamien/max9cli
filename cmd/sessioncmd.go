// cmd/sessioncmd.go
package cmd

import (
	"fmt"
	"os"

	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

var sessionCmd = &cobra.Command{
	Use:   "session",
	Short: "Manage session ID",
}

var sessionNewCmd = &cobra.Command{
	Use:   "new",
	Short: "Generate a new session ID",
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := transport.NewSessionID("")
		if err != nil {
			return fmt.Errorf("no new session: %v", err)
		}
		fmt.Println(id)
		if active, source := transport.ResolveSessionID(flagSession, ""); source != "file" {
			fmt.Fprintf(os.Stderr, "note: wrote the shared session file, but %s is active (%s) and takes precedence\n", source, active)
		}
		return nil
	},
}

var sessionShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show current session ID (source on stderr)",
	RunE: func(cmd *cobra.Command, args []string) error {
		id, source, err := transport.ResolveSessionIDStrict(flagSession, "")
		if err != nil {
			return fmt.Errorf("no stored session: %v", err)
		}
		fmt.Println(id)
		fmt.Fprintf(os.Stderr, "source: %s\n", source)
		return nil
	},
}

var sessionListCmd = &cobra.Command{
	Use:   "list",
	Short: "List active sessions",
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("session_list", nil)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var sessionDestroyCmd = &cobra.Command{
	Use:   "destroy <session_id>",
	Short: "Remove a session",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("session_destroy", map[string]any{
			"session_id": args[0],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	sessionCmd.AddCommand(sessionNewCmd)
	sessionCmd.AddCommand(sessionShowCmd)
	sessionCmd.AddCommand(sessionListCmd)
	sessionCmd.AddCommand(sessionDestroyCmd)
	rootCmd.AddCommand(sessionCmd)
}
