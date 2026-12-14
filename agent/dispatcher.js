
autowatch = 1; // 1
const AGENT_VERSION = "0.12.3";
// Fingerprint of this file, written by embed_dispatcher.py (sha256 of the file with this value blank, 12 hex).
const AGENT_CODE_HASH = "c0cf5e4cca12";
inlets = 1; // Receive network messages here
outlets = 2; // For status, responses

// Session management
const root_patcher = this.patcher;

// Named dicts the agent touches stay referenced here. With only short-lived new Dict(name) objects, garbage
// collection can free the named dict between two calls, and a later dict get returned null (1 in 60 at 2 KB,
// 10 in 60 at 20 KB, 2026-11-25).
const held_dicts = new Map();
function named_dict(name) {
    let d = held_dicts.get(name);
    if (!d) {
        d = new Dict(name);
        held_dicts.set(name, d);
    }
    return d;
}
const sessions = {};  // session_id -> {patcher, stack, last_used}
// Session IDs come from the calling agent's session (one per agent session), so an
// agent can sit idle through long discussions; expire only after a working day.
const SESSION_TIMEOUT_MS = 12 * 60 * 60 * 1000;  // 12 hours
// An expired session keeps a marker until it selects a new target, so its
// commands fail loudly instead of silently running against root_patcher.
const expired_sessions = {};  // session_id -> {patcher_name, expired_at}
const EXPIRED_MARKER_TTL_MS = 7 * 24 * 60 * 60 * 1000;  // 7 days
// Actions an expired session may still run: they pick a new target or inspect state.
const TARGET_FREE_ACTIONS = new Set([
    "switch_to_patcher", "list_open_patchers", "close_patcher",
    "session_list", "session_destroy",
    "agent_unlock", "agent_lock"
]);

// Per-patcher spatial state — shared across all sessions operating on the same patcher
const patcher_states = {};  // patcher_path -> {avoid_rect, obj_counter, msp_counter, last_bottom}

function get_patcher_state(patcher) {
    // Use scripting_name or varname as key since patchers don't have a reliable path
    const key = patcher.name || "root";
    patcher_states[key] ??= {
        avoid_rect: false,
        obj_counter: 0,
        msp_counter: 0,
        last_bottom: -1
    };
    return patcher_states[key];
}
let _active_session_id = null;  // set during dispatch

function get_session(session_id = "_default") {
    sessions[session_id] ??= {
        patcher: root_patcher,
        stack: []
    };
    sessions[session_id].last_used = Date.now();
    return sessions[session_id];
}

function cleanup_sessions() {
    const now = Date.now();
    for (const [id, sess] of Object.entries(sessions)) {
        if (id === "_default" || now - sess.last_used <= SESSION_TIMEOUT_MS) continue;
        if (sess.patcher && sess.patcher !== root_patcher) {
            expired_sessions[id] = {patcher_name: sess.patcher.name || "(unsaved)", expired_at: now};
        }
        delete sessions[id];
        // An unlock is per session: left here, a later client reusing the id inherited it.
        delete unlocked_sessions[id];
    }
    for (const [id, marker] of Object.entries(expired_sessions)) {
        if (now - marker.expired_at > EXPIRED_MARKER_TTL_MS) delete expired_sessions[id];
    }
}

// Patcher protection — infrastructure patchers self-register as protected
// Uses filepath as stable identifier (object references may differ across navigation)
var protected_patcher_paths = {};  // filepath_string -> display_name
var unlocked_sessions = {};        // session_id -> true (session-scoped unlock)

// Self-register the agent patcher as protected on load
// root_patcher.filepath gives the on-disk path of the abstraction
var _agent_fp = root_patcher.filepath;
if (_agent_fp) {
    protected_patcher_paths[String(_agent_fp)] = "max-agent";
}
// bootstrap.maxpat holds the agent and is transport only (RULES.md: never write into it); sp bootstrap
// used to make it an ordinary target.
const _bootstrap_fp = root_patcher.parentpatcher && root_patcher.parentpatcher.filepath;
if (_bootstrap_fp && /bootstrap\.maxpat$/.test(String(_bootstrap_fp))) {
    protected_patcher_paths[String(_bootstrap_fp)] = "bootstrap";
}

function is_patcher_protected(p) {
    var fp = p.filepath;
    if (fp && protected_patcher_paths[String(fp)]) {
        return protected_patcher_paths[String(fp)];
    }
    return null;
}

function check_protected_patcher() {
    const name = is_patcher_protected(current_patcher);
    if (name && !unlocked_sessions[_active_session_id]) {
        const hint = current_patcher === root_patcher
            ? ` No target patcher selected for session '${_active_session_id}': run 'max9cli lp' then 'max9cli sp <name>'.`
            : " Use 'max9cli agent-unlock' to temporarily allow edits in this session.";
        throw new Error(`PROTECTED PATCHER: '${name}' is infrastructure and cannot be modified.${hint}`);
    }
}

// Target guard. A session with no target used to act on the agent's own patcher,
// and a session whose target was closed fell back to it in silence: ls listed the agent, reads answered about
// the wrong patcher. Every action that reads or edits the target now needs a live target; the families below
// never touch the target patcher.
const TARGET_INDEPENDENT_RE = /^(agent|buffer|dict|file|folder|global|image|jitter|lapi|max|maxstring|polybuffer|session|sqlite|task|xhr|param_listener)_/;
const TARGET_INDEPENDENT = new Set([
    "list_open_patchers", "switch_to_patcher", "close_patcher", "console_owned", "messnamed", "param_info",
    "listener_destroy", "listener_getvalue", "listener_setvalue", "listener_setvalue_silent"
]);

function needs_target(action) {
    return !!action && !TARGET_INDEPENDENT.has(action) && !TARGET_INDEPENDENT_RE.test(action);
}

// sess.top is the top-level patcher sp chose. Liveness is checked by identity against Max's window list, so
// a patcher closed by hand is noticed without touching the freed patcher.
function target_refusal(sess, session_id) {
    const pick = "Run 'max9cli lp' then 'max9cli sp <name>'.";
    if (sess.patcher !== root_patcher && sess.top) {
        let alive = true;
        try {
            alive = collect_all_patchers().some(e => e.patcher === sess.top);
        } catch (e) {
            alive = true;  // the window list failed: do not refuse on a guess
        }
        if (alive) return null;
        sess.lost = sess.top_name;
        sess.patcher = root_patcher;
        sess.stack = [];
        sess.top = null;
        sess.top_name = null;
        unwatch_unused();
    }
    if (sess.patcher !== root_patcher) return null;
    if (sess.lost) {
        return `TARGET CLOSED: patcher '${sess.lost}' is no longer open, so session '${session_id}' has no target. ${pick}`;
    }
    return `NO TARGET: session '${session_id}' has no target patcher (commands would act on the max9cli agent). ${pick}`;
}

// Console ownership. Max.log does not say which patcher a line came from, so one
// session's errors made another session's command exit 7. For every patcher a session targets, the agent keeps
// a hidden [console @patcherfilter <name>] in its own patcher; its lines come back here as "m9con" messages.
// Measured on Max 9.2.1: outlets fire type (2), then text (1), then class (0) for each line; the filter matches
// the exact patcher name (a subpatcher needs its own); lines without a source object never pass a filter.
const agent_jsthis = this;
const CON_MAX_WATCHERS = 16;
const CON_RING = 400;
const con_watchers = new Map();   // patcher name -> {id, objs: [console, prepend x3]}
const con_lines = [];             // {t, patcher, text, cls, type}
const con_pending = {};           // watcher id -> {type, text}
let con_counter = 0;
let con_creating = false;
// Ids carry the load time: an agent reload starts a new count, and a stale watcher must not match.
const CON_LOAD = Date.now().toString(36);

// A reload of this code (embed, autowatch) forgets the watchers but leaves their boxes in the agent's patcher:
// remove every box a watcher made (varname m9con_*), here at load and before the first new one.
function remove_stale_watchers() {
    const stale = [];
    for (let o = root_patcher.firstobject; o; o = o.nextobject) {
        if (String(o.varname || "").indexOf("m9con_") === 0) stale.push(o);
    }
    if (!stale.length) return;
    const before = top_window_dirty();
    for (const o of stale) {
        try { root_patcher.remove(o); } catch (e) { /* already gone */ }
    }
    if (before && !before.dirty) before.wind.dirty = 0;
}
let con_stale_checked = false;

// A new console replays the lines its filter matches, a moment after it is created (measured: same
// millisecond as the creation, after the creating call returned): those are old lines, not this command's.
const CON_SETTLE_MS = 250;

function con_receive(args) {
    if (con_creating) return;
    const id = String(args[0]);
    const slot = String(args[1]);
    const rest = args.slice(2).join(" ");
    let name = null;
    let watcher = null;
    for (const [n, w] of con_watchers) {
        if (w.id === id) {
            name = n;
            watcher = w;
        }
    }
    if (name === null || Date.now() - watcher.created < CON_SETTLE_MS) return;
    const p = con_pending[id] ??= {};
    if (slot === "c2") {
        p.type = rest;
        p.text = "";
    } else if (slot === "c1") {
        p.text = rest;
    } else if (slot === "c0") {
        con_lines.push({t: Date.now(), patcher: name, text: p.text || "", cls: rest, type: p.type || ""});
        if (con_lines.length > CON_RING) con_lines.splice(0, con_lines.length - CON_RING);
        delete con_pending[id];
    }
}

function top_window_dirty() {
    let top = root_patcher;
    while (top.parentpatcher) top = top.parentpatcher;
    return top.wind ? {wind: top.wind, dirty: top.wind.dirty} : null;
}

function watch_patcher(p) {
    const name = p && p.name;
    if (!name || con_watchers.has(name) || is_patcher_protected(p)) return;
    if (con_watchers.size >= CON_MAX_WATCHERS) unwatch_unused();
    if (con_watchers.size >= CON_MAX_WATCHERS) return;
    const self = agent_jsthis.box;
    if (!self) return;
    if (!con_stale_checked) {
        con_stale_checked = true;
        remove_stale_watchers();
    }
    const before = top_window_dirty();
    const id = "w" + CON_LOAD + "_" + (++con_counter);
    const x = 900 + 140 * (con_counter % 6);
    const objs = [];
    con_creating = true;
    try {
        const con = root_patcher.newdefault(x, 20, "console", "@patcherfilter", name);
        con.hidden = 1;
        con.varname = "m9con_" + id;
        objs.push(con);
        for (let i = 0; i < 3; i++) {
            const pp = root_patcher.newdefault(x + 40 * i, 60, "prepend", "m9con", id, "c" + i);
            pp.hidden = 1;
            pp.varname = "m9con_" + id + "_" + i;
            objs.push(pp);
            root_patcher.connect(con, i, pp, 0);
            root_patcher.connect(pp, 0, self, 0);
        }
    } finally {
        con_creating = false;
    }
    con_watchers.set(name, {id: id, objs: objs, created: Date.now()});
    if (before && !before.dirty) before.wind.dirty = 0;  // the watcher is not an edit the user should save
}

function session_patcher_names(sess) {
    const names = new Set();
    if (sess.top_name) names.add(sess.top_name);
    if (sess.patcher && sess.patcher !== root_patcher && sess.patcher.name) names.add(sess.patcher.name);
    for (const s of sess.stack || []) if (s.patcher && s.patcher.name) names.add(s.patcher.name);
    return names;
}

function unwatch_unused() {
    const used = new Set();
    for (const sess of Object.values(sessions)) for (const n of session_patcher_names(sess)) used.add(n);
    const before = top_window_dirty();
    for (const [name, w] of [...con_watchers]) {
        if (used.has(name)) continue;
        for (const o of w.objs) {
            try { root_patcher.remove(o); } catch (e) { /* already gone */ }
        }
        con_watchers.delete(name);
        delete con_pending[w.id];
    }
    if (before && !before.dirty) before.wind.dirty = 0;
}

// Console lines since since_ms, split into this session's patchers and other sessions' patchers.
function console_owned(request_id, since_ms) {
    const mine = session_patcher_names(get_session(_active_session_id));
    const since = Number(since_ms) || 0;
    const own = [];
    const others = [];
    for (const l of con_lines) {
        if (l.t < since) continue;
        (mine.has(l.patcher) ? own : others).push(l);
    }
    send_response(request_id, {mine: [...mine], watched: [...con_watchers.keys()], own: own, others: others});
}

// Working state — loaded from session before dispatch, saved after
var current_patcher = root_patcher;
var patcher_stack = [];

var obj_count = 0;
var boxes = [];
var lines = [];

var avoid_rect_called = false;
var last_bottom = -1;
var AUTO_POSITION_GAP = 15;

var objects_added_counter = 0;
var OBJECT_COUNT_CHECK_INTERVAL = 10;
var LARGE_PATCH_THRESHOLD = 80;

var msp_objects_counter = 0;
var MSP_SAFETY_CHECK_INTERVAL = 10;

function safe_parse_json(str) {
    try {
        return JSON.parse(str);
    } catch (e) {
        outlet(0, "error", "Invalid JSON: " + e.message);
        return null;
    }
}

function split_long_string(inString, maxLength) {
    // Never cut between the two halves of a surrogate pair: a lone half becomes U+FFFD on the way out, so an
    // emoji or other non-BMP character at a chunk edge arrived corrupted.
    const result = [];
    let i = 0;
    while (i < inString.length) {
        let end = Math.min(i + maxLength, inString.length);
        const c = inString.charCodeAt(end - 1);
        if (end < inString.length && c >= 0xD800 && c <= 0xDBFF && end - 1 > i) end--;
        result.push(inString.substring(i, end));
        i = end;
    }
    return result;
}

// A batch gives each sub-operation the id "_batch_<i>". No client waits on it: a reply sent under that id was
// serialised, pushed through max9cli.server and dropped there, once per sub-operation (twice per `ao`).
function is_batch_id(request_id) {
    return typeof request_id === "string" && request_id.startsWith("_batch_");
}

function send_response(request_id, result) {
    if (is_batch_id(request_id)) return;
    var response = {request_id: request_id, results: result};
    var str = JSON.stringify(response);
    if (str.length > 8000) {
        var parts = split_long_string(str, 8000);
        parts.unshift("response");
        parts.unshift(1);
        outlet.apply(null, parts);
    } else {
        outlet(1, "response", str);
    }
}

function send_error_response(request_id, message) {
    outlet(1, "response", JSON.stringify({
        id: request_id,
        success: false,
        result: null,
        errors: [message]
    }));
}

// Counts the boxes of the patcher being edited. It counted root_patcher, the agent's own patcher, so the
// warning never reflected the user's patch.
function count_current_patcher_objects() {
    let count = 0;
    current_patcher.apply(function(obj) {
        if (obj.maxclass && obj.maxclass !== "patchline") count++;
    });
    return count;
}

function check_large_patch_warning() {
    objects_added_counter++;
    if (objects_added_counter >= OBJECT_COUNT_CHECK_INTERVAL) {
        objects_added_counter = 0;
        var count = count_current_patcher_objects();
        if (count > LARGE_PATCH_THRESHOLD) {
            return "WARNING: Large patch (" + count + " objects in this patcher). Consider using encapsulate() to organize into subpatchers.";
        }
    }
    return null;
}

// Character width lookup for Arial 12pt (slightly wider to prevent wrapping)
function get_text_width(text) {
    var very_narrow = "il|!.,;:'`1";      // ~4px
    var narrow = "jtfr()-[]{}/ -";         // ~5px
    var medium = "aceszvxyknuhbdgpq023456789"; // ~7px
    var wide = "mwMW@%";                   // ~10px
    // Everything else (uppercase, ~, *, +, etc.): ~8px

    var width = 0;
    for (var i = 0; i < text.length; i++) {
        var c = text[i];
        if (very_narrow.indexOf(c) !== -1) {
            width += 4;
        } else if (narrow.indexOf(c) !== -1) {
            width += 5;
        } else if (medium.indexOf(c) !== -1) {
            width += 7;
        } else if (wide.indexOf(c) !== -1) {
            width += 10;
        } else {
            width += 8;  // default for uppercase, symbols like ~ * +
        }
    }
    return width;
}

// Objects that need float formatting to avoid integer truncation
var FLOAT_SENSITIVE_OBJECTS = {
    "+": true, "-": true, "*": true, "/": true, "%": true,
    "pow": true, "scale": true,
    "pack": true, "pak": true, "unpack": true
};

// Format a number with decimal point to ensure Max interprets as float
function format_float_arg(arg) {
    if (typeof arg === "number") {
        var s = arg.toString();
        // Add decimal point if it's a whole number
        if (s.indexOf(".") === -1 && s.indexOf("e") === -1) {
            return s + ".";
        }
        return s;
    }
    // If it's a string that looks like a float indicator (e.g., "1500."), preserve it
    if (typeof arg === "string") {
        return arg;
    }
    return String(arg);
}

// Void actions — these handlers don't send their own response via outlet
var VOID_ACTIONS = {
    "remove_object": true, "connect_objects": true, "disconnect_objects": true,
    "set_object_attribute": true, "set_message_text": true,
    "send_message_to_object": true, "send_bang_to_object": true,
    "set_number": true, "create_subpatcher": true, "enter_subpatcher": true,
    "exit_subpatcher": true, "enter_parent_patcher": true, "autofit_existing": true,
    "add_subpatcher_io": true,
    "session_destroy": true,
    "set_patch_lock_state": true, "set_object_hidden": true, "redraw_object": true, "lapi_set": true, "messnamed": true,
    "buffer_poke": true, "dict_set": true, "dict_import": true, "dict_clear": true,
    "patcher_clean": true, "hiddenconnect": true,
    // Extended API void actions
    "setboxattr": true, "setattrdefault": true, "setboxattrdefault": true,
    "setvalueof": true, "help_object": true,
    "set_obj_property": true,
    "patcher_bringtofront": true, "patcher_sendtoback": true,
    "patcher_setattr": true, "patcher_setattrdefault": true,
    "wind_bringtofront": true, "wind_sendtoback": true,
    "wind_scrollto": true, "wind_setlocation": true, "wind_set_property": true,
    "max_message": true, "max_setattr": true, "max_setcolor": true,
    "buffer_send": true, "buffer_setname": true,
    "dict_append": true, "dict_remove": true, "dict_replace": true,
    "dict_parse": true, "dict_setparse": true, "dict_readany": true, "dict_writeagain": true,
    "dict_export_yaml": true, "dict_import_yaml": true,
    "dict_push_to_coll": true, "dict_pull_from_coll": true,
    "polybuffer_send": true, "polybuffer_readfolder": true, "polybuffer_writefolder": true,
    "polybuffer_append": true, "polybuffer_appendempty": true, "polybuffer_clear": true,
    "listener_setvalue": true, "listener_setvalue_silent": true, "listener_destroy": true,
    "param_listener_setvalue": true, "param_listener_destroy": true,
    "global_sendnamed": true,
    // 100% coverage void actions
    "lapi_set_mode": true, "lapi_set_property_name": true,
    "buffer_freepeer": true, "buffer_setattr": true,
    "dict_freepeer": true,
    "polybuffer_open": true, "polybuffer_wclose": true, "polybuffer_print": true,
    "file_close": true,
    "file_writeline": true, "file_writestring": true, "file_writechars": true, "file_writebytes": true,
    "file_writefloat32": true, "file_writefloat64": true, "file_writeint16": true, "file_writeint32": true,
    "file_set_property": true,
    "folder_reset": true, "folder_close": true, "folder_set_property": true,
    "sqlite_close": true, "sqlite_starttransaction": true, "sqlite_endtransaction": true,
    "task_execute": true, "task_schedule": true, "task_repeat": true,
    "task_cancel": true, "task_destroy": true, "task_set_property": true,
    "global_set": true,
    // Drawing, Jitter, Network void actions
    "mgraphics_set_property": true, "mgraphics_refresh": true,
    "sketch_set_property": true,
    "image_destroy": true,
    "jitter_object_set": true, "jitter_object_destroy": true,
    "jitter_matrix_set": true, "jitter_matrix_setcell": true, "jitter_matrix_destroy": true,
    "jitter_listener_destroy": true,
    "xhr_open": true, "xhr_set_header": true, "xhr_abort": true,
    "xhr_set_property": true, "xhr_destroy": true,
    "jsthis_set": true
};

