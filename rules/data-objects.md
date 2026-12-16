# max9cli rules: `buffer~` and `dict` operations

Read before reading or writing buffer~ samples or dict keys from the CLI. Core rules: `../RULES.md`. Moved from the single RULES.md on 2026-11-10.

## Buffer Operations

```bash
# Create buffer~ in the patch first
max9cli ao "buffer~ mybuf" 50 200

# Metadata
max9cli buf info mybuf              # name, channels, frames, length_ms

# Read/write samples
max9cli buf peek mybuf 1 100        # channel frame → value
max9cli buf poke mybuf 1 100 0.75   # channel frame value

# Messages (resize, fill, etc.)
max9cli buf-send mybuf "sizeinsamps 44100"  # 1 second at 44.1kHz
max9cli buf-send mybuf "fill 0.5"           # fill with constant
```

**Key rules:**
- Channel count is set at creation (`buffer~ name length channels`) and can change after (`setsize <ms> <channels>`, or a `read`/`replace`)
- Out-of-bounds peek returns nil, non-existent buffer returns 0 (not errors)
- `buf-send` passes arbitrary messages to the buffer~ object

## Dict Operations

```bash
max9cli ao "dict mydict" 50 200      # create dict object

max9cli dict set mydict key value    # set a key
max9cli dict get mydict key          # get a key
max9cli dict keys mydict             # list all keys
max9cli dict export mydict           # dump as JSON
max9cli dict clear mydict            # remove all keys
max9cli dict import mydict --file data.json  # load from JSON file
```

**Key rules:**
- Import requires `--file` flag (no inline JSON). `dict export <name>` prints only the dict's JSON, so `dict export d > d.json` then `dict import d2 --file d.json` round-trips (fixed 2026-11-10; it printed a formatted report before)
- `dict-clone <src> <dst>` copies `src` into `dst` (fixed 2026-11-10 in the agent: Max's `Dict.clone(name)` copies the named dict into the one it is called on, and the agent had the direction reversed)
- All values stored as strings internally
