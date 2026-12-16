# Changelog

## [Unreleased]

## [0.13.2] - 2026-12-16

Max 9.2.2 and two parameter attributes; agent 0.13.2, max9cli.server 0.3.3 (unchanged). Each fix has a test that fails on 0.13.1, named in brackets. Tested on Max 9.2.2. Relaunch Max after installing (the agent changed), then run `sp` again in every session. After updating Max, rebuild the knowledge database with `dbbuild/`.

### Added
- `rules/live-params.md`: the five Parameter Visibility values and which ones reach Push, `_parameter_enum_names`, and the `live.banks` `dictionary` message of Max 9.2.2.

### Changed
- The README's database counts are for Max 9.2.2: 5,131 help patches (5,129 in Max 9.2.1); objects, articles, JS classes and Live Object Model classes are unchanged.
- Corrected rules and recipes: the order in which one outlet reaches several objects, enum items with spaces, `sa` on `bpatcher`, changing a `buffer~`'s channel count, keeping edits made inside `poly~` (`patch save-voice`), saving to another path, and a second `bootstrap` window.

### Fixed
- `ga` shows `_parameter_invisible` (Parameter Visibility) and `_parameter_enum_names` on `live.*` objects. Max leaves both out of its attribute list, so `ga` left them out. [`ga reads _parameter_invisible and _parameter_enum_names`]
- `sa <menu> _parameter_enum_names "First Second"` saves two names. It saved one, "First Second". [`sa splits _parameter_enum_names into items, as it does _parameter_range`]
- `apply` accepts `_parameter_enum_names`; it refused the spec with E-ATTR. Give names with spaces as a JSON list. [`TestApplyAcceptsParameterEnumNames`]

## [0.13.1] - 2026-12-14

Agent fixes from an audit of the v8 agent; agent 0.13.1, max9cli.server 0.3.3 (unchanged). Each fix has a test in `agent/dispatcher_test.mjs` that fails on 0.13.0, named in brackets. Tested on Max 9.2.1. Relaunch Max after installing (the agent changed), then run `sp` again in every session.

### Changed
- `chk` and the signal check that `ao` runs on every 10th signal box are one analysis. Both now count `limi~` as a limiter, warn about a missing limiter only when a signal cord feeds a `dac~`, and see a cord from a box to itself as a feedback loop. `ao` warnings use `chk`'s wording. [`limi~ before dac~ counts as a limiter for chk and add_object alike (F-20)`, `a dac~ with no cord into it warns neither in chk nor in add_object (F-20)`, `a signal box corded to itself is a feedback loop for chk and add_object (F-20)`]
- The smoke test sends the listener, parameter listener, matrix cell, image and `lapi_set_mode` actions through `raw` instead of listing them as not reachable from the CLI.

### Fixed (agent)
- `encapsulate` keeps whole-number arguments as written: `/ 2` and `pack 0 0` came back as `/ 2.` and `pack 0. 0.`. [`encapsulate keeps whole-number arguments of / and pack as written (F-1)`]
- `encapsulate` refuses a subpatcher name already in use, before changing anything. A second call with the default name rebuilt its boxes inside the first subpatcher. [`encapsulate refuses a subpatcher name already in use and changes nothing (F-2)`]
- `encapsulate` refuses boxes whose state is not in their text (gen~, gen, mc.gen~, v8.codebox, codebox, rnbo~, bpatcher, live.* and any `@embed 1` box), as it already refused a filled `[p]`. It copied the text only and lost the code, data or settings. [`encapsulate refuses boxes that keep state outside their text and changes nothing (F-4)`]
- `io` reports a box's own inlet and outlet counts. It counted the ports with a cord, so an uncorded `+` read 1 inlet. [`io reports the box's port counts, with or without cords (F-3)`]
- Two sessions on one patch keep their own preflight: one session leaving the patch reset the other's, and its next `ao` got PREFLIGHT REQUIRED. [`another session leaving a shared patcher keeps this session's preflight (F-5)`]
- Two patchers with one name (two `[p sub]`, unnamed windows) keep their own layout state; `ao … auto` placed the first box of an empty one far down. [`two subpatchers with one name keep their own preflight and auto position (F-6)`]
- `session destroy` drops the session's unlock, so the next client using that id no longer edits the agent's own patcher. [`session_destroy drops the destroyed session's unlock (F-7)`]
- An unlocked session is told when its target was closed. [`an unlocked session is told that its target was closed (F-8)`]
- A session inside a subpatcher that another session removed gets TARGET CLOSED instead of working on a freed patcher. [`a session inside a subpatcher another session removed is told its target is gone (F-16)`]
- `clp` refuses `(unnamed)` and `(unsaved)`, the placeholder names `lp` prints, as `sp` does. It could close another session's patcher. [`clp refuses the placeholder names lp prints for a window without a name or file (F-9)`]
- `chk` no longer names unnamed boxes: it labels them in its report only. The names it gave stayed in the patch. [`chk names no box: unnamed boxes are labelled in the report only (F-10)`]
- `chk` passes a delay loop with a gain below 1 and flags `tapout~` straight into `tapin~`; the rule was inverted. [`chk passes a delay loop with a gain below 1 and flags unity feedback (F-11)`]
- `chk` reads `comb~` feedback from its fifth argument, not the gain. [`chk reads comb~ feedback from the fifth argument (F-12)`]
- `cn` on a missing box fails (exit 2, "Object not found"), as `io` does; it exited 0. [`cn on a missing box replies success false, as io does (F-13)`]
- Object and parameter listeners no longer send replies under ids no client waits for. Read their values with `raw listener_getvalue` or `raw param_listener_getvalue`. [`a listener change sends no reply under an id no client waits for (F-14)`]
- `buf-create` creates the buffer~; it only bound to an existing one and replied `created: true`. [`buf-create creates the buffer~, then sizes it in samples (F-17)`]
- Session ids such as `constructor`, `toString` or `__proto__` work like any other id. `sp` never replied and other commands reported SESSION EXPIRED. [`a session id naming an inherited object member is an ordinary session (F-18)`]
- The `task_create` action refuses `repeat_count`, which Max ignores there, and points to `task-repeat`. `task-create` never sends it. [`task_create refuses a repeat count it cannot set (F-19); folder_open of a missing path still opens`]

