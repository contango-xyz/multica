package handler

import (
	"context"
	"testing"
	"time"
)

func TestAcquireInboxReadCapsOnePersonOnly(t *testing.T) {
	orig := inboxReadQueueWait
	inboxReadQueueWait = 20 * time.Millisecond
	t.Cleanup(func() { inboxReadQueueWait = orig })
	ctx := context.Background()
	user, other := "limit-test-user", "limit-test-other"
	var releases []func()
	for i := 0; i < maxInboxReadsPerUser; i++ {
		release, ok := acquireInboxRead(ctx, user)
		if !ok {
			t.Fatalf("request %d refused below the cap", i)
		}
		releases = append(releases, release)
	}
	if _, ok := acquireInboxRead(ctx, user); ok {
		t.Fatal("request over the cap was admitted")
	}
	release, ok := acquireInboxRead(ctx, other)
	if !ok {
		t.Fatal("another person was refused")
	}
	release()

	// A request over the cap waits for a slot instead of failing.
	admitted := make(chan bool)
	inboxReadQueueWait = 2 * time.Second
	go func() {
		release, ok := acquireInboxRead(ctx, user)
		if ok {
			release()
		}
		admitted <- ok
	}()
	time.Sleep(10 * time.Millisecond)
	releases[0]()
	if !<-admitted {
		t.Fatal("a queued request did not get the freed slot")
	}
	for _, release := range releases[1:] {
		release()
	}
}