// Called when a message arrives at inlet 0
function anything() {
    if (messagename === "m9con") {
        con_receive(arrayfromargs(arguments));
        return;
    }
    var msg;
    if (messagename === "command") {
        // UDS path: selector is "command", JSON payload is in arguments
        msg = arrayfromargs(arguments).join("");
    } else {
        // Legacy path: entire message is messagename + arguments joined
        msg = [messagename, ...arguments].join(" ");
    }
    var data = safe_parse_json(msg);
    if (!data) return;

    // --- Protocol compatibility layer ---
    // Flatten params onto data (v8 handlers read flat data.* fields)
    // The envelope (id, action, session_id, request_id) wins: a param of the same name used to replace it,
    // so the reply went to another id or the request ran another action.
    if (data.params) {
        for (const [k, v] of Object.entries(data.params)) {
            if (k !== "id" && k !== "action" && k !== "session_id" && k !== "request_id") data[k] = v;
        }
    }
    // Map protocol field: id → request_id (existing handlers check data.request_id)
    if (data.id && !data.request_id) {
        data.request_id = data.id;
    }
    // --- Session management ---
    _active_session_id = data.session_id || "_default";
    const _expired = expired_sessions[_active_session_id];
    if (_expired && !TARGET_FREE_ACTIONS.has(data.action)) {
        outlet(1, "response", JSON.stringify({
            id: data.id || null,
            success: false,
            result: null,
            errors: [`SESSION EXPIRED: session '${_active_session_id}' was idle too long and lost its target `
                + `'${_expired.patcher_name}'. Run 'max9cli sp ${_expired.patcher_name}' to resume.`]
        }));
        return;
    }
    var _sess = get_session(_active_session_id);
    if (needs_target(data.action) && !unlocked_sessions[_active_session_id]) {
        const refusal = target_refusal(_sess, _active_session_id);
        if (refusal) {
            outlet(1, "response", JSON.stringify({id: data.id || null, success: false, result: null, errors: [refusal]}));
            return;
        }
    }
    // Load session state into working globals
    current_patcher = _sess.patcher;
    patcher_stack = _sess.stack;
    var _pstate = get_patcher_state(current_patcher);
    avoid_rect_called = _pstate.avoid_rect;
    objects_added_counter = _pstate.obj_counter;
    msp_objects_counter = _pstate.msp_counter;
    last_bottom = _pstate.last_bottom;

    try {
        // Every editing action is checked here, single or batch: patcher_setattr and setboxattr used to skip it.
        if (MUTATION_ACTIONS[data.action]) check_protected_patcher();
        switch (data.action) {
            case "console_owned":
                console_owned(data.request_id, data.since_ms);
                break;
            case "get_objects_in_patch":
                get_objects_in_patch(data.request_id);
                break;
            case "get_objects_in_selected":
                get_objects_in_selected(data.request_id);
                break;
            case "get_object_attributes":
                get_object_attributes(data.request_id, data.varname || data.var_name);
                break;
            case "get_avoid_rect_position":
                get_avoid_rect_position(data.request_id);
                break;
            case "agent_unlock":
                unlocked_sessions[_active_session_id] = true;
                send_response(data.request_id, {"success": true, "message": "Session unlocked — infrastructure patchers can be modified"});
                break;
            case "agent_version":
                send_response(data.request_id, {"success": true, "version": AGENT_VERSION, "code_hash": AGENT_CODE_HASH});
                break;
            case "agent_lock":
                delete unlocked_sessions[_active_session_id];
                send_response(data.request_id, {"success": true, "message": "Session locked — infrastructure patchers are protected"});
                break;
            case "add_object":
                check_protected_patcher();
                add_object(data.position[0], data.position[1], data.obj_type, data.args || [], data.varname, data.request_id);
                break;
            case "remove_object":
                check_protected_patcher();
                remove_object(data.varname, data.ignore_missing);
                break;
            case "connect_objects":
                check_protected_patcher();
                connect_objects(data.src_varname, data.outlet_idx || 0, data.dst_varname, data.inlet_idx || 0);
                break;
            case "disconnect_objects":
                check_protected_patcher();
                disconnect_objects(data.src_varname, data.outlet_idx || 0, data.dst_varname, data.inlet_idx || 0);
                break;
            case "set_object_attribute":
                check_protected_patcher();
                set_object_attribute(data.varname, data.attr_name, data.attr_value);
                break;
            case "set_message_text":
                check_protected_patcher();
                set_message_text(data.varname, data.new_text);
                break;
            case "send_message_to_object":
                if (data.inlet) {
                    check_protected_patcher();
                    send_message_to_inlet(data.varname, data.inlet, data.message);
                } else {
                    send_message_to_object(data.varname, data.message);
                }
                break;
            case "send_bang_to_object":
                send_bang_to_object(data.varname);
                break;
            case "set_number":
                set_number(data.varname, data.num);
                break;
            case "create_subpatcher":
                check_protected_patcher();
                create_subpatcher(data.position[0], data.position[1], data.name || "subpatch", data.varname || data.var_name);
                break;
            case "enter_subpatcher":
                enter_subpatcher(data.varname || data.var_name);
                break;
            case "set_cord_color":
                check_protected_patcher();
                send_response(data.request_id, set_cord_color(data.src_varname, data.outlet_idx || 0,
                    data.dst_varname, data.inlet_idx || 0, data.color));
                break;
            case "set_cord_shape":
                check_protected_patcher();
                send_response(data.request_id, set_cord_shape(data.mode, data.src_varname, data.outlet_idx,
                    data.dst_varname, data.inlet_idx, data.points));
                break;
            case "save_voice":
                send_response(data.request_id, save_voice());
                break;
            case "exit_subpatcher":
                exit_subpatcher();
                break;
            case "enter_parent_patcher":
                enter_parent_patcher();
                break;
            case "list_open_patchers":
                list_open_patchers(data.request_id);
                break;
            case "switch_to_patcher":
                switch_to_patcher(data.request_id, data.patcher_name);
                break;
            case "close_patcher":
                close_patcher(data.request_id, data.patcher_name, data.discard);
                break;
            case "get_patcher_context":
                get_patcher_context(data.request_id);
                break;
            case "add_subpatcher_io":
                add_subpatcher_io(data.position[0], data.position[1], data.io_type, data.varname || data.var_name, data.comment || "");
                break;
            case "get_object_connections":
                get_object_connections(data.request_id, data.varname || data.var_name);
                break;
            case "recreate_with_args":
                check_protected_patcher();
                recreate_with_args(data.request_id, data.varname || data.var_name, data.new_args);
                break;
            case "move_object":
                check_protected_patcher();
                move_object(data.request_id, data.varname || data.var_name, data.x, data.y);
                break;
            case "autofit_existing":
                check_protected_patcher();
                autofit_existing(data.varname || data.var_name);
                break;
            case "encapsulate":
                check_protected_patcher();
                encapsulate(data.request_id, data.varnames, data.subpatcher_name, data.subpatcher_varname);
                break;
            case "check_signal_safety":
                check_signal_safety(data.request_id);
                break;
            // C++ reimplementations
            case "get_patch_dirty":
                get_patch_dirty(data.request_id);
                break;
            case "get_patch_lock_state":
                get_patch_lock_state(data.request_id);
                break;
            case "set_patch_lock_state":
                check_protected_patcher();
                set_patch_lock_state(data.locked);
                break;
            case "get_object_hidden":
                get_object_hidden(data.request_id, data.varname);
                break;
            case "set_object_hidden":
                check_protected_patcher();
                set_object_hidden_handler(data.varname, data.hidden);
                break;
            case "redraw_object":
                redraw_object_handler(data.varname);
                break;
            case "get_object_io_info":
                get_object_io_info(data.request_id, data.varname);
                break;
            case "get_object_value":
                get_object_value(data.request_id, data.varname);
                break;
            case "assign_varnames":
                assign_varnames_handler(data.request_id);
                break;
            case "get_patchlines":
                get_patchlines_handler(data.request_id);
                break;
            case "get_boxtext":
                get_boxtext_handler(data.request_id, data.varname);
                break;
            // LiveAPI
            case "lapi_get":
                lapi_get(data.request_id, data.path, data.property);
                break;
            case "lapi_getstring":
                lapi_getstring(data.request_id, data.path, data.property);
                break;
            case "lapi_set":
                lapi_set(data.path, data.property, data.value);
                break;
            case "lapi_call":
                lapi_call(data.request_id, data.path, data["function"], data.args);
                break;
            case "lapi_getcount":
                lapi_getcount(data.request_id, data.path, data.child_type);
                break;
            case "lapi_children":
                lapi_children(data.request_id, data.path);
                break;
            case "lapi_info":
                lapi_info(data.request_id, data.path);
                break;
            case "lapi_navigate":
                lapi_navigate(data.request_id, data.path);
                break;
            case "understands":
                understands_handler(data.request_id, data.varname, data.message);
                break;
            case "messnamed":
                messnamed_handler(data.name, data.message);
                break;
            case "param_info":
                param_info_handler(data.request_id, data.device_path);
                break;
            // Buffer
            case "buffer_info":
                buffer_info(data.request_id, data.name);
                break;
            case "buffer_peek":
                buffer_peek(data.request_id, data.name, data.channel, data.frame);
                break;
            case "buffer_poke":
                buffer_poke(data.name, data.channel, data.frame, data.value);
                break;
            // Dict
            case "dict_get":
                dict_get(data.request_id, data.name, data.key);
                break;
            case "dict_set":
                dict_set(data.name, data.key, data.value);
                break;
            case "dict_keys":
                dict_keys(data.request_id, data.name);
                break;
            case "dict_export":
                dict_export(data.request_id, data.name);
                break;
            case "dict_import":
                dict_import(data.name, data.data);
                break;
            case "dict_clear":
                dict_clear(data.name);
                break;
            // Patcher utilities
            case "patcher_save":
                patcher_save(data.request_id, data.filepath);
                break;
            case "patcher_clean":
                patcher_clean_handler();
                break;
            case "patcher_find":
                patcher_find(data.request_id, data.query, data.by);
                break;
            case "hiddenconnect":
                hiddenconnect_handler(data.src_varname, data.outlet_idx || 0, data.dst_varname, data.inlet_idx || 0);
                break;
            case "batch_operations":
                batch_operations(data.request_id, data.operations, data.stop_on_error);
                break;
            case "session_list":
                var session_list = [];
                var sids = Object.keys(sessions);
                for (var si = 0; si < sids.length; si++) {
                    session_list.push({
                        session_id: sids[si],
                        depth: sessions[sids[si]].stack.length,
                        last_used: sessions[sids[si]].last_used
                    });
                }
                send_response(data.request_id, session_list);
                break;
            case "session_destroy": {
                // The session to remove is named in params. data.session_id is the caller's own (the
                // envelope wins over params), so reading it removed the caller's session instead.
                const doomed = data.params ? data.params.session_id : null;
                if (doomed) {
                    delete sessions[doomed];
                    delete expired_sessions[doomed];
                    unwatch_unused();  // the destroyed session's patchers may have no other watcher
                }
                break;
            }

            // --- Extended Maxobj methods ---
            case "getboxattr":
                getboxattr_handler(data.request_id, data.varname, data.attr_name);
                break;
            case "setboxattr":
                setboxattr_handler(data.varname, data.attr_name, data.attr_value);
                break;
            case "getboxattrnames":
                getboxattrnames_handler(data.request_id, data.varname);
                break;
            case "getattrattr":
                getattrattr_handler(data.request_id, data.varname, data.attr_name, data.attr_attr_name);
                break;
            case "getboxattrattr":
                getboxattrattr_handler(data.request_id, data.varname, data.attr_name, data.attr_attr_name);
                break;
            case "setattrdefault":
                setattrdefault_handler(data.varname, data.attr_name);
                break;
            case "setboxattrdefault":
                setboxattrdefault_handler(data.varname, data.attr_name);
                break;
            case "setvalueof":
                setvalueof_handler(data.varname, data.value);
                break;
            case "getvalueof":
                getvalueof_handler(data.request_id, data.varname);
                break;
            case "attrname_forstylemap":
                attrname_forstylemap_handler(data.request_id, data.varname, data.mapname);
                break;
            case "help_object":
                help_handler(data.varname);
                break;

            // --- Maxobj/Patcher property access ---
            case "get_obj_property":
                get_obj_property(data.request_id, data.varname, data.property);
                break;
            case "set_obj_property":
                set_obj_property(data.varname, data.property, data.value);
                break;
            case "get_patcher_property":
                get_patcher_property(data.request_id, data.property);
                break;

            // --- Patcher extended methods ---
            case "patcher_bringtofront":
                patcher_bringtofront(data.varname);
                break;
            case "patcher_sendtoback":
                patcher_sendtoback(data.varname);
                break;
            case "patcher_newobject":
                patcher_newobject(data.request_id, data.classname, data.args);
                break;
            case "patcher_getlogical":
                patcher_getlogical(data.request_id, data.test_fn);
                break;
            case "patcher_getattr":
                patcher_getattr(data.request_id, data.attr_name);
                break;
            case "patcher_setattr":
                patcher_setattr(data.attr_name, data.attr_value);
                break;
            case "patcher_getattrnames":
                patcher_getattrnames(data.request_id);
                break;
            case "patcher_getattrattr":
                patcher_getattrattr(data.request_id, data.attr_name, data.attr_attr_name);
                break;
            case "patcher_setattrdefault":
                patcher_setattrdefault(data.attr_name);
                break;

            // --- Wind (window) ---
            case "wind_bringtofront":
                wind_bringtofront();
                break;
            case "wind_sendtoback":
                wind_sendtoback();
                break;
            case "wind_scrollto":
                wind_scrollto(data.x, data.y);
                break;
            case "wind_setlocation":
                wind_setlocation(data.left, data.top, data.right, data.bottom);
                break;
            case "wind_get_property":
                wind_get_property(data.request_id, data.property);
                break;
            case "wind_set_property":
                wind_set_property(data.property, data.value);
                break;
            case "wind_get_all":
                wind_get_all(data.request_id);
                break;

            // --- Max singleton ---
            case "max_get_property":
                max_get_property(data.request_id, data.property);
                break;
            case "max_get_all":
                max_get_all(data.request_id);
                break;
            case "max_message":
                max_message_handler(data.message);
                break;
            case "max_getattr":
                max_getattr_handler(data.request_id, data.attr_name);
                break;
            case "max_setattr":
                max_setattr_handler(data.attr_name, data.attr_value);
                break;
            case "max_getattrnames":
                max_getattrnames_handler(data.request_id);
                break;
            case "max_getcolor":
                max_getcolor_handler(data.request_id, data.colorname);
                break;
            case "max_setcolor":
                max_setcolor_handler(data.colorname, data.r, data.g, data.b, data.a);
                break;

            // --- Buffer extended ---
            case "buffer_create":
                buffer_create(data.request_id, data.name, data.duration, data.channels);
                break;
            case "buffer_send":
                buffer_send_msg(data.name, data.message);
                break;
            case "buffer_length":
                buffer_length(data.request_id, data.name);
                break;
            case "buffer_getname":
                buffer_getname(data.request_id, data.name);
                break;
            case "buffer_setname":
                buffer_setname(data.name, data.newname);
                break;

            // --- Dict extended ---
            case "dict_append":
                dict_append(data.name, data.key, data.value);
                break;
            case "dict_contains":
                dict_contains(data.request_id, data.name, data.key);
                break;
            case "dict_remove":
                dict_remove(data.name, data.key);
                break;
            case "dict_replace":
                dict_replace(data.name, data.key, data.value);
                break;
            case "dict_getsize":
                dict_getsize(data.request_id, data.name, data.key);
                break;
            case "dict_gettype":
                dict_gettype(data.request_id, data.name, data.key);
                break;
            case "dict_getnames":
                dict_getnames(data.request_id);
                break;
            case "dict_clone":
                dict_clone(data.request_id, data.name, data.newname);
                break;
            case "dict_stringify":
                dict_stringify(data.request_id, data.name);
                break;
            case "dict_parse":
                dict_parse(data.name, data.json);
                break;
            case "dict_setparse":
                dict_setparse(data.name, data.key, data.value);
                break;
            case "dict_readany":
                dict_readany(data.name, data.filename);
                break;
            case "dict_writeagain":
                dict_writeagain(data.name);
                break;
            case "dict_export_yaml":
                dict_export_yaml(data.name, data.filename);
                break;
            case "dict_import_yaml":
                dict_import_yaml(data.name, data.filename);
                break;
            case "dict_push_to_coll":
                dict_push_to_coll(data.name, data.coll_name);
                break;
            case "dict_pull_from_coll":
                dict_pull_from_coll(data.name, data.coll_name);
                break;

            case "snapshot_call":
                check_protected_patcher();
                send_response(data.request_id, snapshot_call(data.method, data.args || []));
                break;
            // --- SnapshotAPI extended ---

            // --- PolyBuffer ---
            case "polybuffer_info":
                polybuffer_info(data.request_id, data.name);
                break;
            case "polybuffer_dump":
                polybuffer_dump(data.request_id, data.name);
                break;
            case "polybuffer_getbufferlist":
                polybuffer_getbufferlist(data.request_id, data.name);
                break;
            case "polybuffer_send":
                polybuffer_send(data.name, data.index, data.message);
                break;
            case "polybuffer_readfolder":
                polybuffer_readfolder(data.name, data.path);
                break;
            case "polybuffer_writefolder":
                polybuffer_writefolder(data.name, data.path);
                break;
            case "polybuffer_append":
                polybuffer_append(data.name, data.filepath);
                break;
            case "polybuffer_appendempty":
                polybuffer_appendempty(data.name, data.duration, data.channels);
                break;
            case "polybuffer_clear":
                polybuffer_clear(data.name);
                break;

            // --- Listeners ---
            case "listener_create":
                listener_create(data.request_id, data.varname, data.attr_name);
                break;
            case "listener_getvalue":
                listener_getvalue(data.request_id, data.listener_id);
                break;
            case "listener_setvalue":
                listener_setvalue(data.listener_id, data.value);
                break;
            case "listener_setvalue_silent":
                listener_setvalue_silent(data.listener_id, data.value);
                break;
            case "listener_destroy":
                listener_destroy(data.listener_id);
                break;

            // --- ParameterInfoProvider / ParameterListener ---
            case "param_info_getnames":
                param_info_getnames(data.request_id);
                break;
            case "param_info_getinfo":
                param_info_getinfo(data.request_id, data.param_name);
                break;
            case "param_listener_create":
                param_listener_create(data.request_id, data.param_name);
                break;
            case "param_listener_getvalue":
                param_listener_getvalue(data.request_id, data.listener_id);
                break;
            case "param_listener_setvalue":
                param_listener_setvalue(data.listener_id, data.value);
                break;
            case "param_listener_destroy":
                param_listener_destroy(data.listener_id);
                break;

            // --- Global ---
            case "global_sendnamed":
                global_sendnamed(data.name, data.message);
                break;

            // --- LiveAPI extended ---
            case "lapi_get_property":
                lapi_get_property(data.request_id, data.path, data.property);
                break;
            case "lapi_get_all_properties":
                lapi_get_all_properties(data.request_id, data.path);
                break;
            case "lapi_set_mode":
                lapi_set_mode(data.path, data.mode);
                break;
            case "lapi_set_property_name":
                lapi_set_property_name(data.path, data.property);
                break;

            // --- Buffer remaining ---
            case "buffer_freepeer":
                buffer_freepeer(data.name);
                break;
            case "buffer_getattr":
                buffer_getattr(data.request_id, data.name, data.attr_name);
                break;
            case "buffer_setattr":
                buffer_setattr(data.name, data.attr_name, data.value);
                break;

            // --- Dict remaining ---
            case "dict_freepeer":
                dict_freepeer(data.name);
                break;

            // --- PolyBuffer remaining ---
            case "polybuffer_open":
                polybuffer_open(data.name);
                break;
            case "polybuffer_wclose":
                polybuffer_wclose(data.name);
                break;
            case "polybuffer_print":
                polybuffer_print(data.name);
                break;
            case "polybuffer_getshortname":
                polybuffer_getshortname(data.request_id, data.name, data.filename);
                break;

            // --- File class ---
            case "file_open":
                file_open(data.request_id, data.filename, data.access, data.typelist);
                break;
            case "file_open_dialog":
                file_open_dialog(data.request_id, data.typelist);
                break;
            case "file_close":
                file_close(data.file_id);
                break;
            case "file_readline":
                file_readline(data.request_id, data.file_id);
                break;
            case "file_readstring":
                file_readstring(data.request_id, data.file_id, data.count);
                break;
            case "file_readchars":
                file_readchars(data.request_id, data.file_id, data.count);
                break;
            case "file_readbytes":
                file_readbytes(data.request_id, data.file_id, data.count);
                break;
            case "file_readfloat32":
                file_readfloat32(data.request_id, data.file_id);
                break;
            case "file_readfloat64":
                file_readfloat64(data.request_id, data.file_id);
                break;
            case "file_readint16":
                file_readint16(data.request_id, data.file_id);
                break;
            case "file_readint32":
                file_readint32(data.request_id, data.file_id);
                break;
            case "file_writeline":
                file_writeline(data.file_id, data.line);
                break;
            case "file_writestring":
                file_writestring(data.file_id, data.str);
                break;
            case "file_writechars":
                file_writechars(data.file_id, data.data);
                break;
            case "file_writebytes":
                file_writebytes(data.file_id, data.data);
                break;
            case "file_writefloat32":
                file_writefloat32(data.file_id, data.value);
                break;
            case "file_writefloat64":
                file_writefloat64(data.file_id, data.value);
                break;
            case "file_writeint16":
                file_writeint16(data.file_id, data.value);
                break;
            case "file_writeint32":
                file_writeint32(data.file_id, data.value);
                break;
            case "file_get_property":
                file_get_property(data.request_id, data.file_id, data.property);
                break;
            case "file_set_property":
                file_set_property(data.file_id, data.property, data.value);
                break;

            // --- Folder class ---
            case "folder_open":
                folder_open(data.request_id, data.pathname);
                break;
            case "folder_next":
                folder_next(data.request_id, data.folder_id);
                break;
            case "folder_reset":
                folder_reset(data.folder_id);
                break;
            case "folder_close":
                folder_close(data.folder_id);
                break;
            case "folder_get_property":
                folder_get_property(data.request_id, data.folder_id, data.property);
                break;
            case "folder_set_property":
                folder_set_property(data.folder_id, data.property, data.value);
                break;

            // --- SQLite ---
            case "sqlite_open":
                sqlite_open(data.request_id, data.filename);
                break;
            case "sqlite_close":
                sqlite_close(data.db_id);
                break;
            case "sqlite_exec":
                sqlite_exec(data.request_id, data.db_id, data.sql);
                break;
            case "sqlite_starttransaction":
                sqlite_starttransaction(data.db_id);
                break;
            case "sqlite_endtransaction":
                sqlite_endtransaction(data.db_id);
                break;

            // --- Task ---
            case "task_create":
                task_create(data.request_id, data.fn_body, data.interval, data.repeat_count);
                break;
            case "task_execute":
                task_execute(data.task_id);
                break;
            case "task_schedule":
                task_schedule(data.task_id, data.delay);
                break;
            case "task_repeat":
                task_repeat(data.task_id, data.interval, data.repeat_count);
                break;
            case "task_cancel":
                task_cancel(data.task_id);
                break;
            case "task_destroy":
                task_destroy(data.task_id);
                break;
            case "task_get_property":
                task_get_property(data.request_id, data.task_id, data.property);
                break;
            case "task_set_property":
                task_set_property(data.task_id, data.property, data.value);
                break;

            // --- Global shared data ---
            case "global_create":
                global_create(data.request_id, data.name);
                break;
            case "global_set":
                global_set(data.name, data.key, data.value);
                break;
            case "global_get":
                global_get(data.request_id, data.name, data.key);
                break;

            // --- MaxString ---
            case "maxstring_get":
                maxstring_get(data.request_id, data.name);
                break;

            // --- MGraphics ---
            case "mgraphics_call":
                mgraphics_call(data.request_id, data.varname, data.method, data.args);
                break;
            case "mgraphics_batch":
                mgraphics_batch(data.request_id, data.varname, data.commands);
                break;
            case "mgraphics_get_property":
                mgraphics_get_property(data.request_id, data.varname, data.property);
                break;
            case "mgraphics_set_property":
                mgraphics_set_property(data.varname, data.property, data.value);
                break;
            case "mgraphics_refresh":
                mgraphics_refresh(data.varname);
                break;

            // --- Sketch ---
            case "sketch_call":
                sketch_call(data.request_id, data.varname, data.method, data.args);
                break;
            case "sketch_batch":
                sketch_batch(data.request_id, data.varname, data.commands);
                break;
            case "sketch_get_property":
                sketch_get_property(data.request_id, data.varname, data.property);
                break;
            case "sketch_set_property":
                sketch_set_property(data.varname, data.property, data.value);
                break;

            // --- Image ---
            case "image_create":
                image_create(data.request_id, data.filename);
                break;
            case "image_call":
                image_call(data.request_id, data.image_id, data.method, data.args);
                break;
            case "image_get_property":
                image_get_property(data.request_id, data.image_id, data.property);
                break;
            case "image_destroy":
                image_destroy(data.image_id);
                break;

            // --- JitterObject ---
            case "jitter_object_create":
                jitter_object_create(data.request_id, data.classname, data.args);
                break;
            case "jitter_object_call":
                jitter_object_call(data.request_id, data.jitter_id, data.method, data.args);
                break;
            case "jitter_object_get":
                jitter_object_get(data.request_id, data.jitter_id, data.property);
                break;
            case "jitter_object_set":
                jitter_object_set(data.jitter_id, data.property, data.value);
                break;
            case "jitter_object_destroy":
                jitter_object_destroy(data.jitter_id);
                break;

            // --- JitterMatrix ---
            case "jitter_matrix_create":
                jitter_matrix_create(data.request_id, data.name, data.planecount, data.type, data.dim);
                break;
            case "jitter_matrix_call":
                jitter_matrix_call(data.request_id, data.matrix_id, data.method, data.args);
                break;
            case "jitter_matrix_get":
                jitter_matrix_get(data.request_id, data.matrix_id, data.property);
                break;
            case "jitter_matrix_set":
                jitter_matrix_set(data.matrix_id, data.property, data.value);
                break;
            case "jitter_matrix_getcell":
                jitter_matrix_getcell(data.request_id, data.matrix_id, data.coords);
                break;
            case "jitter_matrix_setcell":
                jitter_matrix_setcell(data.matrix_id, data.coords, data.values);
                break;
            case "jitter_matrix_destroy":
                jitter_matrix_destroy(data.matrix_id);
                break;

            // --- JitterListener ---
            case "jitter_listener_create":
                jitter_listener_create(data.request_id, data.jitter_id, data.attr_name);
                break;
            case "jitter_listener_destroy":
                jitter_listener_destroy(data.listener_id);
                break;

            // --- XMLHttpRequest ---
            case "xhr_create":
                xhr_create(data.request_id);
                break;
            case "xhr_open":
                xhr_open(data.xhr_id, data.method, data.url, data.async);
                break;
            case "xhr_set_header":
                xhr_set_header(data.xhr_id, data.header, data.value);
                break;
            case "xhr_send":
                xhr_send(data.request_id, data.xhr_id, data.body);
                break;
            case "xhr_abort":
                xhr_abort(data.xhr_id);
                break;
            case "xhr_get_response":
                xhr_get_response(data.request_id, data.xhr_id);
                break;
            case "xhr_get_property":
                xhr_get_property(data.request_id, data.xhr_id, data.property);
                break;
            case "xhr_set_property":
                xhr_set_property(data.xhr_id, data.property, data.value);
                break;
            case "xhr_destroy":
                xhr_destroy(data.xhr_id);
                break;

            // --- jsthis access on target objects ---
            case "jsthis_call":
                jsthis_call(data.request_id, data.varname, data.method, data.args);
                break;
            case "jsthis_get":
                jsthis_get(data.request_id, data.varname, data.property);
                break;
            case "jsthis_set":
                jsthis_set(data.varname, data.property, data.value);
                break;

            default:
                outlet(1, "response", JSON.stringify({
                    id: data.id || null,
                    success: false,
                    result: null,
                    errors: ["Unknown action: " + data.action]
                }));
                return; // Don't send void response
        }
    } catch (e) {
        // Error during handler execution. A batch that failed half way still added boxes: keep the state.
        save_session_state(_sess, _pstate);
        outlet(1, "response", JSON.stringify({
            id: data.id || null,
            success: false,
            result: null,
            errors: [e.message || String(e)]
        }));
        return; // Don't send void response
    }

    // Send void response for handlers that don't send their own via outlet
    // Request handlers (get_objects_in_patch, add_object, etc.) already called
    // outlet(1, "response", ...) with legacy format — node.script wraps those
    if (VOID_ACTIONS[data.action] && data.id) {
        outlet(1, "response", JSON.stringify({
            id: data.id,
            success: true,
            result: null,
            errors: []
        }));
    }

    save_session_state(_sess, _pstate);
    // Periodic session cleanup
    if (Math.random() < 0.01) cleanup_sessions();
}