## [0.13.0] - 2026-12-14

The planned batch in `apply --dry-run --json`; agent 0.12.3 and max9cli.server 0.3.3 (both unchanged). Tested on Max 9.2.1. Only the CLI changed: no Max relaunch is needed.

### Added
- `apply --dry-run --json` lists the planned batch as `operations`, in send order and in the array form `batch --file` reads, and the box attributes of a `"box_via": "sba"` spec as `box_attributes`. The JSON held only the spec, exit code, request count and time; the plain output already showed both. [`TestApplyDryRunJSONListsOperations`, `TestApplyDryRunJSONListsBoxAttributes`]

## [0.12.3] - 2026-12-14

Faster box placement in large batches; agent 0.12.3, max9cli.server 0.3.3 (unchanged). Output and box positions are unchanged. Tested on Max 9.2.1. Relaunch Max after installing (the agent changed), then run `sp` again in every session.

### Performance

Measured on an Apple silicon Mac in the Node test harness: one batch of `print` adds, time spent placing boxes, median of 7 runs. The real Max host spends more per box, so its share of a live batch is smaller. Every box lands where 0.12.2 put it, checked on these cases and on 1,200 random patches.

| Case | 0.12.2 | 0.12.3 |
|---|---|---|
| Placing 1,000 boxes, one per row (agent) | 11.4 ms | 1.7 ms |
| Placing 3,000 boxes, one per row (agent) | 41.2 ms | 4.6 ms |
| Placing 1,000 boxes over 10 rows (agent) | 13.6 ms | 4.7 ms |
| Placing 3,000 boxes over 10 rows (agent) | 50.9 ms | 26.6 ms |

## [0.12.2] - 2026-12-14

Agent fixes for cords from a box to itself; agent 0.12.2, max9cli.server 0.3.3 (unchanged). Each fix has a test that fails on 0.12.1, named in brackets. Tested on Max 9.2.1. Relaunch Max after installing (the agent changed), then run `sp` again in every session.

### Fixed (agent)
- A cord from a box to itself now shows in `ls`, `cn`, `io` and `patchlines`, is shaped by `cs`, and survives `encapsulate`. Max lists such a cord under inputs only, and these commands read the outputs. [`a cord from a box to itself shows in ls, connections, io, patchlines and cord-shape`, `encapsulate keeps a cord from a moved box to itself`]
- The agent reads a box's cords once per use and copies them: Max rewrites the cord entries of an earlier read when a box's cords are read again. [`recreate_with_args keeps a cord to another box and one to itself`; the test fake now rewrites earlier entries the same way]

## [0.12.1] - 2026-12-14

A bug-fix release from an audit of every layer; agent 0.12.1, max9cli.server 0.3.3 (unchanged). Each fix has a test that fails on 0.12.0, named in brackets. Tested on Max 9.2.1. Relaunch Max after installing (the agent changed), then run `sp` again in every session.

