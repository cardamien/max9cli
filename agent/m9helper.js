// v8-target: max-9.2
// Helper the agent drops into the target patcher for the one call it makes there, then removes. Code in
// the target's own patch reaches what the agent (inside bootstrap) cannot: new SnapshotAPI("patcher")
// snapshots the patch that contains the script (probe 2026-11-27). The answer goes back through a
// Global, read by the agent right after the synchronous call.
autowatch = 0;
const reply = new Global("max9cli_helper");

function snapshot_call(method, args_json) {
    // One SnapshotAPI per call, freed in finally: it used to be freed only after a successful method call,
    // so a throwing call or "methods" kept its peer alive.
    let s = null;
    try {
        const args = args_json ? JSON.parse(args_json) : [];
        if (method === "methods") {
            s = new SnapshotAPI("patcher");
            const names = [];
            let p = s;
            while (p && p !== Object.prototype) {
                for (const k of Object.getOwnPropertyNames(p)) if (typeof s[k] === "function" && k !== "constructor") names.push(k);
                p = Object.getPrototypeOf(p);
            }
            reply.result = JSON.stringify({ok: true, value: [...new Set(names)].sort()});
            return;
        }
        s = new SnapshotAPI("patcher");
        if (typeof s[method] !== "function") throw new Error("SnapshotAPI has no method " + method);
        const v = s[method](...args);
        reply.result = JSON.stringify({ok: true, value: v === undefined ? null : v});
    } catch (e) {
        reply.result = JSON.stringify({ok: false, error: String(e && e.message ? e.message : e)});
    } finally {
        if (s && typeof s.freepeer === "function") s.freepeer();
    }
}
