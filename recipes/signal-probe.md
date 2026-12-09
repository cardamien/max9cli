# Signal Probe: Measure a Signal's Peak from the CLI

## Intent

Check that a signal is really there, and how loud, without listening: tap it with `peakamp~` into a number box, run DSP for that window only, and read the number with `val`. The probe is temporary and comes out again afterwards.

## Objects

| Object | Role | Check |
|--------|------|-------|
| `peakamp~ 100` | Peak absolute value over each 100 ms | `truth peakamp~ -q "argument and output"` |
| `flonum` | Holds the last peak so `val` can read it | |
| `ezdac~` | `startwindow` turns DSP on for this window only; `stop` turns it off | `truth ezdac~ -q "startwindow"` |
| `sig~ 1.` (optional) | Known test input, for checking an effect's gain | |

## Implementation (apply spec)

Add to an existing patch (`"existing": true` keeps the boxes already there in the readback):

```json
{"patcher": "<path>.maxpat",
 "objects": [
  {"name": "Gain", "text": "*~ 0.25", "existing": true},
  {"name": "ProbePeak", "text": "peakamp~ 100", "pos": [240, 150]},
  {"name": "ProbeOut", "text": "flonum", "pos": [240, 195]},
  {"name": "ProbeEz", "text": "ezdac~", "pos": [340, 150]}],
 "connections": [["Gain", 0, "ProbePeak", 0], ["ProbePeak", 0, "ProbeOut", 0]]}
```

Then:

```bash
OFF=$(max9cli console mark)
max9cli msg ProbeEz startwindow            # DSP for this window only
sleep 0.5                                  # let peakamp~ report a few times
max9cli --json val ProbeOut                # result.value is the peak
max9cli msg ProbeEz stop
max9cli console read $OFF                  # errors during DSP (gen~ compile errors appear only now)
```

Remove the probe afterwards with an `apply` spec that lists `ProbePeak`, `ProbeOut`, `ProbeEz` under `"remove"`, or `ro` each name.

## Verified

2026-11-10, Max 9.2.0: on `cycle~ 440` → `*~ 0.25` the probe read 0.25; on a poly~ output it read 0 idle and 0.25 for one note.

## Alternatives

| Approach | When to use | Trade-off |
|----------|-------------|-----------|
| `snapshot~ 50` → `flonum` | Instantaneous value, not peak | Misses short peaks |
| `average~` | RMS level | Slower to settle |
| `live.scope~` | Look at the waveform | Needs a screenshot to read |
| Offline analysis of a rendered file | Accurate measurements | Needs an export |

## Key rules

- `startwindow` turns on audio processing only in this patch and its subpatches (`msp-ref/ezdac~.maxref.xml`): other open patches stop processing until `stop`. In a Max shared with another session, keep the probe short and always send `stop`.
- gen~ compile errors are posted when DSP starts, not when the box is made: read the console after `startwindow`.
- `val` returns the number box's last value; read a few times 0.1 s apart if the level changes.

## Tags

probe, peakamp~, measure, signal, level, DSP, startwindow, test