### Changed
- `apply` refuses a spec that names a box under both `"remove"` and `"objects"` (exit 3, nothing sent); it deleted the box. [`TestApplyRemoveAndObjectsSameNameIsABadSpec`]
- `apply` refuses a spec file with text after its first JSON object (exit 3); a second spec in the file was ignored. [`TestSpecConcatenatedDocumentsAreRejected`]
- `apply` refuses a UI box (`live.*` or a content box) whose class differs from the spec under the same name (exit 6, nothing sent); it kept the wrong box. A `flonum` (reported by Max as `number`) and an `mc.gain~` (reported as `gain~`) still match their spec. [`TestApplyClassConflictOnUIBox`]
- `encapsulate` refuses a `[p]` box with objects inside, as `rt` and `rc` do; it emptied the subpatcher. An empty `[p]` is still encapsulated. [`encapsulate refuses a subpatcher with objects inside`]
- `db verify` checks the integrity of the whole file and exits 2 on damage; it read only the metadata (about 2 s on the 152 MB database). [`TestDBVerifyFindsDamageOutsideMetadata`]
- `search`, `doc search`, `help search` and `guide` print `{"results": [], "total": 0, "limit": N}` with `--json` when nothing matches; stdout was empty. [`TestSearchCommandsEmptyJSON`]
- `truth` exits 3 (silent) when the list asked for has no entries, such as inlets on a refpage without any. [`TestTruthListQuestionWithoutEntriesIsSilent`]
- `session new`, `session show` and every command sent to Max fail when no session ID can be stored in the shared session file; they went on with an ID no later command would find. [`TestSessionCommandsFailWithoutAWritableFile`]

### Fixed (command)
- `apply` with a relative spec path targets that file, not another open patcher whose path ends the same way. [`TestApplyRelativeSpecPathNamesTheWorkingDirectoryFile`]
- `apply --save` skips the save when the batch, readback or console check failed, so a half-built patch is not written. [`TestApplyDoesNotSaveAFailedBuild`]
- `apply` stops (exit 4, nothing sent) when the agent refuses to list the target; a refused readback is one `READBACK` mismatch. [`TestApplyRefusedListing`]
- `apply` creates a replacement box once on trial before a class change removes the original; when that fails it stops (exit 5) and the original and its cords stay. [`TestApplyFailedClassChangeKeepsTheBox`]
- `apply` names boxes first for suffixed listing labels such as `obj-3-1`. [`TestApplyNamesBoxesForSuffixedLabels`]
- Array box text keeps the spelling of its numbers: `25.0`, `1e3` and `0.10` reach Max as written. [`TestSpecTextArrayNumbersKeepTheirSpelling`]
- `doc list --prefix` treats `%` and `_` as literal text. [`TestListObjects_PrefixIsLiteral`]
- `guide` totals count every match, so the total no longer shrinks with `--limit`. [`TestSearchGuides_TotalCountsEveryMatch`]
- `truth` keeps refpage text between `<` and `>`, such as the fields of `live.step fetch` and the operators of `expr`. [`TestTruthKeepsLiteralAngleBrackets`]
- Commands started at the same moment in a new session share one session ID. [`TestConcurrentFirstCallersShareOneID`]

### Fixed (broker)
- A numeric request `id` above 2^53 and numbers in params pass through unchanged. [`TestForwardKeepsLargeNumericID`, `TestForwardKeepsParamNumbers`]
- A readonly claim no longer blocks an exclusive one taken after it. [`TestReadonlyCoexistsInEitherOrder`]
- Every reply to an agent has its own write deadline, and a failed write closes the connection. [`TestEveryAgentWriteHasItsOwnDeadline`, `TestFailedAgentWriteClosesTheConnection`]
- A dropped connection releases every claim and transaction it held; only the first was released. [`TestDisconnectReleasesEverythingTheConnectionOwns`]

### Fixed (agent)
- `session destroy` removes the session it names; it removed the caller's. [`session_destroy removes the session named in params`]
- A batched message to an inlet other than 0 goes to that inlet and checks patcher protection, as the single command does; it went to inlet 0. [`a batched send_message_to_object honours inlet`]
- `rc` / `rt` keep the cords from a box to itself and count each once; Max lists such a cord under inputs only, and it was dropped without being reported as lost. [`recreate_with_args keeps one cord from a box to itself`, `recreate_with_args counts each cord from a box to itself once`]
- A listing that fails while reading cords releases its temporary names. [`a listing that fails while reading cords releases its temporary names`]
- `avn` gives a box the suffixed label `ls` showed (`obj-1-1` when a box is already named `obj-1`); it gave the taken name. [`on a name collision assign_varnames gives the suffixed label`]

## [0.12.0] - 2026-12-09

