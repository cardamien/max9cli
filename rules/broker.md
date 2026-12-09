# max9cli rules: Broker daemon for several agents on one Max

Read only when two or more agents or shells drive Max at the same time. Core rules: `../RULES.md`. Moved from the single RULES.md on 2026-11-10.

## Broker Daemon (Multi-Agent)

The broker is a persistent daemon that serializes multiple CLI agents through a single Max socket connection. It prevents message interleaving when multiple agents work on patches concurrently. It listens on a Unix socket, `~/.max9cli/broker.sock`, in a folder only you can open (0700, socket 0600), and closes any connection from another user or any line that is not JSON.

### When to use

| Scenario | Broker? |
|---|---|
| Single agent (default workflow) | **No** — direct UDS is simpler and faster |
| Parallel subagents building different sections | **Yes** — prevents message interleaving |
| Reader + writer concurrent access | **Yes** — serialized request order |
| Long-running orchestration with many short CLI calls | Optional — avoids per-call socket reconnect overhead |

Rule of thumb: if you are only running CLI commands from one shell, skip the broker. If two or more contexts might fire commands within the same second, start it.

### Auto-discovery and fallback (NOT auto-start)

All commands route identically whether the broker is running or not. The transport layer discovers the broker at call time:

1. Look for `~/.max9cli/broker.sock`
2. If it is a socket you own, closed to other users, and the broker answers on it, route the request through the broker
3. Otherwise, fall back to the direct Max socket: `max.sock` beside the max9cli binary when it exists, else `~/.max9cli/max.sock` (`--socket` or `MAX9CLI_SOCKET` override both)

No flags. No command-syntax changes. Commands do **not** auto-start the broker — if you want brokered routing, you must run `max9cli serve` first.

### Lifecycle

```bash
# Start the broker (blocks until SIGINT/SIGTERM — run in its own shell or background)
max9cli serve                    # listens on ~/.max9cli/broker.sock
max9cli serve &                  # background in current shell

# Check status (JSON: pid, socket, running, reachable)
max9cli broker status

# Stop (SIGTERM, cleans PID file)
max9cli broker stop
```

**Files:**

| File | Purpose |
|------|---------|
| `~/.max9cli/broker.pid` | Running broker's process ID |
| `~/.max9cli/broker.sock` | The broker's socket (0600, in a 0700 folder) |

The PID file and the socket are removed on graceful shutdown. Stale PID files (dead process) are auto-cleaned on next `serve`; a stale socket is replaced only when it is a socket nobody answers on.

### Verification loop

Because broker routing is transparent, confirm you're actually going through it before trusting serialization guarantees:

```bash
max9cli serve &                  # start
max9cli broker status            # expect running=true, reachable=true
max9cli lp                       # issue any command — should succeed
max9cli console mark             # sanity: console still reachable
```

If `broker status` says `running=false` while `broker.sock` exists, the broker died without cleaning up. Run `max9cli serve` again: it replaces the dead socket.

### Startup notes

- The broker warns (but continues) if Max isn't connected yet. It does not reconnect: requests fail until you restart the broker with the agent running, and the same after Max restarts
- Only one broker runs at a time. `serve` errors if a live PID file exists
- The broker forwards any JSON line it doesn't recognize as a `BrokerMessage` straight to Max, so normal request flow is unchanged. It matches each reply to its request by `id` and drops replies that arrive after their request timed out (30 s)

### Scope registration (protocol-level, multi-agent)

Agents register scope claims via the broker's JSON protocol, not the CLI. The CLI is a single-agent consumer — scope matters only when building custom orchestration that speaks directly to the broker socket. Registration is bookkeeping between cooperating agents: the broker checks claims against each other, but it does not check forwarded requests against them.

| Mode | Behavior |
|------|----------|
| `exclusive` | Only one agent on this patcher. Blocks all others. |
| `shared` | Multiple agents, but zones must not overlap (spatial conflict check). |
| `readonly` | Read-only access. Coexists with any mode. |

Zone conflicts are spatial: two `shared` agents on the same patcher fail registration if their `{x, y, width, height}` rectangles overlap. This is enforced in `broker/registry.go`.

Minimal protocol shape (line-delimited JSON over the broker socket):

```json
{"type":"register","agent_id":"sub-1","session_id":"s1","patcher_scope":"MyDevice","scope_mode":"shared","zone":{"x":0,"y":0,"width":400,"height":600}}
{"type":"deregister","agent_id":"sub-1"}
```

The broker answers with `register_ack` / `deregister_ack`. Requests after registration route normally. See `handleRegister` in `broker/broker.go` for the authoritative flow.

### Transactions — broker messages only

The broker-side `TxManager` is implemented (30s default timeout, patcher-scoped locks, per-agent cleanup on disconnect — see `broker/transaction.go`). There is no CLI command for it, and the locks are not checked on forwarded requests. For several operations in one roundtrip, use `max9cli batch` (`rules/builds.md`).

Custom orchestration can take a lock by sending the broker messages directly:

```json
{"type":"tx_begin","agent_id":"sub-1","patcher":"MyDevice"}
{"type":"tx_end","agent_id":"sub-1"}
```

Broker responds with `tx_begin_ack` (with `success` + optional `error`) / `tx_end_ack`.
