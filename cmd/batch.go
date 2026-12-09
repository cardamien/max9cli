// cmd/batch.go
package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

// batchOp represents one operation in a batch.
type batchOp struct {
	Action string         `json:"action"`
	Params map[string]any `json:"params"`
}

// sendBatch sends a batch_operations request and returns the response.
func sendBatch(ops []batchOp, stopOnError bool) (*transport.Response, error) {
	return sendPatch("batch_operations", map[string]any{
		"operations":    ops,
		"stop_on_error": stopOnError,
	})
}

// preflight prepends get_avoid_rect_position to a batch so add_object doesn't fail.
func preflight(ops []batchOp) []batchOp {
	return append([]batchOp{{Action: "get_avoid_rect_position", Params: map[string]any{}}}, ops...)
}

// checkBatchErrors inspects the batch result for operation-level errors.
// Transport may report success even when individual batch operations failed.
func checkBatchErrors(resp *transport.Response) error {
	resultMap, ok := resp.Result.(map[string]any)
	if !ok {
		return nil
	}
	errList, ok := resultMap["errors"].([]any)
	if !ok || len(errList) == 0 {
		return nil
	}
	// Build error message from all batch errors
	var msgs []string
	for _, e := range errList {
		if em, ok := e.(map[string]any); ok {
			msgs = append(msgs, fmt.Sprintf("[%v] %v: %v", em["index"], em["action"], em["error"]))
		}
	}
	completed, _ := resultMap["completed"].(float64)
	total, _ := resultMap["total"].(float64)
	return fmt.Errorf("batch failed (%v/%v completed):\n  %s", int(completed), int(total), strings.Join(msgs, "\n  "))
}

// finishBatch prints a batch response and returns an error when the transport
// or any operation in the batch failed. Under --json the response is always
// printed to stdout first. okText prints the plain-text success summary; when
// nil, the generic response printer is used.
func finishBatch(resp *transport.Response, okText func()) error {
	if !resp.Success {
		return printResponse(resp)
	}
	batchErr := checkBatchErrors(resp)
	if flagJSON {
		if err := printResponse(resp); err != nil {
			return err
		}
		return batchErr
	}
	if batchErr != nil {
		return batchErr
	}
	if okText != nil {
		okText()
		return nil
	}
	return printResponse(resp)
}

// batchCompleted returns how many operations the agent completed.
func batchCompleted(resp *transport.Response) int {
	if m, ok := resp.Result.(map[string]any); ok {
		if c, ok := m["completed"].(float64); ok {
			return int(c)
		}
	}
	return 0
}

// cordEnd matches one endpoint "varname:index"; the varname may itself hold '-' or ':'.
var cordEnd = regexp.MustCompile(`^(.+):(\d+)$`)

// parseCordSpec parses "src:outlet-dst:inlet". Varnames may contain '-'
// (obj-9, ---bus): every '-' is tried as the separator and the spec is
// accepted only when exactly one split gives two valid endpoints.
func parseCordSpec(spec string) (src string, outlet int, dst string, inlet int, err error) {
	type split struct {
		src, dst     string
		outlet, inlt int
	}
	var found []split
	for i := 0; i < len(spec); i++ {
		if spec[i] != '-' {
			continue
		}
		l := cordEnd.FindStringSubmatch(spec[:i])
		r := cordEnd.FindStringSubmatch(spec[i+1:])
		if l == nil || r == nil {
			continue
		}
		o, _ := strconv.Atoi(l[2])
		n, _ := strconv.Atoi(r[2])
		found = append(found, split{l[1], r[1], o, n})
	}
	switch len(found) {
	case 0:
		return "", 0, "", 0, fmt.Errorf("invalid format %q (expected src:outlet-dst:inlet)", spec)
	case 1:
		f := found[0]
		return f.src, f.outlet, f.dst, f.inlt, nil
	default:
		return "", 0, "", 0, fmt.Errorf("ambiguous cord %q: %d ways to split it; use co <src> <outlet> <dst> <inlet>", spec, len(found))
	}
}

