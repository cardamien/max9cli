import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const dispatcherSrc = fs.readFileSync(path.join(__dirname, "dispatcher.js"), "utf8");

class FakeBox {
    constructor(patcher, { maxclass = "newobj", boxtext = "", varname = "", rect = [0, 0, 60, 22], sub = null } = {}) {
        this._patcher = patcher;
        this.maxclass = maxclass;
        this.boxtext = boxtext;
        this.varname = varname;
        this.rect = rect.slice();
        this.hidden = 0;
        this.selected = 0;
        this._sub = sub;
        this._attrs = { numinlets: 2, numoutlets: 1 };
        this._messages = [];
        this._cords = { inputs: [], outputs: [] };
        this._read = [];
        this.nextobject = null;
    }
    // Max 9.2.1 reuses the entries of a box's patchcords: a second read rewrites the entries an earlier read
    // returned (checked live 2026-12-14). Each read here empties the earlier entries, so code that keeps an
    // entry across a second read fails.
    get patchcords() {
        for (const e of this._read) for (const k of Object.keys(e)) delete e[k];
        const copy = (c) => ({ ...c });
        const pc = { inputs: this._cords.inputs.map(copy), outputs: this._cords.outputs.map(copy) };
        this._read = [...pc.inputs, ...pc.outputs];
        return pc;
    }
    subpatcher() { return this._sub; }
    getattrnames() { return Object.keys(this._attrs); }
    getattr(k) { return this._attrs[k]; }
    setattr(k, v) { this._attrs[k] = v; }
    getboxattr(k) { return this._attrs[k]; }
    setboxattr(k, v) { this._attrs[k] = v; }
    message(...args) { this._messages.push(args); }
    understands(name) { return name === "cordcolor" || name === "patchers"; }
}

class FakePatcher {
    constructor(name, filepath, parent = null) {
        this.name = name;
        this.filepath = filepath;
        this.parentpatcher = parent;
        this.locked = 0;
        this.wind = { dirty: 0, assoc: this, next: null, visible: 1, title: name };
        this._boxes = [];
        this._scriptMessages = [];
    }
    get firstobject() { return this._boxes[0] || null; }
    _relink() {
        for (let i = 0; i < this._boxes.length; i++) {
            this._boxes[i].nextobject = this._boxes[i + 1] || null;
        }
    }
    addBox(box) {
        this._boxes.push(box);
        this._relink();
        return box;
    }
    newdefault(x, y, type, ...args) {
        const text = [type, ...args].join(" ");
        const maxclass = type === "jbogus" ? "jbogus" : (type === "message" || type === "comment" || type === "patcher" ? type : "newobj");
        let sub = null;
        if (type === "patcher") {
            sub = new FakePatcher(String(args[0] || "subpatch"), "", this);
        }
        const b = new FakeBox(this, { maxclass, boxtext: text, rect: [x, y, x + 60, y + 22], sub });
        return this.addBox(b);
    }
    remove(obj) {
        const idx = this._boxes.indexOf(obj);
        if (idx >= 0) {
            this._boxes.splice(idx, 1);
            this._relink();
        }
    }
    getnamed(vn) {
        if (!vn) return null;
        return this._boxes.find((b) => b.varname === vn) || null;
    }
    connect(src, outIdx, dst, inIdx) {
        const cord = { srcobject: src, srcoutlet: outIdx, dstobject: dst, dstinlet: inIdx };
        // Max 9.2.1 lists a cord from a box to itself under inputs only (checked live 2026-12-14).
        if (src !== dst) src._cords.outputs.push(cord);
        dst._cords.inputs.push(cord);
    }
    disconnect(src, outIdx, dst, inIdx) {
        src._cords.outputs = src._cords.outputs.filter(
            (c) => !(c.srcoutlet === outIdx && c.dstobject === dst && c.dstinlet === inIdx)
        );
        dst._cords.inputs = dst._cords.inputs.filter(
            (c) => !(c.srcobject === src && c.srcoutlet === outIdx && c.dstinlet === inIdx)
        );
    }
    apply(fn) {
        for (const b of this._boxes.slice()) fn(b);
    }
    applyif(fn, pred) {
        for (const b of this._boxes.slice()) {
            if (pred(b)) fn(b);
        }
    }
    message(...args) { this._scriptMessages.push(args); }
    getattr(k) { return k === "title" ? this.name : undefined; }
    getattrnames() { return ["title"]; }
}

function createHarness() {
    const rootPatcher = new FakePatcher("max-agent", "/tmp/max9cli/agent/max-agent.maxpat");
    const userPatcher = new FakePatcher("TestPatch", "/tmp/TestPatch.maxpat");
    const openPatchers = [rootPatcher, userPatcher];

    // Wire [p Network] -> net_srv inside rootPatcher so list_open_patchers and set_cord_color work.
    const netSub = new FakePatcher("Network", "", rootPatcher);
    const netSrv = new FakeBox(netSub, { maxclass: "max9cli.server", varname: "net_srv" });
    netSub.addBox(netSrv);
    const netBox = new FakeBox(rootPatcher, { maxclass: "patcher", varname: "obj-1", sub: netSub });
    rootPatcher.addBox(netBox);
    const selfBox = new FakeBox(rootPatcher, { maxclass: "v8.codebox", varname: "v8_self" });
    rootPatcher.addBox(selfBox);

    const emitted = [];
    const posts = [];
    const cordColorCalls = [];

    const sandbox = {
        console,
        Date,
        Math,
        JSON,
        Map,
        Set,
        Object,
        Array,
        String,
        Number,
        Boolean,
        RegExp,
        Error,
        TypeError,
        ReferenceError,
        parseInt,
        parseFloat,
        isNaN,
        isFinite,
        patcher: rootPatcher,
        box: selfBox,
        max: { frontpatcher: userPatcher },
        messagename: "",
        arrayfromargs(a) { return Array.from(a); },
        post(msg) { posts.push(String(msg)); },
        outlet(idx, ...args) {
            emitted.push({ idx, args });
        },
        Dict: class FakeDict {
            constructor(name) { this.name = name; this._m = new Map(); }
            get(k) { return this._m.get(k); }
            set(k, v) { this._m.set(k, v); }
            getkeys() { return [...this._m.keys()]; }
            clear() { this._m.clear(); }
            stringify() { return JSON.stringify(Object.fromEntries(this._m)); }
            freepeer() {}
        },
    };
    sandbox.globalThis = sandbox;
    const ctx = vm.createContext(sandbox);
    vm.runInContext(dispatcherSrc, ctx, { filename: "dispatcher.js" });

    netSrv.message = (sel, ...rest) => {
        if (sel === "patchers") {
            ctx.patchers(...openPatchers);
        } else if (sel === "cordcolor") {
            cordColorCalls.push(rest);
            ctx.cordcolor(1);
        }
    };

    function send(reqObj) {
        const before = emitted.length;
        ctx.messagename = "command";
        ctx.anything(JSON.stringify(reqObj));
        const replies = emitted.slice(before).filter((e) => e.idx === 1 && e.args[0] === "response");
        return replies.map((r) => {
            const payload = r.args.slice(1).flat().join("");
            return JSON.parse(payload);
        });
    }

    return { ctx, rootPatcher, userPatcher, openPatchers, emitted, posts, cordColorCalls, send };
}

test("agent_version and target refusal before switch_to_patcher", () => {
    const h = createHarness();
    const [ver] = h.send({ id: "r1", session_id: "s1", action: "agent_version", params: {} });
    assert.equal(ver.request_id, "r1");
    assert.equal(ver.results.success, true);
    assert.ok(ver.results.version);
    assert.match(ver.results.code_hash, /^[0-9a-f]{12}$/);

    // Targeted action without selecting a patcher is refused cleanly.
    const [refusal] = h.send({ id: "r2", session_id: "s1", action: "get_objects_in_patch", params: {} });
    assert.equal(refusal.success, false);
    assert.match(refusal.errors[0], /NO TARGET/);
});

