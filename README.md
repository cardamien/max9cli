# max9cli

Drive a running Max 9 from the terminal: create, wire, configure and check patches, and look up what the installed Max says about any object. Built for coding agents as much as for people. MIT licensed, macOS only, by cardamien. Not affiliated with Cycling '74 or Ableton.

**Version:** 0.12.0 (agent 0.12.0, max9cli.server 0.3.3) | **Go:** 1.26.1+ | **Requires:** Max 9 on macOS

Working rules for agents: `RULES.md` (the short core), then the topic file its section 8 names (`rules/`). Changes: `CHANGELOG.md`.

![A patch built live, one max9cli command at a time](docs/demo/build-patch.gif)

*Fifteen commands build an oscillator patch in a running Max: objects, cords, a dial, then a save. Recorded by `docs/demo/record-demo.sh`.*

## Overview

max9cli provides 184 commands over the agent's 249 actions (`raw` reaches any of them by name) across two domains:

- **Patch Control** — Create, wire, configure, and query Max objects in a running Max instance via Unix Domain Socket. Full access to every Max JS API class: Maxobj, Patcher, LiveAPI, Buffer, Dict, SnapshotAPI, Wind, Max, File, Folder, SQLite, Task, Global, PolyBuffer, MaxobjListener, ParameterInfoProvider, ParameterListener, MGraphics, Sketch, Image, JitterObject, JitterMatrix, JitterListener, XMLHttpRequest, jsthis.
- **Knowledge Database** — Offline SQLite queries against the documentation inside your Max.app (built with `dbbuild/`: about 2,150 objects, 5,100 help patches, 145 user guide articles, the v8 JS API's 39 classes and the Live Object Model's 45 classes for Max 9.2.1). Full-text search with BM25 ranking.

## Architecture

```
                          ┌───────────────────────┐
                          │  max9cli (Go CLI)      │
                          │  Agent A, B, C ...     │
                          └──────────┬────────────┘
                                     │
               ┌─────────────────────┼─────────────────────┐
               │ (single agent)      │ (multi-agent)        │
               │                     │                      │
               │ UDS                 │ UDS broker.sock      │
               │                     ▼                      │
               │          ┌─────────────────────┐           │
               │          │  Broker Daemon       │           │
               │          │  (max9cli serve)     │           │
               │          │  same-user only      │           │
               │          │  request serializing │           │
               │          └──────────┬──────────┘           │
               │                     │ UDS (single conn)    │
               ▼                     ▼                      │
          ┌──────────────────────────────────────┐          │
          │  max9cli.server (max-agent.maxpat)    │         │
          │  v8.codebox (249 handlers)            │         │
          │  Max 9 engine                         │         │
          └──────────────────────────────────────┘
```

**Single agent (default):** CLI connects directly to Max via UDS. No broker needed.

**Multi-agent:** Start the broker daemon (`max9cli serve`) to serialize multiple concurrent agents through a single Max socket. The transport layer auto-discovers the broker — all commands work unchanged.

**Patch control** requires Max 9 running with `max-agent.maxpat` open. The maxpat bundles a v8.codebox (dispatch + patcher manipulation) and the `max9cli.server` external (UDS server, `external/`). `{"action":"health"}` tells a busy Max from a dead agent. Communication is newline-delimited JSON over Unix Domain Socket.

**Knowledge queries** work offline against a local SQLite database with FTS5 indexes. No Max connection needed.

**Checked by default.** Max can accept a command and still reject it, writing the reason only to its console. Every command that changes a patch reads `Max.log` when it ends and exits 7 on an error it caused; lines naming other objects are shown as possibly another session's (`--no-console-check` turns it off). `max9cli version` says whether the agent running in Max matches `agent/dispatcher.js`.

**Beyond the JS API.** Some things v8 cannot do are reached another way: `msg --inlet N` through a temporary message box, `snap` through a helper script the agent drops into the target patch, `cord-color` in C inside `max9cli.server`, `patch save-voice` by writing the `poly~` / `pfft~` voice file.

## Installation

Needs macOS, Max 9 (`/Applications/Max.app`), Go 1.26.1 or later (the version in `go.mod`) and Python 3.10+ (standard library only, for `dbbuild/`). Rebuilding the external also needs zsh (the macOS default shell), the Xcode Command Line Tools (`xcode-select --install`: clang and codesign) and git.

