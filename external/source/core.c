// max9cli.server core. See core.h. Plain POSIX + pthreads; no Max headers.
#include "core.h"

#include <errno.h>
#include <fcntl.h>
#include <poll.h>
#include <pthread.h>
#include <stdatomic.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/un.h>
#include <time.h>
#include <unistd.h>

#define MAX_LINE (64u << 20)    // a request line longer than this closes the client
#define HEALTH_WAIT_MS 100      // how long health waits for the main thread
#define MAX_PENDING 4096        // over this many unanswered requests, the oldest is forgotten

// ---------------------------------------------------------------- small helpers

typedef struct { char *p; size_t len, cap; } buf;

static int buf_add(buf *b, const char *d, size_t n) {
	if (b->len + n + 1 > b->cap) {
		size_t c = b->cap ? b->cap : 4096;
		while (c < b->len + n + 1) c *= 2;
		char *q = realloc(b->p, c);
		if (!q) return -1;
		b->p = q;
		b->cap = c;
	}
	memcpy(b->p + b->len, d, n);
	b->len += n;
	b->p[b->len] = 0;
	return 0;
}
static int buf_str(buf *b, const char *z) { return buf_add(b, z, strlen(z)); }
static void buf_drop(buf *b, size_t n) {
	if (n >= b->len) { b->len = 0; if (b->p) b->p[0] = 0; return; }
	memmove(b->p, b->p + n, b->len - n);
	b->len -= n;
	b->p[b->len] = 0;
}
static void buf_free(buf *b) { free(b->p); b->p = NULL; b->len = b->cap = 0; }

static double now_ms(clockid_t c) {
	struct timespec t;
	clock_gettime(c, &t);
	return t.tv_sec * 1000.0 + t.tv_nsec / 1e6;
}
static double mono_ms(void) { return now_ms(CLOCK_MONOTONIC); }

// ---------------------------------------------------------------- JSON scanning (no full parser needed)

