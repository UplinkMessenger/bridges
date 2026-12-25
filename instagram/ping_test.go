package main

import (
	"context"
	"testing"
	"time"

	"go.mau.fi/mautrix-meta/pkg/instameow"
)

// signedInFor has a client be the one in use for the test, without asking Instagram anything.
func signedInFor(t *testing.T) *instameow.Client {
	t.Helper()
	c := newClient(map[string]string{"sessionid": "s", "csrftoken": "c", "ds_user_id": "1"})
	mu.Lock()
	sess, cli, connected = &session{Me: "1"}, c, false
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		sess, cli, connected = nil, nil, false
		mu.Unlock()
	})
	return c
}

func TestPing(t *testing.T) {
	asked := func() map[string]any {
		t.Helper()
		got, err := do(request{Op: "ping"})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	if m := asked(); m["linked"] != false || m["answered"] != false {
		t.Fatalf("nobody signed in: %v", m)
	}
	c := signedInFor(t)
	if m := asked(); m["linked"] != true || m["connected"] != false || m["answered"] != false {
		t.Fatalf("not connected: %v", m)
	}
	setConnected(c, true)
	if m := asked(); m["connected"] != true || m["answered"] != true || m["heard"] == nil {
		t.Fatalf("connected: %v", m)
	}
}

// Instagram closing the connection in good order ended it for good: nothing opened it again.
func TestHoldConnectsAgain(t *testing.T) {
	oldWait, oldMost := holdWait, holdMost
	holdWait, holdMost = time.Millisecond, 2*time.Millisecond
	t.Cleanup(func() { holdWait, holdMost = oldWait, oldMost })
	c := signedInFor(t)
	times := make(chan bool, 16)
	done := make(chan struct{})
	go func() {
		defer close(done)
		hold(context.Background(), c, func(context.Context) { setConnected(c, true); times <- true })
	}()
	for i := range 3 {
		select {
		case <-times:
		case <-time.After(5 * time.Second):
			t.Fatalf("connected %d times", i)
		}
	}
	// Signed out: it ends.
	mu.Lock()
	cli = nil
	mu.Unlock()
	for {
		select {
		case <-times:
			continue
		case <-done:
			return
		case <-time.After(5 * time.Second):
			t.Fatal("still connecting for a client that is gone")
		}
	}
}