test("switch_to_patcher, add_object, connect, ls, and remove_object", () => {
    const h = createHarness();
    const [sw] = h.send({ id: "sw1", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    assert.equal(sw.results.success, true);

    // Preflight avoid_rect, then add two objects and connect them.
    h.send({ id: "av1", session_id: "s1", action: "get_avoid_rect_position", params: {} });
    const [add1] = h.send({
        id: "a1", session_id: "s1", action: "add_object",
        params: { obj_type: "cycle~", args: [440], position: [50, 50], varname: "osc1" },
    });
    assert.equal(add1.results.success, true);
    assert.equal(add1.results.varname, "osc1");

    const [add2] = h.send({
        id: "a2", session_id: "s1", action: "add_object",
        params: { obj_type: "dac~", args: [], position: [50, 120], varname: "out1" },
    });
    assert.equal(add2.results.success, true);

    const [co] = h.send({
        id: "c1", session_id: "s1", action: "connect_objects",
        params: { src_varname: "osc1", outlet_idx: 0, dst_varname: "out1", inlet_idx: 0 },
    });
    assert.equal(co.success, true);

    // Add an unnamed box and verify ls lists it with temp name and clears temp name afterwards.
    const unnamed = h.userPatcher.newdefault(200, 50, "print");
    const [ls] = h.send({ id: "ls1", session_id: "s1", action: "get_objects_in_patch", params: {} });
    assert.equal(ls.results.boxes.length, 3);
    assert.equal(ls.results.lines.length, 1);
    assert.deepEqual(ls.results.lines[0].patchline.source, ["osc1", 0]);
    assert.deepEqual(ls.results.lines[0].patchline.destination, ["out1", 0]);
    assert.equal(unnamed.varname, "");

    // Remove object succeeds and deletes it from the patcher.
    const [rm] = h.send({ id: "rm1", session_id: "s1", action: "remove_object", params: { varname: "osc1" } });
    assert.equal(rm.success, true);
    assert.equal(h.userPatcher.getnamed("osc1"), null);
});

test("batch_operations happy path and stop_on_error", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });

    const replies = h.send({
        id: "b1", session_id: "s1", action: "batch_operations",
        params: {
            stop_on_error: true,
            operations: [
                { action: "get_avoid_rect_position", params: {} },
                { action: "add_object", params: { obj_type: "cycle~", args: [220], position: [10, 10], varname: "b_osc" } },
                { action: "add_object", params: { obj_type: "dac~", args: [], position: [10, 70], varname: "b_dac" } },
                { action: "connect_objects", params: { src_varname: "b_osc", outlet_idx: 0, dst_varname: "b_dac", inlet_idx: 0 } },
            ],
        },
    });
    const batchResp = replies.find((r) => r.request_id === "b1");
    assert.ok(batchResp);
    assert.equal(batchResp.results.completed, 4);
    assert.equal(batchResp.results.errors.length, 0);

    // Unknown action in batch stops immediately when stop_on_error is true.
    const errReplies = h.send({
        id: "b2", session_id: "s1", action: "batch_operations",
        params: {
            stop_on_error: true,
            operations: [
                { action: "no_such_batch_action", params: {} },
                { action: "add_object", params: { obj_type: "print", position: [10, 140], varname: "never_made" } },
            ],
        },
    });
    const errResp = errReplies.find((r) => r.request_id === "b2");
    assert.equal(errResp.results.completed, 0);
    assert.equal(errResp.results.errors.length, 1);
    assert.equal(h.userPatcher.getnamed("never_made"), null);
});

test("subpatcher navigation, cord color, and chunked long response", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    h.send({ id: "av", session_id: "s1", action: "get_avoid_rect_position", params: {} });

    // Create subpatcher, enter, verify context, exit.
    const [cs] = h.send({
        id: "cs1", session_id: "s1", action: "create_subpatcher",
        params: { position: [20, 20], name: "mysub", varname: "sub1" },
    });
    assert.equal(cs.success, true);

    const [en] = h.send({ id: "en1", session_id: "s1", action: "enter_subpatcher", params: { varname: "sub1" } });
    assert.equal(en.success, true);
    const [ctxResp] = h.send({ id: "ctx1", session_id: "s1", action: "get_patcher_context", params: {} });
    assert.equal(ctxResp.results.depth, 1);

    const [ex] = h.send({ id: "ex1", session_id: "s1", action: "exit_subpatcher", params: {} });
    assert.equal(ex.success, true);

    // exit_subpatcher resets avoid_rect_called; re-run preflight before adding boxes.
    h.send({ id: "av2", session_id: "s1", action: "get_avoid_rect_position", params: {} });
    // Cord color sets temp varnames, invokes net_srv cordcolor, and restores original varnames.
    h.send({ id: "o1", session_id: "s1", action: "add_object", params: { obj_type: "cycle~", position: [10, 80], varname: "srcA" } });
    h.send({ id: "o2", session_id: "s1", action: "add_object", params: { obj_type: "dac~", position: [10, 140], varname: "dstB" } });
    h.send({ id: "co", session_id: "s1", action: "connect_objects", params: { src_varname: "srcA", outlet_idx: 0, dst_varname: "dstB", inlet_idx: 0 } });
    const [cc] = h.send({
        id: "cc1", session_id: "s1", action: "set_cord_color",
        params: { src_varname: "srcA", outlet_idx: 0, dst_varname: "dstB", inlet_idx: 0, color: [1, 0, 0, 1] },
    });
    assert.equal(cc.results.changed, 1);
    assert.equal(h.cordColorCalls.length, 1);
    assert.ok(h.userPatcher.getnamed("srcA"));
    assert.ok(h.userPatcher.getnamed("dstB"));

    // split_long_string splits >8000-char payload into multiple chunks that reassemble verbatim.
    const big = "x".repeat(20000);
    const parts = h.ctx.split_long_string(big, 8000);
    assert.equal(parts.length, 3);
    assert.equal(parts.join(""), big);
});

test("protected patcher refusal and unlock lifecycle", () => {
    const h = createHarness();
    // Unlocking lets the session target max-agent; locking restores protection.
    const [un] = h.send({ id: "u1", session_id: "s1", action: "agent_unlock", params: {} });
    assert.equal(un.results.success, true);

    const [lk] = h.send({ id: "l1", session_id: "s1", action: "agent_lock", params: {} });
    assert.equal(lk.results.success, true);

    // Unknown action returns explicit error envelope.
    const [unk] = h.send({ id: "x1", session_id: "s1", action: "definitely_unknown", params: {} });
    assert.equal(unk.success, false);
    assert.match(unk.errors[0], /NO TARGET|Unknown action/);
});

// Phase 2 reliability regressions. Each failed on the dispatcher before its fix.

function msp_maxclass(h) {
    // Real Max reports the class name for signal objects; [*~] reports "times~" (rules/object-gotchas.md).
    const orig = h.userPatcher.newdefault.bind(h.userPatcher);
    h.userPatcher.newdefault = (x, y, type, ...args) => {
        const b = orig(x, y, type, ...args);
        const head = String(type).split(" ")[0];
        if (head.endsWith("~")) b.maxclass = head === "*~" ? "times~" : head;
        return b;
    };
}

test("params cannot overwrite the request envelope", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    const replies = h.send({
        id: "env1", session_id: "s1", action: "get_patcher_context",
        params: { id: "evil", request_id: "evil", action: "agent_unlock" },
    });
    assert.equal(replies.length, 1);
    assert.equal(replies[0].request_id, "env1");
    assert.equal(replies[0].results.depth, 0);
});

test("void navigation actions report failure instead of success", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    const [en] = h.send({ id: "en", session_id: "s1", action: "enter_subpatcher", params: { varname: "nope" } });
    assert.equal(en.success, false);
    assert.match(en.errors[0], /Object not found: nope/);
    const [ex] = h.send({ id: "ex", session_id: "s1", action: "exit_subpatcher", params: {} });
    assert.equal(ex.success, false);
    assert.match(ex.errors[0], /Already at root/);
    const [io] = h.send({
        id: "io", session_id: "s1", action: "add_subpatcher_io",
        params: { position: [0, 0], io_type: "inlet~", varname: "i1" },
    });
    assert.equal(io.success, false);
    assert.match(io.errors[0], /Invalid io_type/);
});

test("unknown object type gives one error reply, not two", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    h.send({ id: "av", session_id: "s1", action: "get_avoid_rect_position", params: {} });
    const replies = h.send({
        id: "jb", session_id: "s1", action: "add_object",
        params: { obj_type: "jbogus", position: [10, 10], varname: "bad" },
    });
    assert.equal(replies.length, 1);
    assert.equal(replies[0].success, false);
    assert.match(replies[0].errors[0], /OBJECT DOES NOT EXIST/);
});

test("every 10th MSP add runs signal safety and flags a times~ gain", () => {
    const h = createHarness();
    msp_maxclass(h);
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    h.send({ id: "av", session_id: "s1", action: "get_avoid_rect_position", params: {} });
    let last;
    for (let i = 0; i < 10; i++) {
        const [r] = h.send({
            id: "m" + i, session_id: "s1", action: "add_object",
            params: { obj_type: "*~", args: [2], position: [10, 10 + i * 40], varname: "g" + i },
        });
        last = r;
    }
    assert.equal(last.request_id, "m9");
    assert.equal(last.results.success, true);
    assert.ok(last.results.signal_warnings.some((w) => w.includes("HIGH_GAIN")));
});

