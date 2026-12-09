// Stand-alone test of m9c_request, the loop in max9cli.server.c that cuts a request into Max symbols.
// Compiled against maxstub/ (no Max needed). Build and run: ../build.sh test
#include "../source/max9cli.server.c"

#include <stdio.h>

static int fails = 0, checks = 0;
#define CHECK(c, ...) do { checks++; if (!(c)) { fails++; printf("FAIL %s:%d: ", __FILE__, __LINE__); printf(__VA_ARGS__); printf("\n"); } } while (0)

t_symbol *gensym(const char *s) {   // leaks on purpose: a test-sized symbol table
	t_symbol *y = malloc(sizeof *y);
	y->s_name = strdup(s);
	return y;
}

static char *joined;
static size_t joined_len;
static long got_ac, max_chunk;
static int split_utf8;

void *outlet_anything(void *o, t_symbol *s, short ac, t_atom *av) {
	(void)o; (void)s;
	got_ac = ac;
	joined_len = 0;
	max_chunk = 0;
	split_utf8 = 0;
	for (short k = 0; k < ac; k++) {
		const char *p = av[k].a_w.w_sym->s_name;
		size_t n = strlen(p);
		if ((long)n > max_chunk) max_chunk = (long)n;
		if (k > 0 && n && ((unsigned char)p[0] & 0xC0) == 0x80) split_utf8 = 1;
		memcpy(joined + joined_len, p, n);
		joined_len += n;
	}
	return NULL;
}

static void run(const char *name, const char *line, size_t len, int valid_utf8) {
	t_m9c x = {0};
	joined = malloc(len + 1);
	got_ac = -1;
	m9c_request(&x, line, len);
	CHECK(got_ac >= 1 && got_ac <= (long)(len / M9C_CHUNK) + 2, "%s: %ld chunks", name, got_ac);
	CHECK(max_chunk <= M9C_CHUNK, "%s: chunk of %ld bytes", name, max_chunk);
	CHECK(joined_len == len && memcmp(joined, line, len) == 0, "%s: chunks do not rebuild the request", name);
	if (valid_utf8) CHECK(!split_utf8, "%s: a chunk starts inside a UTF-8 sequence", name);
	free(joined);
}

int main(void) {
	size_t len = 3 * M9C_CHUNK + 123;
	char *b = malloc(len);

	memset(b, 'a', len);
	run("ascii", b, len, 1);

	for (size_t i = 0; i + 1 < len; i += 2) { b[i] = (char)0xC3; b[i + 1] = (char)0xA9; }   // "é" repeated
	b[len - 1] = 'z';
	run("two-byte sequences across chunk edges", b, len, 1);

	// one lead byte, then only continuation bytes: the back-off finds no sequence start in reach.
	// Before the fix this wrote past the atom array without end.
	b[0] = 'a';
	memset(b + 1, 0x80, len - 1);
	run("continuation bytes only", b, len, 0);

	memset(b, 0x80, len);
	run("continuation bytes from the start", b, len, 0);

	// lead bytes every M9C_CHUNK / 2 + 1 inside continuation runs: an unbounded back-off cut every chunk in half,
	// needed twice the atoms it had, and dropped the end of the request.
	memset(b, 0x80, len);
	for (size_t i = 1; i < len; i += M9C_CHUNK / 2 + 1) b[i] = (char)0xC3;
	run("lead bytes deep inside continuation runs", b, len, 0);

	free(b);
	printf("%s: %d checks, %d failed\n", fails ? "FAIL" : "PASS", checks, fails);
	return fails != 0;
}
