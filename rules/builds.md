# max9cli rules: `apply` specs and raw `batch`

Read before writing an `apply` spec or a raw `batch` payload. Core rules: `../RULES.md`. Moved from the single RULES.md on 2026-11-10.

## Batch Operations

### `apply`: build from a spec and prove it (prefer this for any build of more than a few objects)

`max9cli apply <spec.json> [--save] [--full] [--skip-batch] [--dry-run] [--no-validate]` writes the whole build as one JSON spec and checks the result in one call:

```json
{"patcher": "patches/probe.maxpat",
 "patcher_attrs": {"openinpresentation": 1},
 "remove": ["obj-3"],
 "objects": [
  {"name": "Osc", "text": "cycle~ 440", "pos": [30, 60]},
  {"name": "Rate", "text": "live.dial", "pos": [200, 40],
"attrs": {"_parameter_longname": "Rate", "_parameter_range": [0.1, 20], "annotation_name": "Rate", "annotation": "..."},
"box": {"presentation": 1, "presentation_rect": [15, 24, 41, 48]},
"msgs": ["set 5"]},
  {"name": "Gain", "text": "*~ 0.25", "existing": true}],
 "connections": [["Osc", 0, "Gain", 0]]}
```

- Order: offline validation against the DB, target check (`sp` only if the current target is not the spec's file), console mark, one batch, `ls` readback diff (objects by name, box text with quotes kept, cords), console read, then with `--save`: save, wait until the file's md5 changes (10 s), compare saved attributes, box attributes and box text.
- E-INLET and E-OUTLET block only when the object's port count is certain: the spec's `"io": [inlets, outlets]`, a fixed or embedded patcher, an argument rule (pack, unpack, trigger, route, select, join, funnel, bondo, buddy, unjoin, spray, gate, switch, selector~, cycle, tapout~). Other cords print `W-UNCHECKED` with the reason (for example `if`, `expr`, `live.gain~`, objects whose arguments set their ports) and are caught after the build by the readback instead (exit 6, objects already built). Add `"io"` to an object to have its cords checked before anything is sent.
- Exit: 0 ok, 3 spec invalid (only E-INLET, E-OUTLET, E-CONN block; other validator findings print as `warn`), 4 wrong target, 5 batch error, 6 readback or saved-file mismatch, 7 console error lines, 8 not saved (no file change, or `saved: dialog`). `--json` prints the same report as JSON.
- Positions only warn: `add_object` moves a box that would overlap another. `--full` also fails on objects and cords the spec does not list.
- The console is global. A line that names a class, object or attribute absent from the spec is printed as another session's and does not fail; a line that names nothing (`patchcord inlet out of range`) counts as yours.
- A spec that names template boxes (`obj-N`) runs `avn` first, which gives each unnamed box its `obj-N` name (`ls` no longer names boxes since 2026-11-10).
- `--skip-batch` re-checks the current patch against the spec after other edits; `--dry-run` validates and prints the batch without contacting Max. With `--json` the report adds `operations` (the batch in send order, the array `batch --file` reads) and, for `"box_via": "sba"`, `box_attributes` (`varname`, `attr`, `value`, sent after the batch). It plans as if no spec box exists yet and lists one batch, where a real run skips boxes already present and splits big specs into chunks.
- Floats: write `"0."` inside `text` or as a string value; numbers keep the form you wrote (`25.0` is sent as `25.0`).

- **Big specs are split for you** (2026-11-27). `apply` sends up to 16 objects per batch (a `live.*` object counts 2), each object with its attributes and messages, then the cords in batches of 200 once every object exists; a spec that fits one chunk still goes as one batch. Measured: 200 objects and 199 cords in 14 chunks, 2 s, exit 0 (the same size in one batch, 2026-11-24, timed out and built nothing). Hand-splitting into several specs with `"existing": true` endpoints is no longer needed. v8 `loadbang()` does not run for objects created by the build: send them a `bang` afterwards. (`cmd/apply_chunk.go`)

### `batch`

Batch executes multiple operations in one round trip (not atomically: it stops at the first failing operation and keeps the earlier ones):

```bash
max9cli batch --stdin <<'EOF'
[
  {"action":"get_avoid_rect_position","params":{}},
  {"action":"add_object","params":{"obj_type":"cycle~","args":["440"],"position":[50,100],"varname":"osc1"}},
  {"action":"connect_objects","params":{"src_varname":"osc1","outlet_idx":0,"dst_varname":"dac1","inlet_idx":0}}
]
EOF
```

**Key rules:**
- Format: `[{action: "...", params: {...}}, ...]` — **params must be nested**, not top-level
- Always prepend `get_avoid_rect_position` before `add_object` in batch
- The batch stops at the first failing operation and leaves earlier ones in place. `batch`, `sab`, `cob`, `ac`, `chain` and `am` exit non-zero when an operation fails (with `--json` too; the JSON still goes to stdout)
- `batch --rollback` removes the objects the batch created when an operation fails. It refuses batches that removal cannot undo (`remove_object`, `disconnect_objects`, `patcher_setattr`, changes to existing objects, cords between existing objects, missing or already-used varnames)
- Supports: `add_object`, `remove_object`, `connect_objects`, `disconnect_objects`, `set_object_attribute`, `set_message_text`, `send_message_to_object`, `send_bang_to_object`, `set_number`, `move_object`, `autofit_existing`, `create_subpatcher`, `add_subpatcher_io`, `patcher_setattr`, `patcher_getattr`, `patcher_getattrnames`

**DSP off for big builds.** `apply` already halves its chunk for `live.*` objects (about 0.5 s each to create, 2026-11-24). With DSP on, every new signal object also recompiles the chain: build with `max9cli send-named dsp stop`, then `dsp start`.