static size_t skip_ws(const char *s, size_t n, size_t i) {
	while (i < n && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r')) i++;
	return i;
}

// Returns the index just past the value starting at i, or (size_t)-1 when malformed.
static size_t skip_value(const char *s, size_t n, size_t i, int depth) {
	if (depth > 512 || i >= n) return (size_t)-1;
	char c = s[i];
	if (c == '"') {
		for (i++; i < n; i++) {
			if (s[i] == '\\') { i++; continue; }
			if (s[i] == '"') return i + 1;
		}
		return (size_t)-1;
	}
	if (c == '{' || c == '[') {
		char close = c == '{' ? '}' : ']';
		i = skip_ws(s, n, i + 1);
		if (i < n && s[i] == close) return i + 1;
		for (;;) {
			if (c == '{') {
				if (i >= n || s[i] != '"') return (size_t)-1;
				i = skip_value(s, n, i, depth + 1);
				if (i == (size_t)-1) return i;
				i = skip_ws(s, n, i);
				if (i >= n || s[i] != ':') return (size_t)-1;
				i = skip_ws(s, n, i + 1);
			}
			i = skip_value(s, n, i, depth + 1);
			if (i == (size_t)-1) return i;
			i = skip_ws(s, n, i);
			if (i >= n) return (size_t)-1;
			if (s[i] == close) return i + 1;
			if (s[i] != ',') return (size_t)-1;
			i = skip_ws(s, n, i + 1);
		}
	}
	size_t j = i;
	while (j < n && (strchr("-+.eE0123456789", s[j]) || (s[j] >= 'a' && s[j] <= 'z'))) j++;
	if (j == i) return (size_t)-1;
	return j;
}

static int json_valid_object(const char *s, size_t n) {
	size_t i = skip_ws(s, n, 0);
	if (i >= n || s[i] != '{') return 0;
	i = skip_value(s, n, i, 0);
	if (i == (size_t)-1) return 0;
	return skip_ws(s, n, i) == n;
}

int json_find_key(const char *s, size_t n, const char *key, size_t *vstart, size_t *vlen) {
	size_t klen = strlen(key);
	size_t i = skip_ws(s, n, 0);
	if (i >= n || s[i] != '{') return -1;
	i = skip_ws(s, n, i + 1);
	if (i < n && s[i] == '}') return -1;
	while (i < n) {
		if (s[i] != '"') return -1;
		size_t ks = i + 1, ke = skip_value(s, n, i, 1);
		if (ke == (size_t)-1) return -1;
		int match = (ke - 1 - ks == klen) && memcmp(s + ks, key, klen) == 0;
		i = skip_ws(s, n, ke);
		if (i >= n || s[i] != ':') return -1;
		i = skip_ws(s, n, i + 1);
		size_t ve = skip_value(s, n, i, 1);
		if (ve == (size_t)-1) return -1;
		if (match) { *vstart = i; *vlen = ve - i; return 0; }
		i = skip_ws(s, n, ve);
		if (i >= n || s[i] != ',') return -1;
		i = skip_ws(s, n, i + 1);
	}
	return -1;
}

size_t json_minify(const char *src, size_t len, char *dst) {
	size_t o = 0;
	int in_str = 0;
	for (size_t i = 0; i < len; i++) {
		char c = src[i];
		if (in_str) {
			dst[o++] = c;
			if (c == '\\' && i + 1 < len) dst[o++] = src[++i];
			else if (c == '"') in_str = 0;
		} else if (c == '"') {
			in_str = 1;
			dst[o++] = c;
		} else if (c != ' ' && c != '\t' && c != '\n' && c != '\r') {
			dst[o++] = c;
		}
	}
	return o;
}

static int raw_is(const char *s, size_t n, const char *lit) { return strlen(lit) == n && memcmp(s, lit, n) == 0; }

// ---------------------------------------------------------------- server state

// out_off: bytes of out already sent. dead: close at the end of this pass.
typedef struct { int fd; unsigned id; buf in, out; size_t out_off; int dead; } client;
typedef struct req { struct req *next; char *line; size_t len; } req;
typedef struct pend { struct pend *next; unsigned conn; char *id; size_t idlen; double t0; } pend;

struct srv {
	srv_notify_fn notify;
	srv_log_fn log;
	void *ctx;
	char version[32];

	pthread_mutex_t mu;   // guards everything below except lfd/wake/stop
	pthread_t th;
	int running;
	int lfd, wake[2];
	atomic_int stop;
	char path[sizeof(((struct sockaddr_un *)0)->sun_path)];
	dev_t dev;
	ino_t ino;
	double started;

	client *cl;
	size_t ncl, capcl;
	unsigned next_id;
	req *qhead, *qtail;
	size_t queued;
	pend *pending;            // oldest first
	size_t npending;
	unsigned long main_seq;   // bumped by every srv_drain
	double main_seen;         // mono time of the last srv_drain
	int probe;                // a health probe waits for the main thread
};

static void logf_(srv *s, const char *fmt, const char *a, const char *b) {
	if (!s->log) return;
	char m[1400];
	snprintf(m, sizeof m, fmt, a ? a : "", b ? b : "");
	s->log(s->ctx, m);
}

static void wake(srv *s) {
	char c = 1;
	if (s->wake[1] >= 0) (void)!write(s->wake[1], &c, 1);
}

static client *find_client(srv *s, unsigned id) {
	for (size_t i = 0; i < s->ncl; i++)
		if (s->cl[i].id == id && !s->cl[i].dead) return &s->cl[i];
	return NULL;
}

// A reply that could not be built or queued closes the client: it sees EOF, never truncated JSON.
static void reply_raw(client *c, buf *msg, int built) {
	if (built != 0 || buf_add(&c->out, msg->p, msg->len)) c->dead = 1;
}

// --------------------------------------------------------------- request handling (socket thread, lock held)

static void reply_error(client *c, const char *why) {
	buf m = {0};
	int bad = buf_str(&m, "{\"id\":null,\"success\":false,\"result\":null,\"errors\":[\"");
	for (const char *p = why; *p; p++) {
		if (*p == '"' || *p == '\\') bad |= buf_add(&m, "\\", 1);
		bad |= buf_add(&m, p, 1);
	}
	bad |= buf_str(&m, "\"]}\n");
	reply_raw(c, &m, bad);
	buf_free(&m);
}

static void handle_health(srv *s, size_t ci, const char *id, size_t idlen) {
	unsigned long seq0 = s->main_seq;
	s->probe = 1;
	if (s->notify) s->notify(s->ctx);
	double until = mono_ms() + HEALTH_WAIT_MS;
	int responsive = 0;
	while (mono_ms() < until && !atomic_load(&s->stop)) {
		pthread_mutex_unlock(&s->mu);
		usleep(2000);
		pthread_mutex_lock(&s->mu);
		if (s->main_seq != seq0) { responsive = 1; break; }
	}
	double now = mono_ms();
	char num[64];
	buf m = {0};
	int bad = buf_str(&m, "{\"id\":");
	bad |= buf_add(&m, id, idlen);
	bad |= buf_str(&m, ",\"success\":true,\"result\":{\"alive\":true,\"server\":\"max9cli.server\",\"version\":\"");
	bad |= buf_str(&m, s->version);
	snprintf(num, sizeof num, "\",\"uptime_s\":%.0f", (now - s->started) / 1000.0);
	bad |= buf_str(&m, num);
	bad |= buf_str(&m, responsive ? ",\"main_responsive\":true" : ",\"main_responsive\":false");
	snprintf(num, sizeof num, ",\"main_last_seen_ms\":%.0f", s->main_seen > 0 ? now - s->main_seen : -1.0);
	bad |= buf_str(&m, num);
	snprintf(num, sizeof num, ",\"queued\":%zu,\"pending\":[", s->queued);
	bad |= buf_str(&m, num);
	int first = 1;
	for (pend *p = s->pending; p; p = p->next) {
		bad |= buf_str(&m, first ? "{\"id\":" : ",{\"id\":");
		first = 0;
		bad |= buf_add(&m, p->id, p->idlen);
		snprintf(num, sizeof num, ",\"age_ms\":%.0f}", now - p->t0);
		bad |= buf_str(&m, num);
	}
	bad |= buf_str(&m, "]},\"errors\":[]}\n");
	// the client array may not move while unlocked (only this thread changes it)
	reply_raw(&s->cl[ci], &m, bad);
	buf_free(&m);
}

static void handle_line(srv *s, size_t ci, char *line, size_t len) {
	if (len && line[len - 1] == '\r') line[--len] = 0;
	client *c = &s->cl[ci];
	if (!json_valid_object(line, len)) { reply_error(c, "JSON parse error: invalid JSON"); return; }
	size_t as, al, is, il;
	const char *id = "null";
	size_t idlen = 4;
	if (json_find_key(line, len, "id", &is, &il) == 0) { id = line + is; idlen = il; }
	if (json_find_key(line, len, "action", &as, &al) == 0) {
		if (raw_is(line + as, al, "\"ping\"")) {
			char tail[128];
			buf m = {0};
			int bad = buf_str(&m, "{\"id\":");
			bad |= buf_add(&m, id, idlen);
			snprintf(tail, sizeof tail, ",\"success\":true,\"result\":{\"status\":\"ok\",\"timestamp\":%.0f},\"errors\":[]}\n",
			         now_ms(CLOCK_REALTIME));
			bad |= buf_str(&m, tail);
			reply_raw(c, &m, bad);
			buf_free(&m);
			return;
		}
		if (raw_is(line + as, al, "\"health\"")) { handle_health(s, ci, id, idlen); return; }
	}
	pend *p = calloc(1, sizeof *p);
	req *r = calloc(1, sizeof *r);
	if (!p || !r || !(p->id = malloc(idlen)) || !(r->line = malloc(len + 1))) {
		if (p) free(p->id);
		free(p);
		if (r) free(r->line);
		free(r);
		reply_error(c, "out of memory");
		return;
	}
	memcpy(p->id, id, idlen);
	p->idlen = idlen;
	p->conn = c->id;
	p->t0 = mono_ms();
	// FIFO: the main thread answers in request order, so a reply whose id several requests share
	// (null, or the same id from two clients) goes to the oldest one, the request it answers.
	if (s->npending >= MAX_PENDING) {
		pend *old = s->pending;   // never answered: forget it rather than grow without end
		s->pending = old->next;
		free(old->id);
		free(old);
		s->npending--;
		logf_(s, "max9cli: over %s unanswered requests, forgot the oldest%s", "4096", NULL);
	}
	pend **tail = &s->pending;
	while (*tail) tail = &(*tail)->next;
	*tail = p;
	s->npending++;
	memcpy(r->line, line, len + 1);
	r->len = len;
	if (s->qtail) s->qtail->next = r; else s->qhead = r;
	s->qtail = r;
	s->queued++;
	if (s->notify) s->notify(s->ctx);
}

static void drop_pending_for(srv *s, unsigned conn) {
	pend **pp = &s->pending;
	while (*pp) {
		if ((*pp)->conn == conn) {
			pend *d = *pp;
			*pp = d->next;
			free(d->id);
			free(d);
			s->npending--;
		} else pp = &(*pp)->next;
	}
}

static void close_client(srv *s, size_t i) {
	close(s->cl[i].fd);
	drop_pending_for(s, s->cl[i].id);
	buf_free(&s->cl[i].in);
	buf_free(&s->cl[i].out);
	s->cl[i] = s->cl[--s->ncl];
}

// ---------------------------------------------------------------- socket thread

static void accept_all(srv *s) {
	for (;;) {
		int fd = accept(s->lfd, NULL, NULL);
		if (fd < 0) return;
		uid_t uid;
		gid_t gid;
		if (getpeereid(fd, &uid, &gid) != 0 || uid != geteuid()) {
			close(fd);
			logf_(s, "max9cli: refused a connection from another user%s%s", NULL, NULL);
			continue;
		}
		fcntl(fd, F_SETFL, fcntl(fd, F_GETFL) | O_NONBLOCK);
		fcntl(fd, F_SETFD, FD_CLOEXEC);
#ifdef SO_NOSIGPIPE
		int one = 1;
		setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &one, sizeof one);
#endif
		if (s->ncl == s->capcl) {
			size_t cap = s->capcl ? s->capcl * 2 : 8;
			client *n = realloc(s->cl, cap * sizeof *n);
			if (!n) { close(fd); continue; }
			s->cl = n;
			s->capcl = cap;
		}
		client *c = &s->cl[s->ncl++];
		memset(c, 0, sizeof *c);
		c->fd = fd;
		c->id = ++s->next_id;
	}
}

