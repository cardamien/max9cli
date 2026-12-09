# Demo recording

`build-patch.gif` shows a patch built live: a new patcher in Max, then one `max9cli` command at a time (objects,
cords, a dial, a message, save). The command that runs is the caption under the picture.

| File | Role |
|---|---|
| `build-demo.sh` | The paced command sequence. Logs each command with its time. |
| `record-demo.sh` | Opens a fresh patcher, films its window, runs `build-demo.sh`, builds the GIF, checks it. |
| `make-gif.py` | Crops the window to the patch canvas, adds the caption bar, writes the GIF with ffmpeg. |
| `captions.swift` | Draws the caption bars. |

Record again, with Max and the agent running (`RULES.md` section 1):

```bash
docs/demo/record-demo.sh            # writes docs/demo/build-patch.gif
```

Needs `ffmpeg` and Swift (Xcode command line tools). Max stays in the background.

## What the film can show

- Only the patcher window is filmed (`screencapture -l <window id>`), cropped to the canvas: no menu bar, desktop, other windows or notifications.
- The title bar (the patch name) is cropped out. The patch lives in a temporary folder that the script deletes.
- Captions are the script's own command text. Commands use no paths.
- After writing the GIF, the script refuses it if the file contains the user name, home folder or machine name.
- Look through the frames before publishing: `ffmpeg -i build-patch.gif -vf fps=2,scale=213:-1,tile=8x6 -frames:v 1 sheet.png`.

The crop and the caption timing rest on measurements of Max 9.2.1 on macOS 27 (shadow and toolbar sizes in `make-gif.py`). If a new Max or macOS shifts them, the sheet above shows it at once.
