// Stand-alone tests of core.c with a fake "main thread" that plays the v8 dispatcher.
// Build and run: ../build.sh test   (AddressSanitizer + UndefinedBehaviorSanitizer)
#include "../source/core.h"

#include <errno.h>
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

static int fails = 0, checks = 0;
#define CHECK(c, ...) do { checks++; if (!(c)) { fails++; printf("FAIL %s:%d: ", __FILE__, __LINE__); printf(__VA_ARGS__); printf("\n"); } } while (0)

// ---------------------------------------------------------------- fake main thread

static pthread_mutex_t mmu = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t mcv = PTHREAD_COND_INITIALIZER;
static int notified = 0;
static atomic_int paused = 0, quit = 0;
static srv *S;
static size_t big_reply = 0;   // when set, "big" requests get a reply of this many bytes

static void notify(void *ctx) {
	(void)ctx;
	pthread_mutex_lock(&mmu);
	notified = 1;
	pthread_cond_signal(&mcv);
	pthread_mutex_unlock(&mmu);
}

static void on_request(void *ctx, const char *line, size_t len) {
	(void)ctx;
	size_t is, il, as, al;
	char id[256] = "null";
	if (json_find_key(line, len, "id", &is, &il) == 0 && il < sizeof id) { memcpy(id, line + is, il); id[il] = 0; }
	if (json_find_key(line, len, "action", &as, &al) != 0) return;
	char *reply;
	if (!strncmp(line + as, "\"legacy\"", al)) {
		// legacy format, pretty-printed, as some v8 handlers send it
		asprintf(&reply, "{ \"request_id\": %s, \"results\": { \"a\": [1, 2], \"s\": \"x y\" } }", id);
	} else if (!strncmp(line + as, "\"legacy_noresults\"", al)) {
		asprintf(&reply, "{\"request_id\":%s,\"other\":1}", id);
	} else if (!strncmp(line + as, "\"big\"", al)) {
		char *pad = malloc(big_reply + 1);
		memset(pad, 'x', big_reply);
		pad[big_reply] = 0;
		asprintf(&reply, "{\"id\":%s,\"success\":true,\"result\":\"%s\",\"errors\":[]}", id, pad);
		free(pad);
	} else {
		asprintf(&reply, "{\"id\":%s,\"success\":true,\"result\":{\"echo\":%.*s},\"errors\":[]}", id, (int)al, line + as);
	}
	srv_respond(S, reply, strlen(reply));
	free(reply);
}

static void *main_loop(void *arg) {
	(void)arg;
	while (!atomic_load(&quit)) {
		pthread_mutex_lock(&mmu);
		while (!notified && !atomic_load(&quit)) pthread_cond_wait(&mcv, &mmu);
		notified = 0;
		pthread_mutex_unlock(&mmu);
		while (atomic_load(&paused) && !atomic_load(&quit)) usleep(1000);
		if (S) srv_drain(S, on_request, NULL);
	}
	return NULL;
}

// ---------------------------------------------------------------- client helpers

static char PATH[512];

static int dial(void) {
	struct sockaddr_un a = { .sun_family = AF_UNIX };
	snprintf(a.sun_path, sizeof a.sun_path, "%s", PATH);   // main() checked the length
	int fd = socket(AF_UNIX, SOCK_STREAM, 0);
	if (connect(fd, (struct sockaddr *)&a, sizeof a) != 0) { close(fd); return -1; }
	struct timeval tv = { 5, 0 };
	setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof tv);
	int one = 1;
	setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &one, sizeof one);
	return fd;
}

// read one line; caller frees
static char *read_line(int fd) {
	size_t cap = 4096, n = 0;
	char *b = malloc(cap);
	for (;;) {
		char c;
		ssize_t r = read(fd, &c, 1);
		if (r <= 0) { free(b); return NULL; }
		if (c == '\n') { b[n] = 0; return b; }
		if (n + 1 >= cap) b = realloc(b, cap *= 2);
		b[n++] = c;
	}
}

