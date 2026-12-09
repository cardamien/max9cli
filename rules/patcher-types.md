# max9cli rules: gen~, poly~, pfft~, bpatcher, subpatchers, patcher arguments, naming patcher I/O

Read before creating or editing any patcher-type object or its inlets and outlets. Core rules: `../RULES.md`. Moved from the single RULES.md on 2026-11-10.

### Always name patchers

Every patcher-type object must have a descriptive `--varname` AND a patcher name as the first argument. The name shows in the box text and is used for file loading or display.

```bash
# gen~ — first arg = patcher name (loads .gendsp if found, else embedded)
max9cli ao "gen~" 200 100 "my_oscillator" @title "Oscillator" @dumpoutlet 1 --varname osc_gen

# poly~ — first arg = voice patcher file (must exist on search path)
max9cli ao "poly~" 200 200 "synth_voice" @voices 8 @steal 1 @parallel 1 --varname synth_poly

# pfft~ — first arg = FFT process patcher, second = FFT size
max9cli ao "pfft~" 200 300 "spectral_fx" 1024 @overlap 4 @fullspectrum 1 --varname fft_proc

# subpatcher — name is the third arg to cs
max9cli create-sub 100 400 "delay_section" --varname delay_sub

# bpatcher — @name loads the patcher (not shown in box text, displays UI instead)
max9cli ao "bpatcher" 100 500 @name "filtergraph~" --varname filter_bp

# gen subpatcher (inside gen~) — uses gen object, not patcher
max9cli ao "gen" 400 100 @name "filter" --varname filter_gen
```

**Patcher type reference:**

| Type | First arg | @-attrs in box text | enter-sub | Notes |
|------|-----------|-------------------|-----------|-------|
| gen~ | patcher-name | yes (all visible) | yes (embedded) | Name loads .gendsp if found; `@title` for display-only |
| poly~ | voice-patcher | yes (all visible) | only if file loaded | File must exist; `no patcher` error if missing |
| pfft~ | process-patcher, fft-size | yes (all visible) | only if file loaded | Second arg is FFT size (int) |
| subpatcher | name (via `create-sub`) | name only | yes (empty) | Always works, no file needed |
| bpatcher | @name patcher | @name NOT in text | only if @name loaded | Displays loaded patcher's UI |
| gen (inside gen~) | @name | yes | yes (embedded) | NOT `patcher` — `patcher` makes jbogus inside gen~ |

### @ attributes in creation text

Use `@attr value` in creation args for explicit, readable object configuration. All `@` attributes show in the box text, making the patch self-documenting:

```bash
# Minimal — harder to read
max9cli ao "poly~" 200 100 synth_voice 4

# Self-documenting — attrs visible in box and ls output
max9cli ao "poly~" 200 100 synth_voice @voices 4 @steal 1 @parallel 1
```

`ls` output shows everything:
```
synth_poly     poly~ synth_voice @voices 8 @steal 1 @parallel 1 [200, 100]
osc_gen        gen~ my_oscillator @title Oscillator @dumpoutlet 1 [105, 50]
fft_proc       pfft~ spectral_fx 1024 @overlap 4 @fullspectrum 1 [232, 150]
```

- **Saving voice edits (2026-11-27):** `es <poly~ or pfft~ varname>`, edit, then `max9cli patch save-voice`. It sends `write` to the voice patcher: the voice file on disk changes and Max reloads every voice from it (a print box added in voice 0 of `poly~ pvoice 2` reached the file; the same with `pfft~ fvoice 1024`). Refused outside a poly~ / pfft~ and when the voice has no file (a `write` without one opens a blocking Save dialog).
- Arguments for a `poly~` voice patcher go after `@args` (`poly~ voice 8 @steal 1 @args ---name`). Written bare after the voice count, `---name` is read as a `poly~` keyword ("requires additional argument") and each voice's `#1` stays empty ("bad arguments creating object").

### bpatcher attributes

bpatcher properties are box-level — use `sba` (not `sa`):

```bash
max9cli sba bp1 name "mysynth.maxpat"      # embedded patcher file
max9cli sba bp1 args "440 0.5"             # #1=440, #2=0.5
max9cli sba bp1 embed 0                    # 0=file reference, 1=embed in parent
max9cli sba bp1 border 1                   # show border
max9cli sba bp1 bgmode 1                   # background mode
max9cli sba bp1 bgcolor 0.2 0.2 0.2 1.0   # background color
max9cli sba bp1 offset 10 20               # scroll offset [x, y]
max9cli sba bp1 clickthrough 0             # pass clicks to embedded patcher
max9cli sba bp1 lockeddragscroll 0         # drag scrolling in locked mode
max9cli sba bp1 lockedsize 1               # prevent drag resizing
max9cli sba bp1 enablehscroll 0            # horizontal scrollbar
max9cli sba bp1 enablevscroll 0            # vertical scrollbar
max9cli sba bp1 presentation 1             # show in presentation mode
```

### Patcher arguments (`#1`, `#2`, `#0`)

Inside abstractions (file-based patchers used as objects):
- `#1`, `#2`, etc. are replaced by arguments from the parent object
- `#0` is replaced by a unique number per instance (for `send`/`receive` isolation)
- `patcherargs` object outputs the args at load time

For bpatcher, set args via `sba bp1 args "440 0.5"` → `#1=440`, `#2=0.5` inside the embedded patch.

For poly~, set args via `@args` in creation: `poly~ myvoice @voices 4 args 440` → `#1=440` inside the voice patcher.