```bash
git clone https://github.com/Cardamien/max9cli && cd max9cli
go build -o max9cli .

# The socket server is a compiled Max external, shipped prebuilt (arm64 + x86_64), ad-hoc signed, not notarized.
# A git clone adds no quarantine flag, so it loads as is. Only a downloaded archive (a release zip, "Download ZIP")
# marks it; then clear the flag:
#   xattr -dr com.apple.quarantine agent/max9cli.server.mxo
# If Max still refuses to load max9cli.server, build it on your machine (fetches Cycling '74's max-sdk-base at a
# pinned commit on first run, signs it ad hoc locally, copies it to agent/), then relaunch Max:
#   external/build.sh mac

# Build the knowledge database from your own Max (about 1 minute; the Live Object Model pages are downloaded from
# docs.cycling74.com, so it needs network access), then install it
python3 dbbuild/build_max_db.py --all --max-path /Applications/Max.app --output max_objects.db
./max9cli db install max_objects.db      # to ~/.local/share/max9cli/max_knowledge.db

./max9cli version

# Optional: run it by name from any folder (the link finds max.sock beside the real binary)
ln -s "$PWD/max9cli" ~/.local/bin/max9cli   # any folder on your PATH
```

### Max-side setup

1. Open the agent, in the background: `open -g -a /Applications/Max.app agent/bootstrap.maxpat` (name the app by path: with Ableton Live installed, `-a Max` can start the Max bundled inside Live, which the CLI cannot reach). Never edit `bootstrap.maxpat`.
2. `max9cli.server` creates its Unix socket `max.sock` in the repository root (the folder above `agent/`, where the binary sits); `MAX9CLI_SOCKET` overrides it. The CLI dials `max.sock` beside its binary when that file exists, else `~/.max9cli/max.sock`, and only when it is a socket you own that other users cannot open.
3. Check: `max9cli health`, then `max9cli lp`.

### For coding agents

Give the agent `RULES.md` first (the short core it should read before its first command), then the topic file in `rules/` its section 8 names for the task. `recipes/` holds tested patterns. If your agent sets an environment variable with its session ID in every command it runs, name it in `MAX9CLI_SESSION_ENV` (or `session_env = NAME` in a `max9cli.conf` beside the binary): each agent session then gets its own target patcher with no setup. Otherwise set `MAX9CLI_SESSION` per agent.

## Quick Start

```bash
# Look up an object
max9cli doc cycle~

# Search documentation
max9cli search "delay feedback"

# Switch to your working patcher
max9cli sp Untitled1
max9cli ls

# Create objects with auto-positioning
max9cli ao cycle~ 100 100 440          # + cycle~ osc_a3f [100, 100] 82x22 (in: Untitled1)
max9cli ao "*~" 100 auto               # + *~ amp_b2e [100, 137] 32x22 (in: Untitled1)
max9cli ao ezdac~ 100 auto             # + ezdac~ out_c4d [100, 174] 59x45 (in: Untitled1)

# Wire them
max9cli cob osc_a3f:0-amp_b2e:0 amp_b2e:0-out_c4d:0 amp_b2e:0-out_c4d:1

# Validation catches common mistakes
max9cli ao + 100 auto 5                # ERROR: FLOAT REQUIRED — use '5.' not '5'
max9cli ao groove~ 100 auto            # ERROR: MISSING ARGS — needs buffer name
max9cli ao max 100 auto                # ERROR: WRONG OBJECT — use 'maximum'

# Create and configure in one call
max9cli ac live.dial 200 100 --varname cutoff \
  --attr _parameter_longname=Cutoff \
  --attr _parameter_shortname=Cut \
  --attr "_parameter_range=20 20000" \
  --attr _parameter_unitstyle=3

# Build a signal chain in one call
max9cli chain "cycle~ 440" "*~ 0.5" ezdac~ \
  --varnames osc,amp,out --x 100 --y 100
```

## Command Reference

### Object Creation

| Command | Alias | Description |
|---------|-------|-------------|
| `add-object <type> <x> <y\|auto>` | `ao` | Create a Max object (auto-preflight, validation, auto-position) |
| `add-configured <type> <x> <y>` | `ac` | Create + set attributes atomically |
| `add-chain <types...>` | `chain` | Create objects wired in sequence |
| `add-many --spec ...` | `am` | Create multiple objects from specs |
| `add-io <x> <y> <type>` | | Add an inlet or outlet to the current subpatcher: `inlet` or `outlet` (it carries signal when a signal is wired to it; `inlet~` is refused) |
| `apply <spec.json> [--save] [--dry-run] [--full] [--skip-batch]` | | Build a patch from a JSON spec in one batch, then validate, read back and diff console and saved file (exit 3 to 8; spec format in `cmd/apply_spec.go` and `rules/builds.md`) |