static char *call(const char *req) {
	int fd = dial();
	if (fd < 0) return NULL;
	write(fd, req, strlen(req));
	char *r = read_line(fd);
	close(fd);
	return r;
}

// ---------------------------------------------------------------- tests

static void test_json(void) {
	const char *j = " { \"a\" : 1, \"id\":\"x,}\\\"y\", \"o\":{\"id\":2}, \"arr\":[1,{\"b\":[]}], \"z\":null } ";
	size_t s, l;
	CHECK(json_find_key(j, strlen(j), "id", &s, &l) == 0 && l == 8 && !strncmp(j + s, "\"x,}\\\"y\"", l), "id span");
	CHECK(json_find_key(j, strlen(j), "z", &s, &l) == 0 && !strncmp(j + s, "null", l), "z");
	CHECK(json_find_key(j, strlen(j), "b", &s, &l) != 0, "nested key not found at top level");
	CHECK(json_find_key("{}", 2, "a", &s, &l) != 0, "empty");
	CHECK(json_find_key("{\"a\":", 5, "a", &s, &l) != 0, "truncated");
	char out[128];
	const char *m = "{ \"a b\" : [ 1 , \"c \\\" d\" ] }\n";
	size_t n = json_minify(m, strlen(m), out);
	out[n] = 0;
	CHECK(!strcmp(out, "{\"a b\":[1,\"c \\\" d\"]}"), "minify: %s", out);
}

static void test_basic(void) {
	char *r = call("{\"id\":\"p1\",\"action\":\"ping\"}\n");
	CHECK(r && !strncmp(r, "{\"id\":\"p1\",\"success\":true,\"result\":{\"status\":\"ok\",\"timestamp\":", 62), "ping: %s", r);
	free(r);
	r = call("{\"id\":\"r1\",\"action\":\"lp\",\"params\":{}}\n");
	CHECK(r && !strcmp(r, "{\"id\":\"r1\",\"success\":true,\"result\":{\"echo\":\"lp\"},\"errors\":[]}"), "protocol: %s", r);
	free(r);
	r = call("{\"id\":\"r2\",\"action\":\"legacy\"}\n");
	CHECK(r && !strcmp(r, "{\"id\":\"r2\",\"success\":true,\"result\":{\"a\":[1,2],\"s\":\"x y\"},\"errors\":[]}"), "legacy: %s", r);
	free(r);
	r = call("{\"id\":\"r3\",\"action\":\"legacy_noresults\"}\n");
	CHECK(r && !strcmp(r, "{\"id\":\"r3\",\"success\":true,\"result\":{\"request_id\":\"r3\",\"other\":1},\"errors\":[]}"), "legacy whole: %s", r);
	free(r);
	r = call("not json\n");
	CHECK(r && strstr(r, "\"success\":false") && strstr(r, "JSON parse error"), "bad json: %s", r);
	free(r);
	r = call("{\"id\":\"r4\",\"action\":\"lp\"}\r\n");
	CHECK(r && strstr(r, "\"r4\""), "CRLF: %s", r);
	free(r);
	r = call("\n\n{\"id\":\"r5\",\"action\":\"ping\"}\n");
	CHECK(r && strstr(r, "\"r5\""), "empty lines ignored before request: %s", r);
	free(r);
	CHECK(srv_running(S) == 1, "srv_running reports 1 while running");
	CHECK(srv_respond(S, "{\"success\":true}", 16) == -1, "reply without id or request_id -> -1");
}