// Save the working globals back to the session. The layout counters go to the state of the patcher they were
// loaded from (pstate): after es / xs, current_patcher is another patcher, and writing the old patcher's
// counters into its state made the next add there start below the wrong box.
function save_session_state(sess, pstate) {
    sess.patcher = current_patcher;
    if (current_patcher !== root_patcher) delete expired_sessions[_active_session_id];
    sess.stack = patcher_stack;
    pstate.avoid_rect = avoid_rect_called;
    pstate.obj_counter = objects_added_counter;
    pstate.msp_counter = msp_objects_counter;
    pstate.last_bottom = last_bottom;
}

// Rect cache for the overlap search during a batch. Reading .rect off every box after each add made a
// batch O(n^2) in property reads: 300 adds 0.23 s, 600 2.37 s, 1000 12.98 s (probe 2026-11-27). The cache
// holds plain numbers for the patcher being edited; any op that can move or remove boxes drops it.
let batch_rect_cache = null;
let in_batch = false;
const RECT_SAFE_ACTIONS = new Set(["add_object", "connect_objects", "disconnect_objects", "send_message_to_object",
    "send_bang_to_object", "set_number", "get_avoid_rect_position", "set_message_text", "setvalueof"]);

function batch_rects() {
    if (!in_batch) return null;
    if (!batch_rect_cache || batch_rect_cache.patcher !== current_patcher) {
        batch_rect_cache = {patcher: current_patcher, list: [], rows: new Map(), tall: []};
        let it = current_patcher.firstobject;
        while (it) {
            if (it.rect) cache_rect(batch_rect_cache, it, it.rect.slice());
            it = it.nextobject;
        }
    }
    return batch_rect_cache;
}

// The cache also files each rect under every RECT_BAND-high band of y it spans, so the overlap search reads the
// bands of one row instead of every rect in the patch (F-29: 1000 adds visited 500499 rects). A rect spanning
// more than 64 bands, or with a non-finite edge, goes in tall, which every search reads.
const RECT_BAND = 50;
function cache_rect(c, obj, r) {
    const e = {obj: obj, r: r};
    c.list.push(e);
    const lo = Math.floor(Math.min(r[1], r[3]) / RECT_BAND), hi = Math.floor(Math.max(r[1], r[3]) / RECT_BAND);
    if (!(hi - lo <= 64)) { c.tall.push(e); return; }
    for (let b = lo; b <= hi; b++) {
        const row = c.rows.get(b);
        if (row) row.push(e); else c.rows.set(b, [e]);
    }
}

// Rects other than obj's that may overlap the band y..y+h. A rect in two bands comes back twice; first_free_x
// gives the same x with or without the copy.
function row_rects(c, obj, y, h) {
    const out = [];
    const lo = Math.floor(y / RECT_BAND), hi = Math.floor((y + h) / RECT_BAND);
    const groups = hi - lo <= 64 ? [c.tall] : [c.list];
    if (groups[0] === c.tall) for (let b = lo; b <= hi; b++) if (c.rows.has(b)) groups.push(c.rows.get(b));
    for (const g of groups) for (const e of g) if (e.obj !== obj) out.push(e.r);
    return out;
}

function batch_operations(request_id, operations, stop_on_error) {
    in_batch = true;
    batch_rect_cache = null;
    try {
        return batch_operations_inner(request_id, operations, stop_on_error);
    } finally {
        in_batch = false;
        batch_rect_cache = null;
    }
}

function batch_operations_inner(request_id, operations, stop_on_error) {
    if (stop_on_error === undefined) stop_on_error = true;
    var results = [];
    var errors = [];
    var completed = 0;

    for (var i = 0; i < operations.length; i++) {
        var op = operations[i];
        if (!op.action) {
            errors.push({index: i, action: null, error: "Missing 'action' field. Batch format: {action: '...', params: {varname: '...', ...}}"});
            results.push(null);
            if (stop_on_error) break;
            continue;
        }
        var sub_data = op.params ? Object.assign({}, op.params) : {};
        sub_data.action = op.action;
        // Use dummy request_id so sub-op outlet responses don't steal the batch connection
        sub_data.request_id = "_batch_" + i;

        if (!RECT_SAFE_ACTIONS.has(op.action) &&
            !(op.action === "set_object_attribute" && String(sub_data.attr_name || "").indexOf("rect") < 0)) {
            batch_rect_cache = null;
        }
        try {
            var result = execute_single_action(sub_data);
            results.push(result);
            completed++;
        } catch (e) {
            errors.push({index: i, action: op.action, error: e.message || String(e)});
            results.push(null);
            if (stop_on_error) break;
        }
    }

    send_response(request_id, {
        completed: completed,
        total: operations.length,
        results: results,
        errors: errors
    });
}

// Actions that modify the patcher — require protection check
var MUTATION_ACTIONS = {
    "add_object": true, "remove_object": true, "connect_objects": true,
    "disconnect_objects": true, "set_object_attribute": true, "set_message_text": true,
    "move_object": true, "autofit_existing": true, "create_subpatcher": true,
    "add_subpatcher_io": true, "recreate_with_args": true, "encapsulate": true,
    "set_object_hidden": true, "set_patch_lock_state": true,
    "patcher_setattr": true, "patcher_setattrdefault": true, "setboxattr": true, "setboxattrdefault": true,
    "setattrdefault": true, "set_obj_property": true, "set_cord_color": true, "set_cord_shape": true, "hiddenconnect": true,
    "patcher_newobject": true, "patcher_clean": true, "assign_varnames": true,
    "patcher_bringtofront": true, "patcher_sendtoback": true
};

function execute_single_action(data) {
    // Check patcher protection for mutations
    if (MUTATION_ACTIONS[data.action]) {
        check_protected_patcher();
    }

    switch (data.action) {
        case "get_avoid_rect_position":
            get_avoid_rect_position(data.request_id);
            return null;
        case "add_object":
            return add_object(data.position[0], data.position[1], data.obj_type, data.args || [], data.varname, data.request_id);
        case "remove_object":
            remove_object(data.varname, data.ignore_missing); return null;
        case "connect_objects":
            connect_objects(data.src_varname, data.outlet_idx || 0, data.dst_varname, data.inlet_idx || 0); return null;
        case "disconnect_objects":
            disconnect_objects(data.src_varname, data.outlet_idx || 0, data.dst_varname, data.inlet_idx || 0); return null;
        case "set_object_attribute":
            set_object_attribute(data.varname, data.attr_name, data.attr_value); return null;
        case "set_message_text":
            set_message_text(data.varname, data.new_text); return null;
        case "send_message_to_object":
            // As the single action does: a batch used to drop the inlet and send to inlet 0.
            if (data.inlet) {
                check_protected_patcher();
                send_message_to_inlet(data.varname, data.inlet, data.message);
            } else {
                send_message_to_object(data.varname, data.message);
            }
            return null;
        case "send_bang_to_object":
            send_bang_to_object(data.varname); return null;
        case "set_number":
            set_number(data.varname, data.num); return null;
        case "move_object":
            return move_object(data.request_id, data.varname || data.var_name, data.x, data.y);
        case "autofit_existing":
            autofit_existing(data.varname || data.var_name); return null;
        case "create_subpatcher":
            create_subpatcher(data.position[0], data.position[1], data.name || "subpatch", data.varname || data.var_name); return null;
        case "add_subpatcher_io":
            add_subpatcher_io(data.position[0], data.position[1], data.io_type, data.varname || data.var_name, data.comment || ""); return null;
        case "patcher_setattr":
            patcher_setattr(data.attr_name, data.attr_value); return null;
        case "patcher_getattr":
            return patcher_getattr(data.request_id, data.attr_name);
        case "patcher_getattrnames":
            return patcher_getattrnames(data.request_id);
        default:
            throw new Error("Unknown batch action: " + data.action);
    }
}

// function fetch_test(request_id) {
// 	var str = get_patcher_objects(request_id)
// 	//outlet(1, request_id)
// }

// --- C++ Reimplementation Handlers ---

function get_patch_dirty(request_id) {
    var w = current_patcher.wind;
    send_response(request_id, {dirty: w ? (w.dirty ? true : false) : false});
}

function get_patch_lock_state(request_id) {
    send_response(request_id, {locked: current_patcher.locked ? true : false});
}

function set_patch_lock_state(locked) {
    current_patcher.locked = locked ? 1 : 0;
}

function get_object_hidden(request_id, varname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    send_response(request_id, {varname: varname, hidden: obj.hidden ? true : false});
}

function set_object_hidden_handler(varname, hidden) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    obj.hidden = hidden ? 1 : 0;
}

function redraw_object_handler(varname) {
    const obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    // Few boxes have a redraw method (a number box has none); v8ui and jsui redraw on "refresh".
    if (obj.understands("redraw")) obj.message("redraw");
    else if (obj.understands("refresh")) obj.message("refresh");
    else throw new Error(obj.maxclass + " has no redraw or refresh method; Max redraws it on its own");
}

function get_object_io_info(request_id, varname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var inputs = {};
    var outputs = {};
    var pc = obj.patchcords;
    if (pc && pc.inputs) {
        for (var i = 0; i < pc.inputs.length; i++) {
            var inlet = pc.inputs[i].dstinlet;
            if (!inputs[inlet]) inputs[inlet] = 0;
            inputs[inlet]++;
        }
    }
    if (pc) {
        for (const c of out_cords(obj)) {
            const outlet_n = c.srcoutlet;
            if (!outputs[outlet_n]) outputs[outlet_n] = 0;
            outputs[outlet_n]++;
        }
    }
    send_response(request_id, {
        varname: varname,
        maxclass: obj.maxclass,
        num_inlets: Math.max(Object.keys(inputs).length, 1),
        num_outlets: Math.max(Object.keys(outputs).length, 1),
        inlet_connections: inputs,
        outlet_connections: outputs
    });
}

function get_object_value(request_id, varname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var mc = obj.maxclass;
    if (mc && mc.indexOf("~") >= 0 && !VALUE_CLASSES[mc]) {
        send_error_response(request_id, mc + " is a signal object — getvalueof() is not meaningful. Read a downstream number/flonum instead");
        return;
    }
    var val = obj.getvalueof();
    send_response(request_id, {varname: varname, value: val, maxclass: mc});
}

function assign_varnames_handler(request_id) {
    // Name every unnamed box "obj-<index>", the label ls shows for it (index in listing order), so a
    // name read from ls can be used once avn has run. ls itself no longer names boxes.
    let index = 0;
    const assigned = [];
    current_patcher.apply(obj => {
        const vn = obj.varname || "";
        if (vn.substring(0, 8) === "maxmcpid") return;
        if (!vn) {
            obj.varname = listing_label(index);  // the label ls showed, suffix included
            assigned.push(obj.varname);
        }
        index++;
    });
    send_response(request_id, {assigned: assigned.length, names: assigned});
}

function get_patchlines_handler(request_id) {
    var patchlines = [];
    current_patcher.apply(function(obj) {
        if (obj.maxclass && obj.maxclass !== "patchline" && obj.patchcords) {
            const cords = out_cords(obj);
            if (cords.length) {
                for (let i = 0; i < cords.length; i++) {
                    const c = cords[i];
                    patchlines.push({
                        src_varname: obj.varname || "",
                        src_outlet: c.srcoutlet,
                        dst_varname: c.dstobject ? (c.dstobject.varname || "") : "",
                        dst_inlet: c.dstinlet
                    });
                }
            }
        }
    });
    send_response(request_id, patchlines);
}

function get_boxtext_handler(request_id, varname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    send_response(request_id, {varname: varname, text: obj.boxtext || ""});
}

// --- LiveAPI Handlers ---

function lapi_get(request_id, path, property) {
    var api = new LiveAPI(path);
    if (!api.valid) { send_error_response(request_id, "Invalid LOM path: " + path); return; }
    var raw = api.get(property);
    var value = [];
    for (var i = 0; i < raw.length; i++) value.push(raw[i]);
    if (value.length === 1) value = value[0];
    send_response(request_id, {path: path, property: property, value: value, type: api.type});
}

function lapi_getstring(request_id, path, property) {
    var api = new LiveAPI(path);
    if (!api.valid) { send_error_response(request_id, "Invalid LOM path: " + path); return; }
    var value = api.getstring(property);
    send_response(request_id, {path: path, property: property, value: value, type: api.type});
}

function lapi_set(path, property, value) {
    var api = new LiveAPI(path);
    if (!api.valid) throw new Error("Invalid LOM path: " + path);
    api.set(property, value);
}

function lapi_call(request_id, path, func_name, func_args) {
    var api = new LiveAPI(path);
    if (!api.valid) { send_error_response(request_id, "Invalid LOM path: " + path); return; }
    var result;
    if (func_args && func_args.length > 0) {
        var call_args = [func_name].concat(func_args);
        result = api.call.apply(api, call_args);
    } else {
        result = api.call(func_name);
    }
    send_response(request_id, {path: path, "function": func_name, result: result});
}

function lapi_getcount(request_id, path, child_type) {
    var api = new LiveAPI(path);
    if (!api.valid) { send_error_response(request_id, "Invalid LOM path: " + path); return; }
    var count = api.getcount(child_type);
    send_response(request_id, {path: path, child_type: child_type, count: count});
}

function lapi_children(request_id, path) {
    var api = new LiveAPI(path);
    if (!api.valid) { send_error_response(request_id, "Invalid LOM path: " + path); return; }
    var raw = api.children;
    var children = [];
    if (raw) { for (var i = 0; i < raw.length; i++) children.push(raw[i]); }
    send_response(request_id, {path: path, type: api.type, children: children});
}

function lapi_info(request_id, path) {
    var api = new LiveAPI(path);
    if (!api.valid) { send_error_response(request_id, "Invalid LOM path: " + path); return; }
    var children = [];
    if (api.children) { for (var i = 0; i < api.children.length; i++) children.push(api.children[i]); }
    send_response(request_id, {
        path: api.unquotedpath,
        type: api.type,
        id: api.id,
        children: children,
        info: api.info
    });
}

function lapi_navigate(request_id, path) {
    var api = new LiveAPI(path);
    if (!api.valid) { send_error_response(request_id, "Invalid LOM path: " + path); return; }
    var children = [];
    if (api.children) { for (var i = 0; i < api.children.length; i++) children.push(api.children[i]); }
    send_response(request_id, {
        path: api.unquotedpath,
        type: api.type,
        id: api.id,
        children: children
    });
}

function understands_handler(request_id, varname, msg) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    send_response(request_id, {varname: varname, message: msg, understands: obj.understands(msg) ? true : false});
}

function messnamed_handler(name, msg) {
    // max.messnamed does not exist in v8 ("max.messnamed is not a function"); the global does.
    messnamed.apply(null, [name].concat(parse_message_args(msg)));
}

function param_info_handler(request_id, device_path) {
    if (!device_path) device_path = "this_device";
    var api = new LiveAPI(device_path);
    if (!api.valid) { send_error_response(request_id, "Invalid path: " + device_path); return; }
    var param_count = api.getcount("parameters");
    var params = [];
    for (var i = 0; i < param_count; i++) {
        var papi = new LiveAPI(device_path + " parameters " + i);
        if (papi.valid) {
            params.push({
                index: i,
                name: papi.getstring("name"),
                value: papi.get("value")[0],
                min: papi.get("min")[0],
                max: papi.get("max")[0],
                default_value: papi.get("default_value")[0],
                is_quantized: papi.get("is_quantized")[0]
            });
        }
    }
    send_response(request_id, params);
}

// --- Buffer Handlers ---

function buffer_info(request_id, name) {
    var buf = new Buffer(name);
    send_response(request_id, {
        name: name,
        length_ms: buf.length(),
        channelcount: buf.channelcount(),
        framecount: buf.framecount()
    });
}

function buffer_peek(request_id, name, channel, frame) {
    var buf = new Buffer(name);
    var value = buf.peek(channel, frame);
    send_response(request_id, {name: name, channel: channel, frame: frame, value: value});
}

function buffer_poke(name, channel, frame, value) {
    var buf = new Buffer(name);
    buf.poke(channel, frame, value);
}

// --- Dict Handlers ---

function dict_get(request_id, name, key) {
    const d = named_dict(name);
    var value = d.get(key);
    send_response(request_id, {name: name, key: key, value: value});
}

function dict_set(name, key, value) {
    const d = named_dict(name);
    d.set(key, value);
}

function dict_keys(request_id, name) {
    const d = named_dict(name);
    var raw = d.getkeys();
    var result = [];
    if (raw) {
        if (typeof raw === "string") {
            result.push(raw);
        } else {
            for (var i = 0; i < raw.length; i++) result.push(raw[i]);
        }
    }
    send_response(request_id, {name: name, keys: result});
}

function dict_export(request_id, name) {
    const d = named_dict(name);
    send_response(request_id, {name: name, data: d.stringify()});
}

function dict_import(name, data) {
    const d = named_dict(name);
    d.parse(typeof data === "string" ? data : JSON.stringify(data));
}

function dict_clear(name) {
    const d = named_dict(name);
    d.clear();
}

// --- Patcher Utility Handlers ---

function patcher_save(request_id, filepath) {
    check_protected_patcher();  // with no target the session sits on the agent patcher: never write it
    const name = current_patcher.name || "(untitled)";
    if (!current_patcher.filepath) {
        // "write" on a patcher without a file opens a macOS Save panel in another process that blocks the
        // agent until Max is force-quit (2026-11-05). Refuse instead; the JS API has no silent save-as.
        throw new Error(`REFUSED: '${name}' has no file, and saving it would open a blocking Save panel. `
            + "Make a file-backed patcher with 'max9cli np <path>', and build there.");
    }
    // Max writes after this handler returns: the CLI waits for the file to change before reporting.
    current_patcher.message("write");
    send_response(request_id, {saved: true, filepath: current_patcher.filepath, patcher: name});
}

function patcher_clean_handler() {
    current_patcher.message("clean");
}

function patcher_find(request_id, query, by) {
    var results = [];
    current_patcher.applydeep(function(obj) {
        if (!obj.maxclass || obj.maxclass === "patchline") return;
        var match = false;
        if (by === "class" && obj.maxclass === query) match = true;
        else if (by === "varname" && obj.varname === query) match = true;
        else if (by === "text") {
            var t = obj.boxtext || obj.maxclass || "";
            if (t.indexOf(query) !== -1) match = true;
        }
        if (match) {
            results.push({
                varname: obj.varname || "",
                maxclass: obj.maxclass,
                text: obj.boxtext || "",
                rect: obj.rect ? [obj.rect[0], obj.rect[1], obj.rect[2], obj.rect[3]] : []
            });
        }
    });
    send_response(request_id, results);
}

function hiddenconnect_handler(src_varname, outlet_idx, dst_varname, inlet_idx) {
    var src = current_patcher.getnamed(src_varname);
    var dst = current_patcher.getnamed(dst_varname);
    if (!src) throw new Error("Source not found: " + src_varname);
    if (!dst) throw new Error("Destination not found: " + dst_varname);
    current_patcher.hiddenconnect(src, outlet_idx, dst, inlet_idx);
}

function add_object(x, y, type, args, var_name, request_id) {
    // Preflight check: require get_avoid_rect_position to be called first
    if (!avoid_rect_called) {
        throw new Error("PREFLIGHT REQUIRED: Run 'max9cli pos' (get_avoid_rect_position) before placing objects with ao. Or use ac/chain/am which auto-preflight.");
    }

    // Auto-position: y == -1 means "place below last object"
    if (y === -1) {
        if (last_bottom >= 0) {
            y = last_bottom + AUTO_POSITION_GAP;
        } else {
            // No previous object — start at a reasonable default
            y = 100;
        }
    }

    var new_obj;

    // For float-sensitive objects, construct boxtext manually to preserve decimal points
    if (FLOAT_SENSITIVE_OBJECTS[type] && args.length > 0) {
        var formatted_args = [];
        for (var i = 0; i < args.length; i++) {
            formatted_args.push(format_float_arg(args[i]));
        }
        var boxtext = type + " " + formatted_args.join(" ");
        new_obj = current_patcher.newdefault(x, y, boxtext);
    } else {
        new_obj = current_patcher.newdefault(x, y, type, args);
    }

    // Check for jbogus - object doesn't exist
    if (new_obj.maxclass === "jbogus") {
        current_patcher.remove(new_obj);
        var bogus_result = {
            "success": false,
            "error": "OBJECT DOES NOT EXIST: '" + type + "' is not a valid Max object."
        };
        // Throw only: the caller (anything() or the batch) reports it. Sending a reply here as well gave one
        // request two replies.
        throw new Error(bogus_result.error);
    }

    new_obj.varname = var_name;
    if (type == "message" || type == "comment" || type == "flonum") {
        new_obj.message("set", args);
    }
    // Auto-fit width based on text content
    autofit_object(new_obj, type, args);
    if (in_batch && batch_rect_cache && batch_rect_cache.patcher === current_patcher) {
        const l = batch_rect_cache.list;
        if (!l.length || l[l.length - 1].obj !== new_obj) cache_rect(batch_rect_cache, new_obj, new_obj.rect.slice());
    }

    // Read actual bounding rect after creation + autofit
    var rect = new_obj.rect;
    var obj_y = rect[1];
    var obj_height = rect[3] - rect[1];
    var obj_width = rect[2] - rect[0];

    // Update last_bottom for sequential auto-positioning
    var bottom_edge = rect[3];
    if (bottom_edge > last_bottom) {
        last_bottom = bottom_edge;
    }

    var warnings = [];

    // Check for large patch (every N objects)
    var large_patch_warning = check_large_patch_warning();
    if (large_patch_warning) {
        warnings.push(large_patch_warning);
    }

    // Check if this is an MSP object and if we should run signal safety check
    var do_signal_safety = false;
    if (type.charAt(type.length - 1) === "~") {
        msp_objects_counter++;
        if (msp_objects_counter >= MSP_SAFETY_CHECK_INTERVAL) {
            msp_objects_counter = 0;
            do_signal_safety = true;
        }
    }

    // Build result with rect + patcher info
    var patcher_name = current_patcher.name || "(unsaved)";
    var result_data = {
        "success": true,
        "varname": var_name,
        "rect": [rect[0], obj_y, obj_width, obj_height],
        "bottom": bottom_edge,
        "patcher": patcher_name
    };
    if (warnings.length > 0) {
        result_data["warnings"] = warnings;
    }

    // In batch context, return result_data directly (don't send via outlet)
    var is_batch = request_id && (typeof request_id === "string") && request_id.indexOf("_batch_") === 0;

    if (do_signal_safety && !is_batch) {
        // Route to signal safety check, which will send the response
        run_signal_safety_for_add_object(request_id, warnings, result_data);
    } else if (!is_batch) {
        var result = {"request_id": request_id, "results": result_data};
        outlet(1, "response", JSON.stringify(result));
    }
    // Return result_data so batch_operations can capture it
    return result_data;
}

