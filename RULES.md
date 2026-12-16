# max9cli Rules

Operational rules for LLM agents using max9cli. Read this before your first command in a session: it is the short list that applies to nearly every session. Before a task that touches a topic in section 8, read that topic file too (once per session).

To search the rules, search both places, from the max9cli folder: `grep -rn '<phrase>' RULES.md rules/`. For human documentation (installation, architecture, command reference), see `README.md`. For recipes (common patterns with intent and alternatives), see `recipes/INDEX.md`.

**Naming convention:** Always use the alias when one exists (e.g., `ao` not `add-object`, `sa` not `set-attr`, `ls` not `list-objects`). Use the full command name only when no alias exists (e.g., `doc`, `truth`, `search`, `console`, `version`). The alias-to-longform mapping is in `README.md`.

## 1. Session Setup

0. **Bootstrap Max + agent (if not already running):** from the max9cli folder (the repository root, where the binary sits beside `agent/`), `open -g -a /Applications/Max.app agent/bootstrap.maxpat` (Max by path: with Ableton Live installed, `-a "Max"` can start the Max bundled in Live, which the agent cannot see; `rules/setup-recovery.md`). `-g` keeps Max in the background; always pass it, for bootstrap and for any patcher or device you open. **`bootstrap.maxpat` is transport only — never write into it**, and never open a second one (a worktree's copy takes over the shared socket). Reload, relaunch, force-quit and the "Recover edits?" dialog: `rules/setup-recovery.md`.
1. **Read this file** on first max9cli use in a session
2. **Verify connection:** `max9cli lp --json` answers only when the agent runs. `max9cli version` prints the CLI's build commit, whether the agent running in Max matches `agent/dispatcher.js` (`matches the source` or `STALE`: reload bootstrap) and whether the knowledge DB was built from the installed Max; `--check` exits 1 on either mismatch, `--offline` skips the agent. `max9cli health` answers even while Max is busy: exit 0 responsive, 1 busy (requests wait), 2 no agent. A timed-out command prints what `health` found: busy means the command may still run, so read the patch before re-sending one that adds something
3. **Create a fresh patcher to build into:** `max9cli np <path>.maxpat` (in a `mktemp -d` folder or the work folder): it writes an empty patcher Max opens as a patcher (a `.maxpat` under 256 bytes opens in Max's text editor, `rules/setup-recovery.md`), opens it in `/Applications/Max.app` in the background, waits for `lp`, and targets it. Never hand-write the empty file. Do not use `max-msg newpatcher` + `patch save <path>`: `patch save` refuses a patcher without a file.
4. **List open patchers:** `max9cli lp --json` — know what's open. The non-JSON output mis-renders unsaved patchers, so prefer `--json`.
5. **Switch to target:** `max9cli sp <name>` (the file name without `.maxpat`). The target is per session (`max9cli session show` prints it and where it came from). Subagents inherit the parent's ID: to drive a second patch in parallel, prefix every command with `MAX9CLI_SESSION=<name>`. On `NO TARGET`, `TARGET CLOSED` or `SESSION EXPIRED`, run `lp` then `sp` again: since agent 0.11.0 a session with no live target refuses every command that reads or edits a patch instead of acting on the agent's own patcher. `sp` refuses `(unnamed)` (Max's own window).
6. **Confirm the target is that file** before building or saving: the `lp --json` entry with `"is_current": true` must carry the expected `filepath`:
   `$M --json lp | python3 -c 'import json,sys; r=json.load(sys.stdin)["result"]; sys.exit(0 if any(p.get("is_current") and str(p.get("filepath","")).endswith("<name>.maxpat") for p in r) else 1)'`
7. **Check existing state:** `max9cli ls` — objects and connections before adding. Boxes without a scripting name show as `obj-<index>` with `"unnamed": true`; run `avn` before addressing them (`rules/cli-traps.md`).
8. **Check positions:** `max9cli pos` — bounding box before placing objects (composites `ac`, `chain`, `am` do this automatically)
9. **Close when done:** `patch save`, then `max9cli clp <name>` (name as `lp` shows it). It refuses unsaved changes (`--discard` for throwaway patchers) and `bootstrap`, and exits 2 when it refuses (as does any refusal the agent sends). Keep only `bootstrap` open. Afterwards `sp` again before the next edit.
10. **Device files:** `patch save <path>` on an `.amxd` is refused unless it is the device's own file: copy on disk instead. A rebuilt external keeps its first-loaded build until Max quits: test it under a new class name and restart once at the end. `rules/setup-recovery.md`.

## 2. Look Up First, Then Verify

Before creating, connecting, or messaging an unfamiliar object, ask the install (all offline):

| Need | Command |
|---|---|
| any fact: defaults, ports, attributes, messages, limits | `max9cli truth <object> [object...] -q "<question>"` (`--module gen` for gen~ operators) |
| a quick listing of inlets, outlets, args, attributes, methods | `max9cli doc <object>` (`--brief`, `--full`) |
| behaviour unclear | `max9cli help <object>` |
| object name unknown | `max9cli search "<description>"` |

`truth` prints each answer with its source (refpage, help patch, userguide) and path:line. Read its flags first: `refpage-vs-help-disagree` (the help patch wins), `ports-vary` (the port count follows the arguments), `refpage-silent` / `type-placeholder` (use the help and userguide lines, or say "undocumented in 9.2.0"). When two refpage lines contradict each other without a flag, the help patch's wiring and comments decide. Details and examples: `rules/lookup.md`.

| Operation | What to verify first |
|---|---|
| Create object | required args, defaults, valid `@` attributes; integer vs float mode (`rules/object-gotchas.md`) |
| Connect objects | outlet types (signal vs message), inlet count (`truth <src> <dst> -q "outlets and inlets"`) |
| Send message | the object understands it, which outlet answers |
| Set attribute | it exists, type, default, range, enum values |

**Verify after each operation.** Max can accept a command and still reject it; the console is the ground truth, and the CLI now reads it for you (step 3).

1. **Do the action** (create, connect, set attr, send message...)
2. **Verify it took effect** — `ls` for objects, `ga <var> <attr>` for one attribute, `get-connections` for wiring
3. **Console:** every command that changes a patch reads the Max console when it ends and exits 7 on an error line it caused (or that names nothing); lines naming other objects, or caught in another session's target patcher (agent 0.11.0 watches every targeted patcher), print as `console (other session...)` and do not fail it; `could not get parameter hub` (live.banks in standalone Max) prints as a warning. It waits until the log is quiet (about 150 ms); `sp`, `es`, `xs`, `ep` and the agent lock commands skip it. `--no-console-check` or `MAX9CLI_CONSOLE_CHECK=0` turns it off; `apply` keeps its own check. For a manual window, `OFFSET=$(max9cli console mark)` then `max9cli console read $OFFSET`. Error table: `rules/cli-traps.md`.

**Common silent failures:** `@attr` on gen~ operators (use positional args); `_parameter_*` attrs on non-live objects; `setattr` on read-only attrs (exportfolder, cpu); an object created as `jbogus` (wrong domain, e.g. `patcher` inside gen~); a connection to the wrong inlet index (no error, just wrong behavior).

## 3. Command Syntax

| Command | Syntax | Example |
|---------|--------|---------|
| `ao` | `ao <type> <x> <y> [args...] [--varname]` | `ao "poly~" 200 100 synth @voices 4 --varname poly1` |
| `ac` | `ac <type> <x> <y> [args...] --attr k=v [--varname]` | `ac live.dial 100 200 --varname cut --attr _parameter_longname=Cutoff` |
| `chain` | `chain "<type args>" "<type args>" --varnames a,b --x N --y N` | `chain "cycle~ 440" "*~ 0.5" ezdac~ --varnames osc,amp,out --x 100 --y 100` |
| `co` | `co <src_varname> <outlet> <dst_varname> <inlet>` | `co osc 0 amp 0` |
| `cob` | `cob <src:out-dst:in> [...]` | `cob osc:0-amp:0 amp:0-out:0` |
| `dc` | `dc <src> <outlet> <dst> <inlet>` | `dc osc 0 amp 0` |
| `sa` / `sba` | `sa <varname> <attr> <value>`; `sba` for box attributes | `sa poly1 voices 8`; `sba d1 presentation_rect 10 10 41 48` |
| `ga` | `ga <varname> [attr]` | `ga osc frequency` |
| `msg` | `msg <varname> <message> [args...] [--inlet N]` | `msg poly1 note 60 127`; `msg Add --inlet 1 10` |
| `rt` / `rc` | `rt <var> <args>` and `rc <var> <args>` are the same command: rebuild with new arguments (never the class: `rt osc "cycle~ 220"` is refused), keeping cords, also to unnamed boxes; the reply's `lost_cords` counts any the new text cannot take | `rt osc 220 0.5` |
| `es` / `xs` / `create-sub` | enter / exit a subpatcher; `create-sub <x> <y> <name> [--varname]` creates one | `es poly1` |
| `add-io` | `add-io <x> <y> <type> [--comment] [--varname]` | `add-io 50 50 inlet --comment "audio in" --varname in1` (no `inlet~`: an inlet carries signal when a signal is wired to it) |
| `apply` | `apply <spec.json> [--save]` builds a whole spec in one batch and proves it | section 7 |

- `--varname` on every object you will reference; prefix with the scope inside subpatchers (`v_`, `fx_`): `obj-3` in a subpatcher is not `obj-3` in the parent. Generated varnames have no spaces (`cycle_440_e5d5`); quote a varname you chose with spaces.
- Name every patcher-type object: a `--varname` and a patcher name as first argument (`gen~ name`, `poly~ voice`, `pfft~ proc 1024`). Arguments for each poly~ voice go after `@args`. `rules/patcher-types.md`.
- Write `@attr value` in the creation text so the box documents itself (`poly~ synth_voice @voices 4 @steal 1`).
- An argument that starts with `-` (negative number, `---bus` name) needs `--` right after the subcommand (`sa x _parameter_range -- -70 6`); it disables flag parsing for the rest of the call. `rules/cli-traps.md`.
- `ao` rejects missing required args (`poly~`, `buffer~`, `groove~` ...), integer-only args on math and pack objects (write `0.` or `f`), `coll` without `@embed 1`, `times~` and `max`. `ac`, `chain` and `batch` do not validate: apply the same rules by hand (`rules/object-gotchas.md`).
- A message box holding only a number: `ao message <x> <y> --varname V`, then `msg V set 1` (`ao "1"` fails).
- `ro` on a name that is not there logs a burst of console errors: read `ls` once and remove only what it lists.
- Not validated by the CLI: signal/message mismatch, unknown messages. `sa` fails on an attribute the object cannot read back.

## 4. Connections and Messaging

- Signal (`~`) outlets go to signal inlets; convert with `snapshot~` (signal to message) or `sig~` (message to signal). MSP inlets sum automatically: no `+~` to merge signals.
- Fan-out order from one outlet follows the destinations' positions (right to left), so moving a box changes it: use `t` (trigger), whose rightmost outlet fires first.
- Check the inlet count before connecting to inlet N (`truth` or `doc --brief`).
- `msg --inlet N` reaches inlet N through a temporary message box the agent removes again (the message is message-box text: `$1` and commas keep that meaning). In a patch, use `prepend`, not a `message` box with `$1` (quoted literally).
- UI objects: `setval` (triggers the parameter system), not `msg <var> set`.
- `send-named` (`snd <name> <message>`) reaches every `receive <name>`.
- Examples: `rules/connections-messaging.md`.

## 5. Navigation

- `lp`, `sp`, `get-context` (depth, path, is_root; not the file path).
- Run `es` alone, then operate in a separate call (do not chain `es` with `co`/`dc`). Wire from the parent after `xs`.
- Inside poly~ and pfft~, edits change the running voice only until `patch save-voice`: it writes the entered voice to its file and Max reloads every voice from it. `rules/patcher-types.md`.

## 6. Patch Save

```bash
max9cli patch save                # save to the patcher's own file
max9cli patch dirty               # check if unsaved changes exist
max9cli patch clean               # clear dirty flag without saving
```

`patch save` refuses a patcher without a file and a path other than the patcher's own (no save-as), and waits (up to 10 s) until the file on disk has changed before it reports `saved: true`; it exits non-zero if the file did not change (`--no-wait` skips the wait).

## 7. Building: `apply` and `batch`

For any build of more than a few objects, write one JSON spec and run `max9cli apply <spec.json> [--save]`: it validates the spec offline, checks the target, sends the batch (split into chunks of 16 objects when large), reads the patch back, reads the console, and with `--save` saves and compares the file. Exit 0 ok, 3 spec invalid, 4 wrong target, 5 batch error, 6 readback or saved-file mismatch, 7 console errors, 8 not saved. A cord whose port count the validator cannot know (`if`, `expr`, `live.gain~`) only warns and is caught by the readback; add `"io": [inlets, outlets]` to the object to have it checked first. Spec format, what blocks and what only warns, raw `batch`: `rules/builds.md`.

`batch`, `sab`, `cob`, `ac`, `chain` and `am` stop at the first failing operation, keep the earlier ones, and exit non-zero. `batch --rollback` removes what the batch created when it fails.

## 8. Where the Rest Lives

| Task | File |
|---|---|
| relaunching Max, force-quit, `lp` cannot see a window, `clp` fails, `.amxd` files | `rules/setup-recovery.md` |
| the full lookup table, `truth` flags, examples | `rules/lookup.md` |
| arguments starting with `-`, quoting, unnamed boxes and `avn`, `cob`, `rt`/`rc`, `sa` vs `sba`, console error table | `rules/cli-traps.md` |
| gen~, poly~, pfft~, bpatcher, subpatchers, `#1` arguments, naming patcher I/O | `rules/patcher-types.md` |
| top-level or subpatcher attributes, M4L attributes | `rules/patcher-attrs.md` |
| `live.*` controls: `_parameter_*`, defaults, appearance values | `rules/live-params.md` |
| device faces: comment bubbles, presentation mode, panels, colours | `rules/ui-faces.md` |
| `apply` specs, raw `batch` | `rules/builds.md` |
| signal vs message, fan-out, messaging examples | `rules/connections-messaging.md` |
| required args, integer vs float mode, argument ranges, wrong object names | `rules/object-gotchas.md` |
| `buffer~`, `dict` from the CLI | `rules/data-objects.md` |
| several agents on one Max (broker) | `rules/broker.md` |

Recipes: `recipes/INDEX.md`; check it before building a pattern you have not built before.

**Adding a rule:** a tested fact goes to the topic file it belongs to (or a new one listed above), or to your own notes. This core changes only for a rule that applies to nearly every session; a Go test keeps it at 150 lines or fewer and checks that every file named here exists.

## Working with Max and Live

These apply to every Max or Live action, with or without `max9cli`.

- Read the topic file section 8 names for the task before the first `max9cli` command. Prefer the aliases (`ao`, `sa`, `ls`, ...).
- First checks after a cold start: `max9cli version`, `lp`, `sp <patcher>`, `ls`. Copy the version `max9cli version` prints into results, notes and reports; never take it from older notes.
- Max runs in the background (`open -g`), never activated. Restart it only with `max9cli restart` (refused while another patcher is open) and only for a reason `rules/setup-recovery.md` lists; clear Max's dialogs without asking, but read the newest crash report first.
- Restart Live only with `live13cli restart` (refused while another client watches or the set is unsaved); force-quit only when it is stuck. After a force-quit, move (not delete) `CrashDetection.cfg`, `CrashRecoveryInfo.cfg`, `Undo/` and `Undo.lock` from the newest `~/Library/Preferences/Ableton/Live <version>/` to a temporary folder before relaunching, so no recover-the-set prompt appears.
- With Ableton Live installed, every Live version shares the bundle id `com.ableton.live`: address the Live you mean by app path in `open -a` and osascript, never by name.
- Max finds an external or abstraction by name only inside its search path (Options > File Preferences). Keep the search path small, since a large tree makes Max rescan for minutes. Add a new external's folder with Max quit, or open patches from the external's folder. Keep test patchers outside the search path.
- Close every patcher you are not using as soon as you are done with it, keeping only `bootstrap`: `max9cli clp <name>` after saving.
- `agent/max-agent.maxpat` is the runtime source of truth: editing `dispatcher.js` does nothing until it is re-embedded into the maxpat.
