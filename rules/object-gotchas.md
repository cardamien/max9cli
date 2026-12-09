# max9cli rules: Required arguments, integer vs float mode, argument ranges, wrong object names

Read before creating math, pack, filter, coll, buffer~ or poly~ objects, or when an object name may be wrong. Core rules: `../RULES.md`. Moved from the single RULES.md on 2026-11-10.

## Object Creation

### Required args

Some objects are useless or broken without arguments. The CLI validates this, but know the pattern:

```bash
# These will error without args:
max9cli ao "poly~" 100 100                    # ERROR: needs patcher name
max9cli ao "buffer~" 100 100                  # ERROR: needs buffer name
max9cli ao "groove~" 100 100                  # ERROR: needs buffer name

# Correct:
max9cli ao "poly~" 100 100 synth_voice @voices 4
max9cli ao "buffer~" 100 100 mybuf
max9cli ao "groove~" 100 100 mybuf
```

### Float args

Math and data objects default to integer mode. The CLI warns when you pass integers:

```bash
max9cli ao "pack" 100 100 0 0        # ERROR: FLOAT REQUIRED
max9cli ao "pack" 100 100 0. 0.      # OK: explicit floats
max9cli ao "pack" 100 100 i i        # OK: type specifiers (i=int, f=float, s=symbol)
max9cli ao "scale" 100 100 0 127 0. 1.  # OK: at least one float
```

> See "Float Enforcement" below for the full rules covering all math and pack objects.

### @embed

`coll` loses data on save without `@embed 1`:

```bash
max9cli ao "coll" 100 100 mycoll @embed 1
```

## Float Enforcement

Math and pack objects default to integer mode, silently truncating floats. This is a common source of bugs.

### Integer-mode objects

| Category | Objects |
|----------|---------|
| Math | `+`, `-`, `*`, `/`, `!+`, `!-`, `!*`, `!/`, `%`, `pow`, `scale` |
| Pack | `pack`, `pak`, `unpack` |

### Rules

1. **Math objects:** At least one argument must have a decimal point. `0` creates integer mode; `0.` creates float mode.

```bash
# Wrong — integer mode, truncates floats:
max9cli ao "+" 100 100 0 --varname add1

# Right — float mode:
max9cli ao "+" 100 100 0. --varname add1
```

2. **Pack/pak/unpack:** Use `f` type specifier for float slots, or decimal args.

```bash
# Wrong — outputs ints (common bug with line~):
max9cli ao "pack" 100 100 0 0 --varname pk1

# Right — outputs floats:
max9cli ao "pack" 100 100 f f --varname pk1
max9cli ao "pack" 100 100 0. 0. --varname pk1
```

3. **JSON serialization trap:** JSON strips `.0` from numbers (`25.0` becomes `25`). In batch payloads, use string format with explicit decimal: `"25."` instead of `25.0`.

```bash
# In batch JSON, use strings to preserve float intent:
{"action":"add_object","params":{"obj_type":"+","args":["0."],...}}
```

4. **`scale` — check output range:** When scaling to a small range (e.g., 0-1), ensure float args even if inputs are integers.

```bash
# Wrong — outputs integers 0 or 1:
max9cli ao "scale" 100 100 0 127 0 1

# Right — outputs floats 0.0-1.0:
max9cli ao "scale" 100 100 0 127 0. 1.
```

**Source:** ersatzben/maxmsp-mcp `FLOAT_REQUIRED_OBJECTS`, `PACK_OBJECTS` in server.py.

## Parameter Range Constraints

Object-specific argument constraints. Getting these wrong causes silent misbehavior or extreme output.

| Object | Constraint | Common Mistake | Correct Usage |
|--------|-----------|----------------|---------------|
| `svf~` | Q/resonance (arg 2) should be 0-1 | Passing 0-100 (extreme resonance) | `svf~ 1000 0.5` |
| `onepole~` | First arg is frequency in Hz (default mode) | Passing 0.99 (gets 0.99 Hz cutoff, not a coefficient) | `onepole~ 5000` or `onepole~ 0.99 linear` for coefficient mode |
| `comb~` | 5 optional arguments: max-delay (ms, default 10), initial delay (ms), gain, feedforward, feedback coefficients (Max 9.2.0 refpage `msp-ref/comb~.maxref.xml`) | Feedback written before gain, or the arguments taken as required | `comb~ 1000 100 1. 0. 0.9` (gain 1, feedforward 0, feedback 0.9) |
| `coll` | Must have `@embed 1` | Data lost on patch save (see "@embed" above) | `coll mycoll @embed 1` |

### onepole~ frequency modes

`onepole~` accepts a second argument to set frequency input mode:
- `onepole~ 5000` — Hz mode (default). Argument is cutoff frequency.
- `onepole~ 0.99 linear` — Linear coefficient mode (0-1).
- `onepole~ 0.5 radians` — Radians mode (0-1).

If the first argument is < 10 and no mode is specified, it's almost certainly a mistake (0.99 Hz cutoff instead of a 0.99 coefficient).

**Source:** ersatzben/maxmsp-mcp `PARAM_RANGE_CHECKS`, `MIN_ARGS_OBJECTS` in server.py.

## Object Name Corrections

Commonly hallucinated or wrong object names. These create broken objects or silent failures.

| Wrong | Correct | Notes |
|-------|---------|-------|
| `times~` | `*~` | `times~` is the file-safe alias of `*~`: Max 9.2.0 instantiates it (maxclass `times~`, probe 2026-11-10) and its refpage `msp-ref/times~.maxref.xml` documents `*~`. `ao` refuses it (`cmd/validate.go`); write `*~` |
| `max` | `maximum` | No object named `max` — silently fails. Use `maximum` for comparing/clamping two values |
| `front()` | `wind.bringtofront()` | JS API hallucination. `front()` does not exist on Patcher objects |
| `js` | `v8` | Legacy JS engine. Always use `v8` (Max 9+) |
| `jsui` | `v8ui` | Legacy JS UI object. Always use `v8ui` (Max 9+) |
| `codebox` | `v8.codebox` | Legacy codebox. Always use `v8.codebox` (Max 9+) |

**Never use legacy JS objects.** Max 9 replaced the old SpiderMonkey engine with V8. The legacy objects (`js`, `jsui`, `codebox`) still exist but are deprecated. Always use their v8 equivalents:

| Legacy (never use) | V8 (always use) |
|---------------------|-----------------|
| `js` | `v8` |
| `jsui` | `v8ui` |
| `codebox` | `v8.codebox` |

The v8 objects are the only ones supported by max9cli's API. Write ES2022: Max 9.2 runs V8 14.6, but a Max for Live device runs in the Max that Live bundles, which can be an earlier Max 9 with an older V8, so features after ES2022 are safe only outside Live.

Note: `patcher` inside gen~ (should be `gen`) is covered in the patcher type table of `rules/patcher-types.md`.

**Source:** ersatzben/maxmsp-mcp `REJECTED_OBJECTS` in server.py. lofi-monster constraint #10 (`front()` hallucination).