function run_signal_safety_for_add_object(request_id, existing_warnings, result_data) {
    var warnings = [];
    var signal_objects = {};
    var signal_connections = [];
    var objects_to_check = [];

    // Collect signal objects and connections
    current_patcher.apply(function(obj) {
        var mc = obj.maxclass;
        if (!mc || mc === "patchline") return;

        if (mc.charAt(mc.length - 1) === "~") {
            var vn = obj.varname;
            if (!vn) {
                vn = "sig-" + Math.floor(Math.random() * 100000);
                obj.varname = vn;
            }
            signal_objects[vn] = { maxclass: mc, varname: vn };

            // [*~] reports maxclass "times~" (rules/object-gotchas.md): "*~" alone never matched
            if (mc === "*~" || mc === "times~" || mc === "comb~") {
                objects_to_check.push(vn);
            }

            var out_cords = obj.patchcords.outputs;
            if (out_cords) {
                for (var i = 0; i < out_cords.length; i++) {
                    var dst = out_cords[i].dstobject;
                    var dst_mc = dst.maxclass;
                    if (dst_mc && dst_mc.charAt(dst_mc.length - 1) === "~") {
                        var dst_vn = dst.varname || "sig-" + Math.floor(Math.random() * 100000);
                        if (!dst.varname) dst.varname = dst_vn;
                        signal_connections.push({
                            src_varname: vn, src_maxclass: mc,
                            dst_varname: dst_vn, dst_maxclass: dst_mc
                        });
                    }
                }
            }
        }
    });

    // Build adjacency list for cycle detection
    var adj = {};
    for (var i = 0; i < signal_connections.length; i++) {
        var conn = signal_connections[i];
        if (!adj[conn.src_varname]) adj[conn.src_varname] = [];
        adj[conn.src_varname].push({ dst_varname: conn.dst_varname, dst_maxclass: conn.dst_maxclass });
    }

    // Detect feedback loops
    var visited = {};
    var rec_stack = {};

    function detect_cycle(node, path) {
        if (rec_stack[node]) {
            var cycle_start = path.indexOf(node);
            var cycle_path = path.slice(cycle_start);
            var has_tapin = false, tapin_is_direct = false;

            for (var i = 0; i < cycle_path.length; i++) {
                var curr_obj = signal_objects[cycle_path[i]];
                if (curr_obj && curr_obj.maxclass === "tapin~") {
                    has_tapin = true;
                    var prev_idx = (i === 0) ? cycle_path.length - 1 : i - 1;
                    var prev_obj = signal_objects[cycle_path[prev_idx]];
                    if (prev_obj && prev_obj.maxclass === "tapout~") tapin_is_direct = true;
                }
            }

            if (!(has_tapin && tapin_is_direct)) {
                warnings.push({ type: "FEEDBACK_LOOP", message: "Dangerous feedback loop detected", objects: cycle_path });
            }
            return;
        }
        if (visited[node]) return;
        visited[node] = true;
        rec_stack[node] = true;
        path.push(node);
        var neighbors = adj[node] || [];
        for (var i = 0; i < neighbors.length; i++) {
            detect_cycle(neighbors[i].dst_varname, path.slice());
        }
        rec_stack[node] = false;
    }

    for (var vn in signal_objects) {
        if (!visited[vn]) detect_cycle(vn, []);
    }

    // Check for missing limiter before dac~
    var has_dac = false;
    var limiter_types = ["clip~", "tanh~", "saturate~", "limiter~", "limi~", "omx.peaklim~", "omx.comp~"];
    var has_limiter = false;

    for (var vn in signal_objects) {
        var mc = signal_objects[vn].maxclass;
        if (mc === "dac~") has_dac = true;
        if (limiter_types.indexOf(mc) !== -1) has_limiter = true;
    }

    if (has_dac && !has_limiter) {
        warnings.push({ type: "NO_LIMITER", message: "No limiter before dac~. Consider adding clip~ or tanh~." });
    }

    // Complete signal safety check directly (gain/feedback arg checking)
    var check_data = {
        request_id: request_id,
        is_add_object_response: true,
        result_data: result_data,
        signal_warnings: warnings,
        objects_to_check: objects_to_check
    };
    complete_signal_safety(JSON.stringify(check_data));
}

function autofit_object(obj, type, args) {
    // Hard skip for inlets/outlets - never resize these
    if (type === "inlet" || type === "outlet") {
        return;
    }

    // Skip UI objects that should keep default sizes
    var skip_types = ["toggle", "button", "slider", "dial", "number", "flonum",
                      "kslider", "panel", "live.dial", "live.slider", "live.toggle",
                      "live.button", "live.numbox", "live.menu", "meter~", "spectroscope~",
                      "gain~", "levelmeter~", "multislider", "matrixctrl", "nodes"];
    if (skip_types.indexOf(type) !== -1) {
        return; // Keep default size
    }

    // Message boxes get fixed 70px width
    if (type === "message") {
        var rect = obj.rect;
        var height = rect[3] - rect[1];
        obj.rect = [rect[0], rect[1], rect[0] + 70, rect[1] + height];
        return;
    }

    // Max doesn't finalize layout immediately after newdefault — rect may be
    // 100x0 inside gen~. Calculate width from full text, force height to 22.
    var text = type;
    if (args && args.length > 0) {
        text = type + " " + (Array.isArray(args) ? args.join(" ") : String(args));
    }
    var box_padding = 16;
    var text_width = get_text_width(text);
    var w = Math.max(32, text_width + box_padding);
    var h = 22;
    var rect = obj.rect;
    obj.rect = [rect[0], rect[1], rect[0] + w, rect[1] + h];

    // --- Overlap check: shift right until no overlaps remain ---
    const MIN_GAP = 15;
    const my_y = rect[1];
    const cached = batch_rects();
    let others = [];
    if (cached) {
        others = row_rects(cached, obj, my_y, h);
    } else {
        for (let it = current_patcher.firstobject; it; it = it.nextobject) {
            if (it !== obj && it.rect) others.push(it.rect);
        }
    }
    const x = first_free_x(rect[0], my_y, w, h, others, MIN_GAP);
    const cur = [x, my_y, x + w, my_y + h];
    obj.rect = cur;
    if (cached) cache_rect(cached, obj, cur.slice());
}

// Smallest x >= x0 where a w x h box at row y clears every rect by gap. One sweep over the rects of that row in
// left-edge order: a rect that overlaps the box covers every x up to its right edge plus gap, so jumping there
// skips no free spot, and the first rect that does not overlap lies to the right of all later ones. It replaced
// a loop that rescanned the patch after each shift, set obj.rect on every shift, and gave up after 20 shifts
// with the box still overlapping.
function first_free_x(x0, y, w, h, rects, gap) {
    const row = rects.filter(o => y < o[3] && y + h > o[1]).sort((a, b) => a[0] - b[0]);
    let x = x0;
    for (const o of row) {
        if (x < o[2] + gap && x + w > o[0] - gap) x = o[2] + gap;
    }
    return x;
}

function remove_object(var_name, ignore_missing) {
    var obj = current_patcher.getnamed(var_name);
    if (!obj && ignore_missing) return;  // apply's remove list: a retry finds the box already gone
    if (!obj) throw new Error("Object not found: " + var_name);
    current_patcher.remove(obj);
}

function connect_objects(src_varname, outlet_idx, dst_varname, inlet_idx) {
    var src = current_patcher.getnamed(src_varname);
    var dst = current_patcher.getnamed(dst_varname);
    if (!src) throw new Error("Source not found: " + src_varname);
    if (!dst) throw new Error("Destination not found: " + dst_varname);
    current_patcher.connect(src, outlet_idx, dst, inlet_idx);
}

function disconnect_objects(src_varname, outlet_idx, dst_varname, inlet_idx) {
    var src = current_patcher.getnamed(src_varname);
    var dst = current_patcher.getnamed(dst_varname);
    if (!src) throw new Error("Source not found: " + src_varname);
    if (!dst) throw new Error("Destination not found: " + dst_varname);
    current_patcher.disconnect(src, outlet_idx, dst, inlet_idx);
}

function set_object_attribute(varname, attr_name, attr_value) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    if (obj.maxclass == "message" || obj.maxclass == "comment") {
        if (attr_name == "text") {
            obj.message("set", attr_value);
        }
    }
    if ((obj.maxclass == "message" || obj.maxclass == "comment") && attr_name == "text") return;
    // _parameter_* attributes are not in getattrnames() but can be set
    var is_param_attr = attr_name.indexOf("_parameter_") === 0;
    if (!is_param_attr) {
        var attrnames = obj.getattrnames() || [];
        if (attrnames.indexOf(attr_name) == -1) {
            // A box attribute (presentation_rect, patching_rect ...) is set on the box.
            const boxnames = (obj.getboxattrnames && obj.getboxattrnames()) || [];
            if (boxnames.indexOf(attr_name) !== -1) {
                apply_attribute(obj, attr_name, attr_value, "setboxattr");
                return;
            }
            // Some settable attributes are missing from getattrnames() (format on flonum),
            // so try the set, then read it back: only a name the object cannot read is unknown. It used to
            // post "Attribute not found" and report success.
            apply_attribute(obj, attr_name, attr_value);
            const back = obj.getattr(attr_name);
            if (back === undefined || back === null) {
                throw new Error("Attribute not found: " + attr_name + " (" + obj.maxclass + " " + varname + ")");
            }
            return;
        }
    }
    apply_attribute(obj, attr_name, attr_value);
}

// Attributes whose value is text even when it looks like a number ("16" as a name stays a name).
const TEXT_ATTRS = new Set(["_parameter_longname", "_parameter_shortname", "_parameter_units", "_parameter_info",
    "annotation", "annotation_name", "text", "texton", "varname", "title", "description", "hint", "label",
    "fontname", "prefix", "suffix", "filename", "jsarguments", "args"]);
// Attributes whose space-separated string is a list of atoms, not one symbol.
const LIST_ATTRS = new Set(["_parameter_range", "jsarguments", "args"]);
const NUMBER_RE = /^[-+]?(\d+\.?\d*|\.\d+)([eE][-+]?\d+)?$/;

// A single numeric string becomes a number only when the attribute holds a number now (or is an unreadable
// _parameter_* attribute): sa X _parameter_initial 16 used to save "16" as a symbol,
// while live.text's text "1" must stay text.
function wants_number(obj, attr_name, setter) {
    if (TEXT_ATTRS.has(attr_name)) return false;
    let cur;
    try {
        cur = setter === "setboxattr" ? obj.getboxattr(attr_name) : obj.getattr(attr_name);
    } catch (e) {
        cur = undefined;
    }
    if (Array.isArray(cur) && cur.length === 1) cur = cur[0];
    if (typeof cur === "number") return true;
    if (cur !== undefined && cur !== null) return false;
    return attr_name.indexOf("_parameter_") === 0;
}

function apply_attribute(obj, attr_name, attr_value, setter = "setattr") {
    const set = (...a) => obj[setter].apply(obj, [attr_name, ...a]);
    // A list from apply's JSON keeps its items: ["Osc 1 Shape", "Osc 2"] is two enum items, not five.
    if (Array.isArray(attr_value)) {
        set(...attr_value);
        return;
    }
    if (typeof attr_value === "string" && /\s/.test(attr_value.trim())) {
        // Split only all-numeric values (colors, ranges, rects) and list attributes; other text stays one symbol.
        const parts = attr_value.trim().split(/\s+/);
        if (parts.every(p => NUMBER_RE.test(p)) || LIST_ATTRS.has(attr_name)) {
            set(...parts.map(p => (NUMBER_RE.test(p) ? Number(p) : p)));
        } else {
            set(attr_value);
        }
        return;
    }
    if (typeof attr_value === "string" && NUMBER_RE.test(attr_value) && wants_number(obj, attr_name, setter)) {
        set(Number(attr_value));
        return;
    }
    set(attr_value);
}

function set_message_text(varname, new_text) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    if (obj.maxclass != "message") {
        throw new Error("Not a message box: " + varname + " is " + obj.maxclass + " (use rt to change an object's text)");
    }
    obj.message("set", new_text);
}

function parse_message_args(message) {
    // Trim first: a leading space made an empty first word. A float needs a digit: "." and "-." became NaN.
    const t = String(message).trim();
    const parts = t === "" ? [] : t.split(/\s+/);
    for (let i = 0; i < parts.length; i++) {
        if (/^-?\d+$/.test(parts[i])) {
            parts[i] = parseInt(parts[i], 10);
        } else if (/^-?(\d+\.\d*|\.\d+)$/.test(parts[i])) {
            parts[i] = parseFloat(parts[i]);
        }
    }
    return parts;
}

function send_message_to_object(varname, message) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    var args = parse_message_args(message);
    obj.message.apply(obj, args);
}

// The JS API sends to inlet 0 only (Maxobj.message). For inlet N a temporary message box is created
// beside the box, corded to that inlet, filled with "set <message>" and banged, then removed with its
// cord; the patch's dirty state is restored. A message box, because its outlet is untyped: Max refuses
// a cord from [t a] to a number-only inlet such as [+]'s right one ("doesn't match a", 2026-11-27).
// The message is message-box text: $1 and commas keep their message-box meaning.
function send_message_to_inlet(varname, inlet, message) {
    const obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    const n = Number(inlet);
    if (!Number.isInteger(n) || n < 0) throw new Error("inlet must be a whole number: " + inlet);
    let nin = null;
    try { nin = obj.getboxattr("numinlets"); } catch (e) { nin = null; }
    if (Array.isArray(nin)) nin = nin[0];
    if (typeof nin === "number" && n >= nin) {
        throw new Error(obj.maxclass + " " + varname + " has " + nin + " inlet(s); inlet " + n + " does not exist");
    }
    const w = current_patcher.wind;
    const was_dirty = !!(w && w.dirty);
    const r = obj.rect || [0, 0, 0, 0];
    const tmp = current_patcher.newdefault(r[0], Math.max(0, r[1] - 30), "message");
    try {
        current_patcher.connect(tmp, 0, obj, n);
        const args = parse_message_args(message);
        tmp.message.apply(tmp, ["set"].concat(args));
        tmp.message("bang");
    } finally {
        current_patcher.remove(tmp);
        if (w && !was_dirty) w.dirty = 0;
    }
}

function send_bang_to_object(varname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    if (!obj.understands("bang")) {
        throw new Error(obj.maxclass + " does not understand 'bang' — use send_message with the appropriate message (e.g. 'startwindow' for ezdac~)");
    }
    obj.message("bang");
}

var VALUE_CLASSES = {
    "number": true, "flonum": true, "slider": true, "dial": true,
    "live.dial": true, "live.slider": true, "live.numbox": true, "live.menu": true,
    "live.tab": true, "live.toggle": true, "toggle": true, "kslider": true,
    "rslider": true, "multislider": true, "umenu": true, "number~": true
};

function set_number(varname, num) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    if (!VALUE_CLASSES[obj.maxclass]) {
        throw new Error(obj.maxclass + " does not support set_number — use send_message instead");
    }
    obj.setvalueof(num);
}

// ========================================
// Subpatcher navigation functions:

// Edits inside poly~ / pfft~ change only the running voice: the voice file is the template. Sending
// "write" to the entered voice patcher saves it to that file, and Max reloads every voice from it
// (probe 2026-11-27: voice 1 went from 3 to 4 boxes with no further message). Refused when the voice has
// no file: write on a patcher without one opens a blocking Save dialog (thispatcher refpage).
function save_voice() {
    if (!patcher_stack.length) throw new Error("not inside a subpatcher: es <poly~ or pfft~ varname> first");
    const top = patcher_stack[patcher_stack.length - 1];
    const box = top.patcher.getnamed(top.name);
    const cls = box ? box.maxclass : "";
    if (cls !== "poly~" && cls !== "pfft~") {
        throw new Error("the entered box " + top.name + " is " + (cls || "unknown") + ", not poly~ or pfft~");
    }
    const fp = current_patcher.filepath;
    if (!fp) throw new Error("the voice patcher has no file (Max would open a Save dialog)");
    current_patcher.message("write");
    return {success: true, filepath: fp, parent: top.name, parent_class: cls};
}

function create_subpatcher(x, y, name, var_name) {
    var new_obj = current_patcher.newdefault(x, y, "patcher", name);
    new_obj.varname = var_name;
    post("Created subpatcher: " + var_name + " (" + name + ")\n");
}

function enter_subpatcher(var_name) {
    var obj = current_patcher.getnamed(var_name);
    // Void actions: a post() and return made the CLI report success. Throw so anything() replies with the error.
    if (!obj) throw new Error("Object not found: " + var_name);

    var subpatch = obj.subpatcher();
    if (!subpatch) throw new Error("Object is not a subpatcher: " + var_name);

    // Push current context onto stack
    patcher_stack.push({
        patcher: current_patcher,
        name: var_name
    });

    // Navigate into subpatcher
    current_patcher = subpatch;
    watch_patcher(subpatch);

    // Reset preflight check - new context requires new avoid rect check
    avoid_rect_called = false;

    post("Entered subpatcher: " + var_name + " (depth: " + patcher_stack.length + ")\n");
}

function exit_subpatcher() {
    if (patcher_stack.length == 0) throw new Error("Already at root patcher");

    var context = patcher_stack.pop();
    current_patcher = context.patcher;

    // Reset preflight check - returning to parent context requires new avoid rect check
    avoid_rect_called = false;

    post("Exited to parent patcher (depth: " + patcher_stack.length + ")\n");
}

function enter_parent_patcher() {
    var parent = current_patcher.parentpatcher;
    if (!parent) throw new Error("No parent patcher available - already at top level");

    // Push current context onto stack so we can return with exit_subpatcher
    patcher_stack.push({
        patcher: current_patcher,
        name: "_parent"
    });

    current_patcher = parent;

    // Reset preflight check
    avoid_rect_called = false;

    post("Entered parent patcher (depth: " + patcher_stack.length + ")\n");
}

// Every patcher that has a window, as max9cli.server lists them (its "patchers" message answers at once,
// through this function, with one Patcher per window in opening order). null when the server cannot answer
// (node.script transport, or an external older than 0.2.0).
let _server_patchers = null;
function patchers(...list) { _server_patchers = list; }

// Cord colour (2026-11-27): v8 cannot reach patchlines, so max9cli.server 0.3.0 sets "patchlinecolor" in C.
// The two boxes get temporary unique scripting names the external looks up in every open patcher; their own
// names are put back afterwards.
let _cordcolor_changed = null;
function cordcolor(n) { _cordcolor_changed = n; }

function set_cord_color(src, outlet_idx, dst, inlet_idx, rgba) {
    const a = current_patcher.getnamed(src), b = current_patcher.getnamed(dst);
    if (!a) throw new Error("Object not found: " + src);
    if (!b) throw new Error("Object not found: " + dst);
    if (!Array.isArray(rgba) || rgba.length !== 4) throw new Error("colour must be 4 numbers: r g b a (0 to 1)");
    const srv = root_patcher.getnamed("obj-1")?.subpatcher()?.getnamed("net_srv");
    if (!srv?.understands("cordcolor")) {
        throw new Error("max9cli.server older than 0.3.0 is loaded: quit and relaunch Max to load the rebuilt external");
    }
    const tag = "__m9c_" + Date.now() + "_";
    const old_a = a.varname, old_b = b.varname;
    // A cord from a box to itself: one name for both ends, or the second rename hides the first.
    const tag_d = a === b ? tag + "s" : tag + "d";
    _cordcolor_changed = null;
    try {
        a.varname = tag + "s";
        b.varname = tag_d;
        srv.message("cordcolor", tag + "s", Number(outlet_idx), tag_d, Number(inlet_idx),
            Number(rgba[0]), Number(rgba[1]), Number(rgba[2]), Number(rgba[3]));
    } finally {
        a.varname = old_a;
        b.varname = old_b;
    }
    if (!_cordcolor_changed) throw new Error("no cord " + src + ":" + outlet_idx + " -> " + dst + ":" + inlet_idx);
    return {success: true, changed: _cordcolor_changed};
}

// Cord shape (2026-12-09): the patcher accepts "script sendpatchline <src> <out> <dst> <in> <mode>" itself (no
// thispatcher, no C external). Modes: lineup (Align Connections for one cord: straight segments), route (Route
// Patch Cords: segments around boxes), clear (drop every midpoint), points (x y pairs, patch coordinates).
// Without a source, every cord whose two boxes have scripting names is shaped; others are counted as skipped.
function set_cord_shape(mode, src, outlet_idx, dst, inlet_idx, points) {
    if (mode !== "lineup" && mode !== "route" && mode !== "clear" && mode !== "points") {
        throw new Error("mode is lineup, route, clear or points");
    }
    const args = [];
    if (mode === "clear") args.push("midpoints");
    else if (mode === "points") {
        if (!Array.isArray(points) || points.length < 2 || points.length % 2) throw new Error("points need x y pairs");
        args.push("midpoints", ...points.map(Number));
    } else args.push(mode);
    let shaped = 0, skipped = 0;
    const one = (s, o, d, i) => {
        current_patcher.message("script", "sendpatchline", s, o, d, i, ...args);
        shaped++;
    };
    if (src) {
        const a = current_patcher.getnamed(src), b = current_patcher.getnamed(dst);
        if (!a) throw new Error("Object not found: " + src);
        if (!b) throw new Error("Object not found: " + dst);
        const hit = out_cords(a).some(c => c.srcoutlet === Number(outlet_idx) &&
            c.dstobject.varname === dst && c.dstinlet === Number(inlet_idx));
        if (!hit) throw new Error("no cord " + src + ":" + outlet_idx + " -> " + dst + ":" + inlet_idx);
        one(src, Number(outlet_idx), dst, Number(inlet_idx));
    } else {
        for (let o = current_patcher.firstobject; o; o = o.nextobject) {
            for (const c of out_cords(o)) {
                if (o.varname && c.dstobject.varname) one(o.varname, c.srcoutlet, c.dstobject.varname, c.dstinlet);
                else skipped++;
            }
        }
    }
    return {success: true, mode: mode, shaped: shaped, skipped: skipped};
}

function server_patchers() {
    _server_patchers = null;
    try {
        const srv = root_patcher.getnamed("obj-1")?.subpatcher()?.getnamed("net_srv");
        if (srv?.understands("patchers")) srv.message("patchers");
    } catch (e) {
        post("max9cli: patchers query failed: " + e + "\n");
    }
    return _server_patchers;
}