// --- rollback planning for batch --rollback ---

var (
	rollbackCreates  = map[string]bool{"add_object": true, "create_subpatcher": true, "add_subpatcher_io": true}
	rollbackReadOnly = map[string]bool{"get_avoid_rect_position": true, "patcher_getattr": true, "patcher_getattrnames": true}
	// undone by removing their object, so only allowed on objects this batch creates
	rollbackOnCreated = map[string]bool{
		"set_object_attribute": true, "set_message_text": true, "send_message_to_object": true,
		"send_bang_to_object": true, "set_number": true, "move_object": true, "autofit_existing": true,
	}
)

func opVarname(p map[string]any) string {
	if v, ok := p["varname"].(string); ok && v != "" {
		return v
	}
	v, _ := p["var_name"].(string)
	return v
}

// planRollback checks that removing the objects a batch creates fully undoes it
// and returns their varnames in creation order. It refuses batches with
// operations that removal cannot undo (remove, disconnect, patcher attributes,
// changes to objects that existed before, cords between existing objects).
func planRollback(ops []batchOp) ([]string, error) {
	created := map[string]bool{}
	var order []string
	refuse := func(i int, op batchOp, why string) error {
		return fmt.Errorf("--rollback refused: operation %d (%s) %s; run without --rollback or split the batch", i, op.Action, why)
	}
	for i, op := range ops {
		p := op.Params
		if p == nil {
			p = map[string]any{}
		}
		switch {
		case rollbackReadOnly[op.Action]:
		case rollbackCreates[op.Action]:
			v := opVarname(p)
			if v == "" {
				return nil, refuse(i, op, "has no varname, so it could not be removed")
			}
			if created[v] {
				return nil, refuse(i, op, fmt.Sprintf("reuses varname %q", v))
			}
			created[v] = true
			order = append(order, v)
		case op.Action == "connect_objects":
			s, _ := p["src_varname"].(string)
			d, _ := p["dst_varname"].(string)
			if !created[s] && !created[d] {
				return nil, refuse(i, op, fmt.Sprintf("connects two objects the batch did not create (%s, %s)", s, d))
			}
		case rollbackOnCreated[op.Action]:
			if v := opVarname(p); !created[v] {
				return nil, refuse(i, op, fmt.Sprintf("changes %q, which the batch did not create", v))
			}
		default:
			return nil, refuse(i, op, "cannot be undone by removing created objects")
		}
	}
	return order, nil
}

// objectExists asks the agent whether a varname resolves in the current
// patcher. Read-only (get_boxtext), unlike ls, which names unnamed boxes.
func objectExists(varname string) (bool, error) {
	resp, err := sendPatch("get_boxtext", map[string]any{"varname": varname})
	if err != nil {
		return false, err
	}
	return resp.Success, nil
}

// existingNames reports which of names resolve in the current patcher, from one listing: one
// get_boxtext per name made --rollback cost 3N+2 round trips for N planned objects. A listing labels
// unnamed boxes obj-<index> only while it runs (unnamed: true), so those are not names. It skips
// maxmcpid* boxes, which getnamed still finds: such names keep the per-name check.
func existingNames(names []string) (map[string]bool, error) {
	resp, err := sendPatch("get_objects_in_patch", nil)
	if err != nil {
		return nil, err
	}
	if !resp.Success {
		return nil, fmt.Errorf("listing the target patcher failed: %s", strings.Join(resp.Errors, "; "))
	}
	named := map[string]bool{}
	m, _ := resp.Result.(map[string]any)
	boxes, _ := m["boxes"].([]any)
	for _, b := range boxes {
		bm, _ := b.(map[string]any)
		box, _ := bm["box"].(map[string]any)
		v, _ := box["varname"].(string)
		if un, _ := box["unnamed"].(bool); v != "" && !un {
			named[v] = true
		}
	}
	out := map[string]bool{}
	for _, n := range names {
		if strings.HasPrefix(n, "maxmcpid") {
			ok, e := objectExists(n)
			if e != nil {
				return nil, e
			}
			out[n] = ok
			continue
		}
		out[n] = named[n]
	}
	return out, nil
}

