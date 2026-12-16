# Control into gen~ (or v8) through `prepend`

## Intent

Drive a named parameter of a `gen~` (a `Param` in its code) or a `v8` function from a control: the control's value goes through `prepend <name>` into the object's left inlet, which sets that parameter by name.

## Objects

| Object | Role | Check |
|--------|------|-------|
| `live.dial` | The control (a Live parameter) | `rules/live-params.md` |
| `prepend rate` | Turns `5.` into `rate 5.` | |
| `gen~ <name>` | Loads `<name>.gendsp`; `rate 5.` sets `Param rate` | `truth gen~ -q "set a param by message"` |
| `v8 <file>.js` (alternative) | `rate 5.` calls the function `rate` | write ES2022 (the Max bundled with Live can be older than yours and run V8 10) |

## Implementation (apply spec)

```json
{"patcher": "<device>.amxd",
 "objects": [
  {"name": "PluginIn", "text": "plugin~", "pos": [30, 40]},
  {"name": "Rate", "text": "live.dial", "pos": [200, 40],
   "attrs": {"_parameter_longname": "Rate", "_parameter_shortname": "Rate", "_parameter_unitstyle": 3,
             "_parameter_range": [0.1, 20], "_parameter_initial_enable": 1, "_parameter_initial": 5,
             "annotation_name": "Rate", "annotation": "Speed of the tremolo LFO in Hz, 0.1 to 20, default 5."}},
  {"name": "RatePre", "text": "prepend rate", "pos": [200, 110]},
  {"name": "Trem", "text": "gen~ r1_trem", "pos": [30, 160]},
  {"name": "PlugOut", "text": "plugout~", "pos": [30, 300]}],
 "connections": [["PluginIn", 0, "Trem", 0], ["PluginIn", 1, "Trem", 1], ["Rate", 0, "RatePre", 0],
  ["RatePre", 0, "Trem", 0], ["Trem", 0, "PlugOut", 0], ["Trem", 1, "PlugOut", 1]]}
```

After the build, `max9cli ga Trem` lists the gen~'s params with their current values (`rate: 5`).

## Verified

2026-11-10, Max 9.2.0: three dials through `prepend rate|depth|shape` into `gen~ r1_trem`; `ga Trem` rate 5, depth 0.5, shape 0; DSP console clean; with a `sig~ 1.` input, Depth 0 gave 1.0 out and Depth 1 Rate 20 a peak of 0.99999987.

## Alternatives

| Approach | When to use | Trade-off |
|----------|-------------|-----------|
| `param <name>` box inside the gen~ wired from an `in` | Signal-rate control | Uses an inlet per control |
| `pak rate 0.` | Several values in one message | One more object per group |
| `attrui` | Quick test without a Live parameter | Not saved as a Live parameter |

## Key rules

- The gen~ code declares `Param rate(5, min=0.1, max=20);` (default first). Writing `Param rate(0.1, 20, 5)` makes 0.1 the default.
- All `prepend` boxes may go into the same left inlet; the parameter name routes the value.
- A `live.dial` that runs to a v8 function needs that function name to exist, or the console shows `no function rate`.

## Tags

gen~, v8, prepend, param, live.dial, control, device, apply spec
