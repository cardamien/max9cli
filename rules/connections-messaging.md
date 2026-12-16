# max9cli rules: Signal vs message, fan-out order, inlet counts, sending messages

Read for the examples behind core section 4. Core rules: `../RULES.md`. Moved from the single RULES.md on 2026-11-10.

## Connection Rules

### Signal (~) vs message domain

Signal objects have `~` suffix. Never connect signal outlets to message inlets or vice versa without explicit conversion:

```bash
# Wrong: cycle~ (signal) → number (message)
max9cli co osc 0 num 0        # silent failure or garbage

# Right: cycle~ → snapshot~ → number
# Or: number → sig~ → *~ (message to signal)
```

### Fan-out ordering is unreliable

When one outlet connects to multiple destinations, Max sends right to left by the position of the receiving objects, so moving a box changes the order; do not rely on cord order or layout:

```bash
# Fragile: order follows the destinations' positions
max9cli co source 0 dest_a 0
max9cli co source 0 dest_b 0

# Reliable: use trigger (t) for guaranteed right-to-left order
max9cli ao "t" 100 100 b b --varname trig
max9cli co source 0 trig 0
max9cli co trig 0 dest_b 0    # fires second (leftmost outlet)
max9cli co trig 1 dest_a 0    # fires first (rightmost outlet)
```

### Verify inlet count

Before connecting to inlet N, confirm the object has N+1 inlets:

```bash
max9cli doc prepend --brief    # 1 inlet — can't connect to inlet 1
max9cli doc pack --brief       # N inlets (one per arg)
```

### MSP inlets auto-sum

Don't use `+~` to combine signals into one inlet — MSP inlets sum automatically.

## Navigation

### Always know where you are

```bash
max9cli lp                     # list all open patchers
max9cli sp Untitled1           # switch to target (names have no spaces)
max9cli get-context            # current depth, path, is_root
```

## Messaging

`send-named` (`snd <name> <message>`) reaches every `receive <name>` (fixed 2026-11-10; it failed with `max.messnamed is not a function` before).

### send-message to other inlets

The JS API sends to inlet 0 only. `msg --inlet N` works around it: the agent creates a message box beside the target, cords it to inlet N, sends it `set <message>` then `bang`, and removes it; the patch's dirty state is restored (2026-11-27).

```bash
max9cli msg Add --inlet 1 10     # [+ 1.] right inlet = 10
max9cli msg Add 5                # left inlet: outputs 15 (measured)
```

- A message box, not `[t a]`: Max refuses a cord from an "anything" outlet to a number-only inlet (`can't connect (trigger) to (+) (doesn't match "a")`, `[+]` right inlet).
- The message is message-box text: `$1` expands to 0 on the bang, a comma splits it into two messages.
- An inlet that does not exist logs `patchcord inlet out of range`; the console check makes the command exit 7.

### setval for UI objects

Use `setval` (not `msg ... set`) for UI objects — it triggers parameter notifications and automation:

```bash
max9cli setval my_dial 0.5           # correct: triggers parameter system
max9cli msg my_dial set 0.5          # wrong: bypasses parameter system
```

### prepend, not message $1

`message` objects with `$1` don't work correctly via CLI (literal quoting issue). Use `prepend`:

```bash
# Wrong:
max9cli ao "message" 100 100 "note $1"    # $1 gets quoted literally

# Right:
max9cli ao "prepend" 100 100 note --varname note_prep
```

## Cord shape (2026-12-09)

`max9cli cord-shape <lineup|route|clear|points> [<src> <out> <dst> <in> [x y ...]]` (alias `cs`) shapes a cord through Max's own `script sendpatchline`, so midpoints can be set at runtime. `lineup` straightens a cord by moving its midpoints, never the boxes; with no source it shapes every cord whose boxes have varnames and counts the rest as skipped. The patcher must not be protected (`check_protected_patcher`). The arrange-menu messages (`align_auto`, `lineupconnections`) cannot be reached from a script and stay manual. Port geometry for planning positions (Max 9.2.1, measured): the port centre is 7 px in from the box edge and ports are `(width - 14) / (count - 1)` apart.
