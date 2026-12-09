// cmd/full_api.go — CLI commands for 100% JS API coverage (File, Folder, SQLite, Task, Global)
package cmd

import (
	"strings"

	"github.com/spf13/cobra"
)

// --- File ---

var fileOpenCmd = &cobra.Command{
	Use:   "file-open <filename> [access]",
	Short: "Open a file (access: read, write, readwrite)",
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{"filename": args[0]}
		if len(args) > 1 {
			params["access"] = args[1]
		}
		resp, err := sendPatch("file_open", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var fileCloseCmd = &cobra.Command{
	Use:   "file-close <file_id>",
	Short: "Close an open file",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("file_close", map[string]any{"file_id": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var fileReadLineCmd = &cobra.Command{
	Use:   "file-readline <file_id>",
	Short: "Read a line from an open file",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("file_readline", map[string]any{"file_id": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var fileWriteLineCmd = &cobra.Command{
	Use:   "file-writeline <file_id> <text>",
	Short: "Write a line to an open file",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		line := strings.Join(args[1:], " ")
		resp, err := sendPatch("file_writeline", map[string]any{
			"file_id": args[0], "line": line,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var fileReadStringCmd = &cobra.Command{
	Use:   "file-readstring <file_id> <count>",
	Short: "Read count characters from an open file",
	Args:  cobra.MatchAll(cobra.ExactArgs(2), intArgs(1)),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("file_readstring", map[string]any{
			"file_id": args[0], "count": parseInt(args[1]),
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var fileWriteStringCmd = &cobra.Command{
	Use:   "file-writestring <file_id> <text>",
	Short: "Write a string to an open file",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		str := strings.Join(args[1:], " ")
		resp, err := sendPatch("file_writestring", map[string]any{
			"file_id": args[0], "str": str,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var filePropCmd = &cobra.Command{
	Use:   "file-prop <file_id> <property>",
	Short: "Get a file property (eof, position, filename, filetype, etc)",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("file_get_property", map[string]any{
			"file_id": args[0], "property": args[1],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Folder ---

var folderOpenCmd = &cobra.Command{
	Use:   "folder-open <pathname>",
	Short: "Open a folder for iteration",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("folder_open", map[string]any{"pathname": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var folderNextCmd = &cobra.Command{
	Use:   "folder-next <folder_id>",
	Short: "Get next file in folder",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("folder_next", map[string]any{"folder_id": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var folderCloseCmd = &cobra.Command{
	Use:   "folder-close <folder_id>",
	Short: "Close an open folder",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("folder_close", map[string]any{"folder_id": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- SQLite ---

var sqliteOpenCmd = &cobra.Command{
	Use:   "sqlite-open <filename>",
	Short: "Open a SQLite database from Max",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("sqlite_open", map[string]any{"filename": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var sqliteCloseCmd = &cobra.Command{
	Use:   "sqlite-close <db_id>",
	Short: "Close a SQLite database",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("sqlite_close", map[string]any{"db_id": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var sqliteExecCmd = &cobra.Command{
	Use:   "sqlite-exec <db_id> <sql>",
	Short: "Execute SQL on an open database",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		sql := strings.Join(args[1:], " ")
		resp, err := sendPatch("sqlite_exec", map[string]any{
			"db_id": args[0], "sql": sql,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Task ---

var taskCreateCmd = &cobra.Command{
	Use:   "task-create <js_function_body> [interval_ms]",
	Short: "Create a scheduled Task from a JS function body",
	Long:  "Creates a Task object from inline JavaScript. The function body runs in the v8 context.\nExample: max9cli task-create 'post(\"hello\")' 1000",
	Args:  cobra.MatchAll(cobra.RangeArgs(1, 2), floatArgs(1)),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{"fn_body": args[0]}
		if len(args) > 1 {
			params["interval"] = parseFloat(args[1])
		}
		resp, err := sendPatch("task_create", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var taskRepeatCmd = &cobra.Command{
	Use:   "task-repeat <task_id> [interval_ms] [count]",
	Short: "Start a repeating task",
	Args:  cobra.MatchAll(cobra.RangeArgs(1, 3), floatArgs(1), intArgs(2)),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{"task_id": args[0]}
		if len(args) > 1 {
			params["interval"] = parseFloat(args[1])
		}
		if len(args) > 2 {
			params["repeat_count"] = parseInt(args[2])
		}
		resp, err := sendPatch("task_repeat", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var taskCancelCmd = &cobra.Command{
	Use:   "task-cancel <task_id>",
	Short: "Cancel a running task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("task_cancel", map[string]any{"task_id": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var taskDestroyCmd = &cobra.Command{
	Use:   "task-destroy <task_id>",
	Short: "Destroy a task (cancel + free)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("task_destroy", map[string]any{"task_id": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Global shared data ---

var globalSetCmd = &cobra.Command{
	Use:   "global-set <name> <key> <value>",
	Short: "Set a value in a Global shared data object",
	Args:  cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("global_set", map[string]any{
			"name": args[0], "key": args[1], "value": args[2],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var globalGetCmd = &cobra.Command{
	Use:   "global-get <name> <key>",
	Short: "Get a value from a Global shared data object",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("global_get", map[string]any{
			"name": args[0], "key": args[1],
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- LiveAPI extended ---

var lapiPropsCmd = &cobra.Command{
	Use:   "lapi-props <path>",
	Short: "Get all LiveAPI properties for a path",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("lapi_get_all_properties", map[string]any{"path": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

// --- Buffer extended ---

var bufCreateCmd = &cobra.Command{
	Use:   "buf-create <name> [duration_samps] [channels]",
	Short: "Create a buffer~",
	Args:  cobra.MatchAll(cobra.RangeArgs(1, 3), intArgs(1, 2)),
	RunE: func(cmd *cobra.Command, args []string) error {
		params := map[string]any{"name": args[0]}
		if len(args) > 1 {
			params["duration"] = parseInt(args[1])
		}
		if len(args) > 2 {
			params["channels"] = parseInt(args[2])
		}
		resp, err := sendPatch("buffer_create", params)
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var bufLengthCmd = &cobra.Command{
	Use:   "buf-length <name>",
	Short: "Get buffer~ length, framecount, channelcount",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		resp, err := sendPatch("buffer_length", map[string]any{"name": args[0]})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

var bufSendCmd = &cobra.Command{
	Use:   "buf-send <name> <message>",
	Short: "Send a message to a buffer~ (e.g. 'read somefile.wav')",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		message := strings.Join(args[1:], " ")
		resp, err := sendPatch("buffer_send", map[string]any{
			"name": args[0], "message": message,
		})
		if err != nil {
			return err
		}
		return printResponse(resp)
	},
}

func init() {
	// File
	rootCmd.AddCommand(fileOpenCmd)
	rootCmd.AddCommand(fileCloseCmd)
	rootCmd.AddCommand(fileReadLineCmd)
	rootCmd.AddCommand(fileWriteLineCmd)
	rootCmd.AddCommand(fileReadStringCmd)
	rootCmd.AddCommand(fileWriteStringCmd)
	rootCmd.AddCommand(filePropCmd)

	// Folder
	rootCmd.AddCommand(folderOpenCmd)
	rootCmd.AddCommand(folderNextCmd)
	rootCmd.AddCommand(folderCloseCmd)

	// SQLite
	rootCmd.AddCommand(sqliteOpenCmd)
	rootCmd.AddCommand(sqliteCloseCmd)
	rootCmd.AddCommand(sqliteExecCmd)

	// Task
	rootCmd.AddCommand(taskCreateCmd)
	rootCmd.AddCommand(taskRepeatCmd)
	rootCmd.AddCommand(taskCancelCmd)
	rootCmd.AddCommand(taskDestroyCmd)

	// Global
	rootCmd.AddCommand(globalSetCmd)
	rootCmd.AddCommand(globalGetCmd)

	// LiveAPI extended
	rootCmd.AddCommand(lapiPropsCmd)

	// Buffer extended
	rootCmd.AddCommand(bufCreateCmd)
	rootCmd.AddCommand(bufLengthCmd)
	rootCmd.AddCommand(bufSendCmd)
}
