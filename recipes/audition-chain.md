# Audition Chain: Source → Gain → Output

## Intent

The smallest audible chain for trying a sound in a patch: a source, a fixed gain so it cannot be loud, and the output, with a bubble that says what it is.

## Objects

| Object | Role | Check |
|--------|------|-------|
| `cycle~ 440` | Source (replace with the object under test) | |
| `*~ 0.25` | Fixed gain, about -12 dB | |
| `ezdac~` | Output with an on/off button | |
| `live.comment` | Bubble explaining the chain (`rules/ui-faces.md`) | |

## Implementation (apply spec)

```json
{"patcher": "<path>.maxpat",
 "patcher_attrs": {"rect": [100, 100, 640, 360], "gridsize": [15, 15]},
 "objects": [
  {"name": "Osc", "text": "cycle~ 440", "pos": [30, 60]},
  {"name": "Gain", "text": "*~ 0.25", "pos": [30, 120]},
  {"name": "Out", "text": "ezdac~", "pos": [30, 180]},
  {"name": "Title", "text": "live.comment", "pos": [30, 15],
   "attrs": {"bubble": 1, "bubbleusescolors": 1, "fontsize": 11, "suppressinlet": 1},
   "msgs": ["set Sine through a fixed gain to the output"],
   "box": {"patching_rect": [30, 15, 300, null]}}],
 "connections": [["Osc", 0, "Gain", 0], ["Gain", 0, "Out", 0], ["Gain", 0, "Out", 1]]}
```

`max9cli apply chain.json --save --full` builds it, reads it back, checks the console and the saved file (exit 0). Measure the level with `signal-probe.md`.

## Verified

2026-11-10, Max 9.2.0: 4 boxes, 3 cords, title text saved, probe peak 0.25; built in one `apply` call.

## Key rules

- Fan the gain out to both `ezdac~` inlets for stereo; MSP inlets sum, so no `+~` is needed.
- Comment text goes through `msgs: ["set ..."]`: text given at creation is not saved for `live.comment`.
- `"box": {"patching_rect": [x, y, w, null]}` sets the width and lets Max choose the height.

## Tags

audition, chain, output, ezdac~, gain, test, apply spec
