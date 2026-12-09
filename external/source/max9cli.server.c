// max9cli.server: the max9cli agent's Unix-socket server as a Max external.
// Messages in max-agent.maxpat's [p Network]:
//   in:  script start | script stop      bind or close the socket
//        response <chunk> [<chunk> ...]  a reply from the v8 dispatcher (chunks joined with no separator)
//        patchers                        answer "patchers <patcher> ..." on out 0 (see m9c_patchers)
//        status                          re-send "running 0|1" on out 1 (the transport face asks after a reload)
//        cordcolor <src> <out> <dst> <in> <r> <g> <b> <a>
//                                        colour the cord between two boxes found by scripting name in any
//                                        open patcher; answers "cordcolor <n changed>" on out 0
//   out 0: command <chunk> [<chunk> ...]  one request for the dispatcher, wired straight to v8 (no route)
//   out 1: running 0|1                    server state, for the transport light
// Socket I/O runs on a thread of its own (core.c); this file only touches Max on the main thread.
#include "ext.h"
#include "ext_obex.h"
#include "jpatcher_api.h"

#include <limits.h>
#include <stdlib.h>
#include <string.h>

#include "core.h"

#define M9C_VERSION "0.3.3"

typedef struct {
	t_object ob;
	void *out_cmd, *out_status;
	void *qe;
	srv *s;
	t_symbol *path;   // @path: socket file; empty = MAX9CLI_SOCKET, else <top patcher folder>/../max.sock
	t_object *patcher;
	void *retry;      // clock: retries a start while the previous server lets go of the socket
	long tries;
	char *resp;
	size_t rcap;
} t_m9c;

static t_class *m9c_class;

static void m9c_notify(void *ctx) { qelem_set(((t_m9c *)ctx)->qe); }   // socket thread; qelem_set is thread-safe
static void m9c_log(void *ctx, const char *msg) { (void)ctx; post("%s", msg); }

#define M9C_CHUNK 16000   // one Max symbol carries at most 32,767 characters to v8; larger requests were dropped

// Send a request as "command <chunk> <chunk> ...": the dispatcher's anything() joins the arguments of
// "command" with no separator. Chunks never split a UTF-8 sequence.
static void m9c_request(void *ctx, const char *line, size_t len) {
	t_m9c *x = ctx;
	// The back-off below moves a cut at most 3 bytes (a UTF-8 sequence is at most 4), so every chunk but the
	// last holds at least M9C_CHUNK - 3 bytes and n atoms always fit the whole request.
	long n = (long)(len / (M9C_CHUNK - 3)) + 2;
	t_atom *av = (t_atom *)sysmem_newptr(n * (long)sizeof(t_atom));
	char *piece = (char *)sysmem_newptr(M9C_CHUNK + 4);
	if (!av || !piece) {
		if (av) sysmem_freeptr(av);
		if (piece) sysmem_freeptr(piece);
		object_error((t_object *)x, "out of memory: dropped a request of %ld bytes", (long)len);
		return;
	}
	long ac = 0;
	size_t i = 0;
	while (i < len && ac < n) {
		size_t full = i + M9C_CHUNK < len ? i + M9C_CHUNK : len, end = full;
		while (end < len && end > i && full - end < 3 && ((unsigned char)line[end] & 0xC0) == 0x80) end--;
		if (end < len && ((unsigned char)line[end] & 0xC0) == 0x80) end = full;   // no sequence start in reach: cut anyway
		memcpy(piece, line + i, end - i);
		piece[end - i] = 0;
		atom_setsym(av + ac++, gensym(piece));
		i = end;
	}
	outlet_anything(x->out_cmd, gensym("command"), ac, av);
	sysmem_freeptr(piece);
	sysmem_freeptr(av);
}

static void m9c_qfn(t_m9c *x) { srv_drain(x->s, m9c_request, x); }

static void m9c_status(t_m9c *x, long v) {
	t_atom a;
	atom_setlong(&a, v);
	outlet_anything(x->out_status, gensym("running"), 1, &a);
}

static void resolve_path(t_m9c *x, char *out, size_t n) {
	if (x->path && x->path->s_name[0]) { snprintf(out, n, "%s", x->path->s_name); return; }
	const char *env = getenv("MAX9CLI_SOCKET");
	if (env && *env) { snprintf(out, n, "%s", env); return; }
	t_symbol *fp = x->patcher ? jpatcher_get_filepath(jpatcher_get_toppatcher(x->patcher)) : NULL;
	if (fp && fp->s_name[0]) {
		// Max paths look like "Macintosh HD:/Users/..."; keep the POSIX part
		const char *p = strstr(fp->s_name, ":/");
		p = p ? p + 1 : fp->s_name;
		char dir[PATH_MAX], real[PATH_MAX];
		snprintf(dir, sizeof dir, "%s", p);
		char *slash = strrchr(dir, '/');
		if (slash) {
			strcpy(slash, "/..");
			if (realpath(dir, real)) { snprintf(out, n, "%s/max.sock", real); return; }
		}
	}
	const char *home = getenv("HOME");
	snprintf(out, n, "%s/.max9cli/max.sock", home ? home : "");
}

