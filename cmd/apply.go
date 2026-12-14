// cmd/apply.go — `max9cli apply <spec>`: build a patch from a declarative spec in one batch and prove it.
package cmd

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Cardamien/max9cli/db"
	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

// Exit codes of apply.
const (
	exitSpecInvalid = 3 // spec does not parse, or a blocking validator finding (E-INLET, E-OUTLET, E-CONN)
	exitTarget      = 4 // the target patcher is not the spec's file
	exitBatch       = 5 // the agent reported an operation error
	exitMismatch    = 6 // readback or saved file differs from the spec
	exitConsole     = 7 // console error lines after the mark that can be tied to this spec
	exitNotSaved    = 8 // save refused, opened a dialog, or the file did not change within the timeout
)

// exitCodeError makes the CLI exit with a specific code.
type exitCodeError struct {
	code int
	msg  string
}

func (e *exitCodeError) Error() string { return e.msg }

// applyClock is replaceable in tests.
var (
	applySaveTimeout = 10 * time.Second
	applyPollEvery   = 250 * time.Millisecond
	applyConsolePath = transport.DefaultLogPath
)

type applyReport struct {
	Spec      string    `json:"spec"`
	Exit      int       `json:"exit"`
	Requests  int       `json:"agent_requests"`
	Findings  []Finding `json:"findings,omitempty"`
	Batch     string    `json:"batch,omitempty"`
	Errors    []string  `json:"batch_errors,omitempty"`
	Mismatch  []string  `json:"mismatches,omitempty"`
	Warnings  []string  `json:"warnings,omitempty"`
	Console   []string  `json:"console,omitempty"`
	Foreign   []string  `json:"console_foreign,omitempty"`
	Saved     string    `json:"saved,omitempty"`
	ElapsedMS int64     `json:"elapsed_ms"`
	Ops       []batchOp `json:"operations,omitempty"`     // dry run: the planned batch, in send order
	BoxAttrs  []sbaOp   `json:"box_attributes,omitempty"` // dry run: box attributes sent after the batch (box_via "sba")
	lines     []string  // plain-text log
	start     time.Time
}

func (r *applyReport) say(format string, a ...any) {
	r.lines = append(r.lines, fmt.Sprintf(format, a...))
}

func (r *applyReport) fail(code int) {
	if r.Exit == 0 {
		r.Exit = code
	}
}

// obj-N, or obj-N-K: the label ls and avn give an unnamed box when another box is already named obj-N.
var templateNameRE = regexp.MustCompile(`^obj-\d+(-\d+)?$`)

func specUsesTemplateNames(s *Spec) bool {
	for _, r := range s.Remove {
		if templateNameRE.MatchString(r) {
			return true
		}
	}
	cords, _ := s.Cords()
	for _, c := range cords {
		if templateNameRE.MatchString(c.Src) || templateNameRE.MatchString(c.Dst) {
			return true
		}
	}
	for _, o := range s.Objects {
		if o.Existing && templateNameRE.MatchString(o.Name) {
			return true
		}
	}
	return false
}

