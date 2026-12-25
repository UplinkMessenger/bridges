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
	// No answer: said at once. X is then left alone for a while.
	f.Lock()
	delete(f.answers, op)
	f.Unlock()
	if m := pinged(t, true); m["linked"] != true || m["answered"] != false || m["heard"] == nil {
		t.Fatalf("no answer: %v", m)
	}
	if m := pinged(t, false); m["answered"] != false || f.times(op) != 3 {
		t.Fatalf("asked %d times: %v", f.times(op), m)
	}
	f.Lock()
	f.answers[op] = users(meID)
	f.Unlock()
	ago(a, askAgain)
	if m := pinged(t, false); m["answered"] != true || f.times(op) != 4 {
		t.Fatalf("answered again, asked %d times: %v", f.times(op), m)
	}
	// Refused, also when looked into: X does that in passing too, so the session stays for now, and X is left alone.
	f.Lock()
	f.refuse[op], f.refuse["messages"] = -1, -1
	f.Unlock()
	for _, now := range []bool{true, false, true} {
		if m := pinged(t, now); m["linked"] != true || m["answered"] != false {
			t.Fatalf("refused a moment ago: %v", m)
		}
	}
	if f.times(op) != 6 {
		t.Fatalf("asked %d times", f.times(op))
	}
	// Something else X took meanwhile: what it refused before no longer counts.
	ago(a, askEvery)
	a.alive.heardAt(time.Now().Add(-askEvery/2), 0)
	if m := pinged(t, true); m["linked"] != true {
		t.Fatalf("taken since the first refusal: %v", m)
	}
	// Still refused as long after the first as X is asked: the session has ended.
	ago(a, askEvery)
	if m := pinged(t, false); m["linked"] != false || m["answered"] != false {
		t.Fatalf("a session X ended: %v", m)
	}
	waitFor(t, buf, "unlinked", func(lines []map[string]any) bool { return said(lines, "unlinked") == 1 })
	if current() == a {
		t.Fatal("still signed in")
	}
}

// ago has what the pings of [a] did so far be [d] longer ago.
func ago(a *account, d time.Duration) {
	a.pingLock.Lock()
	defer a.pingLock.Unlock()
	a.askedAt = a.askedAt.Add(-d)
	if !a.refused.IsZero() {
		a.refused = a.refused.Add(-d)
	}
	a.alive.lock.Lock()
	defer a.alive.lock.Unlock()
	a.alive.at = a.alive.at.Add(-d)
}

// While X can't be reached it is asked less and less, never more often than every ten minutes in the end.
func TestPingLeavesXAlone(t *testing.T) {
	quick(t, time.Millisecond, time.Hour)
	const op = "GetUsersByIdsForXChat"
	f := &fakeX{answers: map[string]string{}, refuse: map[string]int{}}
	a, _ := stage(t, f)
	for range 10 * 60 {
		pinged(t, false)
		ago(a, time.Minute)
	}
	if n := f.times(op); n < 55 || n > 65 {
		t.Fatalf("asked %d times in ten hours", n)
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
