# Device Face Controls: Live Parameters with Info View Text on the Face

## Intent

Put a control on a Max for Live device face in one step: Live parameter attributes, Info View text (so Live's Info View explains every exposed control) and its presentation rectangle, all in the spec, so `apply --save` proves every value reached the saved file.

## Objects

| Object | Role | Check |
|--------|------|-------|
| `live.dial` | Parameter knob, 41 x 48 on the face | `rules/live-params.md` (unit styles, defaults) |
| `live.gain~` | Output level with meter | `truth live.gain~ -q "outlets"` (ports follow its channel count) |

## Implementation (apply spec, top-level device patcher)

```json
{"patcher": "<device>.amxd",
 "patcher_attrs": {"openinpresentation": 1, "devicewidth": 300},
 "objects": [
  {"name": "Rate", "text": "live.dial", "pos": [200, 40],
   "attrs": {"_parameter_longname": "Rate", "_parameter_shortname": "Rate", "_parameter_unitstyle": 3,
             "_parameter_modmode": 3, "_parameter_range": [0.1, 20], "_parameter_exponent": 3.0,
             "_parameter_initial_enable": 1, "_parameter_initial": 5,
             "annotation_name": "Rate",
             "annotation": "Speed of the tremolo LFO in Hz, 0.1 to 20, default 5. Higher values wobble faster. Independent of Depth and Shape."},
   "box": {"presentation": 1, "presentation_rect": [15, 24, 41, 48]}},
  {"name": "OutGain", "text": "live.gain~", "pos": [48, 250], "io": [2, 5],
   "attrs": {"_parameter_longname": "Output", "_parameter_shortname": "Out",
             "annotation_name": "Output", "annotation": "Output level in dB, -70 to +6. Applied after the tremolo."},
   "box": {"presentation": 1, "presentation_rect": [205, 16, 40, 136]}}]}
```

`max9cli apply face.json --save` then exits 0 only if every attribute and box attribute is in the saved file. The validator warns (E-INFO) about any exposed control that lacks `annotation_name`, `annotation` or `_parameter_longname`.

## Verified

2026-11-10, Max 9.2.0: Info View text on 4 of 4 controls in the saved device.

## Key rules

- Layout, colours and the face standard: `rules/ui-faces.md` (device height 169, one full-width panel, theme colours only).
- `_parameter_range` is a list in the spec; through `sa` it is two space-separated values, and `ac --attr` sets it only when the whole pair is quoted (`--attr "_parameter_range=20 20000"`).
- `live.gain~` has 2 inlets and 5 outlets in stereo, but its ports follow its channel count: give it `"io"` so cords to it are checked before the build.
- Enum items (`live.menu`, `live.tab`) with spaces need a JSON list in the `apply` spec (`"_parameter_range": ["Whole Tone", "Harmonic Minor"]`); `sa` and `msg` split them at spaces.

## Tags

device, face, presentation, live.dial, live.gain~, Info View, annotation, parameter, apply spec
