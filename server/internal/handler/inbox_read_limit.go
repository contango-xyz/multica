package handler

// Contango patch 33 (docs/contango/PATCHES.md): one person's mark-as-read
// requests can't take the database pool.

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// maxInboxReadsPerUser caps one person's mark-as-read requests that hold a
// database connection at once. A read is cheap until the database is busy,
// when each holds a connection for seconds (and patch 34's per-person lock
// queues them behind each other): one client retrying a row can take the
// whole pool and fail every agent's calls with it.
const maxInboxReadsPerUser = 4

// inboxReadQueueWait is how long a request over the cap waits for a slot
// before it is refused. Moving through the inbox with J/K opens (and reads) a
// row per key press; those wait here, holding no connection, instead of
// failing.
var inboxReadQueueWait = 5 * time.Second

var inboxReadSlots sync.Map // user id -> chan struct{}

func acquireInboxRead(ctx context.Context, userID string) (release func(), ok bool) {
	v, _ := inboxReadSlots.LoadOrStore(userID, make(chan struct{}, maxInboxReadsPerUser))
	slots := v.(chan struct{})
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, true
	default:
	}
	timer := time.NewTimer(inboxReadQueueWait)
	defer timer.Stop()
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, true
	case <-timer.C:
		return nil, false
	case <-ctx.Done():
		return nil, false
	}
}

// limitInboxRead admits the request or answers 429.
func limitInboxRead(w http.ResponseWriter, r *http.Request) (release func(), ok bool) {
	release, ok = acquireInboxRead(r.Context(), requestUserID(r))
	if !ok {
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusTooManyRequests, "too many mark-as-read requests in flight")
	}
	return release, ok
}