// rollbackCreated removes, in reverse order, every planned object that now
// exists, then checks again. It returns the removed names and those left.
func rollbackCreated(names []string) (removed, left []string, err error) {
	var ops []batchOp
	var present []string
	exists, e := existingNames(names)
	if e != nil {
		return nil, nil, e
	}
	for i := len(names) - 1; i >= 0; i-- {
		if exists[names[i]] {
			present = append(present, names[i])
			ops = append(ops, batchOp{Action: "remove_object", Params: map[string]any{"varname": names[i]}})
		}
	}
	if len(ops) > 0 {
		if _, e := sendBatch(ops, false); e != nil {
			return nil, nil, e
		}
	}
	if len(present) == 0 {
		return removed, left, nil
	}
	after, e := existingNames(present)
	if e != nil {
		return removed, left, e
	}
	for _, n := range present {
		if after[n] {
			left = append(left, n)
		} else {
			removed = append(removed, n)
		}
	}
	return removed, left, nil
}

// --- Generic batch command ---

var batchGenericCmd = &cobra.Command{
	Use:   "batch",
	Short: "Execute multiple actions atomically",
	Long:  "Read a JSON array of operations from --file or --stdin and execute them in one round-trip.",
	RunE: func(cmd *cobra.Command, args []string) error {
		file, _ := cmd.Flags().GetString("file")
		useStdin, _ := cmd.Flags().GetBool("stdin")

		var data []byte
		var err error
		if useStdin {
			data, err = io.ReadAll(os.Stdin)
		} else if file != "" {
			data, err = os.ReadFile(file)
		} else {
			return fmt.Errorf("provide --file or --stdin")
		}
		if err != nil {
			return err
		}

		var ops []batchOp
		if err := json.Unmarshal(data, &ops); err != nil {
			return fmt.Errorf("invalid JSON: %w", err)
		}

		rollback, _ := cmd.Flags().GetBool("rollback")
		var created []string
		if rollback {
			created, err = planRollback(ops)
			if err != nil {
				return err
			}
			exists, err := existingNames(created)
			if err != nil {
				return err
			}
			for _, v := range created {
				if exists[v] {
					return fmt.Errorf("--rollback refused: varname %q already exists in the target patcher; rollback could remove it", v)
				}
			}
		}

		resp, err := sendBatch(ops, true)
		if err != nil {
			return err
		}
		batchErr := finishBatch(resp, nil)
		if batchErr == nil || !rollback || !resp.Success {
			return batchErr
		}
		removed, left, rerr := rollbackCreated(created)
		if rerr != nil {
			return fmt.Errorf("%v\nrollback failed: %v", batchErr, rerr)
		}
		if len(left) > 0 {
			return fmt.Errorf("%v\nrollback incomplete: removed %v, still present %v", batchErr, removed, left)
		}
		return fmt.Errorf("%v\nrolled back: removed %d created object(s) %v", batchErr, len(removed), removed)
	},
}

// --- add-configured (ac) ---

