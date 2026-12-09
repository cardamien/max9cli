# max9cli rules: Object facts: `truth`, `doc`, help, search

Read for the details behind core section 2: the full query table, what each `truth` flag means, and examples. Core rules: `../RULES.md`. Moved from the single RULES.md on 2026-11-10.

### Query hierarchy

| Level | Command | When | What you learn |
|-------|---------|------|----------------|
| **Facts** | `max9cli truth <object> -q "<question>"` | Any question about what an object does, its defaults, ports, attributes or limits | What the installed Max says: refpage, help-patch boxes and comments, userguide, each with tier, version and path:line, plus flags. Offline, about 0.3 s |
| **Reference** | `max9cli doc <object>` | A quick listing before creating or connecting; a cross-check of `truth` | Inlets, outlets, args (type, units, required, default, description), attributes, methods; `--brief` keeps only inlets, outlets and args, `--full` adds attribute and method descriptions and enum values, `--rnbo` shows RNBO entries (hidden by default) |
| **Teaching** | `max9cli help <object>` | When behavior is unclear | Tabbed examples, teaching comments, "how to use" |
| **Discovery** | `max9cli search "<description>"` | When you don't know the object name | FTS5 across all docs, tutorials, articles |

### `truth`: answers with their source

`max9cli truth <object> [object...] -q "<question in words>" [--module gen] [--json]` reads the Max install, not the DB: the refpage XML first, then the object's help patch (box port counts and types as Max saves them, and its comments), then userguide sentences, each shown with the sentence before and after. Without an object, `-q` searches the userguide only (questions about Max in general, Max for Live limits, JavaScript). Several objects are looked up one after the other. Exit 0 answer, 3 the refpage does not answer (read the userguide and help lines), 4 no refpage for that name.

Read the flags before the evidence:
- `refpage-vs-help-disagree`: the help patch wins (an outlet the refpage types as signal outputs bang; arguments the refpage marks required are optional).
- `ports-vary`: the inlet or outlet count follows the arguments or attributes; the flag lists the help boxes with other counts.
- `type-placeholder`, `refpage-silent`: the refpage has a placeholder; use the help and userguide lines, or say "undocumented in 9.2.0".
- `refpage-name-collision`: several refpages claim the name (Max and gen~ `delay`, `counter`, `scale`); add `--module gen` for the gen~ operator.

When two refpage lines contradict each other without a flag (2026-11-10: `pow` says base in the left inlet in its description and exponent in its method text), open the object's help patch: the box wiring and its comments decide. Measured on 30 questions written blind to the tool (Max 9.2.0): 26 correct or derivable, 1 wrong (that `pow` case); `doc --json` 18 correct or derivable, wrong on the same one.

### Examples

```bash
# Before creating poly~ — check args and attributes
max9cli doc poly~
# → arg 0 patcher-name (symbol, required): Name of a patcher to be loaded ...
# → @steal (int): Voice Stealing Enable, @voices (int): Number of Voices ...

# Before connecting — check outlet types
max9cli doc cycle~
# → out 0: signal
# → (signal output — connect to signal inlets only)

# Before messaging — check available methods (one line each; --full adds descriptions)
max9cli doc poly~
# → Methods: ... mute instance:int on/off-flag:int: Mute processing for a patcher instance ...

# Behavior unclear — read the help
max9cli help poly~
# → 11 tabs: basic, voice messages, signals & events, MPE, multithreading ...

# Don't know which object to use
max9cli search "voice allocation polyphony"
# → poly~, thispoly~, poly, mc.poly~
```
