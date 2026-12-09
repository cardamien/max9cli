# MIDI Note Input to Poly~

## Intent

Route MIDI note and velocity data to a poly~ object for voice allocation. poly~ receives `midinote <pitch> <velocity>` messages: a note-on goes to a free voice, a note-off (velocity 0) goes to the voice that played that pitch.

## Objects

| Object | Role | Check |
|--------|------|-------|
| `number` (x2) | Input for pitch and velocity values | `doc number` |
| `pack i i` | Combine pitch + velocity into a list | `doc pack` |
| `prepend midinote` | Prepend "midinote" to make `midinote <pitch> <vel>` | `doc prepend` |
| `poly~` | Receives note message, allocates to free voice | `doc poly~` |

## Implementation

```bash
# Note input
max9cli ao "number" 50 80 --varname midi_note
max9cli ao "number" 130 80 --varname midi_vel

# Pack pitch + velocity
max9cli ao "pack" 80 100 i i --varname note_pack

# Prepend "midinote" (not "note": see Note-off behavior)
max9cli ao "prepend" 50 140 midinote --varname note_prep

# Wire the chain
max9cli co midi_note 0 note_pack 0
max9cli co midi_vel 0 note_pack 1
max9cli co note_pack 0 note_prep 0
max9cli co note_prep 0 poly1 0
```

## Message flow

```
midi_note ─→ pack i i ─→ prepend midinote ─→ poly~
midi_vel  ─↗            "midinote 60 127"
```

poly~ receives `midinote 60 127`, finds a free voice (one where thispoly~ reports not busy), and sends `60 127` to that voice's `in 1` object. `midinote 60 0` sends `60 0` to the voice that played 60.

## Alternatives

| Approach | When to use | Trade-off |
|----------|-------------|-----------|
| `notein` → `pack` → `prepend midinote` | Real MIDI keyboard input | Adds MIDI port selection; keep the note-offs (no `stripnote`) so voices are released |
| `midinote <voice> <pitch> <vel>` message | Direct voice targeting | Bypasses voice allocation — you manage voices manually |
| `kslider` → `prepend midinote` | Visual keyboard input | No velocity control from kslider by default |
| `note <pitch> <vel>` | Each message starts a new sound in the first free voice | Cannot release by pitch: `note 60 0` goes to another, idle voice |
| `midiin` → `midiparse` → routing | Full MIDI parsing | More flexible but more objects; needed for CC, pitchbend |
| `polymidiin` inside voice | MPE support | Requires `@mpemode 1` on poly~, handles per-note expression |

## Why pack, not message $1

`message` objects with `$1` don't work correctly via max9cli — the `$1` gets quoted literally. `pack` + `prepend` is cleaner and more reliable.

## Why pack i i, not pack 0 0

`pack 0 0` triggers a FLOAT REQUIRED validation warning because integer args can silently truncate. `pack i i` uses type specifiers — explicit intent, no ambiguity.

## Note-off behavior

Send `midinote <pitch> 0` (velocity = 0) to release a note: poly~ sends it to the voice that played that pitch. With the `note` message it would go to the first voice not marked busy instead, so the sounding voice is never released (measured 2026-11-10, Max 9.2.0: after `note 60 0` the output stayed at 0.25; with `midinote 60 0` it went to 0). The voice must mark itself busy with `thispoly~` (`poly-voice-simple.md`).

```bash
max9cli msg poly1 midinote 60 0      # release note 60
max9cli msg poly1 allnotesoff        # release all
```

## Source

- `help poly~` tab "voice messages" (message→poly~ pattern)
- `help poly~` tab "basic" (note allocation flow)
- `prepend → outlet` appeared in 100+ of about 240 Max for Live devices studied in 2026 (the most common message routing)
- Tested 2026-03-15; note-off routing corrected and re-tested 2026-11-10 (`midinote`, `msp-ref/poly~.maxref.xml:239`)

## Tags

MIDI, note, poly~, pack, prepend, voice allocation, note-on, note-off, velocity