#define M9C_RETRY_MS 100
#define M9C_RETRY_MAX 30   // 3 s: a previous server may still be letting go of the socket

static void m9c_try_start(t_m9c *x) {
	char path[PATH_MAX], err[1400];
	resolve_path(x, path, sizeof path);
	int rc = srv_start(x->s, path, err, sizeof err);
	if (rc == SRV_OK) {
		post("max9cli: UDS server listening on %s (max9cli.server %s)", path, M9C_VERSION);
		m9c_status(x, 1);
	} else if (rc == SRV_ERR_IN_USE && ++x->tries < M9C_RETRY_MAX) {
		clock_delay(x->retry, M9C_RETRY_MS);
	} else if (rc == SRV_ERR_IN_USE) {
		post("max9cli: not started, %s", err);   // another agent owns the socket; not an error
		m9c_status(x, 0);
	} else {
		object_error((t_object *)x, "%s", err);
		m9c_status(x, 0);
	}
}

static void m9c_retry_tick(t_m9c *x) { defer_low(x, (method)m9c_try_start, NULL, 0, NULL); }

static void m9c_script(t_m9c *x, t_symbol *s, long ac, t_atom *av) {
	(void)s;
	t_symbol *what = ac ? atom_getsym(av) : gensym("");
	if (what == gensym("start")) {
		if (srv_running(x->s)) { m9c_status(x, 1); return; }
		clock_unset(x->retry);
		x->tries = 0;
		m9c_try_start(x);
	} else if (what == gensym("stop")) {
		clock_unset(x->retry);
		srv_stop(x->s);
		m9c_status(x, 0);
	}
}

static void m9c_response(t_m9c *x, t_symbol *s, long ac, t_atom *av) {
	(void)s;
	size_t len = 0;
	for (long i = 0; i < ac; i++) {
		char num[64];
		const char *piece;
		switch (atom_gettype(av + i)) {
			case A_SYM: piece = atom_getsym(av + i)->s_name; break;
			case A_LONG: snprintf(num, sizeof num, "%lld", (long long)atom_getlong(av + i)); piece = num; break;
			case A_FLOAT: snprintf(num, sizeof num, "%.15g", atom_getfloat(av + i)); piece = num; break;
			default: continue;
		}
		size_t n = strlen(piece);
		if (len + n + 1 > x->rcap) {
			size_t cap = x->rcap ? x->rcap : 65536;
			while (cap < len + n + 1) cap *= 2;
			char *q = sysmem_resizeptr(x->resp, (long)cap);
			if (!q) return;
			x->resp = q;
			x->rcap = cap;
		}
		memcpy(x->resp + len, piece, n);
		len += n;
	}
	if (!len) return;
	x->resp[len] = 0;
	srv_respond(x->s, x->resp, len);
}

// Answer "patchers <patcher> <patcher> ..." on the command outlet, synchronously: one object atom per patcher
// window, in opening order. v8 turns each atom into a Patcher object, so the dispatcher can list every open
// patcher. JavaScript alone cannot: Wind.next only walks towards older windows, and max.frontpatcher
// (jwind_getactive) is null until Max has been the active application once (Max 9.2.1, 2026-11-25).
static void m9c_patchers(t_m9c *x) {
	long n = jwind_getcount(), ac = 0;
	t_atom *av = (t_atom *)sysmem_newptr((n + 1) * (long)sizeof(t_atom));
	if (!av) return;
	for (long i = 0; i < n; i++) {
		t_object *w = jwind_getat(i);
		t_object *view = w ? object_attr_getobj(w, gensym("assoc")) : NULL;
		if (!view || object_classname(view) != gensym("patcherview")) continue;
		t_object *p = patcherview_get_patcher(view);
		if (p && ispatcher(p)) atom_setobj(av + ac++, p);
	}
	outlet_anything(x->out_cmd, gensym("patchers"), (short)ac, av);
	sysmem_freeptr(av);
}

static void m9c_query(t_m9c *x) { m9c_status(x, srv_running(x->s) ? 1 : 0); }

// Find the box with scripting name `name` in patcher p or any patcher below it.
static t_object *m9c_find_box(t_object *p, t_symbol *name, int depth) {
	if (!p || depth > 32) return NULL;
	for (t_object *b = jpatcher_get_firstobject(p); b; b = jbox_get_nextobject(b)) {
		if (jbox_get_varname(b) == name) return b;
	}
	for (t_object *b = jpatcher_get_firstobject(p); b; b = jbox_get_nextobject(b)) {
		t_object *o = jbox_get_object(b);
		if (!o) continue;
		long idx = 0;
		t_object *sub;
		while ((sub = (t_object *)object_subpatcher(o, &idx, NULL))) {
			t_object *hit = m9c_find_box(sub, name, depth + 1);
			if (hit) return hit;
		}
	}
	return NULL;
}