function collect_all_patchers() {
    // Ask the socket external first: it reads Max's window list in C, with Max in the background and nothing
    // raised. JavaScript alone misses windows: Wind.next only walks towards older windows (the agent's own
    // window is usually the oldest), and max.frontpatcher is null until Max has been the active application
    // once (Max 9.2.1, 2026-11-25). The walk stays as the fallback. Never call bringtofront() here: it raised
    // Max over the user's windows on every lp/sp/clp.
    const found = [];
    const seen = new Set();
    // Dedupe by identity (wind.assoc below gives one wrapper per patcher): a name|filepath key merged two
    // unsaved subpatcher windows with the same name, and lp then hid one of them.
    const add = p => {
        if (!p || seen.has(p)) return;
        seen.add(p);
        found.push({
            patcher: p,
            name: p.name || "(unnamed)",
            filepath: p.filepath || "(unsaved)",
            is_current: p === current_patcher
        });
    };
    const listed = server_patchers();
    if (listed) {
        // An object atom gives a new wrapper on every call; wind.assoc is the one wrapper Max keeps per
        // patcher, the same object sp stored, so is_current and the session targets compare equal.
        for (const p of listed) if (p && typeof p === "object") add(p.wind?.assoc ?? p);
        return found;
    }
    let top = root_patcher;
    while (top.parentpatcher) top = top.parentpatcher;
    for (const start of [top.wind, max.frontpatcher?.wind]) {
        for (let w = start; w; w = w.next) add(w.assoc);
    }
    return found;
}

function list_open_patchers(request_id) {
    var all = collect_all_patchers();
    // Strip patcher references for JSON output
    var patchers = [];
    for (var i = 0; i < all.length; i++) {
        patchers.push({
            name: all[i].name,
            filepath: all[i].filepath,
            is_current: all[i].is_current
        });
    }
    var results = {"request_id": request_id, "results": patchers};
    outlet(1, "response", JSON.stringify(results, null, 0));
}

function is_inside(p, ancestor) {
    for (let a = p; a; a = a.parentpatcher) if (a === ancestor) return true;
    return false;
}

function close_patcher(request_id, patcher_name, discard) {
    const entry = collect_all_patchers().find(e => e.name === patcher_name || e.filepath === patcher_name);
    if (!entry) {
        send_response(request_id, {success: false, error: "Patcher not found: " + patcher_name});
        return;
    }
    const p = entry.patcher;
    if (is_inside(root_patcher, p) || is_patcher_protected(p)) {
        send_response(request_id, {success: false,
            error: "PROTECTED PATCHER: '" + entry.name + "' hosts the max9cli agent and cannot be closed. Use 'max9cli max-msg quit' to stop Max."});
        return;
    }
    const dirty = !!(p.wind && p.wind.dirty);
    if (dirty && !discard) {
        send_response(request_id, {success: false,
            error: "'" + entry.name + "' has unsaved changes: 'patch save' it first, or pass --discard"});
        return;
    }
    // Retarget every session aimed at this patcher or one of its subpatchers, so no
    // session keeps a reference to a freed patcher.
    const retargeted = [];
    for (const [id, sess] of Object.entries(sessions)) {
        if ((sess.patcher && is_inside(sess.patcher, p)) || sess.top === p) {
            sess.patcher = root_patcher;
            sess.stack = [];
            sess.lost = entry.name;
            sess.top = null;
            sess.top_name = null;
            retargeted.push(id);
        }
    }
    if (is_inside(current_patcher, p)) {
        current_patcher = root_patcher;
        patcher_stack = [];
    }
    delete patcher_states[p.name || "root"];
    // Close now, not from a deferred Task: a second close queued before the first fired would touch the
    // freed patcher ("object_class_internal: bad object" burst).
    if (discard && p.wind) p.wind.dirty = 0;  // otherwise Max stops on a Save dialog
    p.wclose();
    unwatch_unused();
    post("Closed patcher: " + entry.name + "\n");
    send_response(request_id, {success: true, name: entry.name, filepath: entry.filepath,
        discarded_changes: dirty, retargeted_sessions: retargeted});
}

function switch_to_patcher(request_id, patcher_name) {
    var all = collect_all_patchers();
    var found = null;

    for (var i = 0; i < all.length; i++) {
        if (all[i].name === patcher_name || all[i].filepath === patcher_name) {
            found = all[i].patcher;
            break;
        }
    }

    if (!found) {
        var result = {"request_id": request_id, "results": {
            "success": false,
            "error": "Patcher not found: " + patcher_name
        }};
        outlet(1, "response", JSON.stringify(result, null, 0));
        return;
    }
    if (!found.name) {
        // lp lists Max's own internal window (jweb + cedproxy, no file) as "(unnamed)"; edits sent there
        // land in that window (2026-11-05). Never target it.
        throw new Error("REFUSED: '" + patcher_name + "' is a window without a name (Max's internal window); open a file-backed patcher and sp its name.");
    }

    // Reset navigation stack and set new current patcher
    patcher_stack = [];
    current_patcher = found;
    const sess = get_session(_active_session_id);
    sess.top = found;
    sess.top_name = found.name;
    sess.lost = null;
    watch_patcher(found);

    // Reset preflight check
    avoid_rect_called = false;

    post("Switched to patcher: " + found.name + "\n");

    var result = {"request_id": request_id, "results": {
        "success": true,
        "name": found.name,
        "filepath": found.filepath || "(unsaved)"
    }};
    outlet(1, "response", JSON.stringify(result, null, 0));
}

function get_patcher_context(request_id) {
    var path = [];
    for (var i = 0; i < patcher_stack.length; i++) {
        path.push(patcher_stack[i].name);
    }

    var context = {
        depth: patcher_stack.length,
        path: path,
        is_root: (patcher_stack.length == 0)
    };

    var results = {"request_id": request_id, "results": context};
    outlet(1, "response", JSON.stringify(results, null, 0));
}

function add_subpatcher_io(x, y, io_type, var_name, comment) {
    // io_type should be "inlet" or "outlet" (they auto-detect signal vs message)
    if (io_type != "inlet" && io_type != "outlet") {
        throw new Error("Invalid io_type: " + io_type + ". Use inlet or outlet (no ~ needed, they auto-detect)");
    }

    var new_obj = current_patcher.newdefault(x, y, io_type);
    new_obj.varname = var_name;

    if (comment) {
        new_obj.setattr("comment", comment);
    }

    post("Created " + io_type + ": " + var_name + "\n");
}

// ========================================
// fetch request:

// Boxes that received a listing label in collect_objects; cleared again after the listing.
let listing_temp_names = [];
let listing_temp_set = new Set();  // the labels themselves: apply() may pass a new wrapper per pass

function release_listing_names() {
    const w = current_patcher.wind;
    for (const o of listing_temp_names) {
        try { o.varname = ""; } catch (e) { /* box removed meanwhile */ }
    }
    listing_temp_names = [];
    if (w && !listing_was_dirty) w.dirty = 0;  // the temporary names must not leave the patch dirty
}
let listing_was_dirty = false;

function get_objects_in_patch(request_id) {
    obj_count = 0;
    boxes = [];
    lines = [];
    listing_temp_names = [];
    listing_temp_set = new Set();
    listing_was_dirty = !!(current_patcher.wind && current_patcher.wind.dirty);

    // The temporary names are released whatever fails: a box whose cords could not be read threw before
    // the try block below began, and the labels stayed in the patch.
    try {
        // Use apply (not applydeep) to only get objects in current patcher, not nested
        current_patcher.apply(label_unnamed);
        current_patcher.apply(collect_objects);
        var patcher_dict = {};
        patcher_dict["boxes"] = boxes;
        patcher_dict["lines"] = lines;
        outlet(1, "response", split_long_string(JSON.stringify({"request_id": request_id, "results": patcher_dict}, null, 0), 2500));
    } finally {
        release_listing_names();
    }
}

function get_objects_in_selected(request_id) {
    obj_count = 0;
    boxes = [];
    lines = [];
    listing_temp_names = [];
    listing_temp_set = new Set();
    listing_was_dirty = !!(current_patcher.wind && current_patcher.wind.dirty);

    const selected = function (obj) { return obj.selected; };
    try {
        current_patcher.applyif(label_unnamed, selected);
        current_patcher.applyif(collect_objects, selected);
        var patcher_dict = {};
        patcher_dict["boxes"] = boxes;
        patcher_dict["lines"] = lines;
        outlet(1, "response", split_long_string(JSON.stringify({"request_id": request_id, "results": patcher_dict}, null, 0), 2500));
    } finally {
        release_listing_names();
    }
}

// A listing must not change the patch. An unnamed box gets the label "obj-<index>" only while the listing
// runs, so its cords and box text resolve; release_listing_names() clears it afterwards. `avn` gives every
// unnamed box that same name for good. Every box is labelled before any cord is read: labelling while
// collecting left a cord to an unnamed box later in the patch with an empty destination. A label a real box
// already has gets a suffix, or the two boxes shared one name in the listing.
// The one rule for an unnamed box's label, used by the listings and by avn: "obj-<index>", with "-<k>" when
// a box already has that name. avn used to skip the suffix: it gave the box the name another box had,
// while ls had shown "obj-<index>-1".
function listing_label(index) {
    let name = "obj-" + index;
    for (let k = 1; current_patcher.getnamed(name); k++) name = "obj-" + index + "-" + k;
    return name;
}

function label_unnamed(obj) {
    if (obj.varname.substring(0, 8) == "maxmcpid") return;
    if (!obj.varname) {
        const name = listing_label(obj_count);
        obj.varname = name;
        listing_temp_names.push(obj);
        listing_temp_set.add(name);
    }
    obj_count += 1;
}

function collect_objects(obj) {
    if (obj.varname.substring(0, 8) == "maxmcpid"){
        return;
    }
    const unnamed = listing_temp_set.has(obj.varname);

    const outputs = out_cords(obj);
    if (outputs.length){
        for (var i = 0; i < outputs.length; i++) {
            lines.push({patchline: {
                source: [obj.varname, outputs[i].srcoutlet],
                destination: [outputs[i].dstobject.varname, outputs[i].dstinlet]
            }})
        }
    }
    // The box text is read here. It used to be added afterwards: the whole listing went through
    // JSON.stringify and JSON.parse, then one getnamed() per box. A getattrnames()/getattr() loop whose result
    // was never used also ran for every box.
    boxes.push({box:{
        maxclass: obj.maxclass,
        varname: obj.varname,
        unnamed: unnamed,
        patching_rect: obj.rect,
        text: obj.boxtext
    }})
}

function get_object_attributes(request_id, var_name) {
    var obj = current_patcher.getnamed(var_name);
    if (!obj) {
        // Answer: without a response the CLI waited for its socket timeout.
        send_error_response(request_id, "Object not found: " + var_name);
        return;
    }
    var attrnames = obj.getattrnames() || [];
    var attributes = {};
    if (attrnames.length){
        for (var i = 0; i < attrnames.length; i++) {
            var name = attrnames[i];
            var value = obj.getattr(name);
            attributes[name] = value;
        }
    }
    // Also include _parameter_* attributes for live.* objects
    var param_attrs = [
        "_parameter_longname", "_parameter_shortname", "_parameter_type",
        "_parameter_range", "_parameter_initial_enable", "_parameter_initial",
        "_parameter_unitstyle", "_parameter_units", "_parameter_enum",
        "_parameter_mmax", "_parameter_mmin", "_parameter_exponent",
        "_parameter_steps", "_parameter_speedlim", "_parameter_modmode"
    ];
    if (obj.maxclass && obj.maxclass.indexOf("live.") === 0) {
        for (var i = 0; i < param_attrs.length; i++) {
            try {
                var val = obj.getattr(param_attrs[i]);
                if (val !== undefined && val !== null) {
                    attributes[param_attrs[i]] = val;
                }
            } catch(e) {}
        }
    }

    var results = {"request_id": request_id, "results": attributes}
    outlet(1, "response", split_long_string(JSON.stringify(results, null, 0), 2500));
}

function get_avoid_rect_position(request_id) {
    var l, t, r, b;
    current_patcher.apply(function (obj) {
        // Skip objects without valid rects (like patchlines)
        if (!obj.rect || obj.rect[2] <= obj.rect[0]) {
            return;
        }
        if (obj.rect[0] < l || l == undefined) {
            l = obj.rect[0];
        }
        if (obj.rect[1] < t || t == undefined) {
            t = obj.rect[1];
        }
        if (obj.rect[2] > r || r == undefined) {
            r = obj.rect[2];
        }
        if (obj.rect[3] > b || b == undefined) {
            b = obj.rect[3];
        }
    });
    var avoid_rect = [l, t, r, b];

    // Mark preflight check as done
    avoid_rect_called = true;

    if (is_batch_id(request_id)) return;
    var results = {"request_id": request_id, "results": avoid_rect}
    outlet(1, "response", JSON.stringify(results, null, 1));
}

// ========================================
// Object manipulation enhancements:

function get_object_connections(request_id, var_name) {
    var obj = current_patcher.getnamed(var_name);
    if (!obj) {
        var results = {"request_id": request_id, "results": {"error": "Object not found: " + var_name}};
        outlet(1, "response", JSON.stringify(results, null, 0));
        return;
    }

    var inputs = [];
    var outputs = [];

    // Get output connections (from this object to others, and to itself)
    for (const c of out_cords(obj)) {
        outputs.push({
            src_outlet: c.srcoutlet,
            dst_varname: c.dstobject.varname,
            dst_inlet: c.dstinlet
        });
    }

    // Get input connections (from other objects to this one)
    var in_cords = obj.patchcords.inputs;
    if (in_cords && in_cords.length) {
        for (var i = 0; i < in_cords.length; i++) {
            inputs.push({
                src_varname: in_cords[i].srcobject.varname,
                src_outlet: in_cords[i].srcoutlet,
                dst_inlet: in_cords[i].dstinlet
            });
        }
    }

    var connection_info = {
        varname: var_name,
        inputs: inputs,
        outputs: outputs
    };

    var results = {"request_id": request_id, "results": connection_info};
    outlet(1, "response", JSON.stringify(results, null, 0));
}

// Boxes whose box text is their content or value, not "class args" (same list as cmd/apply_diff.go).
const RECREATE_CONTENT_BOXES = new Set(["message", "comment", "textedit", "number", "flonum", "toggle", "slider",
    "dial", "kslider", "multislider", "umenu", "button", "textbutton", "tab", "rslider", "nslider", "pictslider",
    "matrixctrl", "radiogroup", "incdec", "panel", "fpic", "bpatcher", "attrui", "preset", "number~", "gain~",
    "meter~", "scope~", "spectroscope~", "swatch", "playbar", "filtergraph~"]);

// A box's cords, read once and copied. Max 9.2.1 reuses the entries of obj.patchcords: a second read rewrites
// the entries an earlier read returned (checked live 2026-12-14), so no entry is kept across reads.
function cords_of(obj) {
    const pc = obj.patchcords;
    const copy = c => ({srcobject: c.srcobject, srcoutlet: c.srcoutlet, dstobject: c.dstobject, dstinlet: c.dstinlet});
    return {outputs: (pc.outputs || []).map(copy), inputs: (pc.inputs || []).map(copy)};
}

// The cords from a box to itself, each once, from whichever patchcords list holds them.
function self_cords(obj, cords = cords_of(obj)) {
    const seen = new Set();
    const out = [];
    for (const c of [...cords.outputs, ...cords.inputs]) {
        if (c.srcobject !== obj || c.dstobject !== obj) continue;
        const key = c.srcoutlet + ":" + c.dstinlet;
        if (seen.has(key)) continue;
        seen.add(key);
        out.push(c);
    }
    return out;
}

// Every cord leaving a box, cords to itself included: Max lists those under inputs only.
function out_cords(obj, cords = cords_of(obj)) {
    return [...cords.outputs.filter(c => c.dstobject !== obj), ...self_cords(obj, cords)];
}

function recreate_with_args(request_id, var_name, new_args) {
    var obj = current_patcher.getnamed(var_name);
    if (!obj) {
        var results = {"request_id": request_id, "results": {"success": false, "error": "Object not found: " + var_name}};
        outlet(1, "response", JSON.stringify(results, null, 0));
        return;
    }

    // Store object info. Rebuild with the class as typed (first word of the box text): maxclass is Max's
    // internal name, so "*~ 0.25" came back as "times~ 0.5". UI boxes show their content as box text.
    var obj_type = obj.maxclass;
    const typed = String(obj.boxtext || "").trim().split(/\s+/)[0];
    if (typed && !RECREATE_CONTENT_BOXES.has(obj.maxclass) && obj.maxclass.indexOf("live.") !== 0 && isNaN(Number(typed))) {
        obj_type = typed;
    }
    var rect = obj.rect;
    var x = rect[0];
    var y = rect[1];

    // The CLI sends the text as one string; split it into tokens the way add_object receives them,
    // so "220 0.5" makes two arguments, not one quoted symbol.
    if (typeof new_args === "string") {
        new_args = new_args.trim() === "" ? [] : new_args.trim().split(/\s+/);
    }
    // rt v "v8 b.js" made [v8 v8 b.js] and lost its cords: the text is arguments only.
    if (!RECREATE_CONTENT_BOXES.has(obj.maxclass) && new_args.length > 0
        && (String(new_args[0]) === obj_type || String(new_args[0]) === obj.maxclass)) {
        throw new Error(`new text starts with the object's own class '${new_args[0]}' (would make [${obj_type} `
            + `${new_args.join(" ")}]); pass the arguments only, e.g. rt ${var_name} "${new_args.slice(1).join(" ")}"`);
    }

    // Keep the connected boxes themselves, not their names: a box without a scripting name used to lose its
    // cord while the reply still counted it as restored.
    // Max 9.2.1 lists a cord from a box to itself under inputs only (checked live 2026-12-14): skipping it
    // there dropped it on rc / rt. self_cords takes it from either list, once.
    const outputs = [];
    const inputs = [];
    const cords = cords_of(obj);
    for (const c of out_cords(obj, cords)) outputs.push({src_outlet: c.srcoutlet, dst: c.dstobject, dst_inlet: c.dstinlet});
    for (const c of cords.inputs) {
        if (c.srcobject !== obj) inputs.push({src: c.srcobject, src_outlet: c.srcoutlet, dst_inlet: c.dstinlet});
    }

    // A [p] box holds its contents in the box itself: recreating it gave an empty subpatcher
    // (rules/patcher-types.md). Refuse instead of losing them.
    const sub = (typed === "p" || typed === "patcher") && obj.subpatcher ? obj.subpatcher() : null;
    if (sub && sub.firstobject) {
        throw new Error(`${var_name} is a subpatcher with objects inside; recreating it would empty it. `
            + `Edit its contents, or rename it in the saved file`);
    }

    // Create the new box before removing the old one: when the text makes no object (jbogus), the old box
    // and its cords stay as they were. It used to be removed first and then lost.
    var new_obj;
    if (FLOAT_SENSITIVE_OBJECTS[obj_type] && new_args.length > 0) {
        var formatted_args = [];
        for (var i = 0; i < new_args.length; i++) {
            formatted_args.push(format_float_arg(new_args[i]));
        }
        var boxtext = obj_type + " " + formatted_args.join(" ");
        new_obj = current_patcher.newdefault(x, y, boxtext);
    } else {
        new_obj = current_patcher.newdefault(x, y, obj_type, new_args);
    }
    if (!new_obj || new_obj.maxclass === "jbogus") {
        if (new_obj) current_patcher.remove(new_obj);
        throw new Error(`[${obj_type} ${new_args.join(" ")}] makes no object; ${var_name} is unchanged`);
    }
    current_patcher.remove(obj);
    new_obj.varname = var_name;

    // Handle special object types
    if (obj_type == "message" || obj_type == "comment" || obj_type == "flonum") {
        new_obj.message.apply(new_obj, ["set"].concat(new_args));
    }

    // Auto-fit width based on text content
    autofit_object(new_obj, obj_type, new_args);

    // Restore the cords, then count the ones Max really made (an outlet the new text no longer has fails).
    for (const o of outputs) {
        const dst = o.dst === obj ? new_obj : o.dst;
        try { current_patcher.connect(new_obj, o.src_outlet, dst, o.dst_inlet); } catch (e) { /* counted below */ }
    }
    for (const c of inputs) {
        try { current_patcher.connect(c.src, c.src_outlet, new_obj, c.dst_inlet); } catch (e) { /* counted below */ }
    }
    // A cord from the box to itself is counted once, with the outputs.
    const new_cords = cords_of(new_obj);
    const restored_out = out_cords(new_obj, new_cords).length;
    const restored_in = new_cords.inputs.filter(c => c.srcobject !== new_obj).length;
    const lost = outputs.length + inputs.length - restored_out - restored_in;
    if (lost > 0) post(`Recreated ${var_name} lost ${lost} cord(s): the new text has fewer inlets or outlets\n`);

    var results = {
        "request_id": request_id,
        "results": {
            "success": true,
            "varname": var_name,
            "obj_type": obj_type,
            "new_args": new_args,
            "restored_inputs": restored_in,
            "restored_outputs": restored_out,
            "lost_cords": lost
        }
    };
    outlet(1, "response", JSON.stringify(results, null, 0));
    post("Recreated " + var_name + " (" + obj_type + ") with args: " + new_args + "\n");
}

function move_object(request_id, var_name, x, y) {
    var obj = current_patcher.getnamed(var_name);
    // In a batch no one reads this reply: throw so the batch reports the error (it counted the step as done).
    if (!obj && is_batch_id(request_id)) throw new Error("Object not found: " + var_name);
    if (!obj) {
        var results = {"request_id": request_id, "results": {"success": false, "error": "Object not found: " + var_name}};
        outlet(1, "response", JSON.stringify(results, null, 0));
        return;
    }

    // Get current rect to preserve width/height
    var rect = obj.rect;
    var width = rect[2] - rect[0];
    var height = rect[3] - rect[1];

    // Set new position while preserving size
    var new_rect = [x, y, x + width, y + height];
    obj.rect = new_rect;

    var results = {
        "request_id": request_id,
        "results": {
            "success": true,
            "varname": var_name,
            "old_position": [rect[0], rect[1]],
            "new_position": [x, y]
        }
    };
    if (!is_batch_id(request_id)) outlet(1, "response", JSON.stringify(results, null, 0));
    return results.results;
    post("Moved " + var_name + " to [" + x + ", " + y + "]\n");
}

function autofit_existing(var_name) {
    // Call v8 autofit directly
    autofit_v8(var_name);
}

// ========================================
// Signal safety analysis:

function check_signal_safety(request_id) {
    var warnings = [];
    var signal_objects = {};  // varname -> {maxclass, args, boxtext}
    var signal_connections = [];  // {src_varname, src_outlet, dst_varname, dst_inlet}

    // 1. Collect all signal objects and connections
    current_patcher.apply(function(obj) {
        var mc = obj.maxclass;
        if (!mc || mc === "patchline") return;

        // Check if it's a signal object (ends with ~)
        if (mc.charAt(mc.length - 1) === "~") {
            var vn = obj.varname;
            if (!vn) {
                vn = "sig-" + Math.floor(Math.random() * 100000);
                obj.varname = vn;
            }
            signal_objects[vn] = {
                maxclass: mc,
                varname: vn,
                rect: obj.rect
            };

            // Get connections
            var out_cords = obj.patchcords.outputs;
            if (out_cords) {
                for (var i = 0; i < out_cords.length; i++) {
                    var dst = out_cords[i].dstobject;
                    var dst_mc = dst.maxclass;
                    // Only track signal connections
                    if (dst_mc && dst_mc.charAt(dst_mc.length - 1) === "~") {
                        var dst_vn = dst.varname;
                        if (!dst_vn) {
                            dst_vn = "sig-" + Math.floor(Math.random() * 100000);
                            dst.varname = dst_vn;
                        }
                        signal_connections.push({
                            src_varname: vn,
                            src_maxclass: mc,
                            src_outlet: out_cords[i].srcoutlet,
                            dst_varname: dst_vn,
                            dst_maxclass: dst_mc,
                            dst_inlet: out_cords[i].dstinlet
                        });
                    }
                }
            }
        }
    });

    // 2. Collect objects that need arg checking
    var objects_to_check = [];
    for (var vn in signal_objects) {
        var obj = signal_objects[vn];
        if (obj.maxclass === "*~" || obj.maxclass === "times~" || obj.maxclass === "comb~") {
            objects_to_check.push(vn);
        }
    }

    // 3. Build adjacency list for cycle detection
    var adj = {};  // src_varname -> [{dst_varname, dst_maxclass}]
    for (var i = 0; i < signal_connections.length; i++) {
        var conn = signal_connections[i];
        if (!adj[conn.src_varname]) {
            adj[conn.src_varname] = [];
        }
        adj[conn.src_varname].push({
            dst_varname: conn.dst_varname,
            dst_maxclass: conn.dst_maxclass,
            src_maxclass: conn.src_maxclass
        });
    }

    // 4. Check for feedback loops (excluding valid tapin~/tapout~ patterns)
    // Valid: tapout~ -> ... -> tapin~ (direct to tapin~ is OK)
    // Invalid: tapout~ -> ... -> something before tapin~ in the chain
    var visited = {};
    var rec_stack = {};

    function detect_cycle(node, path) {
        if (rec_stack[node]) {
            // Found a cycle - check if it's a valid delay feedback
            var cycle_start = path.indexOf(node);
            var cycle_path = path.slice(cycle_start);

            // Check if cycle goes through tapin~
            var has_tapin = false;
            var tapin_is_direct_target = false;

            for (var i = 0; i < cycle_path.length; i++) {
                var curr = cycle_path[i];
                var curr_obj = signal_objects[curr];
                if (curr_obj && curr_obj.maxclass === "tapin~") {
                    has_tapin = true;
                    // Check if the connection TO tapin~ is from tapout~
                    var prev_idx = (i === 0) ? cycle_path.length - 1 : i - 1;
                    var prev = cycle_path[prev_idx];
                    var prev_obj = signal_objects[prev];
                    if (prev_obj && prev_obj.maxclass === "tapout~") {
                        tapin_is_direct_target = true;
                    }
                }
            }

            if (has_tapin && tapin_is_direct_target) {
                // Valid delay feedback - tapout~ connects directly to tapin~
                return false;
            }

            // Invalid feedback loop
            warnings.push({
                type: "FEEDBACK_LOOP",
                message: "Potentially dangerous feedback loop detected",
                objects: cycle_path
            });
            return true;
        }

        if (visited[node]) return false;

        visited[node] = true;
        rec_stack[node] = true;
        path.push(node);

        var neighbors = adj[node] || [];
        for (var i = 0; i < neighbors.length; i++) {
            detect_cycle(neighbors[i].dst_varname, path.slice());
        }

        rec_stack[node] = false;
        return false;
    }

    for (var vn in signal_objects) {
        if (!visited[vn]) {
            detect_cycle(vn, []);
        }
    }

    // 5. Check for missing limiter before dac~
    var has_dac = false;
    var dac_inputs = [];

    for (var i = 0; i < signal_connections.length; i++) {
        var conn = signal_connections[i];
        if (conn.dst_maxclass === "dac~") {
            has_dac = true;
            dac_inputs.push(conn.src_varname);
        }
    }

    if (has_dac) {
        // Check if any limiter objects exist in the patch
        var limiter_types = ["clip~", "tanh~", "saturate~", "limiter~", "omx.peaklim~", "omx.comp~"];
        var has_limiter = false;

        for (var vn in signal_objects) {
            if (limiter_types.indexOf(signal_objects[vn].maxclass) !== -1) {
                has_limiter = true;
                break;
            }
        }

        if (!has_limiter) {
            warnings.push({
                type: "NO_LIMITER",
                message: "No limiter detected before dac~. Consider adding clip~, tanh~, or similar to prevent clipping.",
                suggestion: "Add [clip~ -1. 1.] or [tanh~] before dac~"
            });
        }
    }

    // 6. Complete signal safety check directly (gain/feedback arg checking via boxtext)
    var check_data = {
        request_id: request_id,
        warnings: warnings,
        objects_to_check: objects_to_check,
        signal_objects_count: Object.keys(signal_objects).length,
        signal_connections_count: signal_connections.length
    };
    complete_signal_safety(JSON.stringify(check_data));
}

// ========================================
// Encapsulate function:

function encapsulate(request_id, varnames, subpatcher_name, subpatcher_varname) {
    // Check if we're at root level - encapsulate only works at root currently
    if (patcher_stack.length > 0) {
        var result = {"request_id": request_id, "results": {
            "success": false,
            "error": "ENCAPSULATE ERROR: Currently only works at root patcher level. Use exit_subpatcher() to return to root first."
        }};
        outlet(1, "response", JSON.stringify(result));
        return;
    }

    // 1. Collect objects and validate
    var objects = [];
    var varname_set = {};

    for (var i = 0; i < varnames.length; i++) {
        var vn = varnames[i];
        var obj = current_patcher.getnamed(vn);
        if (!obj) {
            var result = {"request_id": request_id, "results": {
                "success": false,
                "error": "Object not found: " + vn
            }};
            outlet(1, "response", JSON.stringify(result));
            return;
        }
        // The boxes are recreated from their text. A [p] box holds its contents in the box itself: it
        // came back empty and the original was removed, with success reported. Refuse before any change.
        const typed = String(obj.boxtext || "").trim().split(/\s+/)[0];
        const inner = (typed === "p" || typed === "patcher") && obj.subpatcher ? obj.subpatcher() : null;
        if (inner && inner.firstobject) {
            throw new Error(`${vn} is a subpatcher with objects inside; encapsulating it would empty it. `
                + `Leave it out, or move its contents first`);
        }
        varname_set[vn] = true;
        objects.push({
            varname: vn,
            obj: obj,
            maxclass: obj.maxclass,
            rect: obj.rect
        });
    }

    if (objects.length === 0) {
        var result = {"request_id": request_id, "results": {
            "success": false,
            "error": "No objects to encapsulate"
        }};
        outlet(1, "response", JSON.stringify(result));
        return;
    }

    // 2. Analyze connections
    var internal_connections = [];
    var external_inputs = [];
    var external_outputs = [];

    for (var i = 0; i < objects.length; i++) {
        var obj = objects[i].obj;
        var vn = objects[i].varname;

        // Check outputs (cords to itself included)
        const cords = out_cords(obj);
        if (cords.length) {
            for (let j = 0; j < cords.length; j++) {
                const dst_obj = cords[j].dstobject;
                var dst_vn = dst_obj.varname;
                // Assign varname if missing
                if (!dst_vn) {
                    dst_vn = "obj-ext-" + Math.floor(Math.random() * 10000);
                    dst_obj.varname = dst_vn;
                }
                if (varname_set[dst_vn]) {
                    internal_connections.push({
                        src_varname: vn,
                        src_outlet: cords[j].srcoutlet,
                        dst_varname: dst_vn,
                        dst_inlet: cords[j].dstinlet
                    });
                } else {
                    external_outputs.push({
                        src_varname: vn,
                        src_outlet: cords[j].srcoutlet,
                        dst_varname: dst_vn,
                        dst_inlet: cords[j].dstinlet
                    });
                }
            }
        }

        // Check inputs
        var in_cords = obj.patchcords.inputs;
        if (in_cords) {
            for (var j = 0; j < in_cords.length; j++) {
                var src_obj = in_cords[j].srcobject;
                var src_vn = src_obj.varname;
                // Assign varname if missing
                if (!src_vn) {
                    src_vn = "obj-ext-" + Math.floor(Math.random() * 10000);
                    src_obj.varname = src_vn;
                }
                if (!varname_set[src_vn]) {
                    external_inputs.push({
                        src_varname: src_vn,
                        src_outlet: in_cords[j].srcoutlet,
                        dst_varname: vn,
                        dst_inlet: in_cords[j].dstinlet
                    });
                }
            }
        }
    }

    // 3. Calculate bounding box
    var min_x = Infinity, min_y = Infinity, max_x = -Infinity, max_y = -Infinity;
    for (var i = 0; i < objects.length; i++) {
        var rect = objects[i].rect;
        if (rect[0] < min_x) min_x = rect[0];
        if (rect[1] < min_y) min_y = rect[1];
        if (rect[2] > max_x) max_x = rect[2];
        if (rect[3] > max_y) max_y = rect[3];
    }

    // 4. Create inlet/outlet mappings
    // Group external inputs by (dst_varname, dst_inlet)
    var inlet_map = {};
    var inlet_list = [];

    for (var i = 0; i < external_inputs.length; i++) {
        var ei = external_inputs[i];
        var key = ei.dst_varname + ":" + ei.dst_inlet;
        if (inlet_map[key] === undefined) {
            inlet_map[key] = inlet_list.length;
            inlet_list.push({
                idx: inlet_list.length,
                dst_varname: ei.dst_varname,
                dst_inlet: ei.dst_inlet,
                external: []
            });
        }
        inlet_list[inlet_map[key]].external.push({
            src_varname: ei.src_varname,
            src_outlet: ei.src_outlet
        });
    }

    // Group external outputs by (src_varname, src_outlet)
    var outlet_map = {};
    var outlet_list = [];

    for (var i = 0; i < external_outputs.length; i++) {
        var eo = external_outputs[i];
        var key = eo.src_varname + ":" + eo.src_outlet;
        if (outlet_map[key] === undefined) {
            outlet_map[key] = outlet_list.length;
            outlet_list.push({
                idx: outlet_list.length,
                src_varname: eo.src_varname,
                src_outlet: eo.src_outlet,
                external: []
            });
        }
        outlet_list[outlet_map[key]].external.push({
            dst_varname: eo.dst_varname,
            dst_inlet: eo.dst_inlet
        });
    }

    // 5. Create subpatcher at top-left of bounding box
    var sub_obj = current_patcher.newdefault(min_x, min_y, "patcher", subpatcher_name);
    sub_obj.varname = subpatcher_varname;
    var subpatch = sub_obj.subpatcher();

    // 6. Calculate internal layout
    var internal_offset_x = 50;
    var internal_offset_y = 50 + (inlet_list.length > 0 ? 40 : 0);
    var outlet_y = (max_y - min_y) + internal_offset_y + 50;

    // 7. Create inlets at top of subpatcher
    var inlet_varnames = [];
    for (var i = 0; i < inlet_list.length; i++) {
        var inlet_x = 50 + i * 80;
        var inlet_vn = "_inlet_" + i;
        var inlet_obj = subpatch.newdefault(inlet_x, 30, "inlet");
        inlet_obj.varname = inlet_vn;
        inlet_varnames.push(inlet_vn);
    }

    // 8. Create outlets at bottom
    var outlet_varnames = [];
    for (var i = 0; i < outlet_list.length; i++) {
        var outlet_x = 50 + i * 80;
        var outlet_vn = "_outlet_" + i;
        var outlet_obj = subpatch.newdefault(outlet_x, outlet_y, "outlet");
        outlet_obj.varname = outlet_vn;
        outlet_varnames.push(outlet_vn);
    }

    // 9. Complete encapsulation directly with boxtext access
    var encap_data = {
        request_id: request_id,
        subpatcher_varname: subpatcher_varname,
        objects_info: [],
        internal_connections: internal_connections,
        inlet_list: inlet_list,
        outlet_list: outlet_list,
        inlet_varnames: inlet_varnames,
        outlet_varnames: outlet_varnames,
        varname_set: varname_set
    };
    for (var i = 0; i < objects.length; i++) {
        var o = objects[i];
        encap_data.objects_info.push({
            varname: o.varname,
            maxclass: o.maxclass,
            rect: o.rect,
            new_x: (o.rect[0] - min_x) + internal_offset_x,
            new_y: (o.rect[1] - min_y) + internal_offset_y
        });
    }
    complete_encapsulate(JSON.stringify(encap_data));
}

// ========================================
// V8 handler functions (boxtext access):

function complete_signal_safety(data_str) {
    var data = safe_parse_json(data_str);
    if (!data) return;

    var p = current_patcher;
    var request_id = data.request_id;
    var warnings = data.warnings || [];
    var objects_to_check = data.objects_to_check || [];

    // Check *~ and comb~ objects for dangerous gain/feedback values
    for (var i = 0; i < objects_to_check.length; i++) {
        var vn = objects_to_check[i];
        var obj = p.getnamed(vn);
        if (!obj) continue;

        var boxtext = obj.boxtext || "";
        var parts = boxtext.split(" ");
        var mc = obj.maxclass;

        if (mc === "*~" || mc === "times~") {
            // Check for gain > 1.0
            // *~ can have 0 or 1 argument (the gain multiplier)
            if (parts.length > 1) {
                var gain = parseFloat(parts[1]);
                if (!isNaN(gain) && gain > 1.0) {
                    warnings.push({
                        type: "HIGH_GAIN",
                        message: "*~ with gain > 1.0 may cause clipping",
                        object: vn,
                        value: gain
                    });
                }
            }
        } else if (mc === "comb~") {
            // comb~ args: maxdelay delay feedback feedforward gain
            // feedback is the 3rd argument (index 3 in parts, since parts[0] is "comb~")
            if (parts.length >= 4) {
                var feedback = parseFloat(parts[3]);
                if (!isNaN(feedback) && Math.abs(feedback) >= 1.0) {
                    warnings.push({
                        type: "UNSAFE_FEEDBACK",
                        message: "comb~ feedback >= 1.0 will cause runaway gain",
                        object: vn,
                        value: feedback
                    });
                }
            }
        }
    }

    // Return results
    if (data.is_add_object_response) {
        // Response for add_object with signal safety check
        var result_data = data.result_data || {"success": true};
        var signal_warnings = (data.signal_warnings || []).concat(warnings);

        if (signal_warnings.length > 0) {
            var signal_msgs = [];
            for (var i = 0; i < signal_warnings.length; i++) {
                var w = signal_warnings[i];
                var msg = "[" + w.type + "] " + w.message;
                if (w.object) msg += " (object: " + w.object + ")";
                if (w.value !== undefined) msg += " value: " + w.value;
                signal_msgs.push(msg);
            }
            result_data["signal_warnings"] = signal_msgs;
        }

        var result = { "request_id": request_id, "results": result_data };
        outlet(1, "response", JSON.stringify(result));
    } else {
        // Manual check_signal_safety call - send full response
        var result = {
            "request_id": request_id,
            "results": {
                "safe": warnings.length === 0,
                "warnings": warnings,
                "signal_objects_count": data.signal_objects_count,
                "signal_connections_count": data.signal_connections_count
            }
        };
        outlet(1, "response", JSON.stringify(result));
    }
}

function complete_encapsulate(data_str) {
    var data = safe_parse_json(data_str);
    if (!data) return;

    var p = current_patcher;
    var request_id = data.request_id;
    var subpatcher_varname = data.subpatcher_varname;
    var objects_info = data.objects_info;
    var internal_connections = data.internal_connections;
    var inlet_list = data.inlet_list;
    var outlet_list = data.outlet_list;
    var inlet_varnames = data.inlet_varnames;
    var outlet_varnames = data.outlet_varnames;
    var varname_set = data.varname_set;

    // Get subpatcher
    var sub_obj = p.getnamed(subpatcher_varname);
    if (!sub_obj) {
        var result = {"request_id": request_id, "results": {
            "success": false,
            "error": "Subpatcher not found: " + subpatcher_varname
        }};
        outlet(1, "response", JSON.stringify(result));
        return;
    }
    var subpatch = sub_obj.subpatcher();

    // Map old varnames to new internal varnames
    var new_varname_map = {};

    // Recreate objects inside subpatcher using boxtext
    for (var i = 0; i < objects_info.length; i++) {
        var o = objects_info[i];
        var orig_obj = p.getnamed(o.varname);
        if (!orig_obj) {
            post("encapsulate: original object not found: " + o.varname + "\n");
            continue;
        }

        var boxtext = orig_obj.boxtext || "";
        var obj_type = o.maxclass;
        var new_vn = "_enc_" + o.varname;
        var obj_args = [];

        // Get object type from boxtext when available - this preserves user-facing names
        // (e.g., ">~" instead of "greaterthan~", "t" instead of "trigger")
        if (boxtext && obj_type !== "message" && obj_type !== "comment") {
            var boxtext_parts = boxtext.split(" ");
            if (boxtext_parts[0]) {
                obj_type = boxtext_parts[0];  // Use the user-facing name from boxtext
            }
        }

        // Get original dimensions
        var orig_rect = orig_obj.rect;
        var orig_width = orig_rect[2] - orig_rect[0];
        var orig_height = orig_rect[3] - orig_rect[1];

        // Handle different object types
        if (obj_type === "message") {
            // For message boxes, boxtext IS the content
            obj_args = boxtext.split(" ");
            // Convert numeric strings to numbers, but preserve special Max syntax:
            // $1-$9 (variable substitution), \, \; \$ (escapes), commas, semicolons
            for (var j = 0; j < obj_args.length; j++) {
                var arg = obj_args[j];
                // Skip if contains special characters: $, \, comma, semicolon
                if (arg.indexOf("$") !== -1 ||
                    arg.indexOf("\\") !== -1 ||
                    arg.indexOf(",") !== -1 ||
                    arg.indexOf(";") !== -1) {
                    continue;  // Keep as string
                }
                // Only convert pure numeric values
                if (arg.match(/^-?\d*\.?\d+$/)) {
                    var num = parseFloat(arg);
                    if (!isNaN(num)) {
                        // Preserve integer vs float distinction
                        if (arg.indexOf(".") !== -1) {
                            obj_args[j] = num;
                        } else {
                            obj_args[j] = Math.floor(num);
                        }
                    }
                }
            }
        } else if (obj_type === "comment") {
            // For comments, boxtext is the text content - keep as single string
            obj_args = [boxtext];
        } else if (boxtext) {
            // For regular objects, boxtext is "type arg1 arg2..."
            var parts = boxtext.split(" ");
            obj_args = parts.slice(1);  // Skip the type, just get args
            // Convert string numbers back to numbers
            for (var j = 0; j < obj_args.length; j++) {
                var num = parseFloat(obj_args[j]);
                if (!isNaN(num) && obj_args[j].match(/^-?\d*\.?\d+$/)) {
                    // Preserve integer vs float distinction
                    if (obj_args[j].indexOf(".") !== -1) {
                        obj_args[j] = num;
                    } else {
                        obj_args[j] = Math.floor(num);
                    }
                }
            }
        }

        // Create object in subpatcher (use float formatting for sensitive objects)
        var new_obj;
        if (FLOAT_SENSITIVE_OBJECTS[obj_type] && obj_args.length > 0) {
            var formatted_args = [];
            for (var j = 0; j < obj_args.length; j++) {
                formatted_args.push(format_float_arg(obj_args[j]));
            }
            var boxtext_str = obj_type + " " + formatted_args.join(" ");
            new_obj = subpatch.newdefault(o.new_x, o.new_y, boxtext_str);
        } else {
            new_obj = subpatch.newdefault(o.new_x, o.new_y, obj_type, obj_args);
        }
        new_obj.varname = new_vn;
        new_varname_map[o.varname] = new_vn;

        // Set content for message and comment boxes
        if (obj_type === "message" || obj_type === "comment") {
            new_obj.message("set", obj_args);
        }

        // Preserve original dimensions
        var new_rect = new_obj.rect;
        new_obj.rect = [new_rect[0], new_rect[1], new_rect[0] + orig_width, new_rect[1] + orig_height];
    }

    // Reconnect internal connections
    for (var i = 0; i < internal_connections.length; i++) {
        var ic = internal_connections[i];
        var src = subpatch.getnamed(new_varname_map[ic.src_varname]);
        var dst = subpatch.getnamed(new_varname_map[ic.dst_varname]);
        if (src && dst) {
            subpatch.connect(src, ic.src_outlet, dst, ic.dst_inlet);
        }
    }

    // Connect inlets to internal objects
    for (var i = 0; i < inlet_list.length; i++) {
        var il = inlet_list[i];
        var inlet_obj = subpatch.getnamed(inlet_varnames[i]);
        var dst = subpatch.getnamed(new_varname_map[il.dst_varname]);
        if (inlet_obj && dst) {
            subpatch.connect(inlet_obj, 0, dst, il.dst_inlet);
        }
    }

    // Connect internal objects to outlets
    for (var i = 0; i < outlet_list.length; i++) {
        var ol = outlet_list[i];
        var outlet_obj = subpatch.getnamed(outlet_varnames[i]);
        var src = subpatch.getnamed(new_varname_map[ol.src_varname]);
        if (src && outlet_obj) {
            subpatch.connect(src, ol.src_outlet, outlet_obj, 0);
        }
    }

    // Connect external sources to subpatcher inlets (in parent patcher)
    for (var i = 0; i < inlet_list.length; i++) {
        var il = inlet_list[i];
        for (var j = 0; j < il.external.length; j++) {
            var ext = il.external[j];
            var src = p.getnamed(ext.src_varname);
            if (src) {
                p.connect(src, ext.src_outlet, sub_obj, i);
            }
        }
    }

    // Connect subpatcher outlets to external destinations (in parent patcher)
    for (var i = 0; i < outlet_list.length; i++) {
        var ol = outlet_list[i];
        for (var j = 0; j < ol.external.length; j++) {
            var ext = ol.external[j];
            var dst = p.getnamed(ext.dst_varname);
            if (dst) {
                p.connect(sub_obj, i, dst, ext.dst_inlet);
            }
        }
    }

    // Remove original objects
    for (var i = 0; i < objects_info.length; i++) {
        var orig_obj = p.getnamed(objects_info[i].varname);
        if (orig_obj) {
            p.remove(orig_obj);
        }
    }

    // Return success
    var result = {"request_id": request_id, "results": {
        "success": true,
        "subpatcher_varname": subpatcher_varname,
        "objects_encapsulated": objects_info.length,
        "inlets_created": inlet_list.length,
        "outlets_created": outlet_list.length,
        "internal_connections": internal_connections.length
    }};
    outlet(1, "response", JSON.stringify(result));
    post("Encapsulated " + objects_info.length + " objects into " + subpatcher_varname + "\n");
}

function autofit_v8(var_name) {
    var p = current_patcher;
    var obj = p.getnamed(var_name);

    if (!obj) throw new Error("autofit_v8: Object not found: " + var_name);

    // Hard skip for inlets/outlets - never resize these
    var mc = obj.maxclass;
    if (mc === "inlet" || mc === "outlet") {
        return;
    }

    // Skip UI objects that should keep default sizes
    var skip_classes = ["toggle", "button", "slider", "dial", "number", "flonum",
                        "kslider", "panel", "live.dial", "live.slider", "live.toggle",
                        "live.button", "live.numbox", "live.menu", "meter~", "spectroscope~",
                        "gain~", "levelmeter~", "multislider", "matrixctrl", "nodes"];
    if (skip_classes.indexOf(mc) !== -1) {
        return; // Keep default size
    }

    // Message boxes get fixed 70px width
    if (obj.maxclass === "message") {
        var rect = obj.rect;
        var current_width = rect[2] - rect[0];
        var current_height = rect[3] - rect[1];
        if (current_width !== 70) {
            obj.rect = [rect[0], rect[1], rect[0] + 70, rect[1] + current_height];
            post("autofit_v8 " + var_name + ": " + current_width + "px -> 70px (message)\n");
        }
        return;
    }

    // Auto-size: objects and comments
    var text = obj.boxtext;
    if (!text) {
        text = obj.maxclass;
    }

    var rect = obj.rect;
    var current_width = rect[2] - rect[0];
    var current_height = rect[3] - rect[1];

    // Calculate width using character lookup + box padding
    var box_padding = 16;
    var min_width = 32;
    var text_width = get_text_width(text);
    var calculated_width = Math.max(min_width, text_width + box_padding);

    // Only resize if significantly different
    if (Math.abs(current_width - calculated_width) > 3) {
        obj.rect = [rect[0], rect[1], rect[0] + calculated_width, rect[1] + current_height];
        post("autofit_v8 " + var_name + ": " + current_width + "px -> " + calculated_width + "px (" + text + ")\n");
    }
}

