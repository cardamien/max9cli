# max9cli transport face: drafts and captures

The play / stop box in the agent's window (`agent/transport-ui.js`, v8ui 120 x 55 pt in `max-agent.maxpat`), which
starts and stops the socket server. Every capture is from Max at 2x.

| File | What | Date |
|---|---|---|
| `bootstrap-current-2026-11-27.png` | before: black box, green play, grey stop | 2026-11-27 |
| `face-running-2026-11-27.png` | cardamien face, server running | 2026-11-27 |
| `face-stopped-2026-11-27.png` | cardamien face, server stopped | 2026-11-27 |
| `face-sheet-2026-11-27.png` | the three side by side, labelled | 2026-11-27 |

The cardamien face replaces the black box with the play and stop glyphs: panel ground
#0e1316, no frame; the CD mark top left at the margin (Wave on hover); "max9cli" in cream at 50 % (Ableton Sans
Light, which ships inside Max); play turquoise and breathing while the server runs (turquoise = agents), stop
vermilion when stopped (it needs you), structure grey for the idle glyph, warm grey on hover; the state written
under the lit glyph. Clicks act only below the header. At load and after a script reload the face asks
max9cli.server 0.3.1 for its state (`status`).