A reliability and performance pass over every layer: the socket server, the broker, the database, the CLI and the agent; agent 0.12.0, max9cli.server 0.3.3. Each fixed bug has a test that fails on the code before the fix. Tested on Max 9.2.1 (smoke test 205/205). Relaunch Max after installing (the external and the agent changed), then run `sp` again in every session.

### Added
- `cord-shape` (`cs`): `lineup` (Align Connections), `route` (Route Patch Cords), `clear` (Remove All Segments) or `points x y ...` for one cord or every cord of the target patcher, through `script sendpatchline` sent to the patcher from the v8 agent. No external rebuild, no window focus, boxes stay where they are. README no longer says cord midpoints cannot be set at runtime.
- `docs/demo/`: a GIF of a patch built live from the terminal (`build-patch.gif`) and the scripts that record it again (`record-demo.sh` films only the patcher window and adds the commands as captions; needs ffmpeg and Swift).
- `restart`: quits Max cleanly, reopens `agent/bootstrap.maxpat` in the background and waits for the agent. Refused (exit 2) while any patcher other than bootstrap is open, since a quit drops every session's targets; `--force` skips the check. It never force-quits: exit 1 when Max does not quit within 30 s. Measured on Max 9.2.1: quit 2.6 s, relaunch to agent 6.6 s.
- Tests: Node tests for the agent dispatcher (`agent/dispatcher_test.mjs`, 21), a pipelined-burst and a 32 MB reply test for max9cli.server, and reliability tests in every Go package.

### Changed
- `cs` is `cord-shape` only. `create-sub` had the same alias, but cobra already ran `cord-shape` for it; `create-sub` keeps its full name. README, RULES.md and rules/patcher-types.md no longer say `cs` creates a subpatcher.
- `doc a b --json` prints one JSON array when there is more than one result (it printed several JSON documents in a row). One result still prints one object.
- `doc`, `lom` and `jsapi` report "not found" as `Error: [not found] <name>` and exit 1 through the normal exit path (they called `os.Exit` inside the command).
- `version --check` exits 1 on a stale database or agent, as documented (it exited 2).
- Numeric arguments are checked before anything is sent: `connect a x b 0`, `set-number n abc` or `buf peek b 0 1.5` are refused instead of sending 0. Inlet and outlet numbers must be 0 or more, in commands and in `apply` specs.
- `lapi call <path...> -- <function> [args...]` passes the words after `--` as the function and its arguments, as the help always said.
- The default database path honours an absolute `XDG_DATA_HOME`; a database already under `~/.local/share/max9cli` is still found.
- `enter-sub`, `exit-sub`, `enter-parent`, `add-io` and `autofit` report a missing object, a missing parent, the top level or a bad `io_type` as an error, exit 2 (they posted it to the Max console and returned success).
- `doc search` lists the best matches first: a match in the name ranks above one in the digest, then the body. The results came in database order, and `--limit` kept whichever came first ("filter" gave change, console, stripnote).
- `rt` / `rc` on a `[p]` box with objects inside is refused: recreating it emptied the subpatcher.
- `bootstrap` is a protected patcher like `max-agent`: edits there need `agent-unlock`.
- The transport face shows a fixed turquoise play button while the server runs. Its breathing animation redrew 30 times a second and kept Max at 15-20% CPU while idle; Max now idles at about 2.5% (Max 9.2.1, bootstrap only).
- `add-io` help names the two types it accepts, `inlet` and `outlet`; RULES.md showed `inlet~`, which the agent refuses.

### Fixed (max9cli.server)
- A reply it could not build or queue (out of memory) now closes that client instead of leaving it waiting.
- Pending replies are answered in request order and capped at 4,096 per client.
- Request chunking no longer cuts inside a run of UTF-8 continuation bytes.

### Fixed (broker)
- Reads and writes to Max time out after 30 s.
- A non-string request `id` comes back unchanged, and an over-long line is reported.
- A stale or unreadable PID file no longer stops `serve`. `broker stop` signals the PID only while a broker answers on its socket.
- Transport writes the session file atomically.

### Fixed (database)
- `doc` on an object with no category (5 objects in the 9.2.1 database, e.g. `jit.gl.meshwarp`) failed with a scan error.
- Searches no longer fail with an FTS5 syntax error on words such as `a-b`, `name:x`, `(` or a lone `AND`.
- Prose such as `<none>` or `<default>` in reference text is kept instead of stripped as a tag.
- `db install` refuses a database of another schema version and reports a failed write at close.

### Fixed (command)
- `apply` waits for a readable file after `--save`, refuses a spec without `"patcher"`, stops when replacing a box fails, and checks nested `"patcher"` specs.
- `patch save <relative path>` is no longer refused.