// ========================================
// Extended API Coverage Handlers
// ========================================

// --- Maxobj extended methods ---

function getboxattr_handler(request_id, varname, attr_name) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var val = obj.getboxattr(attr_name);
    send_response(request_id, {varname: varname, attr_name: attr_name, value: val});
}

function setboxattr_handler(varname, attr_name, attr_value) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    // Same multi-value split logic as set_object_attribute. Trimmed: a leading or trailing space gave an empty
    // word, which Number() reads as 0, so "1 2 " set three values.
    if (typeof attr_value === "string" && attr_value.trim().indexOf(" ") !== -1) {
        var parts = attr_value.trim().split(/\s+/);
        var all_numeric = true;
        for (var i = 0; i < parts.length; i++) {
            if (isNaN(Number(parts[i]))) { all_numeric = false; break; }
        }
        if (all_numeric) {
            var typed = [];
            for (var i = 0; i < parts.length; i++) {
                typed.push(Number(parts[i]));
            }
            var args = [attr_name].concat(typed);
            obj.setboxattr.apply(obj, args);
            return;
        }
    }
    obj.setboxattr(attr_name, attr_value);
}

function getboxattrnames_handler(request_id, varname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var names = obj.getboxattrnames() || [];
    send_response(request_id, {varname: varname, names: names});
}

function getattrattr_handler(request_id, varname, attr_name, attr_attr_name) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var val = obj.getattrattr(attr_name, attr_attr_name);
    send_response(request_id, {varname: varname, attr_name: attr_name, attr_attr_name: attr_attr_name, value: val});
}

function getboxattrattr_handler(request_id, varname, attr_name, attr_attr_name) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var val = obj.getboxattrattr(attr_name, attr_attr_name);
    send_response(request_id, {varname: varname, attr_name: attr_name, attr_attr_name: attr_attr_name, value: val});
}

function setattrdefault_handler(varname, attr_name) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    obj.setattrdefault(attr_name);
}

function setboxattrdefault_handler(varname, attr_name) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    obj.setboxattrdefault(attr_name);
}

function setvalueof_handler(varname, value) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    obj.setvalueof(value);
}

function getvalueof_handler(request_id, varname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var val = obj.getvalueof();
    send_response(request_id, {varname: varname, value: val, maxclass: obj.maxclass});
}

function attrname_forstylemap_handler(request_id, varname, mapname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var name = obj.attrname_forstylemap(mapname);
    send_response(request_id, {varname: varname, mapname: mapname, attr_name: name});
}

function help_handler(varname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    obj.help();
}

// --- Maxobj property access ---

function get_obj_property(request_id, varname, property) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var val = obj[property];
    // Handle Maxobj references — return varname instead of object
    if (val && typeof val === "object" && val.varname !== undefined) {
        val = {_type: "Maxobj", varname: val.varname, maxclass: val.maxclass};
    }
    // Handle Patcher references
    if (val && typeof val === "object" && val.name !== undefined && val.firstobject !== undefined) {
        val = {_type: "Patcher", name: val.name, filepath: val.filepath || null};
    }
    send_response(request_id, {varname: varname, property: property, value: val});
}

function set_obj_property(varname, property, value) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    obj[property] = value;
}

// --- Patcher extended methods ---

function patcher_bringtofront(varname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    current_patcher.bringtofront(obj);
}

function patcher_sendtoback(varname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    current_patcher.sendtoback(obj);
}

function patcher_newobject(request_id, classname, args) {
    var new_obj = current_patcher.newobject(classname, args || "");
    if (!new_obj) { send_error_response(request_id, "Failed to create object: " + classname); return; }
    send_response(request_id, {
        varname: new_obj.varname || "",
        maxclass: new_obj.maxclass,
        rect: new_obj.rect
    });
}

function patcher_getlogical(request_id, test_fn_body) {
    var test_fn = new Function("obj", test_fn_body);
    var results = current_patcher.getlogical(test_fn);
    var out = [];
    if (results) {
        for (var i = 0; i < results.length; i++) {
            out.push({varname: results[i].varname || "", maxclass: results[i].maxclass, rect: results[i].rect});
        }
    }
    send_response(request_id, {objects: out, count: out.length});
}

// Both return their result: in a batch it is the step's result (send_response sends nothing for a batch id).
function patcher_getattr(request_id, attr_name) {
    var val = current_patcher.getattr(attr_name);
    const result = {attr_name: attr_name, value: val};
    send_response(request_id, result);
    return result;
}

function patcher_setattr(attr_name, value) {
    current_patcher.setattr(attr_name, value);
}

function patcher_getattrnames(request_id) {
    var names = current_patcher.getattrnames() || [];
    const result = {names: names};
    send_response(request_id, result);
    return result;
}

function patcher_getattrattr(request_id, attr_name, attr_attr_name) {
    var val = current_patcher.getattrattr(attr_name, attr_attr_name);
    send_response(request_id, {attr_name: attr_name, attr_attr_name: attr_attr_name, value: val});
}

function patcher_setattrdefault(attr_name) {
    current_patcher.setattrdefault(attr_name);
}

// --- Patcher property access ---

function get_patcher_property(request_id, property) {
    var val = current_patcher[property];
    // Serialize complex objects
    if (val && typeof val === "object") {
        if (val.varname !== undefined) {
            val = {_type: "Maxobj", varname: val.varname, maxclass: val.maxclass};
        } else if (val.name !== undefined && val.firstobject !== undefined) {
            val = {_type: "Patcher", name: val.name, filepath: val.filepath || null};
        } else if (val.title !== undefined && val.visible !== undefined) {
            // Wind object — serialize its properties
            val = {
                _type: "Wind", title: val.title, visible: val.visible,
                dirty: val.dirty, location: val.location, size: val.size,
                hastitlebar: val.hastitlebar, hasgrow: val.hasgrow,
                haszoom: val.haszoom, hasclose: val.hasclose,
                hashorizscroll: val.hashorizscroll, hasvertscroll: val.hasvertscroll
            };
        }
    }
    send_response(request_id, {property: property, value: val});
}

// --- Wind (window) handlers ---

function wind_bringtofront() {
    var w = current_patcher.wind;
    if (!w) throw new Error("Current patcher has no window");
    w.bringtofront();
}

function wind_sendtoback() {
    var w = current_patcher.wind;
    if (!w) throw new Error("Current patcher has no window");
    w.sendtoback();
}

function wind_scrollto(x, y) {
    var w = current_patcher.wind;
    if (!w) throw new Error("Current patcher has no window");
    w.scrollto(x, y);
}

function wind_setlocation(left, top, right, bottom) {
    var w = current_patcher.wind;
    if (!w) throw new Error("Current patcher has no window");
    w.setlocation(left, top, right, bottom);
}

function wind_get_property(request_id, property) {
    var w = current_patcher.wind;
    if (!w) { send_error_response(request_id, "Current patcher has no window"); return; }
    send_response(request_id, {property: property, value: w[property]});
}

function wind_set_property(property, value) {
    var w = current_patcher.wind;
    if (!w) throw new Error("Current patcher has no window");
    w[property] = value;
}

function wind_get_all(request_id) {
    var w = current_patcher.wind;
    if (!w) { send_error_response(request_id, "Current patcher has no window"); return; }
    send_response(request_id, {
        title: w.title, visible: w.visible, dirty: w.dirty,
        location: w.location, size: w.size,
        hastitlebar: w.hastitlebar, hasgrow: w.hasgrow,
        haszoom: w.haszoom, hasclose: w.hasclose,
        hashorizscroll: w.hashorizscroll, hasvertscroll: w.hasvertscroll
    });
}

// --- Max singleton handlers ---

function max_get_property(request_id, property) {
    var val = max[property];
    send_response(request_id, {property: property, value: val});
}

function max_get_all(request_id) {
    send_response(request_id, {
        version: max.version, apppath: max.apppath, os: max.os,
        osversion: max.osversion, arch: max.arch, time: max.time,
        isplugin: max.isplugin, isruntime: max.isruntime,
        mainthread: max.mainthread, loadbangdisabled: max.loadbangdisabled,
        frontpatcher: max.frontpatcher ? max.frontpatcher.name : null
    });
}

function max_message_handler(message) {
    var args = parse_message_args(message);
    max.message.apply(max, args);
}

function max_getattr_handler(request_id, attr_name) {
    var val = max.getattr(attr_name);
    send_response(request_id, {attr_name: attr_name, value: val});
}

function max_setattr_handler(attr_name, value) {
    max.setattr(attr_name, value);
}

function max_getattrnames_handler(request_id) {
    var names = max.getattrnames() || [];
    send_response(request_id, {names: names});
}

function max_getcolor_handler(request_id, colorname) {
    var val = max.getcolor(colorname);
    send_response(request_id, {colorname: colorname, value: val});
}

function max_setcolor_handler(colorname, r, g, b, a) {
    max.setcolor(colorname, r, g, b, a);
}

// --- Buffer extended methods ---

function buffer_create(request_id, name, duration, channels) {
    var buf = new Buffer(name);
    if (duration && channels) {
        buf.send("sizeinsamps", duration, channels);
    }
    send_response(request_id, {name: name, created: true});
}

function buffer_send_msg(name, message) {
    var buf = new Buffer(name);
    var args = parse_message_args(message);
    buf.send.apply(buf, args);
}

function buffer_length(request_id, name) {
    var buf = new Buffer(name);
    send_response(request_id, {
        name: name,
        length_ms: buf.length(),
        framecount: buf.framecount(),
        channelcount: buf.channelcount()
    });
}

function buffer_getname(request_id, name) {
    var buf = new Buffer(name);
    send_response(request_id, {name: buf.getname()});
}

function buffer_setname(name, newname) {
    var buf = new Buffer(name);
    buf.setname(newname);
}

// --- Dict extended methods ---

function dict_append(name, key, value) {
    const d = named_dict(name);
    d.append(key, value);
}

function dict_contains(request_id, name, key) {
    const d = named_dict(name);
    send_response(request_id, {name: name, key: key, contains: d.contains(key) ? true : false});
}

function dict_remove(name, key) {
    const d = named_dict(name);
    d.remove(key);
}

function dict_replace(name, key, value) {
    const d = named_dict(name);
    d.replace(key, value);
}

function dict_getsize(request_id, name, key) {
    const d = named_dict(name);
    send_response(request_id, {name: name, key: key, size: d.getsize(key)});
}

function dict_gettype(request_id, name, key) {
    const d = named_dict(name);
    send_response(request_id, {name: name, key: key, type: d.gettype(key)});
}

function dict_getnames(request_id) {
    var d = new Dict();
    var names = d.getnames() || [];
    send_response(request_id, {names: names});
}

function dict_clone(request_id, name, newname) {
    // Dict.clone(name) copies the NAMED dict INTO this one (docs.cycling74.com/apiref/js/dict).
    const d = named_dict(newname);
    d.clone(name);
    send_response(request_id, {source: name, clone: newname, keys: d.getkeys()});
}

function dict_stringify(request_id, name) {
    const d = named_dict(name);
    send_response(request_id, {name: name, json: d.stringify()});
}

function dict_parse(name, json_str) {
    const d = named_dict(name);
    d.parse(json_str);
}

function dict_setparse(name, key, value_str) {
    const d = named_dict(name);
    d.setparse(key, value_str);
}

function dict_readany(name, filename) {
    const d = named_dict(name);
    d.readany(filename);
}

function dict_writeagain(name) {
    const d = named_dict(name);
    d.writeagain();
}

function dict_export_yaml(name, filename) {
    const d = named_dict(name);
    d.export_yaml(filename);
}

function dict_import_yaml(name, filename) {
    const d = named_dict(name);
    d.import_yaml(filename);
}

function dict_push_to_coll(name, coll_name) {
    const d = named_dict(name);
    d.push_to_coll(coll_name);
}

function dict_pull_from_coll(name, coll_name) {
    const d = named_dict(name);
    d.pull_from_coll(coll_name);
}

// --- Target-side helper (2026-11-27) ---
// The agent drops a bare [v8] into the target's top patcher, loads agent/m9helper.js into it with
// "compile <path>", makes one synchronous call and removes it. Read-only calls leave the dirty state as it
// was. The answer comes back through the Global "max9cli_helper".
function helper_path() {
    const fp = String(root_patcher.filepath || "");
    const dir = fp.slice(0, fp.lastIndexOf("/") + 1);
    return dir + "m9helper.js";
}

function with_target_helper(read_only, fn) {
    const target = patcher_stack.length ? patcher_stack[0].patcher : current_patcher;
    const w = target.wind;
    const was_dirty = !!(w && w.dirty);
    const h = target.newdefault(-300, -300, "v8");
    const g = new Global("max9cli_helper");
    g.result = "";
    try {
        h.message("compile", helper_path());
        fn(h);
        const r = g.result ? JSON.parse(g.result) : null;
        if (!r) throw new Error("the helper did not answer (" + helper_path() + " not loaded?)");
        if (!r.ok) throw new Error(r.error);
        return r.value;
    } finally {
        target.remove(h);
        if (read_only && w && !was_dirty) w.dirty = 0;
    }
}

function snapshot_call(method, args) {
    const m = String(method || "");
    const read_only = m === "methods" || /^get/.test(m);
    const value = with_target_helper(read_only, (h) => h.message("snapshot_call", m, JSON.stringify(args)));
    return {success: true, method: m, value: value};
}









// --- PolyBuffer handlers ---

function polybuffer_info(request_id, name) {
    var pb = new PolyBuffer(name);
    send_response(request_id, {
        name: pb.name, count: pb.count, size: pb.size
    });
}

function polybuffer_dump(request_id, name) {
    var pb = new PolyBuffer(name);
    send_response(request_id, {name: name, buffers: pb.dump()});
}

function polybuffer_getbufferlist(request_id, name) {
    var pb = new PolyBuffer(name);
    send_response(request_id, {name: name, buffers: pb.getbufferlist()});
}

function polybuffer_send(name, index, message) {
    var pb = new PolyBuffer(name);
    var args = parse_message_args(message);
    pb.send.apply(pb, [index].concat(args));
}

function polybuffer_readfolder(name, path) {
    var pb = new PolyBuffer(name);
    pb.readfolder(path);
}

function polybuffer_writefolder(name, path) {
    var pb = new PolyBuffer(name);
    pb.writefolder(path);
}

function polybuffer_append(name, filepath) {
    var pb = new PolyBuffer(name);
    pb.append(filepath);
}

function polybuffer_appendempty(name, duration, channels) {
    var pb = new PolyBuffer(name);
    pb.appendempty(duration, channels);
}

function polybuffer_clear(name) {
    var pb = new PolyBuffer(name);
    pb.clear();
}

// --- MaxobjListener handlers ---
// Listeners are stateful — store them by ID for later cleanup
var _listeners = {};
var _listener_counter = 0;

function listener_create(request_id, varname, attr_name) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }

    var lid = "listener_" + (++_listener_counter);
    var callback = function(data) {
        // Send notification via outlet
        outlet(1, "response", JSON.stringify({
            id: lid,
            success: true,
            result: {
                type: "listener_notification",
                listener_id: lid,
                varname: varname,
                attr_name: data.attrname || null,
                value: data.value
            },
            errors: []
        }));
    };

    var listener;
    if (attr_name) {
        listener = new MaxobjListener(obj, attr_name, callback);
    } else {
        listener = new MaxobjListener(obj, callback);
    }

    _listeners[lid] = listener;
    send_response(request_id, {listener_id: lid, varname: varname, attr_name: attr_name || null});
}

function listener_getvalue(request_id, listener_id) {
    var l = _listeners[listener_id];
    if (!l) { send_error_response(request_id, "Listener not found: " + listener_id); return; }
    send_response(request_id, {listener_id: listener_id, value: l.getvalue()});
}

function listener_setvalue(listener_id, value) {
    var l = _listeners[listener_id];
    if (!l) throw new Error("Listener not found: " + listener_id);
    l.setvalue(value);
}

function listener_setvalue_silent(listener_id, value) {
    var l = _listeners[listener_id];
    if (!l) throw new Error("Listener not found: " + listener_id);
    l.setvalue_silent(value);
}

function listener_destroy(listener_id) {
    if (_listeners[listener_id]) {
        delete _listeners[listener_id];
    }
}

// --- ParameterInfoProvider / ParameterListener ---

var _param_listeners = {};
var _param_listener_counter = 0;

function param_info_getnames(request_id) {
    var pip = new ParameterInfoProvider(current_patcher);
    var names = pip.getnames() || [];
    send_response(request_id, {names: names});
}

function safe_serialize(obj, depth) {
    if (depth === undefined) depth = 0;
    if (depth > 2) return "[max depth]";
    if (obj === null || obj === undefined) return obj;
    if (typeof obj !== "object") return obj;
    // Detect Max objects with circular refs
    if (obj.firstobject !== undefined) return {_type: "Patcher", name: obj.name || ""};
    if (obj.wind !== undefined && obj.assoc !== undefined) return {_type: "Wind", title: obj.title || ""};
    if (obj.maxclass !== undefined && obj.varname !== undefined) return {_type: "Maxobj", varname: obj.varname, maxclass: obj.maxclass};
    if (Array.isArray(obj)) {
        var arr = [];
        for (var i = 0; i < obj.length; i++) arr.push(safe_serialize(obj[i], depth + 1));
        return arr;
    }
    var result = {};
    var keys = Object.keys(obj);
    for (var k = 0; k < keys.length; k++) {
        result[keys[k]] = safe_serialize(obj[keys[k]], depth + 1);
    }
    return result;
}

function param_info_getinfo(request_id, param_name) {
    var pip = new ParameterInfoProvider(current_patcher);
    var raw = pip.getinfo(param_name);
    send_response(request_id, {param_name: param_name, info: safe_serialize(raw)});
}

function param_listener_create(request_id, param_name) {
    var plid = "paraml_" + (++_param_listener_counter);
    var callback = function(data) {
        outlet(1, "response", JSON.stringify({
            id: plid,
            success: true,
            result: {
                type: "param_listener_notification",
                listener_id: plid,
                param_name: param_name,
                value: data.value
            },
            errors: []
        }));
    };

    var pl = new ParameterListener(param_name, callback);
    _param_listeners[plid] = pl;
    send_response(request_id, {listener_id: plid, param_name: param_name});
}

function param_listener_getvalue(request_id, listener_id) {
    var pl = _param_listeners[listener_id];
    if (!pl) { send_error_response(request_id, "Parameter listener not found: " + listener_id); return; }
    send_response(request_id, {listener_id: listener_id, value: pl.getvalue()});
}

function param_listener_setvalue(listener_id, value) {
    var pl = _param_listeners[listener_id];
    if (!pl) throw new Error("Parameter listener not found: " + listener_id);
    pl.setvalue(value);
}

function param_listener_destroy(listener_id) {
    if (_param_listeners[listener_id]) {
        delete _param_listeners[listener_id];
    }
}

// --- Global object handler ---

function global_sendnamed(name, message) {
    var args = parse_message_args(message);
    messnamed.apply(null, [name].concat(args));
}

// ========================================
// 100% API Coverage — Remaining Classes
// ========================================

// --- LiveAPI missing properties ---

function lapi_get_property(request_id, path, property) {
    var api = new LiveAPI(path);
    if (!api.valid) { send_error_response(request_id, "Invalid LOM path: " + path); return; }
    send_response(request_id, {path: path, property: property, value: api[property]});
}

function lapi_get_all_properties(request_id, path) {
    var api = new LiveAPI(path);
    if (!api.valid) { send_error_response(request_id, "Invalid LOM path: " + path); return; }
    send_response(request_id, {
        path: api.unquotedpath, id: api.id, type: api.type,
        mode: api.mode, info: api.info,
        property: api.property, proptype: api.proptype,
        valid: api.valid,
        patcher: api.patcher ? api.patcher.name : null
    });
}

function lapi_set_mode(path, mode) {
    var api = new LiveAPI(path);
    if (!api.valid) throw new Error("Invalid LOM path: " + path);
    api.mode = mode;
}

function lapi_set_property_name(path, property) {
    var api = new LiveAPI(path);
    if (!api.valid) throw new Error("Invalid LOM path: " + path);
    api.property = property;
}

// --- Buffer remaining methods ---

function buffer_freepeer(name) {
    var buf = new Buffer(name);
    buf.freepeer();
}

function buffer_getattr(request_id, name, attr_name) {
    var buf = new Buffer(name);
    var val = buf.getattr(attr_name);
    send_response(request_id, {name: name, attr_name: attr_name, value: val});
}

function buffer_setattr(name, attr_name, value) {
    var buf = new Buffer(name);
    buf.setattr(attr_name, value);
}

// --- Dict remaining methods ---

function dict_freepeer(name) {
    const d = named_dict(name);
    held_dicts.delete(name);
    d.freepeer();
}

// --- PolyBuffer remaining methods ---

function polybuffer_open(name) {
    var pb = new PolyBuffer(name);
    pb.open();
}

function polybuffer_wclose(name) {
    var pb = new PolyBuffer(name);
    pb.wclose();
}

function polybuffer_print(name) {
    var pb = new PolyBuffer(name);
    pb.print();
}

function polybuffer_getshortname(request_id, name, filename) {
    var pb = new PolyBuffer(name);
    var result = pb.getshortname(filename);
    send_response(request_id, {name: name, filename: filename, shortnames: result});
}

// --- File class ---
var _files = {};
var _file_counter = 0;

function file_open(request_id, filename, access, typelist) {
    var fid = "file_" + (++_file_counter);
    var f = new File(filename, access || "read", typelist || "");
    if (!f.isopen) {
        send_error_response(request_id, "Could not open file: " + filename);
        return;
    }
    _files[fid] = f;
    send_response(request_id, {
        file_id: fid, filename: f.filename, foldername: f.foldername,
        filetype: f.filetype, isopen: f.isopen, eof: f.eof
    });
}

function file_open_dialog(request_id, typelist) {
    // A file dialog is modal: with Max in the background it blocks the agent until someone answers it.
    throw new Error("REFUSED: file_open_dialog opens a modal file dialog that blocks the agent; pass a path to file_open.");
}

function file_close(file_id) {
    var f = _files[file_id];
    if (!f) throw new Error("File not found: " + file_id);
    f.close();
    delete _files[file_id];
}

function file_readline(request_id, file_id) {
    var f = _files[file_id];
    if (!f) { send_error_response(request_id, "File not found: " + file_id); return; }
    var line = f.readline();
    send_response(request_id, {file_id: file_id, line: line, eof: f.eof, position: f.position});
}

function file_readstring(request_id, file_id, count) {
    var f = _files[file_id];
    if (!f) { send_error_response(request_id, "File not found: " + file_id); return; }
    var str = f.readstring(count);
    send_response(request_id, {file_id: file_id, data: str, eof: f.eof, position: f.position});
}

function file_readchars(request_id, file_id, count) {
    var f = _files[file_id];
    if (!f) { send_error_response(request_id, "File not found: " + file_id); return; }
    var data = f.readchars(count);
    send_response(request_id, {file_id: file_id, data: data, eof: f.eof, position: f.position});
}

function file_readbytes(request_id, file_id, count) {
    var f = _files[file_id];
    if (!f) { send_error_response(request_id, "File not found: " + file_id); return; }
    var data = f.readbytes(count);
    send_response(request_id, {file_id: file_id, data: data, eof: f.eof, position: f.position});
}

function file_readfloat32(request_id, file_id) {
    var f = _files[file_id];
    if (!f) { send_error_response(request_id, "File not found: " + file_id); return; }
    send_response(request_id, {file_id: file_id, value: f.readfloat32(), position: f.position});
}

