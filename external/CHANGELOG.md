# Changelog

## 0.3.2 - 2026-12-08

- A request whose next 16,000 bytes are all UTF-8 continuation bytes no longer hangs Max: the chunking loop wrote past its atom array without end. A chunk with no sequence start in reach is now cut at 16,000 bytes, and the loop never writes more atoms than it allocated. `test/request_test.c` covers it without Max.
- `build.sh` fetches max-sdk-base at a pinned commit and stops when the checkout is at another one.
- `test/core_test.c` stops with a message when `M9C_TEST_DIR` makes the socket path too long.

## 0.3.1 - 2026-11-27

- `status`: re-sends `running 0|1` on outlet 1, so the transport face shows the true state after its script reloads.

## 0.3.0 - 2026-11-27

- `cordcolor <src> <out> <dst> <in> <r> <g> <b> <a>`: colours the cord between two boxes found by scripting name in any open patcher (recursing into subpatchers) through the `patchlinecolor` attribute; answers `cordcolor <n changed>` on outlet 0.

## 0.2.0 (2026-11-25)

- `patchers` message: answers `patchers <patcher> ...` on the command outlet, one object atom per patcher window in opening order (`jwind_getcount` / `jwind_getat`, windows whose `assoc` is a `patcherview`). Lets the agent list every open patcher with Max in the background.

## 0.1.0 (2026-11-25)

- First build: `max9cli.server` is the agent's socket server in `[p Network]`.
- Socket thread plus main-thread queue; `ping` and new `health` answered without the main thread.
- Requests cut into 16,000-character symbols, so requests above 32,767 characters reach v8.
- Refuses to take over a live socket (retries 3 s); replaces a stale one; removes only its own file.
- Stand-alone core tests under AddressSanitizer and UndefinedBehaviorSanitizer.
