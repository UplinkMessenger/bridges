package main

import (
	"errors"
	"testing"
	"time"

	"go.mau.fi/mautrix-twitter/pkg/twittermeow"
)

func pinged(t *testing.T, now bool) map[string]any {
	t.Helper()
	got, err := do(request{Op: "ping", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	return got.(map[string]any)
}

func TestPing(t *testing.T) {
	quick(t, time.Millisecond, time.Hour)
	mu.Lock()
	acct = nil
	mu.Unlock()
	if m := pinged(t, true); m["linked"] != false || m["answered"] != false {
		t.Fatalf("nobody signed in: %v", m)
	}
	const op = "GetUsersByIdsForXChat"
	f := &fakeX{answers: map[string]string{op: users(meID)}, refuse: map[string]int{}}
	a, buf := stage(t, f)
	if m := pinged(t, false); m["linked"] != true || m["connected"] != false || m["answered"] != true || m["heard"] == nil || m["ms"] == nil {
		t.Fatalf("answered: %v", m)
	}
	// X is not asked again so soon, unless the person asks.
	if m := pinged(t, false); m["answered"] != true || f.times(op) != 1 {
		t.Fatalf("asked %d times: %v", f.times(op), m)
	}
	if m := pinged(t, true); m["answered"] != true || f.times(op) != 2 {
		t.Fatalf("asked %d times: %v", f.times(op), m)
	}
	// No answer: said at once, and asked again the next time.
	f.Lock()
	delete(f.answers, op)
	f.Unlock()
	if m := pinged(t, true); m["linked"] != true || m["answered"] != false || m["heard"] == nil {
		t.Fatalf("no answer: %v", m)
	}
	f.Lock()
	f.answers[op] = users(meID)
	f.Unlock()
	if m := pinged(t, false); m["answered"] != true {
		t.Fatalf("answered again: %v", m)
	}
	// Refused, and refused again when looked into: the session has ended.
	f.Lock()
	f.refuse[op], f.refuse["messages"] = -1, -1
	f.Unlock()
	if m := pinged(t, true); m["linked"] != false || m["answered"] != false {
		t.Fatalf("a session X ended: %v", m)
	}
	waitFor(t, buf, "unlinked", func(lines []map[string]any) bool { return said(lines, "unlinked") == 1 })
	if current() == a {
		t.Fatal("still signed in")
	}
}

func said(lines []map[string]any, name string) (n int) {
	for _, l := range lines {
		if l["ev"] == name {
			n++
		}
	}
	return n
}

// A live connection that goes is said to have gone: it was not, and Uplink took X for connected for good.
func TestLiveConnectionSays(t *testing.T) {
	a, buf := stage(t, &fakeX{})
	a.onLive(0, twittermeow.XChatSocketConnected, nil)
	a.onLive(0, twittermeow.XChatSocketConnected, nil)
	a.onLive(0, twittermeow.XChatSocketDisconnected, errors.New("gone"))
	a.onLive(0, twittermeow.XChatSocketConnected, nil)
	a.onLive(0, twittermeow.XChatSocketBadCredentials, twittermeow.ErrCouldNotAuthenticate)
	lines := buf.lines()
	if said(lines, "connected") != 2 || said(lines, "disconnected") != 2 {
		t.Fatalf("said: %v", lines)
	}
	select {
	case <-a.liveRefused:
	default:
		t.Fatal("a refusal was not passed on to be looked into")
	}
}