test("entering a subpatcher leaves its layout state clean", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    h.send({ id: "av", session_id: "s1", action: "get_avoid_rect_position", params: {} });
    h.send({ id: "o", session_id: "s1", action: "add_object", params: { obj_type: "print", position: [10, 500], varname: "low" } });
    h.send({ id: "cs", session_id: "s1", action: "create_subpatcher", params: { position: [20, 20], name: "inner", varname: "sub1" } });
    const [en] = h.send({ id: "en", session_id: "s1", action: "enter_subpatcher", params: { varname: "sub1" } });
    assert.equal(en.success, true);
    // The parent's counters used to be written into the subpatcher's state, so its first box went below y=500.
    const sub = h.userPatcher.getnamed("sub1").subpatcher();
    const st = h.ctx.get_patcher_state(sub);
    assert.equal(st.obj_counter, 0);
    assert.ok(!(st.last_bottom >= 500), "subpatcher inherited the parent's last_bottom: " + st.last_bottom);
});

test("split_long_string keeps surrogate pairs whole", () => {
    const h = createHarness();
    const s = "a".repeat(7) + "\u{1F600}" + "b".repeat(5);
    const parts = h.ctx.split_long_string(s, 8);
    assert.equal(parts.join(""), s);
    for (const p of parts) {
        const last = p.charCodeAt(p.length - 1);
        assert.ok(!(last >= 0xD800 && last <= 0xDBFF), "chunk ends on a lead surrogate");
    }
});

test("cord colour works on a cord from a box to itself", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    h.send({ id: "av", session_id: "s1", action: "get_avoid_rect_position", params: {} });
    h.send({ id: "o", session_id: "s1", action: "add_object", params: { obj_type: "t", position: [10, 10], varname: "loop" } });
    h.send({ id: "c", session_id: "s1", action: "connect_objects", params: { src_varname: "loop", outlet_idx: 0, dst_varname: "loop", inlet_idx: 1 } });
    // The fake server reports success only when both names it receives resolve to boxes.
    const srv = h.rootPatcher.getnamed("obj-1").subpatcher().getnamed("net_srv");
    srv.message = (sel, sname, o, dname) => {
        h.cordColorCalls.push([sname, dname]);
        h.ctx.cordcolor(h.userPatcher.getnamed(sname) && h.userPatcher.getnamed(dname) ? 1 : 0);
    };
    const [cc] = h.send({
        id: "cc", session_id: "s1", action: "set_cord_color",
        params: { src_varname: "loop", outlet_idx: 0, dst_varname: "loop", inlet_idx: 1, color: [1, 0, 0, 1] },
    });
    assert.equal(cc.results.changed, 1);
    assert.equal(h.userPatcher.getnamed("loop").varname, "loop");
});

test("session cleanup drops the session's unlock", () => {
    const h = createHarness();
    h.send({ id: "u", session_id: "old", action: "agent_unlock", params: {} });
    vm.runInContext('sessions["old"].last_used = 0; cleanup_sessions();', h.ctx);
    assert.equal(vm.runInContext('unlocked_sessions["old"]', h.ctx), undefined);
});

// Phase 3 hot paths.

test("batch sub-operations send no replies of their own", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    const replies = h.send({
        id: "b", session_id: "s1", action: "batch_operations",
        params: { operations: [
            { action: "get_avoid_rect_position", params: {} },
            { action: "add_object", params: { obj_type: "print", position: [10, 10], varname: "m1" } },
            { action: "move_object", params: { varname: "m1", x: 40, y: 40 } },
        ] },
    });
    assert.equal(replies.length, 1);
    assert.equal(replies[0].request_id, "b");
    assert.equal(replies[0].results.completed, 3);
});

test("autofit places a box past a crowded row (more than 20 overlaps)", () => {
    const h = createHarness();
    const rects = [];
    for (let i = 0; i < 40; i++) rects.push([i * 30, 0, i * 30 + 25, 22]);
    const x = h.ctx.first_free_x(0, 0, 40, 22, rects, 15);
    assert.equal(x, 39 * 30 + 25 + 15);
    for (const o of rects) assert.ok(!(x < o[2] + 15 && x + 40 > o[0] - 15));
});

test("batch reports a move of a missing box and returns patcher attribute values", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    const [r] = h.send({
        id: "b", session_id: "s1", action: "batch_operations",
        params: { stop_on_error: false, operations: [
            { action: "move_object", params: { varname: "ghost", x: 1, y: 1 } },
            { action: "patcher_getattr", params: { attr_name: "title" } },
            { action: "patcher_getattrnames", params: {} },
        ] },
    });
    assert.equal(r.results.completed, 2);
    assert.equal(r.results.errors.length, 1);
    assert.match(r.results.errors[0].error, /Object not found: ghost/);
    assert.deepEqual(r.results.results[1], { attr_name: "title", value: "TestPatch" });
    assert.deepEqual(r.results.results[2], { names: ["title"] });
});

// Remaining Phase 2 agent items.

test("parse_message_args trims and never makes NaN", () => {
    const h = createHarness();
    assert.deepEqual(Array.from(h.ctx.parse_message_args(" set 1 2.5 . -. .5 x")), ["set", 1, 2.5, ".", "-.", 0.5, "x"]);
    assert.deepEqual(Array.from(h.ctx.parse_message_args("   ")), []);
});

test("setboxattr ignores stray spaces around numbers", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    const b = h.userPatcher.newdefault(10, 10, "print");
    b.varname = "p";
    const calls = [];
    b.setboxattr = (...a) => calls.push(a);
    h.send({ id: "sa", session_id: "s1", action: "setboxattr", params: { varname: "p", attr_name: "bgcolor", attr_value: "1 0 0 1 " } });
    assert.deepEqual(calls, [["bgcolor", 1, 0, 0, 1]]);
});

test("listing names a cord's unnamed destination and avoids a label a real box has", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    const src = h.userPatcher.newdefault(10, 10, "button");
    src.varname = "src";
    const real = h.userPatcher.newdefault(10, 60, "print");
    real.varname = "obj-2";
    const anon = h.userPatcher.newdefault(10, 120, "print");
    h.userPatcher.connect(src, 0, anon, 0);
    const [ls] = h.send({ id: "ls", session_id: "s1", action: "get_objects_in_patch", params: {} });
    const names = ls.results.boxes.map(b => b.box.varname);
    assert.equal(new Set(names).size, names.length, "labels must be unique: " + names);
    const anonName = ls.results.boxes.find(b => b.box.unnamed).box.varname;
    assert.deepEqual(ls.results.lines[0].patchline.destination, [anonName, 0]);
    assert.equal(anon.varname, "");
    assert.equal(ls.results.boxes.find(b => b.box.varname === "obj-2").box.unnamed, false);
});

test("recreate keeps the old box when the new text makes no object", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    const old = h.userPatcher.newdefault(10, 10, "cycle~", 440);
    old.varname = "osc";
    const orig = h.userPatcher.newdefault.bind(h.userPatcher);
    h.userPatcher.newdefault = (x, y, type, ...args) => {
        const b = orig(x, y, type, ...args);
        if (String(args.flat().join(" ")).includes("bad")) b.maxclass = "jbogus";
        return b;
    };
    const [r] = h.send({ id: "rc", session_id: "s1", action: "recreate_with_args", params: { varname: "osc", new_args: "bad" } });
    assert.equal(r.success, false);
    assert.equal(h.userPatcher.getnamed("osc"), old);
    assert.equal(h.userPatcher._boxes.filter(b => b.maxclass === "jbogus").length, 0);
});