function file_readfloat64(request_id, file_id) {
    var f = _files[file_id];
    if (!f) { send_error_response(request_id, "File not found: " + file_id); return; }
    send_response(request_id, {file_id: file_id, value: f.readfloat64(), position: f.position});
}

function file_readint16(request_id, file_id) {
    var f = _files[file_id];
    if (!f) { send_error_response(request_id, "File not found: " + file_id); return; }
    send_response(request_id, {file_id: file_id, value: f.readint16(), position: f.position});
}

function file_readint32(request_id, file_id) {
    var f = _files[file_id];
    if (!f) { send_error_response(request_id, "File not found: " + file_id); return; }
    send_response(request_id, {file_id: file_id, value: f.readint32(), position: f.position});
}

function file_writeline(file_id, line) {
    var f = _files[file_id];
    if (!f) throw new Error("File not found: " + file_id);
    f.writeline(line);
}

function file_writestring(file_id, str) {
    var f = _files[file_id];
    if (!f) throw new Error("File not found: " + file_id);
    f.writestring(str);
}

function file_writechars(file_id, data) {
    var f = _files[file_id];
    if (!f) throw new Error("File not found: " + file_id);
    f.writechars(data);
}

function file_writebytes(file_id, data) {
    var f = _files[file_id];
    if (!f) throw new Error("File not found: " + file_id);
    f.writebytes(data);
}

function file_writefloat32(file_id, value) {
    var f = _files[file_id];
    if (!f) throw new Error("File not found: " + file_id);
    f.writefloat32(value);
}

function file_writefloat64(file_id, value) {
    var f = _files[file_id];
    if (!f) throw new Error("File not found: " + file_id);
    f.writefloat64(value);
}

function file_writeint16(file_id, value) {
    var f = _files[file_id];
    if (!f) throw new Error("File not found: " + file_id);
    f.writeint16(value);
}

function file_writeint32(file_id, value) {
    var f = _files[file_id];
    if (!f) throw new Error("File not found: " + file_id);
    f.writeint32(value);
}

function file_get_property(request_id, file_id, property) {
    var f = _files[file_id];
    if (!f) { send_error_response(request_id, "File not found: " + file_id); return; }
    send_response(request_id, {file_id: file_id, property: property, value: f[property]});
}

function file_set_property(file_id, property, value) {
    var f = _files[file_id];
    if (!f) throw new Error("File not found: " + file_id);
    f[property] = value;
}

// --- Folder class ---
var _folders = {};
var _folder_counter = 0;

function folder_open(request_id, pathname) {
    var fid = "folder_" + (++_folder_counter);
    var f = new Folder(pathname);
    _folders[fid] = f;
    send_response(request_id, {
        folder_id: fid, pathname: f.pathname, count: f.count
    });
}

function folder_next(request_id, folder_id) {
    var f = _folders[folder_id];
    if (!f) { send_error_response(request_id, "Folder not found: " + folder_id); return; }
    f.next();
    send_response(request_id, {
        folder_id: folder_id,
        filename: f.filename, filetype: f.filetype,
        moddate: f.moddate, extension: f.extension,
        end: f.end, index: f.index
    });
}

function folder_reset(folder_id) {
    var f = _folders[folder_id];
    if (!f) throw new Error("Folder not found: " + folder_id);
    f.reset();
}

function folder_close(folder_id) {
    var f = _folders[folder_id];
    if (!f) throw new Error("Folder not found: " + folder_id);
    f.close();
    delete _folders[folder_id];
}

function folder_get_property(request_id, folder_id, property) {
    var f = _folders[folder_id];
    if (!f) { send_error_response(request_id, "Folder not found: " + folder_id); return; }
    send_response(request_id, {folder_id: folder_id, property: property, value: f[property]});
}

function folder_set_property(folder_id, property, value) {
    var f = _folders[folder_id];
    if (!f) throw new Error("Folder not found: " + folder_id);
    f[property] = value;
}

// --- SQLite class ---
var _databases = {};
var _db_counter = 0;

function sqlite_open(request_id, filename) {
    var dbid = "db_" + (++_db_counter);
    var db = new SQLite();
    var result = db.open(filename);
    if (result) {
        send_error_response(request_id, "Could not open database: " + filename + " (" + result + ")");
        return;
    }
    _databases[dbid] = db;
    send_response(request_id, {db_id: dbid, filename: filename});
}

function sqlite_close(db_id) {
    var db = _databases[db_id];
    if (!db) throw new Error("Database not found: " + db_id);
    db.close();
    delete _databases[db_id];
}

function sqlite_exec(request_id, db_id, sql) {
    var db = _databases[db_id];
    if (!db) { send_error_response(request_id, "Database not found: " + db_id); return; }
    // v8 SQLite.exec() requires 2 args: query string + SQLResult object
    var result = new SQLResult();
    var err = db.exec(sql, result);
    if (err) { send_error_response(request_id, "SQL error: " + err); return; }
    var rows = [];
    var fields = [];
    for (var fi = 0; fi < result.numfields(); fi++) {
        fields.push(result.fieldname(fi));
    }
    for (var ri = 0; ri < result.numrecords(); ri++) {
        var row = {};
        for (var fi2 = 0; fi2 < fields.length; fi2++) {
            row[fields[fi2]] = result.value(fi2, ri);
        }
        rows.push(row);
    }
    send_response(request_id, {
        db_id: db_id,
        fields: fields,
        numrecords: rows.length,
        rows: rows,
        lastinsertid: db.lastinsertid()
    });
}

function sqlite_starttransaction(db_id) {
    var db = _databases[db_id];
    if (!db) throw new Error("Database not found: " + db_id);
    db.starttransaction();
}

function sqlite_endtransaction(db_id) {
    var db = _databases[db_id];
    if (!db) throw new Error("Database not found: " + db_id);
    db.endtransaction();
}

// --- Task class ---
var _tasks = {};
var _task_counter = 0;

function task_create(request_id, fn_body, interval, repeat_count) {
    var tid = "task_" + (++_task_counter);
    var fn = new Function(fn_body);
    var t = new Task(fn);
    if (interval !== undefined) t.interval = interval;
    // Note: t.iterations may not be settable in v8.codebox context
    try { if (repeat_count !== undefined) t.iterations = repeat_count; } catch(e) {}
    _tasks[tid] = t;
    send_response(request_id, {task_id: tid, interval: t.interval});
}

function task_execute(task_id) {
    var t = _tasks[task_id];
    if (!t) throw new Error("Task not found: " + task_id);
    t.execute();
}

function task_schedule(task_id, delay) {
    var t = _tasks[task_id];
    if (!t) throw new Error("Task not found: " + task_id);
    t.schedule(delay);
}

function task_repeat(task_id, interval, repeat_count) {
    var t = _tasks[task_id];
    if (!t) throw new Error("Task not found: " + task_id);
    if (interval !== undefined) t.interval = interval;
    // iterations is read-only; repeat(n) takes the count (docs.cycling74.com/apiref/js/task).
    if (repeat_count !== undefined) t.repeat(repeat_count);
    else t.repeat();
}

function task_cancel(task_id) {
    var t = _tasks[task_id];
    if (!t) throw new Error("Task not found: " + task_id);
    t.cancel();
}

function task_destroy(task_id) {
    var t = _tasks[task_id];
    if (t) {
        t.cancel();
        t.freepeer();
        delete _tasks[task_id];
    }
}

function task_get_property(request_id, task_id, property) {
    var t = _tasks[task_id];
    if (!t) { send_error_response(request_id, "Task not found: " + task_id); return; }
    send_response(request_id, {task_id: task_id, property: property, value: t[property]});
}

function task_set_property(task_id, property, value) {
    var t = _tasks[task_id];
    if (!t) throw new Error("Task not found: " + task_id);
    t[property] = value;
}

// --- Global shared data ---
var _globals = {};

function global_create(request_id, name) {
    var g = new Global(name);
    _globals[name] = g;
    send_response(request_id, {name: name, created: true});
}

function global_set(name, key, value) {
    var g = _globals[name];
    if (!g) {
        g = new Global(name);
        _globals[name] = g;
    }
    g[key] = value;
}

function global_get(request_id, name, key) {
    var g = _globals[name];
    if (!g) {
        g = new Global(name);
        _globals[name] = g;
    }
    send_response(request_id, {name: name, key: key, value: g[key]});
}

// --- MaxString ---

function maxstring_get(request_id, name) {
    var ms = new MaxString(name);
    send_response(request_id, {name: name, value: ms.get ? ms.get() : String(ms)});
}

// ========================================
// Drawing, Jitter, and Network API Coverage
// ========================================

// --- MGraphics ---
// Access via v8ui object's js.mgraphics property

function mgraphics_call(request_id, varname, method, args) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var jsobj = obj.js;
    if (!jsobj) { send_error_response(request_id, varname + " has no JS context (not a v8ui/jsui?)"); return; }
    var mg = jsobj.mgraphics;
    if (!mg) { send_error_response(request_id, varname + " has no mgraphics context"); return; }
    if (typeof mg[method] !== "function") { send_error_response(request_id, "MGraphics has no method: " + method); return; }
    var result = mg[method].apply(mg, args || []);
    send_response(request_id, {varname: varname, method: method, result: result !== undefined ? result : null});
}

function mgraphics_batch(request_id, varname, commands) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var jsobj = obj.js;
    if (!jsobj) { send_error_response(request_id, varname + " has no JS context"); return; }
    var mg = jsobj.mgraphics;
    if (!mg) { send_error_response(request_id, varname + " has no mgraphics context"); return; }
    var results = [];
    for (var i = 0; i < commands.length; i++) {
        var cmd = commands[i];
        if (typeof mg[cmd.method] !== "function") {
            results.push({method: cmd.method, error: "not a function"});
            continue;
        }
        var r = mg[cmd.method].apply(mg, cmd.args || []);
        results.push({method: cmd.method, result: r !== undefined ? r : null});
    }
    send_response(request_id, {varname: varname, completed: results.length, results: results});
}

function mgraphics_get_property(request_id, varname, property) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var jsobj = obj.js;
    if (!jsobj || !jsobj.mgraphics) { send_error_response(request_id, varname + " has no mgraphics context"); return; }
    send_response(request_id, {varname: varname, property: property, value: jsobj.mgraphics[property]});
}

function mgraphics_set_property(varname, property, value) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    var jsobj = obj.js;
    if (!jsobj || !jsobj.mgraphics) throw new Error(varname + " has no mgraphics context");
    jsobj.mgraphics[property] = value;
}

function mgraphics_refresh(varname) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    var jsobj = obj.js;
    if (!jsobj) throw new Error(varname + " has no JS context");
    jsobj.refresh();
}

// --- Sketch ---
// Access via v8ui/jsui object's js.sketch property, or standalone

var _sketches = {};
var _sketch_counter = 0;

function sketch_call(request_id, varname, method, args) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var jsobj = obj.js;
    if (!jsobj) { send_error_response(request_id, varname + " has no JS context"); return; }
    var sk = jsobj.sketch;
    if (!sk) { send_error_response(request_id, varname + " has no sketch context"); return; }
    if (typeof sk[method] !== "function") { send_error_response(request_id, "Sketch has no method: " + method); return; }
    var result = sk[method].apply(sk, args || []);
    send_response(request_id, {varname: varname, method: method, result: result !== undefined ? result : null});
}

function sketch_batch(request_id, varname, commands) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var jsobj = obj.js;
    if (!jsobj) { send_error_response(request_id, varname + " has no JS context"); return; }
    var sk = jsobj.sketch;
    if (!sk) { send_error_response(request_id, varname + " has no sketch context"); return; }
    var results = [];
    for (var i = 0; i < commands.length; i++) {
        var cmd = commands[i];
        if (typeof sk[cmd.method] !== "function") {
            results.push({method: cmd.method, error: "not a function"});
            continue;
        }
        var r = sk[cmd.method].apply(sk, cmd.args || []);
        results.push({method: cmd.method, result: r !== undefined ? r : null});
    }
    send_response(request_id, {varname: varname, completed: results.length, results: results});
}

function sketch_get_property(request_id, varname, property) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var jsobj = obj.js;
    if (!jsobj || !jsobj.sketch) { send_error_response(request_id, varname + " has no sketch context"); return; }
    send_response(request_id, {varname: varname, property: property, value: jsobj.sketch[property]});
}

function sketch_set_property(varname, property, value) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    var jsobj = obj.js;
    if (!jsobj || !jsobj.sketch) throw new Error(varname + " has no sketch context");
    jsobj.sketch[property] = value;
}

// --- Image ---

var _images = {};
var _image_counter = 0;

function image_create(request_id, filename) {
    var iid = "img_" + (++_image_counter);
    var img;
    if (filename) {
        img = new Image(filename);
    } else {
        img = new Image();
    }
    _images[iid] = img;
    send_response(request_id, {image_id: iid, size: img.size});
}

function image_call(request_id, image_id, method, args) {
    var img = _images[image_id];
    if (!img) { send_error_response(request_id, "Image not found: " + image_id); return; }
    if (typeof img[method] !== "function") { send_error_response(request_id, "Image has no method: " + method); return; }
    var result = img[method].apply(img, args || []);
    send_response(request_id, {image_id: image_id, method: method, result: result !== undefined ? result : null});
}

function image_get_property(request_id, image_id, property) {
    var img = _images[image_id];
    if (!img) { send_error_response(request_id, "Image not found: " + image_id); return; }
    send_response(request_id, {image_id: image_id, property: property, value: img[property]});
}

function image_destroy(image_id) {
    var img = _images[image_id];
    if (img) {
        img.freepeer();
        delete _images[image_id];
    }
}

// --- JitterObject ---

var _jitter_objects = {};
var _jitter_counter = 0;

function jitter_object_create(request_id, classname, args) {
    var jid = "jit_" + (++_jitter_counter);
    var jobj;
    if (args && args.length > 0) {
        // JitterObject constructor takes classname + args
        var constructor_args = [classname].concat(args);
        jobj = new (Function.prototype.bind.apply(JitterObject, [null].concat(constructor_args)));
    } else {
        jobj = new JitterObject(classname);
    }
    _jitter_objects[jid] = jobj;
    send_response(request_id, {jitter_id: jid, classname: classname, name: jobj.getregisteredname ? jobj.getregisteredname() : null});
}

function jitter_object_call(request_id, jitter_id, method, args) {
    var jobj = _jitter_objects[jitter_id];
    if (!jobj) { send_error_response(request_id, "JitterObject not found: " + jitter_id); return; }
    // JitterObject methods are accessed dynamically
    var result;
    if (args && args.length > 0) {
        result = jobj[method].apply(jobj, args);
    } else if (typeof jobj[method] === "function") {
        result = jobj[method]();
    } else {
        result = jobj[method]; // property access
    }
    send_response(request_id, {jitter_id: jitter_id, method: method, result: result !== undefined ? result : null});
}

function jitter_object_get(request_id, jitter_id, property) {
    var jobj = _jitter_objects[jitter_id];
    if (!jobj) { send_error_response(request_id, "JitterObject not found: " + jitter_id); return; }
    send_response(request_id, {jitter_id: jitter_id, property: property, value: jobj[property]});
}

function jitter_object_set(jitter_id, property, value) {
    var jobj = _jitter_objects[jitter_id];
    if (!jobj) throw new Error("JitterObject not found: " + jitter_id);
    jobj[property] = value;
}

function jitter_object_destroy(jitter_id) {
    var jobj = _jitter_objects[jitter_id];
    if (jobj) {
        jobj.freepeer();
        delete _jitter_objects[jitter_id];
    }
}

// --- JitterMatrix ---

var _jitter_matrices = {};
var _jmatrix_counter = 0;

function jitter_matrix_create(request_id, name, planecount, type, dim) {
    var mid = "jmat_" + (++_jmatrix_counter);
    var mat;
    if (name && planecount && type && dim) {
        mat = new JitterMatrix(planecount, type, dim);
        mat.name = name;
    } else if (name) {
        mat = new JitterMatrix(name);
    } else {
        mat = new JitterMatrix();
    }
    _jitter_matrices[mid] = mat;
    send_response(request_id, {
        matrix_id: mid, name: mat.name, planecount: mat.planecount,
        type: mat.type, dim: mat.dim, size: mat.size
    });
}

function jitter_matrix_call(request_id, matrix_id, method, args) {
    var mat = _jitter_matrices[matrix_id];
    if (!mat) { send_error_response(request_id, "JitterMatrix not found: " + matrix_id); return; }
    if (typeof mat[method] !== "function") { send_error_response(request_id, "JitterMatrix has no method: " + method); return; }
    var result = mat[method].apply(mat, args || []);
    send_response(request_id, {matrix_id: matrix_id, method: method, result: result !== undefined ? result : null});
}

function jitter_matrix_get(request_id, matrix_id, property) {
    var mat = _jitter_matrices[matrix_id];
    if (!mat) { send_error_response(request_id, "JitterMatrix not found: " + matrix_id); return; }
    send_response(request_id, {matrix_id: matrix_id, property: property, value: mat[property]});
}

function jitter_matrix_set(matrix_id, property, value) {
    var mat = _jitter_matrices[matrix_id];
    if (!mat) throw new Error("JitterMatrix not found: " + matrix_id);
    mat[property] = value;
}

function jitter_matrix_getcell(request_id, matrix_id, coords) {
    var mat = _jitter_matrices[matrix_id];
    if (!mat) { send_error_response(request_id, "JitterMatrix not found: " + matrix_id); return; }
    var val = mat.getcell.apply(mat, coords);
    send_response(request_id, {matrix_id: matrix_id, coords: coords, value: val});
}

function jitter_matrix_setcell(matrix_id, coords, values) {
    var mat = _jitter_matrices[matrix_id];
    if (!mat) throw new Error("JitterMatrix not found: " + matrix_id);
    // setcell takes coords... then "val" then values
    var args = coords.concat(["val"]).concat(values);
    mat.setcell.apply(mat, args);
}

function jitter_matrix_destroy(matrix_id) {
    if (_jitter_matrices[matrix_id]) {
        delete _jitter_matrices[matrix_id];
    }
}

// --- JitterListener ---

var _jitter_listeners = {};
var _jlistener_counter = 0;

function jitter_listener_create(request_id, jitter_id, attr_name) {
    var jobj = _jitter_objects[jitter_id];
    if (!jobj) { send_error_response(request_id, "JitterObject not found: " + jitter_id); return; }
    var jlid = "jitl_" + (++_jlistener_counter);
    var callback = function(event) {
        outlet(1, "response", JSON.stringify({
            id: jlid,
            success: true,
            result: {
                type: "jitter_listener_notification",
                listener_id: jlid,
                jitter_id: jitter_id,
                eventname: event.eventname,
                subjectname: event.subjectname
            },
            errors: []
        }));
    };
    var jl;
    if (attr_name) {
        jl = new JitterListener(jobj, attr_name, callback);
    } else {
        jl = new JitterListener(jobj, callback);
    }
    _jitter_listeners[jlid] = jl;
    send_response(request_id, {listener_id: jlid, jitter_id: jitter_id, attr_name: attr_name || null});
}

function jitter_listener_destroy(listener_id) {
    if (_jitter_listeners[listener_id]) {
        delete _jitter_listeners[listener_id];
    }
}

// --- XMLHttpRequest ---

var _xhr_objects = {};
var _xhr_counter = 0;

function xhr_create(request_id) {
    var xid = "xhr_" + (++_xhr_counter);
    var xhr = new XMLHttpRequest();
    _xhr_objects[xid] = xhr;
    send_response(request_id, {xhr_id: xid});
}

function xhr_open(xhr_id, method, url, async) {
    var xhr = _xhr_objects[xhr_id];
    if (!xhr) throw new Error("XMLHttpRequest not found: " + xhr_id);
    xhr.open(method, url, async !== undefined ? async : true);
}

function xhr_set_header(xhr_id, header, value) {
    var xhr = _xhr_objects[xhr_id];
    if (!xhr) throw new Error("XMLHttpRequest not found: " + xhr_id);
    xhr.setRequestHeader(header, value);
}

function xhr_send(request_id, xhr_id, body) {
    var xhr = _xhr_objects[xhr_id];
    if (!xhr) { send_error_response(request_id, "XMLHttpRequest not found: " + xhr_id); return; }

    // Set up completion callback
    var rid = request_id;
    xhr.onload = function() {
        send_response(rid, {
            xhr_id: xhr_id, status: xhr.status, statusText: xhr.statusText,
            responseText: xhr.responseText, readyState: xhr.readyState
        });
    };
    xhr.onerror = function() {
        send_error_response(rid, "XHR request failed: " + xhr.statusText);
    };
    xhr.ontimeout = function() {
        send_error_response(rid, "XHR request timed out");
    };

    xhr.send(body || null);
}

function xhr_abort(xhr_id) {
    var xhr = _xhr_objects[xhr_id];
    if (!xhr) throw new Error("XMLHttpRequest not found: " + xhr_id);
    xhr.abort();
}

function xhr_get_response(request_id, xhr_id) {
    var xhr = _xhr_objects[xhr_id];
    if (!xhr) { send_error_response(request_id, "XMLHttpRequest not found: " + xhr_id); return; }
    send_response(request_id, {
        xhr_id: xhr_id, status: xhr.status, statusText: xhr.statusText,
        responseText: xhr.responseText, readyState: xhr.readyState,
        responseHeaders: xhr.getAllResponseHeaders()
    });
}

function xhr_get_property(request_id, xhr_id, property) {
    var xhr = _xhr_objects[xhr_id];
    if (!xhr) { send_error_response(request_id, "XMLHttpRequest not found: " + xhr_id); return; }
    send_response(request_id, {xhr_id: xhr_id, property: property, value: xhr[property]});
}

function xhr_set_property(xhr_id, property, value) {
    var xhr = _xhr_objects[xhr_id];
    if (!xhr) throw new Error("XMLHttpRequest not found: " + xhr_id);
    xhr[property] = value;
}

function xhr_destroy(xhr_id) {
    if (_xhr_objects[xhr_id]) {
        delete _xhr_objects[xhr_id];
    }
}

// --- Pattern (MGraphics patterns) ---

var _patterns = {};
var _pattern_counter = 0;

function pattern_create_rgba(request_id, r, g, b, a) {
    var pid = "pat_" + (++_pattern_counter);
    var mg_dummy = {pattern_create_rgba: MGraphics.prototype ? MGraphics.prototype.pattern_create_rgba : null};
    // Patterns are created via MGraphics context — store for later use
    _patterns[pid] = {type: "rgba", r: r, g: g, b: b, a: a};
    send_response(request_id, {pattern_id: pid, type: "rgba"});
}

// --- jsthis property access on target objects ---

function jsthis_call(request_id, varname, method, args) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var jsobj = obj.js;
    if (!jsobj) { send_error_response(request_id, varname + " has no JS context"); return; }
    if (typeof jsobj[method] !== "function") { send_error_response(request_id, "jsthis has no method: " + method); return; }
    var result = jsobj[method].apply(jsobj, args || []);
    send_response(request_id, {varname: varname, method: method, result: result !== undefined ? result : null});
}

function jsthis_get(request_id, varname, property) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) { send_error_response(request_id, "Object not found: " + varname); return; }
    var jsobj = obj.js;
    if (!jsobj) { send_error_response(request_id, varname + " has no JS context"); return; }
    send_response(request_id, {varname: varname, property: property, value: jsobj[property]});
}

function jsthis_set(varname, property, value) {
    var obj = current_patcher.getnamed(varname);
    if (!obj) throw new Error("Object not found: " + varname);
    var jsobj = obj.js;
    if (!jsobj) throw new Error(varname + " has no JS context");
    jsobj[property] = value;
}

// ========================================
// for debugging use only:


