# max9cli.server

The max9cli agent's Unix-socket server as a Max external, inside `[p Network]` of `agent/max-agent.maxpat`.

The CLI uses its `health` answer (`max9cli health`, timeout messages). Tested with Max 9.2.1 on macOS, Apple silicon.

## How it works

Think of a post office with two counters. The back counter (a thread of its own) handles all socket traffic: it reads each request line and puts it in a tray. The front counter is Max's main thread: it takes requests from the tray and hands them to the v8 dispatcher, then puts the dispatcher's reply in the right client's outbox. The back counter never touches the patch and the front counter never touches a socket, which keeps the external safe inside Max.

- `source/core.c`: sockets, framing, request queue, reply routing, `ping` and `health`. No Max headers, so it is tested on its own.
- `source/max9cli.server.c`: the Max object. Messages:
  - in: `script start` / `script stop`, `response <chunk> ...` (from v8)
  - out 0: `command <chunk> <chunk> ...`, wired straight to v8's inlet (a `route` would turn the first chunk into the selector). Requests are cut into 16,000-character symbols: one symbol carries at most 32,767 characters into v8, and longer requests used to vanish.
  - out 1: `running 0|1`
  - `@path`: socket file; empty means `MAX9CLI_SOCKET`, else `../max.sock` beside the top patcher's folder (`max.sock` at the repository root), else `~/.max9cli/max.sock`.

Behaviour:
- It lives as long as the object; it cannot die when idle.
- `script start` while another server answers on the socket: it retries every 100 ms for 3 s then posts one line and stays off. It never steals the socket. A stale file from a crash is replaced.
- On `script stop` or deletion it removes the socket file only if the file is still its own.
- Socket mode 0600; connections from another user are refused.
- `{"action":"health"}` is answered on the socket thread: `alive`, `version`, `uptime_s`, `main_responsive` (the main thread answered a probe within 100 ms), `main_last_seen_ms`, `queued`, and `pending` with each unanswered request's age.
- A client that disconnects drops its pending requests.

## Build and test

```bash
external/build.sh test
```

```bash
external/build.sh mac
```

`test` builds `test/core_test.c` with AddressSanitizer and UndefinedBehaviorSanitizer and runs it (33 checks: JSON scanning, ping, legacy and protocol replies, split and pipelined requests, a 4 MB reply, 16 clients x 50 calls, a client vanishing, health while the main thread is stalled, a second server refused, stale and regular files at the path, 50 start/stop cycles), then `test/request_test.c`: the request chunking of `max9cli.server.c`, compiled against stand-in Max headers (`test/maxstub/`), on ASCII, two-byte sequences across chunk edges and runs of UTF-8 continuation bytes. Apple clang 17.0.0 on macOS 27.2.1 builds tests whose AddressSanitizer runtime hangs before `main`; put a newer LLVM first in `PATH` (for example Homebrew's `llvm`) for `test`. `mac` builds a universal (arm64 + x86_64), ad-hoc signed `max9cli.server.mxo` into `build/` and copies it to `../agent/`, where Max finds it beside `max-agent.maxpat`. A rebuilt external needs a Max relaunch.

Max SDK: Cycling '74's `max-sdk-base` (MIT), fetched into `vendor/max-sdk-base` on first build at the commit pinned in `build.sh` (`SDK_COMMIT`); `M9C_SDK_BASE` points at another checkout, which must be at the same commit. The build stops on any other commit.

## Results, 2026-11-25 (Max 9.2.1, macOS on Apple silicon)

| Check | Result |
|---|---|
| Core tests (ASan + UBSan) | 33/33, three runs |
| CLI `lp` x100 | 10.9 ms median (p95 13.7) |
| 1,000 sequential socket calls | 2.5 ms each; 0 wrong replies |
| 8 clients x 100 concurrent | 0.71 s; 0 errors |
| 4 agents x 50 calls through the broker | 0 failures |
| Requests of 32.8 KB to 1 MB | all applied |
| Second server on the same socket | refused after 3 s; first kept serving; deleting it left the socket |
| 30 minutes with no call, then health and `lp` | both answered (uptime 1,813 s) |
| Clean quit / kill -9 | socket removed / stale file replaced on relaunch |
| Max console over all of the above | no error or warning from our objects |

Not covered: the full `smoke_test.sh`, which cannot open its test patcher while Live's own Max is running (`rules/setup-recovery.md`); opening and closing the bootstrap window 20 times (needs Accessibility access for System Events).