test("recreate refuses a subpatcher with objects inside", () => {
    const h = createHarness();
    h.send({ id: "sw", session_id: "s1", action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    const p = h.userPatcher.newdefault(10, 10, "patcher", "inner");
    p.varname = "sub";
    p.boxtext = "p inner";
    p.subpatcher().newdefault(0, 0, "print");
    const [r] = h.send({ id: "rc", session_id: "s1", action: "recreate_with_args", params: { varname: "sub", new_args: "renamed" } });
    assert.equal(r.success, false);
    assert.match(r.errors[0], /would empty it/);
    assert.equal(h.userPatcher.getnamed("sub"), p);
});

// staff-audit P1.3: characterization tests for the code that findings F-3, F-4, F-14, F-16, F-17, F-18 and
// F-29 will edit. A test tagged "PINS F-n" asserts what the dispatcher does today, which the finding calls
// wrong: the fix for F-n changes that assertion, and only that one.

function target(h, session = "s1") {
    const [sw] = h.send({ id: "sw-" + session, session_id: session, action: "switch_to_patcher", params: { patcher_name: "TestPatch" } });
    assert.equal(sw.results.success, true);
}

function session_ids(h, from) {
    const [list] = h.send({ id: "sl", session_id: from, action: "session_list", params: {} });
    return list.results.map((s) => s.session_id).sort();
}

test("session_list names every session that has sent a request", () => {
    const h = createHarness();
    target(h, "A");
    target(h, "B");
    assert.deepEqual(session_ids(h, "C"), ["A", "B", "C"]);
});

test("session_destroy removes the session named in params and keeps the caller's (F-3)", () => {
    const h = createHarness();
    target(h, "A");
    target(h, "B");
    const [r] = h.send({ id: "sd", session_id: "A", action: "session_destroy", params: { session_id: "B" } });
    assert.equal(r.success, true);
    assert.deepEqual(session_ids(h, "C"), ["A", "C"]);
    // A session can still remove itself; one without a name removes nothing.
    h.send({ id: "sd2", session_id: "A", action: "session_destroy", params: {} });
    assert.deepEqual(session_ids(h, "C"), ["A", "C"]);
    h.send({ id: "sd3", session_id: "A", action: "session_destroy", params: { session_id: "A" } });
    assert.deepEqual(session_ids(h, "C"), ["C"]);
});

test("send_message_to_object: inlet 0, a later inlet through a temporary message box, a missing inlet", () => {
    const h = createHarness();
    target(h);
    const b = h.userPatcher.newdefault(10, 10, "+");
    b.varname = "add";
    const [m0] = h.send({ id: "m0", session_id: "s1", action: "send_message_to_object", params: { varname: "add", message: "10" } });
    assert.equal(m0.success, true);
    assert.deepEqual(b._messages, [[10]]);

    const [m1] = h.send({ id: "m1", session_id: "s1", action: "send_message_to_object", params: { varname: "add", message: "7", inlet: 1 } });
    assert.equal(m1.success, true);
    assert.deepEqual(b._messages, [[10]], "an inlet message goes through the temporary box, not Maxobj.message");
    assert.equal(h.userPatcher._boxes.length, 1, "the temporary message box is removed");

    const [m2] = h.send({ id: "m2", session_id: "s1", action: "send_message_to_object", params: { varname: "add", message: "10", inlet: 2 } });
    assert.equal(m2.success, false);
    assert.match(m2.errors[0], /has 2 inlet\(s\); inlet 2 does not exist/);
    assert.deepEqual(b._messages, [[10]]);
});

test("a batched send_message_to_object honours inlet as the single action does (F-4)", () => {
    const h = createHarness();
    target(h);
    const b = h.userPatcher.newdefault(10, 10, "+");
    b.varname = "add";
    const run = (params) => h.send({
        id: "b", session_id: "s1", action: "batch_operations",
        params: { stop_on_error: true, operations: [{ action: "send_message_to_object", params }] },
    })[0].results;

    // A missing inlet is an error and nothing reaches the box.
    const bad = run({ varname: "add", message: "10", inlet: 2 });
    assert.equal(bad.completed, 0);
    assert.match(bad.errors[0].error, /has 2 inlet\(s\); inlet 2 does not exist/);
    assert.deepEqual(b._messages, []);

    // Inlet 1 goes through the temporary message box, which is removed.
    const right = run({ varname: "add", message: "7", inlet: 1 });
    assert.equal(right.completed, 1);
    assert.deepEqual(b._messages, []);
    assert.equal(h.userPatcher._boxes.length, 1);

    // Inlet 0, given or not, is Maxobj.message as before.
    assert.equal(run({ varname: "add", message: "10", inlet: 0 }).completed, 1);
    assert.equal(run({ varname: "add", message: "11" }).completed, 1);
    assert.deepEqual(b._messages, [[10], [11]]);
});

test("encapsulate moves plain boxes into a new subpatcher and keeps their cord", () => {
    const h = createHarness();
    target(h);
    const a = h.userPatcher.newdefault(10, 10, "button");
    a.varname = "a";
    a.boxtext = "button";
    const p = h.userPatcher.newdefault(10, 60, "print", "x");
    p.varname = "p";
    h.userPatcher.connect(a, 0, p, 0);
    const [r] = h.send({
        id: "en", session_id: "s1", action: "encapsulate",
        params: { varnames: ["a", "p"], subpatcher_name: "grp", subpatcher_varname: "grp" },
    });
    assert.equal(r.results.success, true);
    assert.equal(h.userPatcher.getnamed("a"), null);
    assert.equal(h.userPatcher.getnamed("p"), null);
    const inner = h.userPatcher.getnamed("grp").subpatcher();
    // The boxes are recreated from their text under the name "_enc_<old name>".
    const moved = inner.getnamed("_enc_p");
    assert.equal(moved.boxtext, "print x");
    assert.equal(inner.getnamed("_enc_a").patchcords.outputs[0].dstobject, moved);
});

test("a cord from a box to itself shows in ls, connections, io, patchlines and cord-shape", () => {
    const h = createHarness();
    target(h);
    const t = h.userPatcher.newdefault(10, 10, "t", "b", "b");
    t.varname = "tt";
    h.userPatcher.connect(t, 1, t, 0);
    const send = (action, params = {}) => h.send({ id: action, session_id: "s1", action, params })[0];
    const ls = send("get_objects_in_patch");
    assert.deepEqual(ls.results.lines.map(l => l.patchline), [{ source: ["tt", 1], destination: ["tt", 0] }]);
    const cn = send("get_object_connections", { varname: "tt" });
    assert.deepEqual(cn.results.outputs, [{ src_outlet: 1, dst_varname: "tt", dst_inlet: 0 }]);
    assert.equal(cn.results.inputs.length, 1);
    const io = send("get_object_io_info", { varname: "tt" });
    assert.deepEqual(io.results.outlet_connections, { 1: 1 });
    assert.deepEqual(io.results.inlet_connections, { 0: 1 });
    const pl = send("get_patchlines");
    assert.equal(pl.results.length, 1);
    const one = send("set_cord_shape", { mode: "lineup", src_varname: "tt", outlet_idx: 1, dst_varname: "tt", inlet_idx: 0 });
    assert.equal(one.results.shaped, 1);
    const all = send("set_cord_shape", { mode: "lineup" });
    assert.equal(all.results.shaped, 1);
});

test("encapsulate keeps a cord from a moved box to itself", () => {
    const h = createHarness();
    target(h);
    const t = h.userPatcher.newdefault(10, 10, "t", "b", "b");
    t.varname = "tt";
    t.boxtext = "t b b";
    h.userPatcher.connect(t, 1, t, 0);
    const [r] = h.send({
        id: "en", session_id: "s1", action: "encapsulate",
        params: { varnames: ["tt"], subpatcher_name: "grp", subpatcher_varname: "grp" },
    });
    assert.equal(r.results.success, true);
    const moved = h.userPatcher.getnamed("grp").subpatcher().getnamed("_enc_tt");
    assert.deepEqual(moved.patchcords.inputs.map(c => [c.srcobject, c.srcoutlet, c.dstinlet]), [[moved, 1, 0]]);
});

test("encapsulate refuses a subpatcher with objects inside and changes nothing (F-14)", () => {
    const h = createHarness();
    target(h);
    const plain = h.userPatcher.newdefault(10, 60, "print", "x");
    plain.varname = "plain";
    const sub = h.userPatcher.newdefault(10, 10, "patcher", "inner");
    sub.varname = "sub";
    sub.boxtext = "p inner";
    const child = sub.subpatcher().newdefault(0, 0, "print");
    child.varname = "child";
    const [r] = h.send({
        id: "en", session_id: "s1", action: "encapsulate",
        params: { varnames: ["plain", "sub"], subpatcher_name: "grp", subpatcher_varname: "grp" },
    });
    assert.equal(r.success, false);
    assert.match(r.errors[0], /sub is a subpatcher with objects inside/);
    assert.equal(h.userPatcher.getnamed("grp"), null, "no wrapper was made");
    assert.equal(h.userPatcher.getnamed("plain"), plain);
    assert.equal(h.userPatcher.getnamed("sub"), sub);
    assert.equal(sub.subpatcher().getnamed("child"), child);

    // An empty subpatcher has nothing to lose and is still encapsulated.
    const empty = h.userPatcher.newdefault(10, 110, "patcher", "void");
    empty.varname = "empty";
    empty.boxtext = "p void";
    const [ok] = h.send({
        id: "en2", session_id: "s1", action: "encapsulate",
        params: { varnames: ["empty"], subpatcher_name: "grp2", subpatcher_varname: "grp2" },
    });
    assert.equal(ok.results.success, true);
});

test("recreate_with_args restores cords to other boxes and reports none lost", () => {
    const h = createHarness();
    target(h);
    const src = h.userPatcher.newdefault(10, 10, "button");
    src.varname = "src";
    const pk = h.userPatcher.newdefault(10, 60, "pack", "i", "i");
    pk.varname = "pk";
    pk.boxtext = "pack i i";
    const dst = h.userPatcher.newdefault(10, 120, "print");
    dst.varname = "dst";
    h.userPatcher.connect(src, 0, pk, 0);
    h.userPatcher.connect(pk, 0, dst, 0);
    const [r] = h.send({ id: "rc", session_id: "s1", action: "recreate_with_args", params: { varname: "pk", new_args: "i i i" } });
    assert.equal(r.results.success, true);
    assert.equal(r.results.restored_inputs, 1);
    assert.equal(r.results.restored_outputs, 1);
    assert.equal(r.results.lost_cords, 0);
    assert.notEqual(h.userPatcher.getnamed("pk"), pk);
});

test("recreate_with_args keeps one cord from a box to itself", () => {
    const h = createHarness();
    target(h);
    const pk = h.userPatcher.newdefault(10, 10, "pack", "i", "i");
    pk.varname = "pk";
    pk.boxtext = "pack i i";
    h.userPatcher.connect(pk, 0, pk, 1);
    const [r] = h.send({ id: "rc", session_id: "s1", action: "recreate_with_args", params: { varname: "pk", new_args: "i i i" } });
    assert.equal(r.results.restored_inputs, 0);
    assert.equal(r.results.restored_outputs, 1);
    assert.equal(r.results.lost_cords, 0);
});

test("recreate_with_args counts each cord from a box to itself once (F-16)", () => {
    const h = createHarness();
    target(h);
    const src = h.userPatcher.newdefault(10, 10, "button");
    src.varname = "src";
    const pk = h.userPatcher.newdefault(10, 60, "pack", "i", "i", "i");
    pk.varname = "pk";
    pk.boxtext = "pack i i i";
    h.userPatcher.connect(src, 0, pk, 0);
    h.userPatcher.connect(pk, 0, pk, 1);
    h.userPatcher.connect(pk, 0, pk, 2);
    const [r] = h.send({ id: "rc", session_id: "s1", action: "recreate_with_args", params: { varname: "pk", new_args: "i i i i" } });
    assert.equal(r.results.success, true);
    assert.equal(r.results.restored_inputs, 1);   // from src
    assert.equal(r.results.restored_outputs, 2);  // the two cords to itself
    assert.equal(r.results.lost_cords, 0);
});

test("recreate_with_args keeps a cord to another box and one to itself", () => {
    const h = createHarness();
    target(h);
    const src = h.userPatcher.newdefault(10, 10, "button");
    src.varname = "src";
    const t = h.userPatcher.newdefault(10, 60, "t", "b", "b");
    t.varname = "tt";
    t.boxtext = "t b b";
    const dst = h.userPatcher.newdefault(10, 120, "print");
    dst.varname = "dst";
    h.userPatcher.connect(src, 0, t, 0);
    h.userPatcher.connect(t, 0, dst, 0);
    h.userPatcher.connect(t, 1, t, 0);
    const [r] = h.send({ id: "rc", session_id: "s1", action: "recreate_with_args", params: { varname: "tt", new_args: "b b b" } });
    assert.equal(r.results.success, true);
    assert.deepEqual([r.results.restored_inputs, r.results.restored_outputs, r.results.lost_cords], [1, 2, 0]);
    const now = h.userPatcher.getnamed("tt");
    const pc = now.patchcords;
    assert.deepEqual(pc.outputs.map(c => [c.srcoutlet, c.dstobject.varname, c.dstinlet]), [[0, "dst", 0]]);
    assert.deepEqual(pc.inputs.map(c => [c.srcobject.varname, c.srcoutlet, c.dstinlet]).sort(), [["src", 0, 0], ["tt", 1, 0]]);
});

test("assign_varnames gives unnamed boxes the labels the listing showed", () => {
    const h = createHarness();
    target(h);
    h.userPatcher.newdefault(10, 10, "button").varname = "named";
    const anon = h.userPatcher.newdefault(10, 60, "print");
    const [ls] = h.send({ id: "ls", session_id: "s1", action: "get_objects_in_patch", params: {} });
    assert.deepEqual(ls.results.boxes.map((b) => b.box.varname), ["named", "obj-1"]);
    const [avn] = h.send({ id: "avn", session_id: "s1", action: "assign_varnames", params: {} });
    assert.deepEqual(avn.results.names, ["obj-1"]);
    assert.equal(anon.varname, "obj-1");
});

test("on a name collision assign_varnames gives the suffixed label the listing showed (F-18)", () => {
    const h = createHarness();
    target(h);
    const real = h.userPatcher.newdefault(10, 10, "button");
    real.varname = "obj-1";
    const anon = h.userPatcher.newdefault(10, 60, "print");
    const anon2 = h.userPatcher.newdefault(10, 110, "print");
    const taken = h.userPatcher.newdefault(10, 160, "print");
    taken.varname = "obj-2";
    const [ls] = h.send({ id: "ls", session_id: "s1", action: "get_objects_in_patch", params: {} });
    const shown = ls.results.boxes.map((b) => b.box.varname);
    assert.deepEqual(shown, ["obj-1", "obj-1-1", "obj-2-1", "obj-2"]);
    const [avn] = h.send({ id: "avn", session_id: "s1", action: "assign_varnames", params: {} });
    assert.deepEqual(avn.results.names, ["obj-1-1", "obj-2-1"]);
    assert.deepEqual(h.userPatcher._boxes.map((b) => b.varname), shown);
    assert.equal(real.varname, "obj-1");
});

test("a listing that fails while reading cords releases its temporary names (F-17)", () => {
    const h = createHarness();
    target(h);
    const first = h.userPatcher.newdefault(10, 10, "button");
    const anon = h.userPatcher.newdefault(10, 60, "print");
    Object.defineProperty(anon, "patchcords", { get() { throw new Error("read failed"); } });
    for (const action of ["get_objects_in_patch", "get_objects_in_selected"]) {
        first.selected = anon.selected = 1;
        h.userPatcher.wind.dirty = 0;
        const [r] = h.send({ id: "ls", session_id: "s1", action, params: {} });
        assert.equal(r.success, false);
        assert.match(r.errors[0], /read failed/);
        assert.equal(first.varname, "", action);
        assert.equal(anon.varname, "", action);
        assert.equal(h.userPatcher.wind.dirty, 0, action + " left the patch dirty");
    }
});

// F-29 placement: the positions a batch gives its boxes. A faster scan must give the same ones.
function batch_positions(h, ops) {
    const [r] = h.send({
        id: "bp", session_id: "s1", action: "batch_operations",
        params: { stop_on_error: true, operations: [{ action: "get_avoid_rect_position", params: {} }].concat(ops) },
    });
    assert.equal(r.results.errors.length, 0);
    return ops.map((o) => h.userPatcher.getnamed(o.params.varname).rect.slice(0, 2));
}

test("batch placement: boxes on separate rows keep the requested positions", () => {
    const h = createHarness();
    target(h);
    const ops = [];
    for (let i = 0; i < 10; i++) ops.push({ action: "add_object", params: { obj_type: "print", position: [0, 40 * i], varname: "r" + i } });
    assert.equal(JSON.stringify(batch_positions(h, ops)), JSON.stringify(ops.map((o) => o.params.position)));
});

test("batch placement: boxes requested at one position spread along the row", () => {
    const h = createHarness();
    target(h);
    const ops = [];
    for (let i = 0; i < 6; i++) ops.push({ action: "add_object", params: { obj_type: "print", position: [0, 0], varname: "c" + i } });
    assert.equal(JSON.stringify(batch_positions(h, ops)), "[[0,0],[59,0],[118,0],[177,0],[236,0],[295,0]]");
});

// staff-audit of the agent (REFACTOR_PLAN-tools-max9cli-agent.md), Phase 1. A test tagged "PINS F-n" asserts
// what the dispatcher does today, which finding F-n of that plan calls wrong: the fix for F-n changes that
// assertion, and only that one.

// P1.1: encapsulate, for P2.1 (F-1, F-2, F-4).
function box(h, x, y, varname, type, ...args) {
    const b = h.userPatcher.newdefault(x, y, type, ...args);
    b.varname = varname;
    return b;
}

function enc(h, varnames, name) {
    const [r] = h.send({
        id: "en-" + name, session_id: "s1", action: "encapsulate",
        params: { varnames, subpatcher_name: name, subpatcher_varname: name },
    });
    return r;
}

test("encapsulate keeps a decimal argument as written", () => {
    const h = createHarness();
    target(h);
    box(h, 10, 10, "m", "*", "0.5");
    assert.equal(enc(h, ["m"], "grp").results.success, true);
    assert.equal(h.userPatcher.getnamed("grp").subpatcher().getnamed("_enc_m").boxtext, "* 0.5");
});

test("encapsulate keeps whole-number arguments of / and pack as written (F-1)", () => {
    const h = createHarness();
    target(h);
    box(h, 10, 10, "d", "/", "2");
    box(h, 10, 60, "pk", "pack", "0", "0");
    assert.equal(enc(h, ["d", "pk"], "grp").results.success, true);
    const inner = h.userPatcher.getnamed("grp").subpatcher();
    assert.equal(inner.getnamed("_enc_d").boxtext, "/ 2");
    assert.equal(inner.getnamed("_enc_pk").boxtext, "pack 0 0");
});

test("encapsulate refuses a subpatcher name already in use and changes nothing (F-2)", () => {
    const h = createHarness();
    target(h);
    box(h, 10, 10, "a", "print", "A");
    const b = box(h, 300, 10, "b", "print", "B");
    assert.equal(enc(h, ["a"], "subpatch").results.success, true);
    const r = enc(h, ["b"], "subpatch");
    assert.equal(r.success, false);
    assert.match(r.errors[0], /already named subpatch/);
    assert.equal(h.userPatcher._boxes.filter((x) => x.varname === "subpatch").length, 1);
    assert.equal(h.userPatcher.getnamed("b"), b);
    assert.equal(h.userPatcher.getnamed("subpatch").subpatcher().getnamed("_enc_b"), null);
});

test("encapsulate refuses boxes that keep state outside their text and changes nothing (F-4)", () => {
    const h = createHarness();
    target(h);
    const plain = box(h, 10, 60, "plain", "print", "x");
    const cases = [["g", "gen~"], ["cb", "v8.codebox"], ["c", "coll", "data", "@embed", "1"], ["dl", "live.dial"]];
    for (const [vn, ...text] of cases) {
        const b = box(h, 10, 10, vn, ...text);
        const r = enc(h, ["plain", vn], "grp");
        assert.equal(r.success, false, vn);
        assert.match(r.errors[0], new RegExp(vn + " \\(" + text[0].replace(".", "\\.") + "\\) keeps"));
        assert.equal(h.userPatcher.getnamed(vn), b);
        assert.equal(h.userPatcher.getnamed("grp"), null, "no wrapper was made");
    }
    assert.equal(h.userPatcher.getnamed("plain"), plain);
    // A coll without @embed holds its data in a file: it is still encapsulated.
    box(h, 10, 200, "c2", "coll", "data");
    assert.equal(enc(h, ["c2"], "grp").results.success, true);
});

// P1.2: io, clp and cn, for P2.2 (F-3), P2.5 (F-9) and P2.7 (F-13).
function ask(h, action, params, session = "s1") {
    const [r] = h.send({ id: action, session_id: session, action, params });
    return r;
}

test("io lists the cords on each inlet and outlet", () => {
    const h = createHarness();
    target(h);
    const a = box(h, 10, 10, "a", "button");
    const p = box(h, 10, 60, "p", "+", "1");
    h.userPatcher.connect(a, 0, p, 1);
    const r = ask(h, "get_object_io_info", { varname: "p" }).results;
    assert.deepEqual(r.inlet_connections, { 1: 1 });
    assert.deepEqual(r.outlet_connections, {});
    assert.equal(ask(h, "get_object_io_info", { varname: "nope" }).success, false);
});

test("io reports the box's port counts, with or without cords (F-3)", () => {
    const h = createHarness();
    target(h);
    const p = box(h, 10, 10, "p", "unpack", "0", "0", "0");
    p._attrs.numinlets = 1;
    p._attrs.numoutlets = 3;
    const r = ask(h, "get_object_io_info", { varname: "p" }).results;
    assert.equal(r.num_inlets, 1);
    assert.equal(r.num_outlets, 3);
    // Without the attribute, the count of corded ports (at least 1) stays the fallback.
    delete p._attrs.numoutlets;
    assert.equal(ask(h, "get_object_io_info", { varname: "p" }).results.num_outlets, 1);
});

test("cn lists a box's cords", () => {
    const h = createHarness();
    target(h);
    const a = box(h, 10, 10, "a", "button");
    const p = box(h, 10, 60, "p", "print");
    h.userPatcher.connect(a, 0, p, 0);
    const r = ask(h, "get_object_connections", { varname: "a" });
    assert.equal(r.results.error, undefined);
    assert.equal(JSON.stringify(r.results).includes('"p"'), true);
});

test("cn on a missing box replies success false, as io does (F-13)", () => {
    const h = createHarness();
    target(h);
    const r = ask(h, "get_object_connections", { varname: "nope" });
    const io = ask(h, "get_object_io_info", { varname: "nope" });
    assert.equal(r.success, false);
    assert.deepEqual(Object.keys(r).sort(), Object.keys(io).sort());
    assert.match(JSON.stringify(r), /Object not found: nope/);
});

function closable(h, name, filepath) {
    const p = new FakePatcher(name, filepath);
    p.closed = false;
    p.wclose = () => { p.closed = true; };
    h.openPatchers.push(p);
    return p;
}

test("clp closes a clean patcher by name and sp refuses a window without a name", () => {
    const h = createHarness();
    const other = closable(h, "Other", "/tmp/Other.maxpat");
    const r = ask(h, "close_patcher", { patcher_name: "Other" });
    assert.equal(r.results.success, true);
    assert.equal(other.closed, true);
    closable(h, "", "");
    const sp = ask(h, "switch_to_patcher", { patcher_name: "(unnamed)" });
    assert.match(JSON.stringify(sp), /REFUSED/);
});

test("clp refuses the placeholder names lp prints for a window without a name or file (F-9)", () => {
    const h = createHarness();
    const anon = closable(h, "", "");
    const r = ask(h, "close_patcher", { patcher_name: "(unnamed)" });
    assert.equal(r.results.success, false);
    assert.match(r.results.error, /REFUSED: '\(unnamed\)' is lp's placeholder/);
    assert.equal(anon.closed, false);
    const untitled = closable(h, "Untitled", "");
    assert.equal(ask(h, "close_patcher", { patcher_name: "(unsaved)" }).results.success, false);
    assert.equal(untitled.closed, false);
    // By its own name the unsaved patcher still closes.
    assert.equal(ask(h, "close_patcher", { patcher_name: "Untitled" }).results.success, true);
    assert.equal(untitled.closed, true);
});

// P1.3: sessions and layout state, for P2.3 (F-5, F-6), P2.4 (F-7, F-8, F-16) and P2.11 (F-18).
function other_patcher(h) {
    const p = new FakePatcher("Other", "/tmp/Other.maxpat");
    h.openPatchers.push(p);
    return p;
}

function add(h, session, varname, position) {
    return ask(h, "add_object", { obj_type: "print", position, varname }, session);
}

test("a session keeps its preflight while it stays on its patcher", () => {
    const h = createHarness();
    target(h, "B");
    ask(h, "get_avoid_rect_position", {}, "B");
    assert.equal(add(h, "B", "b1", [10, 10]).results.success, true);
    assert.equal(add(h, "B", "b2", [10, 60]).results.success, true);
});

test("another session leaving a shared patcher keeps this session's preflight (F-5)", () => {
    const h = createHarness();
    other_patcher(h);
    target(h, "A");
    target(h, "B");
    ask(h, "get_avoid_rect_position", {}, "B");
    const sw = ask(h, "switch_to_patcher", { patcher_name: "Other" }, "A");
    assert.equal(sw.results.success, true);
    assert.equal(add(h, "B", "b1", [10, 10]).results.success, true);
    // A's own pos on the patcher it moved to is still required.
    assert.match(JSON.stringify(add(h, "A", "a1", [10, 10])), /PREFLIGHT REQUIRED/);
});

test("two subpatchers with one name keep their own preflight and auto position (F-6)", () => {
    const h = createHarness();
    target(h, "A");
    target(h, "B");
    ask(h, "get_avoid_rect_position", {}, "A");
    ask(h, "create_subpatcher", { position: [20, 20], name: "subpatch", varname: "s1" }, "A");
    ask(h, "create_subpatcher", { position: [200, 20], name: "subpatch", varname: "s2" }, "A");
    ask(h, "enter_subpatcher", { varname: "s1" }, "A");
    ask(h, "get_avoid_rect_position", {}, "A");
    assert.equal(add(h, "A", "deep", [10, 600]).results.success, true);
    // B enters the other, empty subpatcher: it needs its own pos, and its first auto-placed box starts at the top.
    ask(h, "enter_subpatcher", { varname: "s2" }, "B");
    assert.match(JSON.stringify(add(h, "B", "first", [10, -1])), /PREFLIGHT REQUIRED/);
    ask(h, "get_avoid_rect_position", {}, "B");
    const r = add(h, "B", "first", [10, -1]);
    assert.equal(r.results.success, true);
    assert.ok(r.results.rect[1] < 600, "first box in the empty s2 at y " + r.results.rect[1]);
});

test("a closed target is reported to a locked session", () => {
    const h = createHarness();
    const other = other_patcher(h);
    ask(h, "switch_to_patcher", { patcher_name: "Other" }, "B");
    h.openPatchers.splice(h.openPatchers.indexOf(other), 1);  // closed by hand
    assert.match(JSON.stringify(ask(h, "get_patcher_context", {}, "B")), /TARGET CLOSED/);
});

test("an unlocked session is told that its target was closed (F-8)", () => {
    const h = createHarness();
    const other = other_patcher(h);
    ask(h, "switch_to_patcher", { patcher_name: "Other" }, "A");
    ask(h, "agent_unlock", {}, "A");
    h.openPatchers.splice(h.openPatchers.indexOf(other), 1);
    const r = ask(h, "get_patcher_context", {}, "A");
    assert.match(JSON.stringify(r), /TARGET CLOSED/);
    assert.equal(vm.runInContext('sessions["A"].patcher === root_patcher', h.ctx), true);
    // Still unlocked: it may now work on the agent's own patcher.
    assert.doesNotMatch(JSON.stringify(ask(h, "get_patcher_context", {}, "A")), /TARGET CLOSED|NO TARGET/);
});

test("session_destroy drops the destroyed session's unlock (F-7)", () => {
    const h = createHarness();
    ask(h, "agent_unlock", {}, "A");
    ask(h, "session_destroy", { session_id: "A" }, "admin");
    assert.equal(vm.runInContext('unlocked_sessions["A"]', h.ctx), undefined);
    assert.match(JSON.stringify(ask(h, "get_patcher_context", {}, "A")), /NO TARGET/);
});

test("a session inside a subpatcher another session removed is told its target is gone (F-16)", () => {
    const h = createHarness();
    target(h, "A");
    target(h, "B");
    ask(h, "get_avoid_rect_position", {}, "B");
    ask(h, "create_subpatcher", { position: [20, 20], name: "inner", varname: "sub" }, "B");
    assert.equal(ask(h, "enter_subpatcher", { varname: "sub" }, "A").success, true);
    ask(h, "remove_object", { varname: "sub" }, "B");
    assert.equal(h.userPatcher.getnamed("sub"), null);
    assert.match(JSON.stringify(add(h, "A", "orphan", [10, 10])), /TARGET CLOSED: patcher 'sub'/);
    assert.equal(vm.runInContext('sessions["A"].patcher === root_patcher', h.ctx), true);
    // B, on the top patcher, goes on working.
    assert.equal(add(h, "B", "b1", [10, 300]).results.success, true);
});

test("a session in a subpatcher, and back out of it, keeps its target", () => {
    const h = createHarness();
    target(h);
    ask(h, "get_avoid_rect_position", {});
    ask(h, "create_subpatcher", { position: [20, 20], name: "inner", varname: "sub" });
    ask(h, "enter_subpatcher", { varname: "sub" });
    ask(h, "get_avoid_rect_position", {});
    assert.equal(add(h, "s1", "in1", [10, 10]).results.success, true);
    ask(h, "exit_subpatcher", {});
    ask(h, "get_avoid_rect_position", {});
    assert.equal(add(h, "s1", "out1", [10, 300]).results.success, true);
});

test("a session id naming an inherited object member is an ordinary session (F-18)", () => {
    const h = createHarness();
    for (const sid of ["constructor", "toString", "__proto__", "hasOwnProperty"]) {
        target(h, sid);
        const r = ask(h, "get_patcher_context", {}, sid);
        assert.doesNotMatch(JSON.stringify(r), /SESSION EXPIRED|error/i, sid);
    }
});

// P1.4: signal safety (chk), for P2.6 (F-10, F-11, F-12).
function chk(build) {
    const h = createHarness();
    msp_maxclass(h);
    target(h);
    const make = (vn, type, ...args) => {
        const b = h.userPatcher.newdefault(10, 10, type, ...args);
        if (vn) b.varname = vn;
        return b;
    };
    build(make, (a, b) => h.userPatcher.connect(a, 0, b, 0));
    return { h, r: ask(h, "check_signal_safety", {}).results };
}

const warning_types = (r) => r.warnings.map((w) => w.type);

test("chk passes an oscillator through a gain and a limiter to dac~", () => {
    const { r } = chk((make, cord) => {
        const o = make("o", "cycle~", "440"), g = make("g", "*~", "0.2"), c = make("c", "clip~", "-1", "1"), d = make("d", "dac~");
        cord(o, g); cord(g, c); cord(c, d);
    });
    assert.equal(r.safe, true);
    assert.deepEqual(r.warnings, []);
    assert.equal(r.signal_connections_count, 3);
});

test("chk names no box: unnamed boxes are labelled in the report only (F-10)", () => {
    const { h, r } = chk((make, cord) => {
        const a = make("", "cycle~", "440"), b = make("", "*~", "2"), c = make("", "*~", "3");
        cord(a, b); cord(a, c);
    });
    assert.equal(r.signal_objects_count, 3);
    assert.equal(r.signal_connections_count, 2);
    assert.deepEqual(h.userPatcher._boxes.map((b) => b.varname), ["", "", ""]);
    // Both gains are checked though neither has a name; two boxes at one spot get distinct labels.
    assert.deepEqual(r.warnings.map((w) => w.object).sort(), ["(times~ at 10,10)", "(times~ at 10,10)#2"]);
});

test("chk passes a delay loop with a gain below 1 and flags unity feedback (F-11)", () => {
    const withGain = chk((make, cord) => {
        const ti = make("ti", "tapin~", "1000"), to = make("to", "tapout~", "250"), fb = make("fb", "*~", "0.5");
        cord(ti, to); cord(to, fb); cord(fb, ti);
    }).r;
    assert.deepEqual(warning_types(withGain), []);
    const unity = chk((make, cord) => {
        const ti = make("ti", "tapin~", "1000"), to = make("to", "tapout~", "250");
        cord(ti, to); cord(to, ti);
    }).r;
    assert.deepEqual(warning_types(unity), ["FEEDBACK_LOOP"]);
    // A loop without tapin~ warns whatever its gain.
    const noDelay = chk((make, cord) => {
        const a = make("a", "*~", "0.5"), b = make("b", "lores~", "500");
        cord(a, b); cord(b, a);
    }).r;
    assert.deepEqual(warning_types(noDelay), ["FEEDBACK_LOOP"]);
});

test("chk reads comb~ feedback from the fifth argument (F-12)", () => {
    // comb~ arguments: max delay, delay, gain, feedforward, feedback.
    const runaway = chk((make) => { make("cb", "comb~", "100", "10", "0.5", "0.5", "1.5"); }).r;
    assert.deepEqual(warning_types(runaway), ["UNSAFE_FEEDBACK"]);
    assert.equal(runaway.warnings[0].value, 1.5);
    const unityGain = chk((make) => { make("cb", "comb~", "100", "10", "1", "0", "0.3"); }).r;
    assert.deepEqual(warning_types(unityGain), []);
});

// P1.7: the add_object copy of the signal-safety analysis, for P4.1 (F-20). add_object runs it on every 10th
// signal box added outside a batch and folds its warnings into the reply as text.
function chk_add(build) {
    const h = createHarness();
    msp_maxclass(h);
    target(h);
    const make = (vn, type, ...args) => {
        const b = h.userPatcher.newdefault(10, 10, type, ...args);
        if (vn) b.varname = vn;
        return b;
    };
    build(make, (a, b) => h.userPatcher.connect(a, 0, b, 0));
    ask(h, "get_avoid_rect_position", {});
    const replies = [];
    for (let i = 0; i < 10; i++) {
        replies.push(ask(h, "add_object", { obj_type: "sig~", args: [0], position: [300, 10 + 30 * i], varname: "fill" + i }).results);
    }
    return { h, replies, w: replies[9].signal_warnings || [] };
}

const add_types = (w) => w.map((m) => m.match(/^\[(\w+)\]/)[1]);

test("add_object runs the signal check on the 10th signal box and reports its warnings as text", () => {
    const { replies, w } = chk_add((make, cord) => {
        const o = make("o", "cycle~", "440"), g = make("g", "*~", "2"), d = make("d", "dac~");
        cord(o, g); cord(g, d);
    });
    assert.deepEqual(replies.slice(0, 9).map((r) => r.signal_warnings), Array(9).fill(undefined));
    assert.equal(replies[9].success, true);
    assert.deepEqual(w, [
        "[NO_LIMITER] No limiter detected before dac~. Consider adding clip~, tanh~, or similar to prevent clipping.",
        "[HIGH_GAIN] *~ with gain > 1.0 may cause clipping (object: g) value: 2",
    ]);
});

test("add_object's signal check flags unity delay feedback and passes a damped loop, as chk does", () => {
    const unity = chk_add((make, cord) => {
        const ti = make("ti", "tapin~", "1000"), to = make("to", "tapout~", "250");
        cord(ti, to); cord(to, ti);
    }).w;
    assert.deepEqual(unity, ["[FEEDBACK_LOOP] Potentially dangerous feedback loop detected"]);
    const damped = chk_add((make, cord) => {
        const ti = make("ti", "tapin~", "1000"), to = make("to", "tapout~", "250"), fb = make("fb", "*~", "0.5");
        cord(ti, to); cord(to, fb); cord(fb, ti);
    }).w;
    assert.deepEqual(damped, []);
});

test("limi~ before dac~ counts as a limiter for chk and add_object alike (F-20)", () => {
    const build = (make, cord) => {
        const o = make("o", "cycle~", "440"), l = make("l", "limi~"), d = make("d", "dac~");
        cord(o, l); cord(l, d);
    };
    assert.deepEqual(warning_types(chk(build).r), []);
    assert.deepEqual(chk_add(build).w, []);
});

test("a dac~ with no cord into it warns neither in chk nor in add_object (F-20)", () => {
    const build = (make) => { make("o", "cycle~", "440"); make("d", "dac~"); };
    assert.deepEqual(warning_types(chk(build).r), []);
    assert.deepEqual(chk_add(build).w, []);
});

test("a signal box corded to itself is a feedback loop for chk and add_object (F-20)", () => {
    // Max lists a cord from a box to itself under the box's inputs only (out_cords reads both).
    const build = (make, cord) => {
        const f = make("f", "lores~", "500");
        cord(f, f);
    };
    const r = chk(build).r;
    assert.deepEqual(warning_types(r), ["FEEDBACK_LOOP"]);
    assert.deepEqual(r.warnings[0].objects, ["f"]);
    assert.equal(r.signal_connections_count, 1);
    assert.deepEqual(add_types(chk_add(build).w), ["FEEDBACK_LOOP"]);
});

// P1.5: listeners, buffer, task and folder handles, for P2.8 (F-14) and P2.10 (F-17, F-19). The harness has
// none of these Max classes: each test installs a fake that records what the agent calls.
function fake_listeners(h) {
    const made = [];
    h.ctx.MaxobjListener = class {
        constructor(obj, a, b) {
            this.obj = obj;
            this.callback = typeof a === "function" ? a : b;
            this.attr = typeof a === "function" ? null : a;
            made.push(this);
        }
        getvalue() { return 42; }
    };
    return made;
}

test("listen returns an id, and the value can be read through it", () => {
    const h = createHarness();
    fake_listeners(h);
    target(h);
    box(h, 10, 10, "t", "toggle");
    const c = ask(h, "listener_create", { varname: "t" }).results;
    assert.equal(c.listener_id, "listener_1");
    assert.equal(ask(h, "listener_getvalue", { listener_id: "listener_1" }).results.value, 42);
});

test("a listener change sends no reply under an id no client waits for (F-14)", () => {
    const h = createHarness();
    const made = fake_listeners(h);
    h.ctx.ParameterListener = class {
        constructor(name, cb) { this.callback = cb; made.push(this); }
        getvalue() { return 7; }
    };
    target(h);
    box(h, 10, 10, "t", "toggle");
    ask(h, "listener_create", { varname: "t" });
    ask(h, "param_listener_create", { param_name: "Gain" });
    const before = h.emitted.length;
    for (const l of made) l.callback({ value: 1 });
    assert.equal(h.emitted.length, before);
    assert.equal(ask(h, "listener_getvalue", { listener_id: "listener_1" }).results.value, 42);
    assert.equal(ask(h, "param_listener_getvalue", { listener_id: "paraml_1" }).results.value, 7);
    ask(h, "listener_destroy", { listener_id: "listener_1" });
    assert.equal(ask(h, "listener_getvalue", { listener_id: "listener_1" }).success, false);
});

test("buf-create creates the buffer~, then sizes it in samples (F-17)", () => {
    const h = createHarness();
    const calls = [];
    h.ctx.Buffer = class {
        constructor(name) { calls.push(["new", name]); }
        send(...a) { calls.push(["send", ...a]); }
        create(...a) { calls.push(["create", ...a]); }
    };
    const r = ask(h, "buffer_create", { name: "nobuf", duration: 1000, channels: 1 }).results;
    assert.deepEqual(r, { name: "nobuf", created: true });
    assert.deepEqual(calls, [["new", "nobuf"], ["create", "nobuf"], ["send", "sizeinsamps", 1000, 1]]);
});

function fake_tasks(h) {
    const made = [];
    h.ctx.Task = class {
        constructor(fn) { this.fn = fn; this.interval = 0; this.repeats = []; made.push(this); }
        get iterations() { return 0; }
        set iterations(v) { throw new Error("iterations is read-only"); }
        repeat(n) { this.repeats.push(n); }
    };
    return made;
}

test("task-repeat passes the repeat count to repeat()", () => {
    const h = createHarness();
    const made = fake_tasks(h);
    const id = ask(h, "task_create", { fn_body: "return 1;", interval: 50 }).results.task_id;
    ask(h, "task_repeat", { task_id: id, repeat_count: 3 });
    assert.deepEqual(made[0].repeats, [3]);
});

test("task_create refuses a repeat count it cannot set (F-19); folder_open of a missing path still opens", () => {
    const h = createHarness();
    const made = fake_tasks(h);
    const r = ask(h, "task_create", { fn_body: "return 1;", interval: 50, repeat_count: 3 });
    assert.equal(r.success, false);
    assert.match(r.errors[0], /task_repeat/);
    assert.equal(made.length, 0, "no task was made");
    assert.deepEqual(ask(h, "task_create", { fn_body: "return 1;", interval: 50 }).results, { task_id: "task_1", interval: 50 });
    // Not fixed: Max reports a missing folder like an empty one (end true, count 0), so folder_open cannot tell.
    h.ctx.Folder = class {
        constructor(path) { this.pathname = path; this.count = 0; }  // what Max reports for a path that does not exist
    };
    const f = ask(h, "folder_open", { pathname: "/no/such/folder" });
    assert.equal(f.results.folder_id, "folder_1");
    assert.equal(f.results.count, 0);
});

test("a session that went into a subpatcher and up with ep keeps its target", () => {
    const h = createHarness();
    target(h);
    ask(h, "get_avoid_rect_position", {});
    ask(h, "create_subpatcher", { position: [20, 20], name: "inner", varname: "sub" });
    ask(h, "enter_subpatcher", { varname: "sub" });
    assert.equal(ask(h, "enter_parent_patcher", {}).success, true);
    ask(h, "get_avoid_rect_position", {});
    const r = add(h, "s1", "up1", [10, 300]);
    assert.equal(r.results.success, true);
    assert.equal(r.results.patcher, "TestPatch");
});

// Max 9.2.2: these are not in getattrnames(), getattr() reads them, and setattr() takes list items one by one.
function live_box(h, maxclass, varname, attrs) {
    const b = h.userPatcher.addBox(new FakeBox(h.userPatcher, { maxclass, varname }));
    const param = { ...attrs };
    b.getattr = (k) => (k in param ? param[k] : b._attrs[k]);
    b.setattr = (k, ...v) => { param[k] = v.length === 1 ? v[0] : v; };
    return param;
}

test("ga reads _parameter_invisible and _parameter_enum_names", () => {
    const h = createHarness();
    target(h);
    live_box(h, "live.dial", "d", { _parameter_invisible: 3, _parameter_enum_names: null });
    live_box(h, "live.tab", "t", { _parameter_invisible: 0, _parameter_enum_names: ["First", "Second"] });
    const d = ask(h, "get_object_attributes", { varname: "d" }).results;
    assert.equal(d._parameter_invisible, 3);
    assert.equal("_parameter_enum_names" in d, false, "an unset attribute is left out");
    const t = ask(h, "get_object_attributes", { varname: "t" }).results;
    assert.equal(t._parameter_invisible, 0);
    assert.deepEqual(t._parameter_enum_names, ["First", "Second"]);
});

test("sa splits _parameter_enum_names into items, as it does _parameter_range", () => {
    const h = createHarness();
    target(h);
    const p = live_box(h, "live.tab", "t", { _parameter_enum_names: null });
    ask(h, "set_object_attribute", { varname: "t", attr_name: "_parameter_enum_names", attr_value: "First Second" });
    assert.deepEqual(Array.from(p._parameter_enum_names), ["First", "Second"]);
});