### Object Modification

| Command | Alias | Description |
|---------|-------|-------------|
| `set-attr <varname> <attr> <val>` | `sa` | Set one attribute |
| `set-attrs-batch <varname> k=v...` | `sab` | Set multiple attributes |
| `move-object <varname> <x> <y>` | `mo` | Reposition object |
| `recreate <varname> <new_args>` | `rc` | Change creation args (preserves wiring). The old box stays when the new text makes no object |
| `replace-text <varname> <text>` | `rt` | Change object text (preserves wiring). Refused on a `[p]` box with objects inside, which it would empty |
| `autofit <varname>` | | Auto-size to text content |
| `remove-object <varname>` | `ro` | Delete object |
| `hide <varname>` | | Hide object |
| `unhide <varname>` | | Show hidden object |
| `assign-varnames` | `avn` | Auto-assign varnames to unnamed objects |

### Connections

| Command | Alias | Description |
|---------|-------|-------------|
| `connect <src> <out> <dst> <in>` | `co` | Wire two objects |
| `cord-color <src> <out> <dst> <in> r g b [a]` | `cc` | Colour a cord, saved with the patch (max9cli.server 0.3.0) |
| `cord-shape <lineup\|route\|clear\|points> [<src> <out> <dst> <in> [x y ...]]` | `cs` | Align Connections, Route Patch Cords, Remove All Segments, or set segment points; one cord or all; objects do not move |
| `connect-batch <specs...>` | `cob` | Wire multiple (format: `src:out-dst:in`) |
| `disconnect <src> <out> <dst> <in>` | | Remove patchcord |
| `hco <src> <out> <dst> <in>` | | Hidden connection |
| `get-connections <varname>` | | Show object's connections |
| `patchlines` | `pl` | List all patchcords |

### Patcher Navigation

| Command | Alias | Description |
|---------|-------|-------------|
| `list-objects` | `ls` | List all objects + connections |
| `list-patchers` | `lp` | List open patcher windows |
| `switch-patcher <name>` | `sp` | Switch target patcher |
| `new-patcher <path.maxpat> [--no-open] [--no-switch]` | `np` | Write an empty patcher in Max's own layout (never under 256 bytes, which Max opens as text), open it in `/Applications/Max.app` in the background, wait for `lp`, target it; refuses an existing file |
| `close-patcher <name> [--discard]` | `clp` | Close a patcher window; refuses unsaved changes unless `--discard`, refuses the patcher hosting the agent, retargets sessions aimed at it |
| `create-sub <x> <y> <name>` | | Create subpatcher |
| `enter-sub <varname>` | `es` | Navigate into subpatcher; exit 2 when the box is missing or not a subpatcher |
| `exit-sub` | `xs` | Navigate to parent; exit 2 at the top level |
| `find <query>` | | Deep recursive search |
| `get-position` | `pos` | Get bounding rect of all objects |
| `agent-unlock` | | Temporarily allow edits to protected patchers (`max-agent` and `bootstrap`; session-scoped) |
| `agent-lock` | | Re-protect infrastructure patchers |
| `list-selected` | | List selected objects |
| `encapsulate` | | Move selected objects into subpatcher |

### Patcher State

| Command | Alias | Description |
|---------|-------|-------------|
| `patch dirty` | | Check if patcher has unsaved changes |
| `patch clean` | | Mark patcher as saved |
| `patch lock` | | Lock patcher |
| `patch unlock` | | Unlock patcher |
| `patch save [path]` | | Save patcher to its own file and wait until the file changes |
| `patch save-voice` | | Inside a `poly~` / `pfft~` (after `es`): save the voice file; Max reloads every voice |
| `params` | | List all device parameters |

### Messaging & Values

| Command | Alias | Description |
|---------|-------|-------------|
| `send-bang <varname>` | `bang` | Send bang (guarded — errors on non-bang objects) |
| `raw <action> ['<json>']` | | Send any agent action with JSON params (for the actions without a named command) |
| `send-message <varname> <msg>` | `msg` | Send message to inlet 0, or `--inlet N` (auto-splits args) |
| `send-named <name> <msg>` | `snd` | Send to named receiver |
| `set-number <varname> <num>` | `num` | Set value via `setvalueof()` (guarded — UI objects only) |
| `setval <varname> <val>` | | Set value via `setvalueof()` API |
| `val <varname>` | | Get current value (guarded — errors on signal objects) |
| `set-message <varname> <text>` | `sm` | Set message box text |

### Documentation (offline)

| Command | Alias | Description |
|---------|-------|-------------|
| `truth <object...> -q "<question>"` | | What the installed Max says, with source and path:line (offline; first stop for object facts) |
| `doc <object>` | | Object reference |
| `help <object>` | | Help patch content |
| `search <query>` | | Unified FTS5 search |
| `guide <query>` | | Search user guide articles (and tutorials, when the database has them) |
| `jsapi <class>` | | JavaScript API docs |
| `jsapi list` | | List all JS API classes |
| `lom <class>` | | Live Object Model docs |
| `lom list` | | List LOM classes |
| `lom tree` | | LOM class hierarchy |

### Live API (requires Ableton Live)

| Command | Description |
|---------|-------------|
| `lapi get <path> <prop>` | Get LOM property |
| `lapi set <path> <prop> <val>` | Set LOM property |
| `lapi navigate <path>` | Navigate LOM tree |
| `lapi children <path>` | List child objects |
| `lapi call <path> <func>` | Call LOM function |
| `lapi info <class>` | Class documentation |

### Data Structures

| Command | Description |
|---------|-------------|
| `buf info <name>` | Buffer metadata |
| `buf peek <name> <ch> <start> <end>` | Read buffer samples |
| `buf poke <name> <ch> <idx> <val>` | Write buffer samples |
| `dict get <name> <key>` | Read dictionary |
| `dict set <name> <key> <val>` | Write dictionary |
| `dict keys <name>` | List dictionary keys |
| `snap list` / `save` / `restore <slot>` / `delete <slot>` / `setname <slot> <name>` / `call <method> ['[args]']` | Snapshots of the target's parameter values. SnapshotAPI only reaches the patch that holds the calling script, so the agent drops `agent/m9helper.js` into the target's top patcher for each call and removes it (read-only calls leave the dirty state as it was) |

### Window

| Command | Alias | Description |
|---------|-------|-------------|
| `wind` | `wi` | Show window info |
| `wind-front` | | Bring window to front |
| `wind-set <prop> <val>` | | Set window property (title, visible, etc) |
| `wind-setloc <l> <t> <r> <b>` | | Set window location |

### Max Environment

| Command | Description |
|---------|-------------|
| `max-info` | Show Max version, OS, paths |
| `max-msg <message>` | Send message to Max app |
| `health` | Socket server state without Max's main thread: responsive, busy (exit 1) or no agent (exit 2); pending requests and their age |
| `restart` | Quit Max cleanly and reopen bootstrap; refused (exit 2) while a patcher other than bootstrap is open, `--force` skips that; exit 1 if Max does not quit within 30 s |

### Object Properties

| Command | Alias | Description |
|---------|-------|-------------|
| `get-prop <var> <prop>` | `gp` | Get Maxobj property |
| `set-prop <var> <prop> <val>` | `spr` | Set Maxobj property |
| `get-boxattr <var> <attr>` | `gba` | Get box attribute |
| `set-boxattr <var> <attr> <val>` | `sba` | Set box attribute |
| `get-boxattrnames <var>` | `gban` | List box attribute names |
| `bring-front <var>` | | Bring to front |
| `send-back <var>` | | Send to back |
| `understands <var> <msg>` | | Check message support |
| `help-obj <var>` | | Open help patcher |

### File I/O

| Command | Description |
|---------|-------------|
| `file-open <name> [access]` | Open file (uses Max search path) |
| `file-close <id>` | Close file |
| `file-readline <id>` | Read a line |
| `file-writeline <id> <text>` | Write a line |
| `file-readstring <id> <n>` | Read N chars |
| `file-writestring <id> <text>` | Write string |
| `file-prop <id> <prop>` | Get file property |

### Folder

| Command | Description |
|---------|-------------|
| `folder-open <path>` | Open folder for iteration |
| `folder-next <id>` | Get next file |
| `folder-close <id>` | Close folder |

### SQLite (from Max)

| Command | Description |
|---------|-------------|
| `sqlite-open <file>` | Open database |
| `sqlite-exec <id> <sql>` | Execute SQL |
| `sqlite-close <id>` | Close database |

### Task

| Command | Description |
|---------|-------------|
| `task-create <js_body> [interval]` | Create from inline JS |
| `task-repeat <id> [interval] [count]` | Start repeating (`count` times, or until cancelled) |
| `task-cancel <id>` | Cancel |
| `task-destroy <id>` | Cancel + free |

### Global Shared Data

| Command | Description |
|---------|-------------|
| `global-set <name> <key> <val>` | Set shared value |
| `global-get <name> <key>` | Get shared value |

### Listeners

| Command | Description |
|---------|-------------|
| `listen <var> [attr]` | Create MaxobjListener |
| `unlisten <id>` | Destroy listener |
| `param-names` | List parameter names |
| `param-detail <name>` | Get parameter info |

### PolyBuffer

| Command | Description |
|---------|-------------|
| `polybuf-info <name>` | Get info |
| `polybuf-dump <name>` | Dump all contents |

### Drawing (MGraphics / Sketch)

| Command | Description |
|---------|-------------|
| `mg-call <var> <method> [args_json]` | Call MGraphics method on v8ui |
| `mg-batch <var> <commands_json>` | Batch MGraphics commands |
| `mg-refresh <var>` | Trigger v8ui redraw |
| `sk-call <var> <method> [args_json]` | Call Sketch method |
| `sk-batch <var> <commands_json>` | Batch Sketch commands |

### Jitter

| Command | Description |
|---------|-------------|
| `jit-create <class> [args]` | Create JitterObject |
| `jit-call <id> <method> [args]` | Call method |
| `jit-destroy <id>` | Destroy |
| `jmat-create [name] [planes] [type] [dim]` | Create JitterMatrix |
| `jmat-call <id> <method> [args]` | Call method |
| `jmat-destroy <id>` | Destroy |

### Network

| Command | Description |
|---------|-------------|
| `xhr <method> <url> [body]` | Make HTTP request from Max |

### jsthis Access

| Command | Description |
|---------|-------------|
| `js-call <var> <method> [args]` | Call method on JS object |
| `js-get <var> <prop>` | Get jsthis property |
| `js-set <var> <prop> <val>` | Set jsthis property |

### Console

| Command | Description |
|---------|-------------|
| `console mark` | Save current console offset |
| `console read <offset>` | Read console from offset |

### Broker (Multi-Agent)

| Command | Description |
|---------|-------------|
| `serve` | Start broker daemon on `~/.max9cli/broker.sock` (0600; other users and non-JSON lines are refused) |
| `broker status` | Show broker PID, socket, reachability |
| `broker stop` | Stop running broker (SIGTERM) |

### Session & Database Management

| Command | Description |
|---------|-------------|
| `session list` | List active sessions |
| `session destroy <id>` | Destroy session |
| `db install <path>` | Install knowledge database |
| `db status` | Check database status |
| `db verify` | Verify database integrity |
| `version [--check] [--offline]` | CLI build commit, running agent against its source, knowledge DB against the installed Max |

### More commands

Commands not in the tables above (`max9cli help <command>` gives each one's syntax).

| Command | Alias | Description |
|---------|-------|-------------|
| `buf-create` |  | Create a buffer~ |
| `buf-length` |  | Get buffer~ length, framecount, channelcount |
| `buf-send` |  | Send a message to a buffer~ (e.g. 'read somefile.wav') |
| `check-signals` | `chk` | Check for signal safety issues |
| `dict clear` |  | Clear all dict entries |
| `dict export` |  | Print the dict's contents as JSON (redirect to a file; dict import --file reads it back) |
| `dict import` |  | Load JSON into dict |
| `dict-clone` |  | Clone a dict |
| `dict-contains` |  | Check if dict contains a key |
| `dict-json` |  | Get dict contents as JSON string |
| `dict-names` |  | List all named dicts |
| `dict-remove` |  | Remove a key from dict |
| `doc list` |  | List objects by module, prefix, or category |
| `doc search` |  | Search objects by keyword, best matches first (a match in the name ranks above one in the digest, then the body) |
| `enter-parent` | `ep` | Navigate up via parentpatcher |
| `get-attrs` | `ga` | Get all object attributes, or one |
| `get-context` | `ctx` | Show current navigation context |
| `get-hidden` |  | Check if object is hidden |
| `io` |  | Get inlet/outlet info |
| `lapi getcount` |  | Count children of a type |
| `lapi getstring` |  | Read a LOM property as string |
| `lapi-props` |  | Get all LiveAPI properties for a path |
| `patch attr-names` |  | List all patcher attribute names |
| `patch get-attr` | `pga` | Get a patcher attribute value |
| `patch locked` |  | Check lock state |
| `patch set-attr` | `psa` | Set a patcher attribute (e.g. openinpresentation, gridsize) |
| `patch-prop` |  | Get a patcher property (filepath, count, name, locked, wind, etc) |
| `redraw` |  | Force object redraw |
| `session new` |  | Generate a new session ID |
| `session show` |  | Show current session ID (source on stderr) |
| `snap call` |  | Call any SnapshotAPI method (methods lists them) |
| `snap delete` |  | Delete snapshot <slot> |
| `snap restore` |  | Restore the parameter values of snapshot <slot> (from 0) |
| `snap save` |  | Add a snapshot of the current parameter values |
| `snap setname` |  | Name snapshot <slot> |
| `text` |  | Get object's creation text |

## Global Flags

```
--brief          Compact output (default)
--full           Complete reference output
--json           JSON output
--limit N        Max results for search/list (default: 20)
--db <path>      Database path (default: $XDG_DATA_HOME/max9cli/max_knowledge.db, else ~/.local/share/max9cli/max_knowledge.db)
--socket <path>  UDS socket (default: max.sock beside the binary if it exists, else ~/.max9cli/max.sock; env: MAX9CLI_SOCKET)
--session <id>   Session ID override (env: MAX9CLI_SESSION, then the variable MAX9CLI_SESSION_ENV names)
--no-console-check  Skip the console read after a changing command (env: MAX9CLI_CONSOLE_CHECK=0)
```

## Batch Operations

Composite commands (`ac`, `chain`, `am`) run multiple operations atomically in a single round-trip. They auto-prepend a position preflight check.

For arbitrary batch operations, pipe a JSON array:

```bash
echo '[
  {"action": "add_object", "params": {"obj_type": "cycle~", "position": [100,100], "varname": "osc"}},
  {"action": "add_object", "params": {"obj_type": "ezdac~", "position": [100,160], "varname": "out"}},
  {"action": "connect_objects", "params": {"src_varname": "osc", "outlet_idx": 0, "dst_varname": "out", "inlet_idx": 0}}
]' | max9cli batch --stdin
```

`apply` splits a large spec on its own: up to 16 objects per batch (`live.*` counts 2), cords after every object exists. In a batch the overlap search uses a rect cache: 1,000 adds take about 0.4 s (13 s before 0.10.0).

A spec is a program: its `msgs` and its object text send arbitrary Max messages and can create objects that run code, so applying someone else's spec means running their program. Read it before you apply it.

Batch runs with `stop_on_error: true` by default. Failed operations report the index, action, and error message.

`batch --rollback` removes the objects the batch created when an operation fails, then checks they are gone. It checks names with one patch listing per phase, not one request per name. It refuses, before sending anything, a batch that removal cannot undo (`remove_object`, `disconnect_objects`, `patcher_setattr`, changes to existing objects, cords between existing objects, created objects without a fresh varname).

## Sessions

max9cli uses session IDs to maintain patcher context (current patcher, navigation stack) across CLI invocations. Each session has its own target, so concurrent sessions can build different patches in the same Max without interfering. Placement state (preflight, counters) is per patcher and shared by every session on that patcher.

The session ID resolves in this order:

1. `--session <id>` flag
2. `MAX9CLI_SESSION` env var (subagents, other agents, scripts)
3. the variable named by `MAX9CLI_SESSION_ENV`, or by `session_env` in `max9cli.conf` next to the binary: for agents that set a session ID in every command they run, so each agent session is isolated with no setup (the ID is prefixed `env_`)
4. `~/.max9cli/session` (shared fallback for plain terminals)

Sessions expire after 12 hours idle. An expired session's commands then fail with `SESSION EXPIRED`, naming the lost target, until it runs `sp` again. A new session starts with no target; mutations fail with `PROTECTED PATCHER ... No target patcher selected` until `sp`.

```bash
max9cli session show          # Print the active ID (source on stderr)
max9cli session list          # Show active sessions
max9cli session destroy <id>  # Clean up
```

## Database

`dbbuild/build_max_db.py` builds the knowledge database (SQLite, schema v9) from the documentation inside your Max.app. Built from Max 9.2.1 (about 33 MB):

| Content | Count |
|---------|-------|
| Max objects (refpages) | 2,151 |
| Help patches | 5,129 |
| User guide articles | 145 |
| JS API classes (from Max's code editor declarations) | 39, with 493 methods and 208 properties |
| Live Object Model classes (downloaded from docs.cycling74.com) | 45, with 361 properties and 163 functions |

All text is indexed with SQLite FTS5 for full-text search with BM25 ranking. Search is tilde-agnostic (`delay` matches `delay~`). The JS API comes from the TypeScript declarations Max's code editor ships with (`dbbuild/jsapi_editor.py`). Max does not install the Live Object Model reference, so the build downloads its pages (`dbbuild/lom_fetch.py`) and keeps them in `dbbuild/cache/lom/`; a rebuild fetches only missing pages. Without network access the build finishes with a warning and `lom` stays empty until you rebuild.

## Testing

```bash
# Self-contained smoke test (requires Max 9 + the agent running); its own test patcher, files in a temp folder, exit 1 on any failure
bash smoke_test.sh
# Opt-in parts that touch things outside the test patcher
bash smoke_test.sh --with-live --with-network --with-window
# Go unit tests, with the race detector (no Max needed)
go test -race ./...
# Agent dispatcher tests in Node's vm against a fake patcher (no Max needed)
node --test agent/dispatcher_test.mjs
# max9cli.server tests under AddressSanitizer and UBSan (needs Homebrew LLVM)
PATH=/opt/homebrew/opt/llvm/bin:$PATH external/build.sh test
# The code embedded in max-agent.maxpat matches agent/dispatcher.js
python3 agent/embed_dispatcher.py --check
```

The smoke test checks every API class with both exit codes and Max console error detection; it runs with Max in the background (205 checks, 205 pass on 2026-12-09, Max 9.2.1). Known untestable in standalone Max: LiveAPI (needs Ableton). Each bug fixed in the 2026-12 reliability pass has a test that fails on the code before the fix.

## Limitations

- **Max 9 only.** The v8.codebox API is Max 9 specific. Older versions are not supported.
- **LiveAPI and `live.banks` require Ableton Live** running with a Live Set open: standalone Max has no parameter hub (`new LiveAPI(null, "live_set")` gives id 0; `live.banks` posts `could not get parameter hub for this device`). The only route is an agent running inside Live as a Max for Live device, kept as a separate project.
- **Snapshots** hold the values of parameter-enabled objects (`live.*`, or `@parameter_enable 1`).
- **MGraphics/Sketch/jsthis** require a v8ui object with loaded JavaScript code.
- **File I/O** uses Max's file search path, not POSIX paths. `file-open /tmp/foo.txt` fails — use filename only.
- **`send-message --inlet N`** goes through a temporary message box corded to that inlet (the JS API itself reaches inlet 0 only), so the message is message-box text: `$1` and commas keep their message-box meaning.
- **`set-attr` with negative values** requires `--` separator: `sa obj min -- -100`.
- **`sa` vs `sba`:** Object-level attributes use `sa` (set-attr). Box-level attributes (bpatcher name, args, embed, offset, etc.) require `sba` (set-boxattr). Use `gban` to list available box attributes.
- **Multi-value attributes** (colors, ranges, coordinates) are space-separated. The v8 handler auto-splits all-numeric strings into separate args. Text strings with spaces stay whole. Enum string lists for `_parameter_range` are force-split.
- **M4L patcher attributes** (`is_mpe`, `latency`, `minimum_live_version`, `platform_compatibility`, `external_mpe_tuning_enabled`) only exist on top-level patchers, not subpatchers.
- **OSC patcher attributes** — `oscprefix` and `oscdefer` work on subpatchers; mode attributes (`oscprefixmode`, `oscreceivemode`, `oscsendmode`) may be top-level only.
- **Patchcord colour:** `cord-color <src> <out> <dst> <in> r g b [a]` (max9cli.server 0.3.0, in C: the v8 API cannot reach patchlines); saved as the patchline's `color`. Cord segments are set with `cord-shape`: the patcher accepts `script sendpatchline <src> <out> <dst> <in> lineup|route|midpoints ...` itself, so it needs no external and no window focus (measured 2026-12-09, Max 9.2.1). The Arrange menu's selection commands (Auto Align Cmd-Y, `align_auto`; Align Connections Cmd-Opt-Y; Route Patch Cords Cmd-Shift-Y) go to the patcher view, which neither v8 nor `thispatcher` reaches; `cord-shape` covers the cord ones, and Auto Align (it moves boxes) is not available.
- **`poly~` / `pfft~` voice edits** last only after `patch save-voice` (inside the voice, after `es`): it writes the voice patcher to its own file and Max reloads every voice from it. Refused for a voice with no file.
- **`patch save`** writes the patcher's own file and refuses a patcher without one (Max would open a blocking Save dialog); create files with `np`.
- **No undo integration.** Object creation and wiring bypass Max's undo system. No route exists headless: the patcherview `undo` / `redo` messages did nothing with Max in the background, and Max's undo commands are internal classes with no public API. An undo log kept by max9cli was considered and declined: save the patch before a risky change instead.
- **Single target per session.** Use `sp` (switch-patcher) to move between patches, or `--session` / `MAX9CLI_SESSION` to drive two patches in parallel from one agent session.
- **FTS5 quoting.** Queries containing `~` are handled automatically (trailing tildes stripped).

## Known Issues

- **Embedded v8 code.** The v8 source (`agent/dispatcher.js`) is embedded in `agent/max-agent.maxpat` with `agent/embed_dispatcher.py --write`, which also stamps `AGENT_CODE_HASH`. Max reloads it within seconds and every session must `sp` again; `max9cli version` tells whether the running agent matches.
- **Connection fan-out ordering** from a single outlet is nondeterministic via `get_object_connections`. Use `trigger` (t) objects for guaranteed execution order.
- **`newdefault` with float args.** Some objects require explicit decimal points (e.g., `"0."` not `0`). The CLI validates float-sensitive objects at creation time and provides actionable error messages.
- **`live.dial` fontface** — `fontface` attribute accepts values but live.* objects override it. Use `fontname` instead (e.g., "Ableton Sans Bold").
- **`_parameter_initial`** given as a number saves as a number since agent 0.11.0 (`sa` used to save the symbol "16").

## Project Structure

```
max9cli/
  main.go              Entry point
  cmd/                  Commands (Cobra CLI)
    validate.go        Object validation traits (40+ rules)
    autoconsole.go     Console check after every changing command
    apply_chunk.go     Splits large apply specs into batches
    serve.go           Broker daemon start
    brokercmd.go       Broker stop/status
  broker/              Broker daemon (scope, registry, health, transactions)
  db/                   Database queries + FTS5 search
  transport/            UDS socket, broker client, sessions, console reader
  format/               Text + JSON output formatting
  internal/             Shared type definitions
  agent/               Max-side agent: max-agent.maxpat, dispatcher.js (embedded), m9helper.js (dropped into
                       a target for snapshots), max9cli.server.mxo (socket server, cord colour)
  external/            max9cli.server C source, build.sh, core tests
  recipes/             Pre-validated patterns for common tasks
```

## Development

```bash
# Build
go build -o max9cli .

# Run tests
go test ./...

# Add a new command
# 1. Create cmd/newcmd.go with cobra.Command
# 2. Register in init() with rootCmd.AddCommand()
# 3. Add v8 handler in agent/dispatcher.js if it needs Max interaction
# 4. Re-embed v8 code into max-agent.maxpat
```

### Re-embedding v8 code

After editing `agent/dispatcher.js`, update the maxpat:

```bash
python3 agent/embed_dispatcher.py --write
```

It replaces only the codebox's `code` literal and leaves the rest of the maxpat untouched. `go test` fails (`TestDispatcherIsEmbedded`) while the two differ. Max 9.2.1 reloads the embedded code within a few seconds (measured 2026-11-27; `max9cli version` shows when the running agent matches); the reload clears every session's target, so run `sp` again.

## Security

Access to the socket is the right to run code inside Max as you. Only your own user can connect, and nothing listens on the network. A spec, a batch file or a recipe is a program: read it before you run it. Details, known limitations and how to report a vulnerability: `SECURITY.md`. To contribute: `CONTRIBUTING.md`.

## License

MIT, see `LICENSE`. Max and Max for Live are trademarks of Cycling '74; Live and Push are trademarks of Ableton. This project is not affiliated with either. `external/build.sh` fetches Cycling '74's `max-sdk-base` (MIT) at a pinned commit at build time. The prebuilt external `agent/max9cli.server.mxo` is built against the Max SDK (MIT, Cycling '74); see `THIRD_PARTY_NOTICES.md`.
