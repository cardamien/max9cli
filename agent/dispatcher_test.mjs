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