// Many requests in one write: each line used to be dropped with a memmove of the rest of the buffer, so this
// cost grew with the square of the request count. All replies must come back, in order.
typedef struct { int fd; const char *p; size_t n; } wjob;
static void *pipe_writer(void *arg) {
	wjob *j = arg;
	for (size_t o = 0; o < j->n;) {
		ssize_t w = write(j->fd, j->p + o, j->n - o);
		if (w <= 0) break;
		o += (size_t)w;
	}
	return NULL;
}
static void test_pipelined_burst(void) {
	enum { N = 20000 };
	char *req = malloc((size_t)N * 40);
	size_t rl = 0;
	for (int k = 0; k < N; k++) rl += (size_t)snprintf(req + rl, (size_t)N * 40 - rl, "{\"id\":%d,\"action\":\"ping\"}\n", k);
	int fd = dial();
	wjob j = {fd, req, rl};
	pthread_t t;
	struct timespec ts0, ts1;
	clock_gettime(CLOCK_MONOTONIC, &ts0);
	pthread_create(&t, NULL, pipe_writer, &j);
	int lines = 0, ordered = 1;
	char rb[65536], cur[256];
	size_t cl = 0;
	while (lines < N) {
		ssize_t r = read(fd, rb, sizeof rb);
		if (r <= 0) break;
		for (ssize_t x = 0; x < r; x++) {
			if (rb[x] != '\n') { if (cl < sizeof cur - 1) cur[cl++] = rb[x]; continue; }
			cur[cl] = 0;
			char want[32];
			snprintf(want, sizeof want, "{\"id\":%d,", lines);
			if (strncmp(cur, want, strlen(want))) ordered = 0;
			cl = 0;
			lines++;
		}
	}
	pthread_join(t, NULL);
	close(fd);
	free(req);
	clock_gettime(CLOCK_MONOTONIC, &ts1);
	double ms = (ts1.tv_sec - ts0.tv_sec) * 1e3 + (ts1.tv_nsec - ts0.tv_nsec) / 1e6;
	printf("pipelined burst: %d pings in one write answered in %.0f ms\n", N, ms);
	CHECK(lines == N && ordered, "%d pipelined pings: %d replies, in order %d", N, lines, ordered);
}

static void test_split_and_pipelined(void) {
	int fd = dial();
	const char *a = "{\"id\":\"s1\",\"act", *b = "ion\":\"lp\"}\n{\"id\":\"s2\",\"action\":\"ping\"}\n{\"id\":\"s3\",\"action\":\"lp\"}";
	write(fd, a, strlen(a));
	usleep(20000);
	write(fd, b, strlen(b));
	usleep(20000);
	write(fd, "\n", 1);
	int seen = 0;
	for (int i = 0; i < 3; i++) {
		char *r = read_line(fd);
		if (r && strstr(r, "\"s1\"")) seen |= 1;
		if (r && strstr(r, "\"s2\"")) seen |= 2;
		if (r && strstr(r, "\"s3\"")) seen |= 4;
		free(r);
	}
	CHECK(seen == 7, "split + pipelined replies, seen=%d", seen);
	close(fd);
}

static void test_big(void) {
	big_reply = 4u << 20;
	char *r = call("{\"id\":\"b1\",\"action\":\"big\"}\n");
	CHECK(r && strlen(r) > big_reply, "4 MB reply, got %zu", r ? strlen(r) : 0);
	free(r);
}

// A 32 MB reply read in bulk. The server used to move the unsent rest of the reply after every partial send.
static void test_big_bulk(void) {
	big_reply = 32u << 20;
	int fd = dial();
	const char *q = "{\"id\":\"b2\",\"action\":\"big\"}\n";
	write(fd, q, strlen(q));
	struct timespec ts0, ts1;
	clock_gettime(CLOCK_MONOTONIC, &ts0);
	static char rb[1 << 16];
	size_t got = 0;
	int done = 0;
	while (!done) {
		ssize_t r = read(fd, rb, sizeof rb);
		if (r <= 0) break;
		got += (size_t)r;
		done = memchr(rb, '\n', (size_t)r) != NULL;
	}
	clock_gettime(CLOCK_MONOTONIC, &ts1);
	close(fd);
	printf("big reply: %zu bytes in %.0f ms\n", got,
	       (ts1.tv_sec - ts0.tv_sec) * 1e3 + (ts1.tv_nsec - ts0.tv_nsec) / 1e6);
	CHECK(done && got > big_reply, "32 MB reply read in bulk, got %zu", got);
	big_reply = 4u << 20;
}

