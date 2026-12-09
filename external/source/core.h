// max9cli.server core: the Unix-socket side of the max9cli agent, with no Max headers so it can be
// tested on its own. One socket thread does all socket I/O; the host (Max's main thread) drains requests
// with srv_drain() and answers with srv_respond(). Protocol: newline-delimited JSON.
#ifndef MAX9CLI_CORE_H
#define MAX9CLI_CORE_H

#include <stddef.h>

typedef struct srv srv;

// Called on the socket thread when requests are waiting or a health probe needs the main thread.
// The host must schedule srv_drain() on its main thread (Max: qelem_set). Must be thread-safe.
typedef void (*srv_notify_fn)(void *ctx);
// Called by srv_drain() for each queued request line (NUL-terminated, without the newline).
typedef void (*srv_request_fn)(void *ctx, const char *line, size_t len);
// Optional log hook (host console); called on the socket thread or the caller's thread.
typedef void (*srv_log_fn)(void *ctx, const char *msg);

enum { SRV_OK = 0, SRV_ERR_IN_USE = 1, SRV_ERR_SYS = 2 };

srv *srv_new(srv_notify_fn notify, srv_log_fn log, void *ctx, const char *version);
// Bind and start the socket thread. SRV_ERR_IN_USE when a live server already answers on path.
// errbuf receives a readable reason on failure.
int srv_start(srv *s, const char *path, char *errbuf, size_t errlen);
// Stop the thread, close every connection, unlink the socket file if it is still ours. Idempotent.
void srv_stop(srv *s);
int srv_running(srv *s);
void srv_free(srv *s);

// Main thread: hand every queued request to fn, mark the main thread as seen (health).
void srv_drain(srv *s, srv_request_fn fn, void *ctx);
// Main thread: route one reply from the dispatcher to the connection that sent its request.
// Accepts protocol replies ({"id":..,"success":..}) and legacy ones ({"request_id":..,"results":..}),
// Returns 0 when delivered, -1 when unparseable or out of memory (the client is closed), 1 when the client is gone.
// Requests that share an id (null, or one id from two clients) are answered oldest first.
int srv_respond(srv *s, const char *json, size_t len);

// Helpers, exposed for tests.
// Find the raw text of a top-level key's value in a JSON object. Returns 0 on success.
int json_find_key(const char *s, size_t n, const char *key, size_t *vstart, size_t *vlen);
// Copy src without whitespace outside strings. dst must hold len bytes. Returns the new length.
size_t json_minify(const char *src, size_t len, char *dst);

#endif