### Naming patcher I/O

All patcher inputs and outputs should be named. The method differs by patcher type:

**Standard patcher** (`p`, `bpatcher`):
- Objects: `inlet`, `outlet` (no `~` variants — they auto-detect signal vs message)
- Name via `@comment` at creation or `sa` after:

```bash
max9cli add-io 50 30 inlet --varname in1 --comment "MIDI note"
max9cli add-io 50 200 outlet --varname out1 --comment "gate output"
# Or set after creation:
max9cli sa in1 comment "MIDI note"
```

- `@cool 1` marks an inlet as cold (no trigger on input):

```bash
max9cli sa in1 cool 1
```

**poly~ / pfft~ patcher:**
- Objects: `in N`, `out N` (message), `in~ N`, `out~ N` (signal)
- Name via `sa ... attr_comment` (NOT `msg ... comment` — msg splits words):

```bash
max9cli sa obj_in attr_comment "pitch MIDI note"
max9cli sa obj_out attr_comment "audio L"
```

- `out~` has `@chans` for multi-channel output:

```bash
max9cli sa obj_out chans 2
```

- `attr_comment` and other edits inside a voice persist once you run `max9cli patch save-voice` (see "Saving voice edits" above).

**gen~ patcher:**
- Objects: `in N`, `out N`
- Name via `@comment` in creation text (must be part of `ao` args):

```bash
max9cli ao "in" 50 14 1 @comment "freq(Hz)" @min 20 @max 20000 --varname gen_in1
max9cli ao "out" 176 400 1 @comment "audio" --varname gen_out1
```

- `@min`, `@max` set input range. `@index` sets explicit inlet number.
- `replace-text` (`rt`) and `recreate` (`rc`) split their text into arguments and keep the typed class (since 2026-11-10): `rc Trem r1_trem @title Tremolo` makes `gen~ r1_trem @title Tremolo` and keeps its cords. Before, `recreate` dropped every token after the first and `rt` sent the text as one quoted symbol (2026-09-29).
- `rt` on a `p` (subpatcher) box empties it: the box is recreated with no contents (2026-12-09, Max 9.2.1). Rename a subpatcher by editing its saved text outside the live session, or rebuild it; never `rt` a box that holds objects.

**Summary:**

| Context | Objects | Naming attribute | How to set |
|---------|---------|-----------------|------------|
| Standard patcher | `inlet`, `outlet` | `@comment` | `add-io --comment` or `sa <var> comment "text"` |
| poly~ / pfft~ | `in`, `out`, `in~`, `out~` | `@attr_comment` | `sa <var> attr_comment "text"`, then `patch save-voice` |
| gen~ | `in`, `out` | `@comment` | In `ao` creation args: `ao "in" x y N @comment "text"` |

Write inlet and outlet comments as `(type[, unit][, range]) description`, for example `(float, ms) attack`.

### Subpatcher workflow

```bash
max9cli cs 100 200 "my_sub" --varname sub1    # create
max9cli es sub1                                # enter
# ... build contents ...
max9cli add-io 50 50 inlet --comment "in"      # add I/O
max9cli add-io 50 200 outlet --comment "out"
max9cli xs                                     # exit
max9cli co source 0 sub1 0                     # wire from parent
```

### Scope isolation

Objects inside a subpatcher have their own ID namespace. `obj-3` inside a subpatcher is different from `obj-3` in the parent. Use explicit `--varname` with scope prefixes to avoid confusion.

### Separate enter-sub from subsequent operations

Don't chain `es` with immediate `dc`/`co` commands in the same shell call. Run `es` first, then operate. This avoids scope resolution timing issues.

## poly~

### File first

poly~ loads a patcher file by name. The file must exist in Max's search path **before** creating the poly~ object. If the file doesn't exist, poly~ creates with no inlets/outlets and `enter-sub` will fail.

```bash
# Create the voice patcher file first
# Then create poly~
max9cli ao "poly~" 200 100 synth_voice @voices 4 --varname poly1
```

### @ attributes for poly~

Always use `@` syntax — it makes the configuration self-documenting:

```bash
max9cli ao "poly~" 200 100 synth_voice @voices 4 @steal 1 @parallel 0
```

Key attributes: `@voices` (count), `@steal` (voice stealing), `@target` (message routing), `@parallel` (multithreading), `@midimode` (MIDI to all voices), `@mpemode` (MPE channel = voice).

### enter-sub works on poly~

Navigate into a poly~ to inspect or modify the voice patcher:

```bash
max9cli es poly1               # enter voice patcher
max9cli ls                     # see voice contents
# modify...
max9cli xs                     # exit to parent
```

Edits made inside a poly~ voice live in the running voices until `max9cli patch save-voice` writes the voice file; poly~ then reloads every voice from it. Labels on `in`/`out`/`out~` set with `sa` persist the same way.

### Messages to poly~

```bash
max9cli msg poly1 target 1           # route messages to voice 1
max9cli msg poly1 target 0           # route to all voices
max9cli msg poly1 note 60 127        # allocate note to free voice
max9cli msg poly1 midinote 1 64 100  # send to specific voice
max9cli msg poly1 mute 2 1           # mute voice 2
max9cli msg poly1 allnotesoff        # release all voices
max9cli msg poly1 open 1             # open voice 1 for viewing
```

### Dynamic changes

```bash
max9cli sa poly1 voices 8            # change voice count (runtime)
max9cli sa poly1 steal 1             # enable voice stealing
```

Note: creation text (`max9cli text poly1`) shows original args, not current attribute values.
