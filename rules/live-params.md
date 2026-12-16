# max9cli rules: `live.*` parameter attributes, defaults and appearance values

Read before creating or configuring any `live.*` control (set `annotation_name` and `annotation` so Live's Info View explains it). Core rules: `../RULES.md`. Moved from the single RULES.md on 2026-11-10.

### live.* parameter attributes

All `live.*` UI objects (dial, slider, toggle, menu, tab, text, button, numbox, gain~) share `_parameter_*` attributes for Push/Live integration. These are set via `sa` (set-attr):

```bash
# Names (always set these)
max9cli sa my_dial _parameter_longname "Filter Cutoff"
max9cli sa my_dial _parameter_shortname "Cutoff"

# Range — space-separated min max
max9cli sa my_dial _parameter_range 20 20000

# Type: 0=float, 1=int (max 256 values), 2=enum
max9cli sa my_dial _parameter_type 0

# Unit style (display format)
max9cli sa my_dial _parameter_unitstyle 3
#   0=Int (42)  1=Float (42.50)  2=Time (42 ms)  3=Hz (440 Hz)
#   4=dB (-6 dB)  5=Percent (50%)  6=Pan (L50/C/R50)  7=Semitones (+12 st)
#   8=MIDI (C3)  9=Custom (uses _parameter_units string)  10=Native (enum display)

# Custom unit string (only used when unitstyle=9)
max9cli sa my_dial _parameter_units "BPM"

# Exponent: 1=linear, >1=logarithmic curve (3.0 is good for frequency)
max9cli sa my_dial _parameter_exponent 3.0

# Steps: 0=continuous, N=N discrete steps
max9cli sa my_dial _parameter_steps 0

# Modulation mode
max9cli sa my_dial _parameter_modmode 3
#   0=None  1=Unipolar  2=Additive  3=Bipolar  4=Absolute

# Initial value (recalled on device load)
max9cli sa my_dial _parameter_initial_enable 1
max9cli sa my_dial _parameter_initial 440

# Enum values (for type 2 — live.menu, live.tab, live.text, live.toggle)
max9cli sa my_menu _parameter_range "LP HP BP Notch"

# Other words shown for those items; the items stay as they are (needs agent 0.13.2)
max9cli sa my_menu _parameter_enum_names "Low High Band Notch"

# Parameter Visibility
max9cli sa my_dial _parameter_invisible 3
#   0=Automated and Stored  1=Stored Only  2=Hidden  3=Visible  4=Visible (Not Stored)
```

**Parameter Visibility on Push** (tested 2026-12-16 with Max 9.2.2 and a virtual Push). `3` and `4` put a control on Push without adding it to Live's parameter list, so it cannot be automated: use them for a page or view selector. `3` keeps its value with the Live Set, `4` does not. `1` and `2` never reach Push: a `live.banks` slot that names such a parameter stays empty. Keep parameters that change the sound at `0`.

**Enum items with spaces go through `apply`.** A JSON list keeps each item whole (`"_parameter_range": ["Off", "Osc 1 Shape"]` saves two items, agent 0.11.0). `sa V _parameter_range Off "Osc 1 Shape"` still splits on every space (`sa` joins its words), and backslash escapes are stored literally (2026-11-05): from `sa`, use single-word items (`Shape1`, `ModWheel`, `1Bar`). `sa V _parameter_initial 16` saves the number 16 since 0.11.0 (it was the symbol "16"). `annotation` and `annotation_name` (Info View) take multi-word text through `sa` and persist.

**Multi-value attributes** (ranges, colors, enums) are space-separated:

```bash
# Range: two values
max9cli sa my_dial _parameter_range 20 20000

# Colors: four RGBA values (0.0-1.0)
max9cli sa my_dial activedialcolor 0.3 0.6 0.9 1.0
max9cli sa my_dial textcolor 0.9 0.9 0.9 1.0
max9cli sa my_dial panelcolor 0.15 0.15 0.15 1.0

# Enum: space-separated strings
max9cli sa my_menu _parameter_range "LP HP BP Notch"
```

**Numeric vs enum defaults:**

| Object | type | range | modmode | unitstyle |
|--------|------|-------|---------|-----------|
| live.dial | 0 (float) | [0, 127] | 3 (bipolar) | 0 (int) |
| live.slider | 0 (float) | [0, 127] | 3 (bipolar) | 0 (int) |
| live.numbox | 0 (float) | [0, 127] | 3 (bipolar) | 0 (int) |
| live.gain~ | 0 (float) | [-70, 6] | 3 (bipolar) | 4 (dB) |
| live.toggle | 2 (enum) | [off, on] | 0 (absolute) | 10 |
| live.button | 2 (enum) | [off, on] | 0 (absolute) | 10 |
| live.menu | 2 (enum) | [one, two, three] | 0 (absolute) | 10 |
| live.tab | 2 (enum) | [one, two, three] | 0 (absolute) | 9 |
| live.text | 2 (enum) | [val1, val2] | 0 (absolute) | 10 |

**Object-specific appearance values** (set via `sa <varname> appearance <N>`):

| Object | Values |
|--------|--------|
| live.dial | 0=Vertical, 1=Tiny, 2=Panel, 3=Large |
| live.slider | orientation: 0=Vertical, 1=Horizontal; relative: 0=Absolute, 1=Relative |
| live.toggle | 0=Default, 1=LCD |
| live.button | transition: 0=Zero->One, 1=One->Zero, 2=Both |
| live.menu | 0=Default, 1=LCD |
| live.tab | 0=Default, 1=LCD; mode: 0=Equal Spaced, 1=Proportional |
| live.text | 0=Default, 1=Label, 2=LCD; mode: 0=Button, 1=Toggle |
| live.numbox | 0=Default, 1=Triangle, 2=Slider, 3=Bipolar, 4=LCD |
| live.gain~ | orientation: 0=Vertical, 1=Horizontal; mode: 0=deciBel, 1=Linear; metering: 0=Pre Fader, 1=Post Fader |

**One-call creation with `ac`:**

```bash
max9cli ac live.dial 100 200 --varname cutoff \
  --attr _parameter_longname=Cutoff \
  --attr _parameter_shortname=Cut \
  --attr _parameter_unitstyle=3 \
  --attr _parameter_exponent=3.0
# Then set range separately (or quote the pair in ac: --attr "_parameter_range=20 20000"):
max9cli sa cutoff _parameter_range 20 20000
```

### `live.banks` (Push parameter banks)

`live.banks` works only in a device loaded in Live: in standalone Max it posts `could not get parameter hub for this device`. The Parameter Banks window also needs Live (open the device with Edit in Max); banks set there are saved in the device, and a saved layout is the reliable one.

`dictionary <name>` (Max 9.2.2) sets the layout from a `dict`: a `banks` array replaces every bank, an `index` changes one bank, and `getbanks` returns the same format. Push follows both. Adding or renaming a bank while the device is in focus on Push moves Push to the last bank (tested 2026-12-16).