static void read_client(srv *s, size_t i) {
	char tmp[65536];
	for (;;) {
		ssize_t r = read(s->cl[i].fd, tmp, sizeof tmp);
		if (r > 0) {
			if (s->cl[i].in.len + (size_t)r > MAX_LINE || buf_add(&s->cl[i].in, tmp, (size_t)r)) { s->cl[i].dead = 1; return; }
			continue;
		}
		if (r == 0) s->cl[i].dead = 1;   // peer closed: drop it and its pending requests
		else if (errno != EAGAIN && errno != EWOULDBLOCK && errno != EINTR) s->cl[i].dead = 1;
		break;
	}
	// Walk the complete lines with an offset and drop them once: dropping each line moved the rest of the
	// buffer every time, quadratic in the number of requests a client sends in one write.
	buf *in = &s->cl[i].in;
	size_t off = 0;
	char *nl;
	while (off < in->len && (nl = memchr(in->p + off, '\n', in->len - off))) {
		size_t n = (size_t)(nl - (in->p + off));
		char *line = malloc(n + 1);
		if (!line) { s->cl[i].dead = 1; return; }
		memcpy(line, in->p + off, n);
		line[n] = 0;
		off += n + 1;
		if (n) handle_line(s, i, line, n);
		free(line);
	}
	buf_drop(in, off);
}

static void write_client(srv *s, size_t i) {
	// Sent bytes stay in the buffer behind out_off until everything is sent. Dropping them after each send moved
	// the unsent rest of a multi-megabyte reply once per send (a Unix socket takes a few kB per send).
	client *c = &s->cl[i];
	while (c->out_off < c->out.len) {
#ifdef MSG_NOSIGNAL
		ssize_t w = send(c->fd, c->out.p + c->out_off, c->out.len - c->out_off, MSG_NOSIGNAL);
#else
		ssize_t w = send(c->fd, c->out.p + c->out_off, c->out.len - c->out_off, 0);
#endif
		if (w > 0) { c->out_off += (size_t)w; continue; }
		if (!(w < 0 && (errno == EAGAIN || errno == EWOULDBLOCK || errno == EINTR))) c->dead = 1;
		return;
	}
	buf_drop(&c->out, c->out_off);   // all sent: out.len is 0 again, which is what poll and the caller test
	c->out_off = 0;
}

static void *thread_main(void *arg) {
	srv *s = arg;
	struct pollfd *fds = NULL;
	size_t cap = 0;
	while (!atomic_load(&s->stop)) {
		pthread_mutex_lock(&s->mu);
		size_t n = 2 + s->ncl;
		if (n > cap) {
			struct pollfd *q = realloc(fds, n * sizeof *q);
			if (!q) { pthread_mutex_unlock(&s->mu); usleep(10000); continue; }
			fds = q;
			cap = n;
		}
		fds[0] = (struct pollfd){ .fd = s->wake[0], .events = POLLIN };
		fds[1] = (struct pollfd){ .fd = s->lfd, .events = POLLIN };
		for (size_t i = 0; i < s->ncl; i++)
			fds[2 + i] = (struct pollfd){ .fd = s->cl[i].fd,
			                              .events = (short)(POLLIN | (s->cl[i].out.len ? POLLOUT : 0)) };
		size_t polled = s->ncl;
		pthread_mutex_unlock(&s->mu);

		int r = poll(fds, (nfds_t)(2 + polled), 1000);
		if (r < 0 && errno != EINTR) usleep(10000);
		if (atomic_load(&s->stop)) break;

		pthread_mutex_lock(&s->mu);
		if (fds[0].revents & POLLIN) {
			char junk[256];
			while (read(s->wake[0], junk, sizeof junk) > 0) {}
		}
		// clients first (indices match the poll set; accept appends after them)
		for (size_t i = 0; i < polled && i < s->ncl; i++) {
			short ev = fds[2 + i].revents;
			if (ev & POLLIN) read_client(s, i);
			if (ev & (POLLERR | POLLNVAL)) s->cl[i].dead = 1;
			if ((ev & POLLHUP) && !(ev & POLLIN)) s->cl[i].dead = 1;
		}
		for (size_t i = 0; i < s->ncl; i++)
			if (s->cl[i].out.len && !s->cl[i].dead) write_client(s, i);
		if (fds[1].revents & POLLIN) accept_all(s);
		for (size_t i = s->ncl; i-- > 0;)
			if (s->cl[i].dead) close_client(s, i);
		pthread_mutex_unlock(&s->mu);
	}
	free(fds);
	return NULL;
}

// ---------------------------------------------------------------- public API

srv *srv_new(srv_notify_fn notify, srv_log_fn log, void *ctx, const char *version) {
	srv *s = calloc(1, sizeof *s);
	if (!s) return NULL;
	s->notify = notify;
	s->log = log;
	s->ctx = ctx;
	snprintf(s->version, sizeof s->version, "%s", version ? version : "");
	pthread_mutex_init(&s->mu, NULL);
	s->lfd = s->wake[0] = s->wake[1] = -1;
	return s;
}

static int mkdirs(const char *dir) {
	char tmp[1024];
	snprintf(tmp, sizeof tmp, "%s", dir);
	for (char *p = tmp + 1; *p; p++) {
		if (*p != '/') continue;
		*p = 0;
		if (mkdir(tmp, 0700) && errno != EEXIST) return -1;
		*p = '/';
	}
	if (mkdir(tmp, 0700) && errno != EEXIST) return -1;
	return 0;
}

static int err(char *e, size_t el, int code, const char *what, const char *path) {
	if (e && el) snprintf(e, el, "%s %s: %s", what, path, code == SRV_ERR_IN_USE ? "another max9cli server answers there" : strerror(errno));
	return code;
}

int srv_start(srv *s, const char *path, char *e, size_t el) {
	pthread_mutex_lock(&s->mu);
	int running = s->running;
	pthread_mutex_unlock(&s->mu);
	if (running) return SRV_OK;
	struct sockaddr_un a = { .sun_family = AF_UNIX };
	if (strlen(path) >= sizeof a.sun_path) { errno = ENAMETOOLONG; return err(e, el, SRV_ERR_SYS, "socket path too long:", path); }
	strcpy(a.sun_path, path);

	char dir[1024];
	snprintf(dir, sizeof dir, "%s", path);
	char *slash = strrchr(dir, '/');
	if (slash && slash != dir) { *slash = 0; if (mkdirs(dir)) return err(e, el, SRV_ERR_SYS, "cannot create folder", dir); }

	struct stat st;
	if (lstat(path, &st) == 0) {
		if (!S_ISSOCK(st.st_mode)) { errno = EEXIST; return err(e, el, SRV_ERR_SYS, "not a socket:", path); }
		int probe = socket(AF_UNIX, SOCK_STREAM, 0);
		if (probe >= 0) {
			int live = connect(probe, (struct sockaddr *)&a, sizeof a) == 0;
			close(probe);
			if (live) return err(e, el, SRV_ERR_IN_USE, "cannot listen on", path);
		}
		unlink(path);   // stale file from a crash or a dead process
	}

	int fd = socket(AF_UNIX, SOCK_STREAM, 0);
	if (fd < 0) return err(e, el, SRV_ERR_SYS, "socket()", path);
	fcntl(fd, F_SETFD, FD_CLOEXEC);
	fcntl(fd, F_SETFL, fcntl(fd, F_GETFL) | O_NONBLOCK);
	// No umask(077) around bind: umask is process-wide and would race Max's other threads. The chmod below
	// closes the gap, and accept_all refuses peers of another user (getpeereid) in any case.
	int b = bind(fd, (struct sockaddr *)&a, sizeof a);
	if (b != 0) { int k = errno; close(fd); errno = k; return err(e, el, SRV_ERR_SYS, "bind", path); }
	chmod(path, 0600);
	if (listen(fd, 64) != 0 || stat(path, &st) != 0) { int k = errno; close(fd); unlink(path); errno = k; return err(e, el, SRV_ERR_SYS, "listen", path); }
	if (pipe(s->wake) != 0) { int k = errno; close(fd); unlink(path); errno = k; return err(e, el, SRV_ERR_SYS, "pipe for", path); }
	for (int i = 0; i < 2; i++) {
		fcntl(s->wake[i], F_SETFL, fcntl(s->wake[i], F_GETFL) | O_NONBLOCK);
		fcntl(s->wake[i], F_SETFD, FD_CLOEXEC);
	}
	pthread_mutex_lock(&s->mu);
	s->lfd = fd;
	s->dev = st.st_dev;
	s->ino = st.st_ino;
	snprintf(s->path, sizeof s->path, "%s", path);
	s->started = mono_ms();
	atomic_store(&s->stop, 0);
	if (pthread_create(&s->th, NULL, thread_main, s) != 0) {
		int k = errno;
		pthread_mutex_unlock(&s->mu);
		close(fd);
		close(s->wake[0]);
		close(s->wake[1]);
		s->lfd = s->wake[0] = s->wake[1] = -1;
		unlink(path);
		errno = k;
		return err(e, el, SRV_ERR_SYS, "thread for", path);
	}
	s->running = 1;
	pthread_mutex_unlock(&s->mu);
	return SRV_OK;
}

void srv_stop(srv *s) {
	pthread_mutex_lock(&s->mu);
	int running = s->running;
	pthread_mutex_unlock(&s->mu);
	if (!running) return;
	atomic_store(&s->stop, 1);
	wake(s);
	pthread_join(s->th, NULL);
	pthread_mutex_lock(&s->mu);
	while (s->ncl) close_client(s, s->ncl - 1);
	while (s->qhead) {
		req *r = s->qhead;
		s->qhead = r->next;
		free(r->line);
		free(r);
	}
	s->qtail = NULL;
	s->queued = 0;
	close(s->lfd);
	close(s->wake[0]);
	close(s->wake[1]);
	s->lfd = s->wake[0] = s->wake[1] = -1;
	struct stat st;
	if (lstat(s->path, &st) == 0 && st.st_dev == s->dev && st.st_ino == s->ino) unlink(s->path);
	s->running = 0;
	pthread_mutex_unlock(&s->mu);
}

int srv_running(srv *s) {
	pthread_mutex_lock(&s->mu);
	int r = s->running;
	pthread_mutex_unlock(&s->mu);
	return r;
}

void srv_free(srv *s) {
	if (!s) return;
	srv_stop(s);
	free(s->cl);
	pthread_mutex_destroy(&s->mu);
	free(s);
}

