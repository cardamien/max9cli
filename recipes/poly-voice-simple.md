# Simple Poly~ Voice

## Intent

Create a basic polyphonic synth voice that poly~ can load: pitch and velocity in, sine out, silent when idle, and marked busy while it plays so poly~ allocates voices correctly.

## Objects

| Object | Role | Check |
|--------|------|-------|
| `in 1` | Receives `pitch velocity` from the parent poly~ | `truth in -q "inlets"` |
| `unpack 0 0` | Splits pitch and velocity | `truth unpack -q "outlets"` |
| `mtof` | MIDI note to frequency | `truth mtof -q "output"` |
| `cycle~` | Sine oscillator | `truth cycle~ -q "inlets"` |
| `scale 0 127 0. 0.25` | Velocity to gain (0 when the note is released) | `truth scale -q "float output"` |
| `*~` | Gain; no argument, so it multiplies by 0 until a velocity arrives | `truth *~ -q "right inlet default"` |
| `out~ 1` | Audio output to the parent poly~ | `truth out~ -q "outlets"` |
| `thispoly~` | Velocity marks the voice busy (non-zero) or free (0) | `truth thispoly~ -q "busy"` |

## Implementation (apply specs)

Create the voice with `max9cli np <dir>/synth_voice.maxpat` (it opens and targets it), then:

```json
{"patcher": "<dir>/synth_voice.maxpat",
 "objects": [
  {"name": "In", "text": "in 1", "pos": [30, 30]},
  {"name": "Unp", "text": "unpack 0 0", "pos": [30, 70]},
  {"name": "Mtof", "text": "mtof", "pos": [30, 110]},
  {"name": "Osc", "text": "cycle~", "pos": [30, 150]},
  {"name": "VelGain", "text": "scale 0 127 0. 0.25", "pos": [130, 110]},
  {"name": "Gain", "text": "*~", "pos": [30, 200]},
  {"name": "Out", "text": "out~ 1", "pos": [30, 250]},
  {"name": "Busy", "text": "thispoly~", "pos": [250, 110]}],
 "connections": [["In", 0, "Unp", 0], ["Unp", 0, "Mtof", 0], ["Mtof", 0, "Osc", 0], ["Unp", 1, "VelGain", 0],
  ["VelGain", 0, "Gain", 1], ["Osc", 0, "Gain", 0], ["Gain", 0, "Out", 0], ["Unp", 1, "Busy", 0]]}
```

`max9cli apply voice.json --save`, then `max9cli clp synth_voice`. Create the parent in the same folder with `max9cli np <dir>/synth.maxpat` (poly~ searches the parent's folder for the voice file) and apply:

```json
{"patcher": "<dir>/synth.maxpat",
 "objects": [
  {"name": "Poly", "text": "poly~ synth_voice @voices 4 @steal 1", "pos": [30, 60]},
  {"name": "Dac", "text": "dac~", "pos": [30, 120]}],
 "connections": [["Poly", 0, "Dac", 0], ["Poly", 0, "Dac", 1]]}
```

Play and release notes with `midinote` (see `midi-note-to-poly.md`): `max9cli msg Poly midinote 60 127`, then `max9cli msg Poly midinote 60 0`.

## Signal flow

```
in 1 → unpack ─ pitch → mtof → cycle~ → *~ → out~ 1
              └ velocity → scale 0 127 0. 0.25 → *~ (right inlet)
              └ velocity → thispoly~ (busy while non-zero)
```

## Verified

2026-11-10, Max 9.2.0: no note 0; `midinote 60 127` 0.25; `midinote 60 0` 0; two notes 0.50; console clean. The earlier version of this recipe (no velocity gain, `thispoly~` unwired) read about 1.0 with no note: each idle voice's `cycle~` sat at 0 Hz, which outputs a constant 1, times 0.25, times 4 voices.

## Alternatives

| Approach | When to use | Trade-off |
|----------|-------------|-----------|
| `adsr~` instead of the velocity gain | Note shaping with attack and release | Wire `adsr~`'s right outlet to `thispoly~` so the voice frees itself when the release ends |
| `line~` between `scale` and `*~` | Avoid clicks on note on and off | A few ms ramp; the voice is marked free at note-off, before the ramp ends |
| `saw~` / `rect~` instead of `cycle~` | Richer timbre | More harmonics, may need filtering |
| `mc.poly~` instead of `poly~` | Multi-channel output (separate voices) | Voices don't mix — each gets its own channel |

## Key rules

- The voice patcher file must exist before the poly~ object is created; changes made inside poly~ through the CLI are runtime only (poly~ reloads from the file) until you run `max9cli patch save-voice` inside the voice (after `es`).
- An oscillator in a voice keeps running when the voice is idle: gate it to 0 (velocity gain or envelope), or idle voices add a constant offset.
- Prefix varnames with `v_` when editing inside a voice to avoid scope collisions.
- `attr_comment` on in/out objects persists only after `max9cli patch save-voice`; for a voice with no file, use `saved_object_attributes` in JSON.

## Source

- `max9cli truth poly~ -q "note message velocity 0"`: `note` goes to the first voice not marked busy; `midinote` with velocity 0 goes to the voice that played the pitch (`msp-ref/poly~.maxref.xml:239`, `:287`).
- `help poly~` tab "basic" (poly~ → gain~ → ezdac~).

## Tags

poly~, voice, synth, polyphony, thispoly~, oscillator, simple, midinote