// Colour the cord(s) from <src> outlet <out> to <dst> inlet <in>. Max 9.2.1 keeps the "patchlinecolor"
// attribute (saved as the patchline's "color"); jpatchline_set_color returned -1 and a runtime "color" did
// not win (measured 2026-11-27). The boxes are named by the agent with temporary unique scripting names.
static void m9c_cordcolor(t_m9c *x, t_symbol *s, long ac, t_atom *av) {
	(void)s;
	long changed = 0;
	if (ac >= 8 && atom_gettype(av) == A_SYM && atom_gettype(av + 2) == A_SYM) {
		t_symbol *src = atom_getsym(av), *dst = atom_getsym(av + 2);
		long outn = atom_getlong(av + 1), inn = atom_getlong(av + 3);
		t_atom rgba[4];
		for (int i = 0; i < 4; i++) atom_setfloat(rgba + i, atom_getfloat(av + 4 + i));
		t_object *sbox = NULL;
		long n = jwind_getcount();
		for (long i = 0; i < n && !sbox; i++) {
			t_object *w = jwind_getat(i);
			t_object *view = w ? object_attr_getobj(w, gensym("assoc")) : NULL;
			if (!view || object_classname(view) != gensym("patcherview")) continue;
			sbox = m9c_find_box(patcherview_get_patcher(view), src, 0);
		}
		t_object *p = sbox ? jbox_get_patcher(sbox) : NULL;
		for (t_object *l = p ? jpatcher_get_firstline(p) : NULL; l; l = jpatchline_get_nextline(l)) {
			t_object *b2 = jpatchline_get_box2(l);
			if (jpatchline_get_box1(l) == sbox && b2 && jbox_get_varname(b2) == dst &&
				jpatchline_get_outletnum(l) == outn && jpatchline_get_inletnum(l) == inn) {
				if (object_attr_setvalueof(l, gensym("patchlinecolor"), 4, rgba) == MAX_ERR_NONE) changed++;
			}
		}
	}
	t_atom r;
	atom_setlong(&r, changed);
	outlet_anything(x->out_cmd, gensym("cordcolor"), 1, &r);
}

static void m9c_assist(t_m9c *x, void *b, long m, long a, char *s) {
	(void)x; (void)b;
	if (m == ASSIST_INLET) snprintf(s, 256, "script start|stop, status, response <json>, patchers, cordcolor");
	else snprintf(s, 256, a == 0 ? "command <json>: requests for the dispatcher; patchers <objects>" : "running 0|1");
}

static void *m9c_new(t_symbol *s, long ac, t_atom *av) {
	(void)s;
	t_m9c *x = (t_m9c *)object_alloc(m9c_class);
	if (!x) return NULL;
	x->path = gensym("");
	x->out_status = outlet_new(x, NULL);
	x->out_cmd = outlet_new(x, NULL);
	x->qe = qelem_new(x, (method)m9c_qfn);
	x->retry = clock_new(x, (method)m9c_retry_tick);
	x->s = srv_new(m9c_notify, m9c_log, x, M9C_VERSION);
	if (!x->s) {   // every method dereferences x->s
		object_error((t_object *)x, "out of memory");
		object_free(x);
		return NULL;
	}
	object_obex_lookup(x, gensym("#P"), &x->patcher);
	attr_args_process(x, (short)ac, av);
	return x;
}

static void m9c_free(t_m9c *x) {
	clock_unset(x->retry);
	object_free(x->retry);
	srv_free(x->s);   // joins the socket thread first, so no qelem_set can follow
	qelem_free(x->qe);
	if (x->resp) sysmem_freeptr(x->resp);
}

C74_EXPORT void ext_main(void *r) {
	(void)r;
	t_class *c = class_new("max9cli.server", (method)m9c_new, (method)m9c_free, sizeof(t_m9c), NULL, A_GIMME, 0);
	class_addmethod(c, (method)m9c_script, "script", A_GIMME, 0);
	class_addmethod(c, (method)m9c_response, "response", A_GIMME, 0);
	class_addmethod(c, (method)m9c_patchers, "patchers", 0);
	class_addmethod(c, (method)m9c_cordcolor, "cordcolor", A_GIMME, 0);
	class_addmethod(c, (method)m9c_query, "status", 0);
	class_addmethod(c, (method)m9c_assist, "assist", A_CANT, 0);
	CLASS_ATTR_SYM(c, "path", 0, t_m9c, path);
	CLASS_ATTR_LABEL(c, "path", 0, "Socket path (empty: MAX9CLI_SOCKET, else ../max.sock beside the patch)");
	class_register(CLASS_BOX, c);
	m9c_class = c;
	post("max9cli.server %s", M9C_VERSION);
}
