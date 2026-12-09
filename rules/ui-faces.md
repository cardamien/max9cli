# max9cli rules: Device faces: comment bubbles, presentation mode, panels, colours on display zones

Read before laying out a device face or writing patch comments. Core rules: `../RULES.md`. Moved from the single RULES.md on 2026-11-10.

### Comment bubbles (Max for Live device style)

Patch comments are `live.comment` bubbles. Create the box with its attributes, then set the text with `msg ... set`:

```bash
max9cli ac live.comment <x> <y> --varname <V> --attr bubble=1 --attr bubbleusescolors=1 --attr fontsize=11 --attr suppressinlet=1
max9cli msg <V> set "Fade 5 ms so parameter jumps do not click"
max9cli sba <V> patching_rect <x> <y> <width> 24    # width only; Max sets the height from the line count
```

- Text given to `ao live.comment <x> <y> "text"` and text set with `rt` are not saved: the saved box has no `text` key, and `rt` also drops the bubble attributes. `msg <V> set` persists the text, including commas and decimals. Verified 2026-11-05 (Max 9.2.0, save and JSON inspection).
- `bubbleside 1` is the default and is not written to the file.

**`rt` (replace-text) takes the arguments only, without the class.** `rt <V> probe.js mailslot` makes `v8 probe.js mailslot` (two arguments) since 2026-11-10; before, the words became one quoted symbol (`v8 "probe.js mailslot"`, 2026-11-06, the device loaded in Live without binding its port). Writing the class again (`rt <V> "udpreceive 7481"`) still gives `udpreceive udpreceive 7481`.

## Presentation Mode

Full workflow for M4L device UI layout:

```bash
# Enable presentation on the patcher
max9cli patch set-attr openinpresentation 1

# Add UI objects
max9cli ao "live.dial" 50 50

# Enable presentation + set rect on each object (use sba, not sa)
max9cli sba live_dial_abc1 presentation 1
max9cli sba live_dial_abc1 presentation_rect "10 10 50 50"
#                                             x  y  w   h
```

**Key rules:**
- `presentation` and `presentation_rect` are **box attributes** — use `sba`
- Max auto-adjusts height to object minimum (e.g., live.dial enforces 48px)
- `presentation_rect` format: `[x, y, width, height]`
- Objects must have `presentation 1` to appear in presentation view

### Comment justification, thin panels, hiding controls (2026-11-06, Dérive face v3)

- `sa <var> textjustification 1` and `sba` leave a `live.comment` at 0 (no error); `msg <var> textjustification 1` sets it.
- A `panel` is never narrower than 4 px (`presentation_rect` width 1 saved as 4). For a 1 px hairline, leave a 1 px gap
  between two black panels over a grey one.
- A `live.comment` wraps inside its width and grows taller: give a name its width plus about 6 px.
- v8 shows and hides presentation objects with `maxobj.hidden = 0 | 1` (tested with a page tab: each switch hid the
  other page's 12 or 8 objects and showed its own).

### Controls on a black display zone, theme names, window size (2026-11-06, Dérive face v4)

- A `live.dial` keeps the grey-panel colours on a black `live_lcd_bg` zone: black track (`activefgdialcolor` 0.04) and
  black needle (0.06), so it vanishes, and its inactive colours (0.15) are lighter than the active ones. On black set
  `activefgdialcolor` and `fgdialcolor` to `live_lcd_frame`, `activeneedlecolor` to `live_lcd_control_fg_zombie`,
  `needlecolor` to `live_lcd_frame`.
- Theme names resolve through `sa` (read back with `--json ga`, Max 9.2.0 default theme): `live_lcd_frame` 0.271,
  `live_lcd_control_fg_zombie` 0.706, `live_lcd_title` and `live_control_fg` 0.878, `live_surface_bg` 0.22,
  `live_lcd_bg` 0.063, `live_control_bg` 0.094, `live_lcd_control_fg` and `live_control_selection` orange
  (1, 0.678, 0.337), `live_value_arc` and `live_lcd_control_fg_alt` cyan (0.012, 0.765, 0.835), `live_selection`
  (0.69, 0.867, 0.922). `live_control_text` resolves to transparent black.
- A `live.numbox` slider (`appearance 2`) and a `live.dial` arc default to teal / cyan even where the LCD text is
  orange: set the identity colour on every control of a group, not only the ones that look wrong.
- `live.tab` `num_lines_presentation` is saved in patch JSON but cannot be set (`sa`: "Attribute not found"; `sba`: "doesn't understand"). With `multiline 1` (the default) Max picks the layout from the box: seven cells gave one row up to 44 pt tall, 2 x 4 at 46 pt and taller in a wide box, one column in a narrow tall box; never 4 + 3. Size the box for the layout.
- `patch set-attr rect` and `openrect` did not resize an open patcher window, and System Events lists no Max window
  while Max sits on another Space; capture with `screencapture -l <id>` at the window's own size.

### live.dial triangle and compact boxes (2026-11-24)

- `triangle 1` on a `live.dial` with `showname 0` in a 47 x 36 box redraws the dial smaller and to the left, with its value about 8 pt lower than its untriangled neighbours; in a 47 x 48 box it sits centred but about 7 pt higher, and the triangle lands on a name placed above it. There is no other centre-zero setting (attributes: `triangle`, colours, `needlemode`, `appearance`). For a centre-zero control on a grid, set `activedialcolor` to `0 0 0 0` (no arc) and let the needle show the place.
- A `live.tab` with `multiline 1` picks its rows from the box: a 44 x 22 box gave one row of four cramped pictures, 44 x 34 gave 2 + 1 for three words; 44 x 31 gives 2 x 2, 44 x 46 three rows. A 62 pt LCD tab cut White to Whi; use a `live.menu` (`appearance 1`) or a wider tab.
- `live.line` draws connectors: `arrows` 0 none, 1 start, 2 end, 3 both; `orientation` 0 vertical, 1 horizontal, 2 automatic (the default, from the box's longer side: a 7 x 4 box meant as a short down-arrow drew sideways). Set the orientation on every short line. `linecolor` takes an RGBA list. 2026-11-24.
- Setting `showname 0` on a `live.dial` after its `presentation_rect` shrinks the box to 27 pt wide, so its value is cut ("-inf d"): set the attributes first, then the rect (2026-11-24).