void srv_drain(srv *s, srv_request_fn fn, void *ctx) {
	pthread_mutex_lock(&s->mu);
	req *r = s->qhead;
	s->qhead = s->qtail = NULL;
	s->queued = 0;
	s->main_seq++;
	s->main_seen = mono_ms();
	s->probe = 0;
	pthread_mutex_unlock(&s->mu);
	while (r) {
		req *next = r->next;
		fn(ctx, r->line, r->len);
		free(r->line);
		free(r);
		r = next;
	}
}

static int falsy(const char *v, size_t n) {
	return raw_is(v, n, "null") || raw_is(v, n, "\"\"") || raw_is(v, n, "0") || raw_is(v, n, "false");
}

int srv_respond(srv *s, const char *json, size_t len) {
	if (!json_valid_object(json, len)) {
		logf_(s, "max9cli: response parse error%s%s", NULL, NULL);
		return -1;
	}
	char *min = malloc(len + 1);
	if (!min) return -1;
	size_t mlen = json_minify(json, len, min);
	min[mlen] = 0;

	size_t is, il, ss, sl, rs, rl;
	buf out = {0};
	int bad = 0;
	const char *id;
	size_t idlen;
	if (json_find_key(min, mlen, "id", &is, &il) == 0 && json_find_key(min, mlen, "success", &ss, &sl) == 0) {
		id = min + is;
		idlen = il;
		bad |= buf_add(&out, min, mlen);
	} else if (json_find_key(min, mlen, "request_id", &is, &il) == 0 && !falsy(min + is, il)) {
		id = min + is;
		idlen = il;
		bad |= buf_str(&out, "{\"id\":");
		bad |= buf_add(&out, id, idlen);
		bad |= buf_str(&out, ",\"success\":true,\"result\":");
		if (json_find_key(min, mlen, "results", &rs, &rl) == 0) bad |= buf_add(&out, min + rs, rl);
		else bad |= buf_add(&out, min, mlen);
		bad |= buf_str(&out, ",\"errors\":[]}");
	} else {
		logf_(s, "max9cli: response has no id or request_id%s%s", NULL, NULL);
		free(min);
		return -1;
	}
	bad |= buf_add(&out, "\n", 1);

	int rc = 1;
	pthread_mutex_lock(&s->mu);
	for (pend **pp = &s->pending; *pp; pp = &(*pp)->next) {
		pend *p = *pp;
		if (p->idlen == idlen && memcmp(p->id, id, idlen) == 0) {
			client *c = find_client(s, p->conn);
			if (c) { reply_raw(c, &out, bad); rc = c->dead ? -1 : 0; }
			*pp = p->next;
			free(p->id);
			free(p);
			s->npending--;
			break;
		}
	}
	// wake under the lock: srv_stop closes the pipe under it, so the write never meets a closed fd
	if (rc != 1) wake(s);
	pthread_mutex_unlock(&s->mu);
	if (bad) logf_(s, "max9cli: out of memory building a reply%s%s", NULL, NULL);
	buf_free(&out);
	free(min);
	return rc;
}