static void *many_worker(void *arg) {
	long k = (long)arg;
	char req[128], want[64];
	int ok = 1;
	for (int i = 0; i < 50; i++) {
		snprintf(req, sizeof req, "{\"id\":\"m%ld_%d\",\"action\":\"lp\"}\n", k, i);
		snprintf(want, sizeof want, "\"m%ld_%d\"", k, i);
		char *r = call(req);
		if (!r || !strstr(r, want)) ok = 0;
		free(r);
	}
	return (void *)(long)ok;
}

static void test_many(void) {
	pthread_t t[16];
	for (long i = 0; i < 16; i++) pthread_create(&t[i], NULL, many_worker, (void *)i);
	int ok = 1;
	for (int i = 0; i < 16; i++) { void *r; pthread_join(t[i], &r); ok &= (long)r != 0; }
	CHECK(ok, "16 clients x 50 calls");
}

static void test_vanish(void) {
	atomic_store(&paused, 1);
	int fd = dial();
	write(fd, "{\"id\":\"v1\",\"action\":\"lp\"}\n", 26);
	usleep(20000);
	close(fd);
	usleep(20000);
	atomic_store(&paused, 0);
	char *h = call("{\"id\":\"hv\",\"action\":\"health\"}\n");
	CHECK(h && !strstr(h, "\"v1\""), "a vanished client's request is no longer pending: %s", h);
	free(h);
	notify(NULL);
	usleep(50000);
	char *r = call("{\"id\":\"v2\",\"action\":\"lp\"}\n");
	CHECK(r && strstr(r, "\"v2\""), "server fine after a client vanished: %s", r);
	free(r);
	CHECK(srv_respond(S, "{\"id\":\"nobody\",\"success\":true}", 30) == 1, "reply for unknown id -> 1");
	CHECK(srv_respond(S, "garbage", 7) == -1, "garbage reply -> -1");
}

static void test_health(void) {
	char *r = call("{\"id\":\"h1\",\"action\":\"health\"}\n");
	CHECK(r && strstr(r, "\"main_responsive\":true") && strstr(r, "\"alive\":true"), "health responsive: %s", r);
	free(r);
	atomic_store(&paused, 1);
	int fd = dial();
	write(fd, "{\"id\":\"stuck\",\"action\":\"lp\"}\n", 29);
	usleep(30000);
	r = call("{\"id\":\"h2\",\"action\":\"health\"}\n");
	CHECK(r && strstr(r, "\"main_responsive\":false") && strstr(r, "{\"id\":\"stuck\",\"age_ms\":"), "health busy: %s", r);
	free(r);
	atomic_store(&paused, 0);
	notify(NULL);
	r = read_line(fd);
	CHECK(r && strstr(r, "\"stuck\""), "stuck request answered after resume: %s", r);
	free(r);
	close(fd);
}

// Two clients send the same id while the main thread is busy: each must get the reply to its own request.
static void test_shared_id(void) {
	atomic_store(&paused, 1);
	int a = dial(), b = dial();
	const char *qa = "{\"id\":\"dup\",\"action\":\"first\"}\n", *qb = "{\"id\":\"dup\",\"action\":\"second\"}\n";
	write(a, qa, strlen(qa));
	usleep(20000);
	write(b, qb, strlen(qb));
	usleep(20000);
	atomic_store(&paused, 0);
	notify(NULL);
	char *ra = read_line(a), *rb = read_line(b);
	CHECK(ra && strstr(ra, "\"first\""), "shared id: first client got %s", ra);
	CHECK(rb && strstr(rb, "\"second\""), "shared id: second client got %s", rb);
	free(ra);
	free(rb);
	close(a);
	close(b);
}