### Fixed (agent)
- Every 10th signal object added outside a batch failed with `result_data is not defined` instead of running the signal-safety check. That check never saw `[*~]` (it reports maxclass `times~`), so a gain above 1 went unflagged.
- A request parameter named `id`, `action`, `session_id` or `request_id` no longer replaces the request's own. An unknown object type gets one error reply instead of two.
- Entering a subpatcher no longer writes the parent's layout counters into the subpatcher's state. A request that fails still saves the session state.
- Long replies are no longer cut inside a UTF-16 surrogate pair.
- `cord-color` works on a cord from a box to itself. An expired session's `agent-unlock` is dropped with it. `lp` lists two open patchers that share a name and path.
- `ls` gives a cord to an unnamed box its listing label (the destination was empty when the box came later in the patch), and a label never repeats a name a real box has.
- In a batch, `move_object` on a missing box is reported as an error (it counted as done), and `patcher_getattr` / `patcher_getattrnames` return their values.
- `rc` / `rt` keep the old box when the new text makes no object (it was removed first, then lost).
- Message text with a leading space or a lone `.` no longer gives an empty word or NaN. `sba` ignores spaces around numbers (`"1 2 "` set three values).
- The large-patch warning counts the patcher being edited (it counted the agent's own patcher).
- `m9helper.js` frees its SnapshotAPI when the call fails. `transport-ui.js` stops its redraw task when the box is deleted.

### Fixed (tools)
- `agent/embed_dispatcher.py` checks the maxpat before writing anything, writes both files atomically, and rewrites a CRLF `dispatcher.js` with LF so its hash matches `max9cli version`.

### Performance

Measured on an Apple silicon Mac with Max 9.2.1. Agent rows run in the Node test harness; the others are stress cases from the test suite or timed commands. Output is unchanged.

| Case | 0.11.0 | 0.12.0 |
|---|---|---|
| `ls` on 1,000 boxes (agent) | 4.8 ms | 1.3 ms |
| Autofit placing a box in a 5,000-box row (agent) | 29.7 ms | 0.13 ms |
| 32 MB reply from max9cli.server | 2,054 ms | 210 ms |
| Broker memory per short connection | 4.2 MB | 67 KB |
| `apply` validation, 23-object spec | 384 ms | 31 ms |
| `truth` for one object / four objects | 126 / 472 ms | 32 / 96 ms |
| `batch --rollback` name checks, 11 planned objects | 34 round trips | 5 round trips |
| Max idle CPU with only the bootstrap open | 15-20% | about 2.5% |

`ls` reads each box's text while listing, with no JSON round trip and no lookup per box. Batch sub-operations no longer send replies nobody waits for. Autofit finds the first free spot in one sweep and no longer stops after 20 shifts with the box still overlapping. max9cli.server sends a large reply from a per-client offset instead of moving the unsent rest after each partial send. The broker's read buffer starts at 64 KiB and grows to the same 4 MiB limit. `apply` reads the corpus counts of the spec's classes only. `truth` scans the user guide once per sentence and builds context only for the hits shown. `batch --rollback` checks names with one listing per phase. The transport face no longer animates while the server runs.

## [0.11.0] - 2026-12-08

Security fixes for the broker, the socket server and file handling; agent 0.11.0, max9cli.server 0.3.2.

### Security
- The broker (`max9cli serve`) listens on a Unix socket, `~/.max9cli/broker.sock`, instead of TCP ports 7400-7410 on 127.0.0.1. Any local process could reach the TCP port, an HTTP request from a web page included, and every JSON line it sent was forwarded to Max, where the agent can run JavaScript. The socket's folder is 0700 and the socket 0600, a connection from another user is closed before it is read (peer uid check, as in max9cli.server), and a line that is not JSON closes the connection. `serve --port` and `~/.max9cli/broker.port` are gone; the CLI finds the broker by its socket.
- The broker matches each reply from Max to its request by `id` and drops a late reply to a request that timed out; before, that reply could be handed to the next request.
- The CLI dials the Max socket and the broker socket only when the path is a socket owned by the current user with no group or other permission bits; a symlink or a regular file is refused.
- max9cli.server 0.3.2: a request whose next 16,000 bytes were all UTF-8 continuation bytes made the external write past its buffer without end (heap overflow, Max hung). A chunk with no sequence start in reach is now cut at 16,000 bytes, and the loop stops at the number of atoms it allocated.
- `external/build.sh` fetches max-sdk-base at a pinned commit and stops when the checkout is at any other commit.
- `new-patcher` creates its file with `O_EXCL`: a dangling symlink at the path is refused instead of followed.
- The knowledge database path reaches SQLite as an escaped `file:` URI, so `?`, `#` or `%` in the path can no longer change how the file is opened.
- `truth` reads notes only from `MAX9CLI_REPO/knowledge/`; without `MAX9CLI_REPO` it used to search the `knowledge/` folder two levels above the binary. Its evidence line says "repo note".

### Fixed
- A session with no target, or whose target was closed (by `clp` or by hand), now gets `NO TARGET` or `TARGET CLOSED` on every command that reads or edits a patch; it used to act on the agent's own patcher in silence (`ls` listed the agent). `patcher_setattr`, `setboxattr` and the other setters now pass the protection check too.
- Console check: the agent keeps a hidden `[console @patcherfilter]` for each targeted patcher (`console_owned` action), so an error line caught in another session's patcher no longer fails this session's command with exit 7 (3 of 3 before, 0 of 3 after). `could not get parameter hub` prints as a host-only warning. `sp`, `es`, `xs`, `ep` and the agent lock commands skip the 150 ms console wait (`sp` about 170 ms -> 12 ms).
- `ao` fails on a refused request (exit 0 before, and `--json` printed nothing).
- Coordinates must be numbers in `ao`, `ac`, `am`, `mo`, `cs` and `add-io` (`ao prepend note 200 220` made `[prepend 220]` at x=0). Generated varnames have no spaces. `ac`, `chain` and `am` run the object validator; `js` and `jsui` print a legacy warning.
- `apply` updates objects already in the patcher in place (attributes, box text through `rc`, cords) instead of adding a duplicate; `remove` tolerates boxes already gone; a JSON list attribute keeps its items (`["Osc 1 Shape", "Osc 2"]` is two enum items); the saved-file check reads `parameter_enum`, compares lists item by item, flags a number saved as a symbol, and accepts a 0..127 range Max does not save; it waits for the console to be quiet before reading it.
- `sa` saves a numeric value as a number when the attribute holds a number (`_parameter_initial 16`), and splits `jsarguments` / `args` into atoms.
- `rt` / `rc` keep cords to boxes without a scripting name, report the cords actually restored (`lost_cords`), and refuse text that repeats the object's class (`[+ + 3.]`).
- `set_message_text` fails on a box that is not a message; `remove_object` takes `ignore_missing`.
- README: the Overview no longer promises JS API and LOM classes the public build does not have; `jsapi list`, `lom list`, `lom tree` were listed under names that do not exist (`jsapi-list` ...).
- A symlink to the binary (for example one on PATH) finds `max.sock` next to the real binary: `DefaultSocketPath()` resolves symlinks, as `max9cli.conf` lookup already did. It fell back to `~/.max9cli/max.sock` and `health` exited 2.
- Broker client: a request is re-sent on the direct socket only when the broker cannot be dialed. A broker that took the request and then dropped the connection or timed out made the CLI send it a second time (one `ao` built two objects, exit 0); it now reports the error and says the request may have run. The broker request uses the caller's timeout instead of a fixed 15 s.
- `health` before Max's main thread has run once (server value -1) says `BUSY (main thread has not run since the server started, up N s)`, and a timeout's diagnosis says the same; it printed `last ran -0.0 s ago`.
- `console read` and the console checks read Max.log lines up to 4 MB and report a read error; a line over 64 KB ended the read silently and hid every line after it.
- `console read` takes the offset as optional: with none it prints the last 40 lines; `--tail N` keeps the last N (with or without an offset).
- `help <object> --full` prints every tab's comments under a heading per tab; it printed the same tab list as `help <object>`. Tabs with no digest showed `0 comments` (a NULL digest made the row scan fail silently); they show their real count. `help <command>` (`help apply`, `help patch save`) prints that command's help when the name is not a Max object in the database.
- `patch save-voice` reads the voice file's state before sending `save_voice`, so a file Max wrote before the reply no longer makes it wait the full 10 s; like `patch save`, it fails when the file never changes.
- Help texts: root `max9cli --help` describes the tool (it said "knowledge database CLI"); `msg --inlet` says a temporary message box (not `[t a]`); `patch save` points to `max9cli np` for a new patch; `sk-call`/`sk-batch` say v8ui (not jsui); the no-socket error says bootstrap instead of a retired patch name.

### Added
- The database build downloads the Live Object Model reference (45 classes) from docs.cycling74.com, because Max does not install it; `lom`, `lom list` and `lom tree` work after a normal build. Canonical paths and the Parent.Child hierarchy are filled in.
- The public database builder (`dbbuild/`) includes the v8 JS API from Max.app's code editor declarations (39 classes, 493 methods, 208 properties for Max 9.2.1), so `jsapi` works without the web reference.
- `ls --names` (one scripting name per line), `--class C` (repeatable filter) and `--compact` (one line of JSON: name, class, text, position, cords as `[src, outlet, dst, inlet]`). On 200 objects: `--compact` 13.6 KB against 71.5 KB for `--json`, `--names` 890 bytes.
- `max9cli --help` lists commands in seven groups (targets, build, read, messages, data, knowledge, console and system); Cobra's own `help` no longer appears beside max9cli's, and `max9cli help` with no argument prints the root help.

### Changed
- Session isolation is agent-neutral: `MAX9CLI_SESSION_ENV` (or `session_env = NAME` in a `max9cli.conf` beside the binary) names the variable an agent sets per session, and each value gets its own target (IDs prefixed `env_`). The one agent's variable that earlier versions read built in is gone: name yours instead. Session IDs from it are now prefixed `env_`, so a running agent session runs `sp` once after updating.
- The transport face in the agent's window (`agent/transport-ui.js`) is redrawn in the cardamien look: panel ground, CD mark with its Wave, "max9cli" in lower case, turquoise play while running, vermilion stop when stopped, the state written under it; clicks only below the header. It asks max9cli.server 0.3.1 for the server state at load, so a script reload no longer shows a wrong state. Captures in `docs/design/`.

### Removed
- The Node transport (`agent/server.js`, `agent/package.json` and the `node` / `external` switch in `[p Network]`). `max9cli.server` is the only socket server.
- The 11 `snapshot_*` agent stubs that only threw (`snap` goes through `snapshot_call`), the `fetch_test` alias; `file_open_dialog` is refused (it blocked the agent on a modal dialog).
- `tx begin` / `tx end`: stubs that only printed a placeholder. The broker's unused parts are gone: health-monitor `Ping`/`Reconnect` and the backoff helper (never called), the never-filled transaction queues, and a Max connection field that was never set. `Broker.Stop()` now closes the connection to Max that the broker actually holds. The broker's patcher locks (`tx_begin`/`tx_end` messages) remain.

### Docs
- README lists the 37 commands its tables missed and the agent's real action count (249); obsolete rules removed (`clp` on spaced names, closing bootstrap with osascript, poly~ edits and `attr_comment` "not persisting").
- README Installation: link the binary onto PATH (`ln -s "$PWD/max9cli" ~/.local/bin/max9cli`); the link finds `max.sock` beside the real binary.
- README: a spec's `msgs` and object text send arbitrary Max messages, so applying someone else's spec means running their program. The broker no longer claims scope isolation (registrations are not checked against forwarded requests). Installation names its prerequisites, says when the quarantine flag needs clearing, and what to do when Max refuses the external.

## [0.10.0] - 2026-11-27

The limitations pass: console check, agent fingerprint, chunked and faster builds, any inlet, snapshots of the target, voice saving, cord colour, `raw`. Agent 0.10.0, max9cli.server 0.3.0. Smoke test 205/205 with Max in the background.

### Added
- `new-patcher <path.maxpat>` (`np`): writes an empty patcher in Max's own layout (about 350 bytes), opens it in `/Applications/Max.app` in the background, waits until `lp` lists it and targets it; refuses an existing file; `--no-open`, `--no-switch`. Max opens any `.maxpat` under 256 bytes in its text editor (measured: 254 and 255 bytes as text, 256 to 258 as patchers), and hand-written empty patches were under it. `smoke_test.sh`, RULES.md 1.3, the `poly-voice-simple` recipe, the `patch save` refusal and the 2026-11-09 bench helper now use it.
- Automatic console check: every command that sends a changing action marks Max.log before it and reads it once the command ends; an error line it caused, or one that names nothing, prints as `CONSOLE ...` and exits 7. Lines naming other objects print as `console (other session?)` without failing. It waits for the log to be quiet for 150 ms (Max wrote the line 20-45 ms after the CLI had its answer, Max 9.2.1). `--no-console-check` / `MAX9CLI_CONSOLE_CHECK=0` opt out; `apply` keeps its own spec-filtered check. Measured: `msg osc nonsense` exited 0 before, 7 now; a clean `msg` takes 199 ms instead of about 55 ms.
- `console read` reads a rotated Max.log from the start when the mark is past its end.
- `version` prints the git commit the binary was built from (`+dirty` for uncommitted changes) and compares the running agent with `agent/dispatcher.js`: `embed_dispatcher.py --write` writes `AGENT_CODE_HASH` (sha256 of the file with the value blank, 12 hex), the new `agent_version` action returns it, `version` reports `matches the source` or `STALE`. `--check` also fails on a stale agent; `--offline` skips the agent. The `AgentVersion` constant is gone (it never contacted the agent).
- `apply` splits a large spec into batches: up to 16 objects each (`live.*` counts 2), each object with its settings, then cords in batches of 200; error indexes are mapped back to the whole spec. A spec that fits one chunk still goes as one batch. Measured in Max 9.2.1: 200 objects and 199 cords in 14 chunks, 2 s, exit 0; the same size in one batch timed out with nothing built (2026-11-24).
- `msg --inlet N`: reaches any inlet through a temporary message box corded to it, then removed, dirty state restored (new agent function `send_message_to_inlet`). `[t a]` was tried first: Max refuses its cord to `[+]`'s number-only right inlet. Measured: `[+ 1.]` right inlet 10, left 5, outputs 15; patch left clean with its 2 boxes and 1 cord.
- The console check joins Max's one-word-per-line log runs (`connecting` / `outlet` / `1` ...) into one line.
- `raw <action> ['<json params>']` sends any agent action, with the same refusal handling and console check: 39 agent actions had no CLI command. `smoke_test.sh` now calls 24 of them through `raw` (getvalueof, wind_*, max_*, buffer_*, dict_*, getattrattr, setattrdefault, attrname_forstylemap ...); 15 remain listed as unreachable (snapshot_* refused anyway, listener, jitter cell and image actions that need ids from earlier steps). Smoke test without a screen: 201 checks, 201 pass (`max-msg checkpreempt` now passes its receive name, per the refpage).
- `patch save-voice`: inside a `poly~` or `pfft~` (after `es`), writes the voice patcher to its own file; Max reloads every voice from it, so CLI edits inside voices now last (new agent action `save_voice`; route from the probe report). Tested on `poly~ pvoice 2` and `pfft~ fvoice 1024`; refused outside a voice and for a voice with no file.
- `snap` works on the target patcher: `list`, `save`, `restore <slot>`, `delete <slot>`, `setname`, `call <method> [args]`. SnapshotAPI snapshots the patch that holds the calling script, so the agent creates a bare `[v8]` in the target's top patcher, loads `agent/m9helper.js` into it with `compile <path>`, makes one synchronous call (answer through the Global `max9cli_helper`) and removes it. Measured: a `live.dial` at 10, `save`, set to 77, `restore 0` gave 10; the helper left no box behind. Smoke test: 205 checks, 205 pass.
- `cord-color <src> <outlet> <dst> <inlet> r g b [a]` (alias `cc`): colours a patch cord, saved with the patch. max9cli.server 0.3.0 adds a `cordcolor` message that finds the two boxes by temporary unique scripting names in every open patcher (subpatchers included) and sets `patchlinecolor` (the probe found `jpatchline_set_color` returns -1 and a runtime `color` does not win); the agent puts the boxes' own names back. Measured: a root cord red and a subpatcher cord green, both saved as `color`; a cord that does not exist is refused. Needs a Max relaunch after the rebuild.
### Fixed
- Batches were O(n^2): after each add the overlap search read `.rect` off every box in the patch. During a batch it now searches a cache of plain rects built once per patcher (dropped by any op that can move or remove boxes). Measured in Max 9.2.1, adds with no explicit position: 300 / 600 / 1000 objects 0.27 / 0.36 / 0.43 s, against 0.23 / 2.37 / 12.98 s before (probe report 2026-11-27).
- `lp` and `sp` saw only bootstrap: a patch opened afterwards with `open -g` was invisible, so `sp` answered `Patcher not found` and `smoke_test.sh` stopped at its probe. Cause, measured in Max 9.2.1: `Wind.next` only walks towards older windows (bootstrap is usually the oldest), and `max.frontpatcher` is null until Max has been the active application once. The agent now asks `max9cli.server` 0.2.0 for every patcher window (`patchers` message, read in C with Max in the background) and keeps the walk as the fallback for the `node` transport. Smoke test: 177 checks, 176 pass, 0 fail (the one console error is its own `max-msg checkpreempt` line).
- `smoke_test.sh` opens its probe with `/Applications/Max.app` by path.

### Docs
- README Limitations: undo has no headless route and the max9cli undo log was declined; LiveAPI / `live.banks` need an agent inside Live (separate project). `rules/cli-traps.md`: why `[console @patcherfilter]` does not replace `Max.log` (it misses `No such object`).
- `rules/setup-recovery.md`: the window paragraphs rewritten from the measurements (replaces the 2026-11-25 entry that called `Wind.next` null on every window); a window titled `<name>.maxpat` is Max's text editor, listed as `(unnamed)`. RULES.md section 1.3: how to write a probe patch Max opens as a patcher.

Earlier development happened in a private repository; this public history starts at 0.10.0.