var addConfiguredCmd = &cobra.Command{
	Use:     "add-configured <type> <x> <y> [args...]",
	Aliases: []string{"ac"},
	Short:   "Create an object and set attributes in one call",
	Args:    cobra.MinimumNArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		x, y, err := parseCoords(args[1], args[2])
		if err != nil {
			return fmt.Errorf("%v (syntax: ac <type> <x> <y> [args...])", err)
		}
		varname, _ := cmd.Flags().GetString("varname")
		attrs, _ := cmd.Flags().GetStringArray("attr")
		if err := validateAddObject(args[0], args[3:]); err != nil {
			return err
		}
		if w := preCreateWarnings(args[0], args[3:]); w != "" {
			fmt.Println(w)
		}

		if varname == "" {
			varname = autoVarname(args[0])
		}

		addParams := map[string]any{
			"obj_type": args[0],
			"position": []float64{x, y},
			"varname":  varname,
		}
		if len(args) > 3 {
			addParams["args"] = args[3:]
		}

		ops := []batchOp{{Action: "add_object", Params: addParams}}

		for _, attr := range attrs {
			parts := strings.SplitN(attr, "=", 2)
			if len(parts) != 2 {
				return fmt.Errorf("invalid attr format %q (expected key=value)", attr)
			}
			ops = append(ops, batchOp{
				Action: "set_object_attribute",
				Params: map[string]any{
					"varname":    varname,
					"attr_name":  parts[0],
					"attr_value": parts[1],
				},
			})
		}

		resp, err := sendBatch(preflight(ops), true)
		if err != nil {
			return err
		}
		return finishBatch(resp, func() {
			fmt.Printf("+ %s %s [%.0f, %.0f] (%d attrs)\n", args[0], varname, x, y, len(attrs))
		})
	},
}

// --- set-attrs-batch (sab) ---

var setAttrsBatchCmd = &cobra.Command{
	Use:     "set-attrs-batch <varname> <key=value...>",
	Aliases: []string{"sab"},
	Short:   "Set multiple attributes on one object",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		varname := args[0]
		var ops []batchOp
		for _, kv := range args[1:] {
			parts := strings.SplitN(kv, "=", 2)
			if len(parts) != 2 {
				return fmt.Errorf("invalid format %q (expected key=value)", kv)
			}
			ops = append(ops, batchOp{
				Action: "set_object_attribute",
				Params: map[string]any{
					"varname":    varname,
					"attr_name":  parts[0],
					"attr_value": parts[1],
				},
			})
		}
		resp, err := sendBatch(ops, true)
		if err != nil {
			return err
		}
		return finishBatch(resp, func() {
			fmt.Printf("%s: %d attrs set\n", varname, len(ops))
		})
	},
}

// --- connect-batch (cob) ---

var connectBatchCmd = &cobra.Command{
	Use:     "connect-batch <spec...>",
	Aliases: []string{"cob"},
	Short:   "Wire multiple connections (format: src:outlet-dst:inlet)",
	Args:    cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var ops []batchOp
		for _, spec := range args {
			src, outlet, dst, inlet, err := parseCordSpec(spec)
			if err != nil {
				return err
			}
			ops = append(ops, batchOp{
				Action: "connect_objects",
				Params: map[string]any{
					"src_varname": src,
					"outlet_idx":  outlet,
					"dst_varname": dst,
					"inlet_idx":   inlet,
				},
			})
		}
		resp, err := sendBatch(ops, true)
		if err != nil {
			return err
		}
		err = finishBatch(resp, func() {
			for _, spec := range args {
				fmt.Printf("  %s\n", spec)
			}
		})
		if err != nil && !flagJSON && resp.Success {
			// name the cords made before the failure, so a retry can skip them
			for _, spec := range args[:min(batchCompleted(resp), len(args))] {
				fmt.Printf("  %s (made)\n", spec)
			}
		}
		return err
	},
}

// --- add-chain (chain) ---

