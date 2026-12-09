# max9cli Recipes

Pre-validated patterns for common Max patching tasks. Each recipe includes intent, implementation, alternatives, and source.

## How to use

Read a recipe before building a pattern you haven't built in this session. Recipes are not rigid templates — adapt to your context.

## Catalog

| Recipe | Tags | Source |
|--------|------|--------|
| [poly-voice-simple](poly-voice-simple.md) | poly~, voice, synth, polyphony, apply spec | Tested in Max 9.2.0 2026-11-10 (silent idle voices, midinote release) |
| [midi-note-to-poly](midi-note-to-poly.md) | MIDI, midinote, poly~, pack, prepend | Tested; note-off via `midinote` re-tested 2026-11-10 |
| [signal-probe](signal-probe.md) | probe, peakamp~, measure, DSP, apply spec | Tested in Max 9.2.0 2026-11-10 (sine and poly~ output) |
| [audition-chain](audition-chain.md) | chain, output, gain, comment bubble, apply spec | Tested in Max 9.2.0 2026-11-10 |
| [control-into-gen](control-into-gen.md) | gen~, v8, prepend, Param, live.dial, apply spec | Tested in Max 9.2.0 2026-11-10 |
| [device-face-controls](device-face-controls.md) | device face, Info View, presentation, live.gain~, apply spec | Tested in Max 9.2.0 2026-11-10 |

## Adding recipes

Recipe format:
- **Intent:** What problem does this solve
- **Objects:** What Max objects are involved (query `doc` for each)
- **Implementation:** max9cli commands to build it
- **Alternatives:** Other valid approaches with trade-offs
- **Source:** help tab or tested implementation
- **Tags:** For discovery

Recipes are curated, not auto-generated. See RULES.md section 2 and rules/lookup.md for how to query help data to inform new recipes.