static void test_lifecycle(void) {
	char e[512];
	srv *two = srv_new(NULL, NULL, NULL, "t");
	int rc = srv_start(two, PATH, e, sizeof e);
	CHECK(rc == SRV_ERR_IN_USE, "second server refused (rc=%d %s)", rc, e);
	srv_free(two);
	char *r = call("{\"id\":\"l1\",\"action\":\"ping\"}\n");
	CHECK(r != NULL, "first server still serving after refusal");
	free(r);
	struct stat st;
	CHECK(stat(PATH, &st) == 0 && (st.st_mode & 0777) == 0600, "socket mode 0600 (%o)", st.st_mode & 0777);

	// stop with a request pending
	atomic_store(&paused, 1);
	int fd = dial();
	write(fd, "{\"id\":\"p\",\"action\":\"lp\"}\n", 25);
	usleep(20000);
	srv_stop(S);
	CHECK(stat(PATH, &st) != 0, "socket file removed on stop");
	atomic_store(&paused, 0);
	char *x = read_line(fd);
	CHECK(x == NULL, "pending client sees EOF on stop");
	free(x);
	close(fd);

	// stale socket file (bound, never listened, closed) is recovered
	int s = socket(AF_UNIX, SOCK_STREAM, 0);
	struct sockaddr_un a = { .sun_family = AF_UNIX };
	snprintf(a.sun_path, sizeof a.sun_path, "%s", PATH);
	bind(s, (struct sockaddr *)&a, sizeof a);
	close(s);
	CHECK(stat(PATH, &st) == 0, "stale file present");
	rc = srv_start(S, PATH, e, sizeof e);
	CHECK(rc == SRV_OK, "start over a stale file: %s", e);
	r = call("{\"id\":\"l2\",\"action\":\"ping\"}\n");
	CHECK(r != NULL, "serving after stale recovery");
	free(r);
	CHECK(srv_start(S, PATH, e, sizeof e) == SRV_OK, "start while running is a no-op");

	// a regular file at the path is not deleted
	srv_stop(S);
	FILE *f = fopen(PATH, "w");
	fclose(f);
	rc = srv_start(S, PATH, e, sizeof e);
	CHECK(rc == SRV_ERR_SYS && stat(PATH, &st) == 0, "refuses to replace a regular file (%s)", e);
	unlink(PATH);
	for (int i = 0; i < 50; i++) {
		if (srv_start(S, PATH, e, sizeof e) != SRV_OK) { CHECK(0, "restart %d: %s", i, e); break; }
		srv_stop(S);
	}
	CHECK(stat(PATH, &st) != 0, "50 start/stop cycles leave no file");
}

int main(void) {
	const char *base = getenv("M9C_TEST_DIR") ? getenv("M9C_TEST_DIR") : ".";
	int plen = snprintf(PATH, sizeof PATH, "%s/t%d/sub/max.sock", base, getpid());
	if (plen < 0 || (size_t)plen >= sizeof ((struct sockaddr_un *)0)->sun_path) {
		printf("FAIL: socket path %s is %d bytes, over the %zu-byte limit: set a shorter M9C_TEST_DIR\n", PATH, plen,
			sizeof ((struct sockaddr_un *)0)->sun_path - 1);
		return 1;
	}
	pthread_t m;
	S = srv_new(notify, NULL, NULL, "test");
	char e[512];
	int rc = srv_start(S, PATH, e, sizeof e);
	if (rc) { printf("start failed: %s\n", e); return 1; }
	pthread_create(&m, NULL, main_loop, NULL);

	test_json();
	test_basic();
	test_split_and_pipelined();
	test_pipelined_burst();
	test_big();
	test_big_bulk();
	test_many();
	test_vanish();
	test_health();
	test_shared_id();
	test_lifecycle();

	atomic_store(&quit, 1);
	notify(NULL);
	pthread_join(m, NULL);
	srv_free(S);
	char dir[600];
	snprintf(dir, sizeof dir, "%s/t%d/sub", base, getpid());
	rmdir(dir);
	snprintf(dir, sizeof dir, "%s/t%d", base, getpid());
	rmdir(dir);
	printf("%s: %d checks, %d failed\n", fails ? "FAIL" : "PASS", checks, fails);
	return fails != 0;
}