var addChainCmd = &cobra.Command{
	Use:     "add-chain <type1> <type2> ...",
	Aliases: []string{"chain"},
	Short:   "Create objects wired linearly, auto-positioned",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		startX, _ := cmd.Flags().GetFloat64("x")
		startY, _ := cmd.Flags().GetFloat64("y")
		spacing, _ := cmd.Flags().GetFloat64("spacing")
		varnameStr, _ := cmd.Flags().GetString("varnames")

		var names []string
		if varnameStr != "" {
			names = strings.Split(varnameStr, ",")
		}

		// Each chain item is "type [args...]" in one word list; check it like ao does.
		for _, item := range args {
			f := strings.Fields(item)
			if len(f) == 0 {
				return fmt.Errorf("empty object in the chain")
			}
			if err := validateAddObject(f[0], f[1:]); err != nil {
				return err
			}
			if w := preCreateWarnings(f[0], f[1:]); w != "" {
				fmt.Println(w)
			}
		}
		// Ensure we have enough names
		for len(names) < len(args) {
			names = append(names, autoVarname(args[len(names)]))
		}

		var ops []batchOp
		for i, objType := range args {
			ops = append(ops, batchOp{
				Action: "add_object",
				Params: map[string]any{
					"obj_type": objType,
					"position": []float64{startX, startY + float64(i)*spacing},
					"varname":  names[i],
				},
			})
		}

		for i := 0; i < len(names)-1; i++ {
			ops = append(ops, batchOp{
				Action: "connect_objects",
				Params: map[string]any{
					"src_varname": names[i],
					"outlet_idx":  0,
					"dst_varname": names[i+1],
					"inlet_idx":   0,
				},
			})
		}

		resp, err := sendBatch(preflight(ops), true)
		if err != nil {
			return err
		}
		return finishBatch(resp, func() {
			for i, name := range names {
				fmt.Printf("+ %s %s [%.0f, %.0f]\n", args[i], name, startX, startY+float64(i)*spacing)
			}
			fmt.Printf("%d connections\n", len(names)-1)
		})
	},
}

// --- add-many (am) ---

var addManyCmd = &cobra.Command{
	Use:     "add-many",
	Aliases: []string{"am"},
	Short:   "Create multiple objects from --spec flags",
	RunE: func(cmd *cobra.Command, args []string) error {
		specs, _ := cmd.Flags().GetStringArray("spec")
		if len(specs) == 0 {
			return fmt.Errorf("provide at least one --spec \"type x y [--varname name]\"")
		}

		var ops []batchOp
		for _, spec := range specs {
			parts := strings.Fields(spec)
			if len(parts) < 3 {
				return fmt.Errorf("invalid spec %q (need: type x y [--varname name])", spec)
			}
			x, y, err := parseCoords(parts[1], parts[2])
			if err != nil {
				return fmt.Errorf("spec %q: %v", spec, err)
			}
			if err := validateAddObject(parts[0], nil); err != nil {
				return fmt.Errorf("spec %q: %v", spec, err)
			}
			varname := ""
			for j := 3; j < len(parts)-1; j++ {
				if parts[j] == "--varname" {
					varname = parts[j+1]
				}
			}
			if varname == "" {
				varname = autoVarname(parts[0])
			}
			ops = append(ops, batchOp{
				Action: "add_object",
				Params: map[string]any{
					"obj_type": parts[0],
					"position": []float64{x, y},
					"varname":  varname,
				},
			})
		}

		resp, err := sendBatch(preflight(ops), true)
		if err != nil {
			return err
		}
		return finishBatch(resp, func() {
			fmt.Printf("Created %d objects\n", len(ops))
		})
	},
}

func init() {
	batchGenericCmd.Flags().String("file", "", "JSON file with operations array")
	batchGenericCmd.Flags().Bool("stdin", false, "read operations from stdin")
	batchGenericCmd.Flags().Bool("rollback", false, "on an operation error, remove the objects this batch created (refused for batches that removal cannot undo)")

	addConfiguredCmd.Flags().String("varname", "", "scripting name")
	addConfiguredCmd.Flags().StringArray("attr", nil, "attribute key=value (repeatable)")

	addChainCmd.Flags().Float64("x", 100, "start X position")
	addChainCmd.Flags().Float64("y", 100, "start Y position")
	addChainCmd.Flags().Float64("spacing", 60, "vertical spacing between objects")
	addChainCmd.Flags().String("varnames", "", "comma-separated varnames")

	addManyCmd.Flags().StringArray("spec", nil, "object spec: \"type x y [--varname name]\" (repeatable)")

	rootCmd.AddCommand(batchGenericCmd)
	rootCmd.AddCommand(addConfiguredCmd)
	rootCmd.AddCommand(setAttrsBatchCmd)
	rootCmd.AddCommand(connectBatchCmd)
	rootCmd.AddCommand(addChainCmd)
	rootCmd.AddCommand(addManyCmd)
}
