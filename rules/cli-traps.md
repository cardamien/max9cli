# max9cli rules: Argument parsing, quoting, names, removal, validation limits, console errors

Read when an argument starts with `-`, a varname has spaces, a box has no scripting name, a command seems to do nothing, or the console shows an error you do not recognise. Core rules: `../RULES.md`. Moved from the single RULES.md on 2026-11-10.

### Message boxes holding only a number

`ao "1" <x> <y>` fails ("'1' is not a valid Max object"): a bare number is read as an object name. Create an empty
message box and set its content: `ao message <x> <y> --varname V` then `msg V set 1`. Verified 2026-11-05.

### Renaming, batches, poly~ arguments, save timing (2026-11-05, Dérive build)

- `sa <obj-N> varname <New>` did nothing on objects that came with a device template (no error); `sba <obj-N> varname <New>` renamed them.
- `cob` stops at its first bad endpoint (an unknown varname) and the remaining cords are not made (11 of 38, 2026-11-05). Since 2026-11-10 it exits non-zero, reports `n/m completed` and lists the cords it made; hyphenated varnames (`obj-9:0-B:0`) parse.

- `patch save` used to return `saved: true` before the file on disk was rewritten (the agent replies right after sending `write`; on 2026-11-08 a check of the saved device read the stale file). Since 2026-11-10 the CLI waits (up to 10 s) until the file's content or modification time changes and exits non-zero if it does not; `--no-wait` skips the wait.

### Template boxes and `ls`

`ls` lists a box without a scripting name under the label `obj-<index>` with `"unnamed": true`, and since 2026-11-10 leaves the box unnamed (it used to name every unnamed box, which changed the patch). Run `avn` to give each unnamed box that same `obj-<index>` name before addressing it (`ro obj-3`, cords to `obj-9`); `apply` does this itself when a spec names `obj-N` boxes. Verified on the playground-audio template: 10 unnamed boxes before and after two `ls`, 0 after `avn`.

### Removing objects that may not exist

`ro <varname>` on a name that is not in the patcher logs `object_class_internal: bad object` errors in the Max console
(14 at once from a re-runnable build script's clean-up loop, 2026-11-05). In a re-runnable script, read `ls` once and
remove only the names it lists.

### Validation doesn't catch everything

The CLI validates args at creation time but does NOT validate:
- Connection validity (signal vs message mismatch)
- Message validity (sending a message the object doesn't understand)
- Attribute existence: since 2026-11-10 `sa` (and `sab`, `ac --attr`, batch `set_object_attribute`) fails with `Attribute not found` when the object cannot read the attribute back; an attribute missing from `getattrnames()` but real (`format` on flonum) is still set, and a box attribute (`presentation_rect`) is set on the box. An attribute Max accepts but ignores (`textjustification` on live.comment) still passes: check the saved file (`apply --save`)

For these, look the object up first (`truth`, core section 2).

### sa vs sba

`sa` (set-attr) sets object-level attributes via `setattr`. `sba` (set-boxattr) sets box-level attributes via `setboxattr`. Most objects use `sa`; `bpatcher` properties are box attributes, so use `sba` (`sa` also passes an attribute that only the box lists to `setboxattr`, so it works there too):

```bash
# Object-level (most objects):
max9cli sa my_dial _parameter_longname "Cutoff"

# Box-level (bpatcher, presentation_rect, etc.):
max9cli sba bp1 name "mysynth.maxpat"
max9cli sba bp1 args "440 0.5"
max9cli sba bp1 bgcolor 0.2 0.2 0.2 1.0
```

Use `gban <varname>` to list available box attributes, `gba <varname> <attr>` to read them.

### Arguments starting with `-` (including target varnames)

Cobra parses **any** positional argument that starts with `-` as a flag — this covers both negative numbers AND varnames/bus names that begin with a dash (e.g. `---afill`, `---step3` receive buses). Use `--` before the first dashed argument to stop flag parsing:

```bash
# Negative values
max9cli sa my_slider _parameter_range -- -70 6
max9cli setval my_numbox -- -12

# Varnames starting with --- (a common send/receive bus convention)
max9cli msg -- ---afill set 0.625
max9cli msg -- ---step3 0
max9cli ga -- ---anote
```

Without the `--`, you get `Error: bad flag syntax: ---afill`. Place `--` immediately after the subcommand (`msg`, `sa`, `ga`, `setval`, `send-bang`, and `ao` for an argument such as `ao s 40 40 --varname SLogic -- ---logic`, 2026-12-09) and before the first positional that starts with `-`.

**Trap — cascading flag-parse loss past `--`:** `--` is a one-shot signal that disables flag parsing for the **rest of the call**, not just the next arg. Any flags after `--` (e.g. `--varname rw_recv`) are silently demoted to positionals and consumed as object text:

```bash
# WRONG — --varname is eaten, varname auto-generated as r_xxxx, text becomes 4 fused tokens
max9cli ao "r" 50 60 -- ---commit-radial-window --varname rw_recv

# RIGHT — avoid triple-dash bus names when creating via max9cli; use plain alphanumeric
max9cli ao "r" 50 60 commit_radial_window --varname rw_recv

# OR — quote the full object spec, set varname in a second call
max9cli ao "r ---commit-radial-window" 50 60
max9cli sa <box-id> varname rw_recv
```

The `---name` send/receive bus convention is only safe for hand-built patches. When generating via max9cli, prefer alphanumeric bus names.

Common errors and what they mean:

| Error | Cause | Fix |
|-------|-------|-----|
| `no patcher <name>` | poly~ can't find voice patcher file | Create the file first, check Max search path |
| `Object is not a subpatcher` | enter-sub on object with no subpatcher | Verify patcher loaded (`get-attrs`, check `patchername`) |
| `OBJECT DOES NOT EXIST: '<name>'` | Wrong object name or wrong arg order | Check `doc <name>`, verify `ao <type> <x> <y>` order |
| `patchcord inlet out of range` | Connecting to inlet that doesn't exist | Check `doc <object>` for inlet count |
| `doesn't understand "<msg>"` | Object doesn't respond to that message | Check `doc <object> --full` for methods list |
| `FLOAT REQUIRED` | Integer args on float-sensitive object | Add decimal point: `5.` not `5`, or use type specifiers: `i`, `f` |

## Varname Quoting

Since 0.11.0 generated varnames have no spaces (`cycle~ 440` gives `cycle_440_e5d5`). A name you chose with a space, or one made by an older version, must still be quoted: `max9cli co "cycle 440_e5d5" 0 gain_f2c6 0`.

## The automatic console check and Max's `[console]` object (2026-11-27)

Commands that change a patch read `Max.log` when they end (RULES.md 2.3). Max 9's `[console @patcherfilter <name>]` object was tested as a more precise source: its outlets give the source class, the text and the type (1 = error), filtered to one patcher. It caught `doesn't understand "bogus_word"` and `patchcord inlet out of range` (class `+`) from the filtered patch, but not `nosuchclass_q: No such object`, which Max posts with no source object. So it cannot replace `Max.log`, and was not built in. Max.log writes a multi-atom post as one line per atom; the check joins those runs.