func fileMD5(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// currentIs reports whether the session's current patcher is the spec's file.
func currentIs(rep *applyReport, abs string) (bool, error) {
	rep.Requests++
	resp, err := sendPatch("list_open_patchers", nil)
	if err != nil {
		return false, err
	}
	l, _ := resp.Result.([]any)
	for _, p := range l {
		m, _ := p.(map[string]any)
		cur, _ := m["is_current"].(bool)
		fp, _ := m["filepath"].(string) // fmt.Sprint(nil) gave "<nil>", which could end with a name
		if cur && samePatcherFile(fp, abs) {
			return true, nil
		}
	}
	return false, nil
}

// samePatcherFile reports whether fp, a path as Max reports it, is the file at the absolute path abs.
// The two are compared as files, so a symlinked folder (/tmp and /private/tmp) still matches; a file that
// is not on disk is compared by path. A relative spec path used to match any open patcher whose path ended
// with it: a file of the same name in another folder was edited.
func samePatcherFile(fp, abs string) bool {
	want, werr := os.Stat(abs)
	for _, cand := range maxPathCandidates(fp) {
		if filepath.Clean(cand) == abs {
			return true
		}
		if werr != nil {
			continue
		}
		if st, err := os.Stat(cand); err == nil && os.SameFile(want, st) {
			return true
		}
	}
	return false
}

// maxPathCandidates turns a path from Max into the POSIX paths it can mean. Max writes "Volume:/path":
// the boot volume's /path, or /Volumes/Volume/path on another disk.
func maxPathCandidates(fp string) []string {
	if strings.HasPrefix(fp, "/") {
		return []string{fp}
	}
	vol, rest, ok := strings.Cut(fp, ":")
	if !ok || !strings.HasPrefix(rest, "/") {
		return nil
	}
	return []string{rest, "/Volumes/" + vol + rest}
}

// runApply is the whole apply sequence; it returns the report (exit code inside).
func runApply(specPath string, save, full, validate, skipBatch, dryRun bool) (*applyReport, error) {
	rep := &applyReport{Spec: specPath, start: time.Now()}
	defer func() { rep.ElapsedMS = time.Since(rep.start).Milliseconds() }()

	spec, err := LoadSpec(specPath)
	if err != nil {
		rep.say("APPLY: %v", err)
		rep.fail(exitSpecInvalid)
		return rep, nil
	}
	if strings.TrimSpace(spec.Patcher) == "" {
		// filepath.Abs("") is the working directory: the target guard compared open patchers with it
		rep.say("APPLY: bad spec: no \"patcher\" file")
		rep.fail(exitSpecInvalid)
		return rep, nil
	}
	abs, _ := filepath.Abs(spec.Patcher)

	// 1. Offline validation (blocking: E-INLET, E-OUTLET, E-CONN; the rest warns).
	if validate {
		conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
		if err != nil {
			rep.say("validate: skipped (%v)", strings.SplitN(err.Error(), "\n", 2)[0])
		} else {
			vdb := newValidatorDB(conn)
			dirs := []string{filepath.Dir(abs)}
			for _, d := range spec.SearchDirs {
				dirs = append(dirs, d)
			}
			rep.Findings = ValidateSpec(spec, vdb, dirs)
			conn.Close()
			sortFindings(rep.Findings)
			blocking := 0
			for _, f := range rep.Findings {
				sev := "warn "
				if blockingCodes[f.Code] {
					sev = "ERROR"
					blocking++
				}
				rep.say("%s %-11s %-28s %s", sev, f.Code, f.Where, f.Msg)
			}
			rep.say("validate: %d blocking, %d warning(s) (DB built from Max %s)", blocking, len(rep.Findings)-blocking, vdb.version)
			if blocking > 0 {
				rep.say("APPLY: spec invalid, nothing sent")
				rep.fail(exitSpecInvalid)
				return rep, nil
			}
		}
	}

	if dryRun {
		ops, sba := spec.BatchOps()
		rep.Ops, rep.BoxAttrs = ops, sba
		for _, o := range ops {
			b, _ := json.Marshal(o.Params)
			rep.say("op %s %s", o.Action, b)
		}
		for _, b := range sba {
			rep.say("sba %s %s %s", b.Varname, b.Attr, b.Value)
		}
		rep.say("APPLY: dry run, %d batch operation(s), nothing sent", len(ops))
		return rep, nil
	}

	// 2. Target guard: sp only when the current target is not already this file.
	ok, err := currentIs(rep, abs)
	if err != nil {
		return rep, err
	}
	if !ok {
		name := strings.TrimSuffix(filepath.Base(spec.Patcher), filepath.Ext(spec.Patcher))
		rep.Requests++
		if _, err := sendPatch("switch_to_patcher", map[string]any{"patcher_name": name}); err != nil {
			return rep, err
		}
		if ok, err = currentIs(rep, abs); err != nil {
			return rep, err
		}
		if !ok {
			rep.say("APPLY: target is not %s (run lp --json; the file must be open)", spec.Patcher)
			rep.fail(exitTarget)
			return rep, nil
		}
	}

	logPath := applyConsolePath()
	mark, merr := transport.ConsoleMark(logPath)
	since := time.Now().UnixMilli()

	// 3. One batch.
	if !skipBatch {
		if specUsesTemplateNames(spec) {
			// Template boxes have no scripting name: avn names each unnamed box obj-<index>, the label ls shows.
			rep.Requests++
			if _, err := sendPatch("assign_varnames", nil); err != nil {
				return rep, err
			}
		}
		// Objects already in the patcher are updated in place, so a re-run converges instead of adding a
		// duplicate. A changed box text keeps the box and its cords (recreate).
		present, texts, refused, err := applyPresent(rep)
		if err != nil {
			return rep, err
		}
		if refused != "" {
			// A refused listing read as an empty patch: every object was then added as new.
			rep.say("APPLY: the target cannot be listed, nothing sent: %s", refused)
			rep.fail(exitTarget)
			return rep, nil
		}
		// A UI box of another class under a declared name is refused, not replaced: replacing it would
		// drop its state (a parameter's value and mapping), and updating it in place built the spec on the
		// wrong object while apply reported success.
		conflicts := 0
		for _, o := range spec.Objects {
			if now := texts[o.Name]; present[o.Name] && classConflict(o.TextTokens()[0], now.maxclass) {
				rep.say("CLASS %s: spec %s, Max %s", o.Name, o.TextTokens()[0], now.maxclass)
				rep.Mismatch = append(rep.Mismatch, fmt.Sprintf("CLASS %s: spec %s, Max %s", o.Name, o.TextTokens()[0], now.maxclass))
				conflicts++
			}
		}
		if conflicts > 0 {
			rep.say("APPLY: %d object(s) of another class, nothing sent; remove or rename them, or fix the spec", conflicts)
			rep.fail(exitMismatch)
			return rep, nil
		}
		// A box that changes class is removed and added again by the batch. Its new text is tried first,
		// under a spare name and removed at once: the original used to be removed before anything showed
		// that the new box could be made, and a failed add left nothing.
		probe := []batchOp{{Action: "get_avoid_rect_position", Params: map[string]any{}}}
		for _, o := range spec.Objects {
			if o.Existing || !present[o.Name] || !textChanged(o, texts[o.Name]) || o.TextTokens()[0] == texts[o.Name].class {
				continue
			}
			spare := "m9-replace-" + o.Name
			for present[spare] {
				spare += "-x"
			}
			probe = append(probe, o.addOp(spare), batchOp{"remove_object", map[string]any{"varname": spare}})
		}
		if len(probe) > 1 {
			rep.Requests++
			pr, _, err := sendBatchChunked(probe)
			if err != nil {
				return rep, err
			}
			res, _ := pr.Result.(map[string]any)
			el, _ := res["errors"].([]any)
			if !pr.Success || len(el) > 0 {
				for _, e := range pr.Errors {
					rep.Errors = append(rep.Errors, "replace: "+e)
				}
				for _, e := range el {
					em, _ := e.(map[string]any)
					i, _ := numOf(em["index"])
					name := ""
					if p := probe[min(max(int(i), 0), len(probe)-1)].Params; p != nil {
						name = strings.TrimPrefix(fmt.Sprint(p["varname"]), "m9-replace-")
					}
					rep.Errors = append(rep.Errors, fmt.Sprintf("replace %s: %v", name, em["error"]))
				}
				for _, e := range rep.Errors {
					rep.say("BATCH ERROR %s", e)
				}
				rep.say("APPLY: a replacement cannot be made; the boxes in the patcher are unchanged, nothing else sent")
				rep.fail(exitBatch)
				return rep, nil
			}
		}
		for _, o := range spec.Objects {
			if o.Existing || !present[o.Name] || !textChanged(o, texts[o.Name]) {
				continue
			}
			toks := o.TextTokens()
			if toks[0] != texts[o.Name].class {
				// Another class: replace the box; the batch adds it again and remakes the spec's cords.
				rep.say("update: %s changes class %s -> %s, replaced", o.Name, texts[o.Name].class, toks[0])
				rep.Requests++
				rr, err := sendPatch("remove_object", map[string]any{"varname": o.Name, "ignore_missing": true})
				if err != nil {
					return rep, err
				}
				if !rr.Success { // the batch would add a second box with the same name next to the old one
					return rep, fmt.Errorf("remove %s before replacing it: %v", o.Name, rr.Errors)
				}
				present[o.Name] = false
				continue
			}
			rep.say("update: %s text %q -> %q", o.Name, texts[o.Name].text, o.TextString())
			rep.Requests++
			r, err := sendPatch("recreate_with_args", map[string]any{"var_name": o.Name, "new_args": strings.Join(toks[1:], " ")})
			if err != nil {
				return rep, err
			}
			if !r.Success {
				rep.Errors = append(rep.Errors, fmt.Sprintf("rc %s: %s", o.Name, strings.Join(r.Errors, "; ")))
				rep.fail(exitBatch)
			}
		}
		ops, sba := spec.BatchOpsWith(present)
		rep.Requests++
		resp, nChunks, err := sendBatchChunked(ops)
		if err != nil {
			return rep, err
		}
		if nChunks > 1 {
			rep.Requests += nChunks - 1
			rep.say("batch: sent in %d chunks (up to %d objects each, live.* count 2)", nChunks, chunkBudget)
		}
		if !resp.Success {
			rep.Errors = append(rep.Errors, resp.Errors...)
			rep.fail(exitBatch)
		} else {
			res, _ := resp.Result.(map[string]any)
			rep.Batch = fmt.Sprintf("%d/%d ops completed", batchCompleted(resp), len(ops))
			rep.say("batch: %s", rep.Batch)
			if el, _ := res["errors"].([]any); len(el) > 0 {
				for _, e := range el {
					em, _ := e.(map[string]any)
					rep.Errors = append(rep.Errors, fmt.Sprintf("[%v] %v: %v", em["index"], em["action"], em["error"]))
				}
				rep.fail(exitBatch)
			}
		}
		for _, b := range sba {
			rep.Requests++
			r, err := sendPatch("setboxattr", map[string]any{"varname": b.Varname, "attr_name": b.Attr, "attr_value": b.Value})
			if err != nil {
				return rep, err
			}
			if !r.Success {
				rep.Errors = append(rep.Errors, fmt.Sprintf("sba %s %s: %s", b.Varname, b.Attr, strings.Join(r.Errors, "; ")))
				rep.fail(exitBatch)
			}
		}
		for _, e := range rep.Errors {
			rep.say("BATCH ERROR %s", e)
		}
	}

	// 4. Readback diff.
	rep.Requests++
	lsResp, err := sendPatch("get_objects_in_patch", nil)
	if err != nil {
		return rep, err
	}
	var diffs []Mismatch
	if lsResp.Success {
		diffs = DiffReadback(spec, lsResp.Result, full)
	} else {
		// A refused listing is not an empty patch: an empty --full check passed on it.
		diffs = []Mismatch{{Kind: "READBACK", Msg: "refused: " + strings.Join(lsResp.Errors, "; ")}}
	}
	for _, d := range diffs {
		rep.say("%s", d.String())
		if d.Warn {
			rep.Warnings = append(rep.Warnings, d.Kind+" "+d.Msg)
		} else {
			rep.Mismatch = append(rep.Mismatch, d.Kind+" "+d.Msg)
			rep.fail(exitMismatch)
		}
	}

	// 5. Console since the mark, filtered to lines this spec can have caused.
	readConsole := func(from int64) {
		if merr != nil {
			rep.say("console: not read (%v)", merr)
			return
		}
		entries, err := transport.ConsoleReadSince(logPath, from)
		if err != nil {
			rep.say("console: not read (%v)", err)
			return
		}
		var lines []string
		for _, e := range entries {
			lines = append(lines, e.Text)
		}
		var owned *consoleOwnership
		for _, c := range ClassifyConsole(spec, lines) {
			if !c.Foreign && hostOnlyRE.MatchString(c.Text) {
				rep.Warnings = append(rep.Warnings, "console (host-only) "+c.Text)
				rep.say("console (warning, host-only) %s", c.Text)
				continue
			}
			if !c.Foreign {
				if owned == nil {
					o := ownedQuery(since)
					owned = &o
				}
				c.Foreign = owned.otherSession(c.Text)
			}
			if c.Foreign {
				rep.Foreign = append(rep.Foreign, c.Text)
				rep.say("console (other session?) %s", c.Text)
			} else {
				rep.Console = append(rep.Console, c.Text)
				rep.say("CONSOLE %s", c.Text)
				rep.fail(exitConsole)
			}
		}
	}
	waitConsoleQuiet(logPath) // Max writes an error line 20-45 ms after answering
	readConsole(mark)

	// 6. Save, wait for the file to change, diff the saved file. A build that failed above is not saved:
	// a half-built patch used to be written over the file after the exit code was already set.
	if save && rep.Exit != 0 {
		rep.Saved = "skipped"
		rep.say("APPLY: not saved, the build failed (exit %d); the patcher in Max keeps the edits made", rep.Exit)
	} else if save {
		before, err := fileMD5(abs)
		var beforeMod time.Time
		if st, e := os.Stat(abs); e == nil {
			beforeMod = st.ModTime()
		}
		if err != nil {
			rep.say("APPLY: cannot read %s before saving: %v", abs, err)
			rep.fail(exitNotSaved)
		} else {
			saveMark, serr := transport.ConsoleMark(logPath)
			if serr != nil && merr == nil {
				saveMark = mark // offset 0 would read the whole log and blame old errors on this save
			}
			rep.Requests++
			resp, err := sendPatch("patcher_save", map[string]any{})
			if err != nil {
				return rep, err
			}
			res, _ := resp.Result.(map[string]any)
			if !resp.Success || fmt.Sprint(res["saved"]) == "dialog" {
				rep.Saved = "refused"
				rep.say("APPLY: save refused or opened a dialog: %v %v", resp.Errors, res)
				rep.fail(exitNotSaved)
			} else {
				deadline := time.Now().Add(applySaveTimeout)
				changed := false
				for time.Now().Before(deadline) {
					// Max may be rewriting the file: an unreadable file is not yet a changed one
					after, aerr := fileMD5(abs)
					st, e := os.Stat(abs)
					if aerr == nil && (after != before || (e == nil && !st.ModTime().Equal(beforeMod))) {
						changed = true
						break
					}
					time.Sleep(applyPollEvery)
				}
				if !changed {
					rep.Saved = "unchanged"
					rep.say("APPLY: %s did not change within %s after save", abs, applySaveTimeout)
					rep.fail(exitNotSaved)
				} else {
					rep.Saved = "ok"
					pj, err := loadPatchJSON(abs)
					if err != nil {
						rep.say("APPLY: saved file unreadable: %v", err)
						rep.fail(exitMismatch)
					} else {
						for _, d := range DiffSavedFile(spec, pj) {
							rep.say("%s", d.String())
							rep.Mismatch = append(rep.Mismatch, d.Kind+" "+d.Msg)
							rep.fail(exitMismatch)
						}
					}
				}
			}
			waitConsoleQuiet(logPath)
			readConsole(saveMark)
		}
	}
	rep.say("APPLY: exit %d (%d agent requests)", rep.Exit, rep.Requests)
	return rep, nil
}

// boxNow is an object's class and text as Max holds them before the batch.
type boxNow struct{ class, text, maxclass string }

// applyPresent reads the target once: which spec names already exist, and their current text.
// refused is the agent's reason when it does not answer the listing ("" when it does).
func applyPresent(rep *applyReport) (present map[string]bool, texts map[string]boxNow, refused string, err error) {
	rep.Requests++
	resp, err := sendPatch("get_objects_in_patch", nil)
	if err != nil {
		return nil, nil, "", err
	}
	if !resp.Success {
		if refused = strings.Join(resp.Errors, "; "); refused == "" {
			refused = "no reason given"
		}
		return nil, nil, refused, nil
	}
	present = map[string]bool{}
	texts = map[string]boxNow{}
	for name, b := range parseReadback(resp.Result).boxes {
		present[name] = true
		t := normText(fmt.Sprint(b["text"]))
		mc, _ := b["maxclass"].(string)
		cls := mc
		if f := strings.Fields(t); len(f) > 0 && !contentBoxes[mc] && !strings.HasPrefix(mc, "live.") {
			cls = f[0]
		}
		texts[name] = boxNow{class: cls, text: t, maxclass: mc}
	}
	return present, texts, "", nil
}

// textChanged is true when an existing object's creation text differs from the spec. UI boxes report
// their content as text, so only object boxes are compared (as in DiffReadback).
func textChanged(o SpecObject, now boxNow) bool {
	if contentBoxes[now.maxclass] || strings.HasPrefix(now.maxclass, "live.") || contentBoxes[o.TextTokens()[0]] {
		return false
	}
	return normText(o.TextString()) != now.text
}

var applyCmd = &cobra.Command{
	Use:   "apply <spec.json>",
	Short: "Build a patch from a spec in one batch, then check it against Max",
	Long: `Apply a declarative patch spec (format in cmd/apply_spec.go and rules/builds.md) and prove the result:
  1. validate offline against the knowledge DB (E-INLET, E-OUTLET, E-CONN block; other findings warn)
  2. make sure the session's target is the spec's file (sp only when needed)
  3. mark the console, send every operation in one batch
  4. read the patch back and compare objects, box text and cords (--full: also report extras)
  5. read the console since the mark; lines naming something outside the spec are shown as other sessions'
  6. --save: save, wait until the file on disk changes (patch save returns early), compare saved attributes
Exit: 0 ok, 3 spec invalid, 4 wrong target, 5 batch error, 6 readback or saved-file mismatch,
7 console errors, 8 not saved. --skip-batch re-checks an existing build without sending anything.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		autoConsole.off = true // apply reads the console itself, filtered to its spec
		save, _ := cmd.Flags().GetBool("save")
		full, _ := cmd.Flags().GetBool("full")
		noVal, _ := cmd.Flags().GetBool("no-validate")
		skip, _ := cmd.Flags().GetBool("skip-batch")
		dry, _ := cmd.Flags().GetBool("dry-run")
		rep, err := runApply(args[0], save, full, !noVal, skip, dry)
		if err != nil {
			return err
		}
		if flagJSON {
			b, _ := json.MarshalIndent(rep, "", "  ")
			fmt.Println(string(b))
		} else {
			for _, l := range rep.lines {
				fmt.Println(l)
			}
		}
		if rep.Exit != 0 {
			cmd.SilenceUsage = true  // the report above says what failed; no usage dump
			cmd.SilenceErrors = true // Execute prints the error once
			return &exitCodeError{code: rep.Exit, msg: fmt.Sprintf("apply failed (exit %d)", rep.Exit)}
		}
		return nil
	},
}

func init() {
	applyCmd.Flags().Bool("save", false, "save, wait for the file to change, and compare the saved attributes")
	applyCmd.Flags().Bool("full", false, "also fail on objects and cords in Max that the spec does not list")
	applyCmd.Flags().Bool("no-validate", false, "skip the offline validator")
	applyCmd.Flags().Bool("skip-batch", false, "send nothing: re-check the current patch against the spec")
	applyCmd.Flags().Bool("dry-run", false, "validate and print the batch without contacting Max (--json: operations and box_attributes)")
	rootCmd.AddCommand(applyCmd)
}
