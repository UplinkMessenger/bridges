package main

import (
	"context"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
)

// inUse has [c] be the client in use for the test.
func inUse(t *testing.T, c *whatsmeow.Client) {
	t.Helper()
	mu.Lock()
	cli, connected, held, heldTo = c, false, "", time.Time{}
	mu.Unlock()
	alive.forget()
	t.Cleanup(func() {
		mu.Lock()
		cli, connected, held, heldTo = nil, false, "", time.Time{}
		mu.Unlock()
		alive.forget()
	})
}

func isUp() bool {
	mu.Lock()
	defer mu.Unlock()
	return connected
}

func TestPing(t *testing.T) {
	if m := ping(context.Background()); m["linked"] != false || m["answered"] != false {
		t.Fatalf("nobody signed in: %v", m)
	}
	c := testClient(t)
	inUse(t, c)
	asked := 0
	old := keepAlive
	keepAlive = func(context.Context, *whatsmeow.Client) bool { asked++; return true }
	t.Cleanup(func() { keepAlive = old })
	// No connection to ask on: nothing is asked, and it says so.
	if m := ping(context.Background()); m["linked"] != true || m["connected"] != false || m["answered"] != false || asked != 0 {
		t.Fatalf("not connected: asked %d, %v", asked, m)
	}
	// What whatsmeow heard while it was up still says when it last answered.
	onEvent(c, &events.Connected{})
	if m := ping(context.Background()); m["heard"] == nil {
		t.Fatalf("when it last answered: %v", m)
	}
}

// One keep-alive missed was taken for the connection having gone, and nothing said it had not.
func TestKeepAliveRestored(t *testing.T) {
	c := testClient(t)
	inUse(t, c)
	onEvent(c, &events.Connected{})
	onEvent(c, &events.KeepAliveTimeout{})
	if isUp() {
		t.Fatal("a missed keep-alive")
	}
	onEvent(c, &events.KeepAliveRestored{})
	if !isUp() {
		t.Fatal("the next one was answered")
	}
}

// While WhatsApp will not have the device, ping says why, and it is over once a connection is taken.
func TestHeld(t *testing.T) {
	c := testClient(t)
	inUse(t, c)
	onEvent(c, &events.TemporaryBan{Code: events.TempBanSentToTooManyPeople, Expire: time.Hour})
	mu.Lock()
	why, to := held, heldTo
	mu.Unlock()
	if why == "" || time.Until(to) < 59*time.Minute || time.Until(to) > time.Hour {
		t.Fatalf("held %q until %v", why, to)
	}
	if m := ping(context.Background()); m["held"] != why {
		t.Fatalf("ping while held: %v", m)
	}
	onEvent(c, &events.Connected{})
	if m := ping(context.Background()); m["held"] != nil {
		t.Fatalf("ping after: %v", m)
	}
	onEvent(c, &events.ClientOutdated{})
	mu.Lock()
	why, to = held, heldTo
	mu.Unlock()
	if why == "" || !to.IsZero() || isUp() {
		t.Fatalf("out of date: held %q until %v", why, to)
	}
	// Not for a client that is no longer in use.
	inUse(t, testClientNamed(t, "other"))
	hold(c, "old", 0)
	mu.Lock()
	defer mu.Unlock()
	if held != "" {
		t.Fatal("an old client held the new one")
	}
}

// Another copy of this device took the connection: taken back at once, it would be taken from here again, for ever.
func TestReplaced(t *testing.T) {
	c := testClient(t)
	inUse(t, c)
	onEvent(c, &events.Connected{})
	onEvent(c, &events.StreamReplaced{})
	mu.Lock()
	why, to := held, heldTo
	mu.Unlock()
	if why == "" || time.Until(to) < replacedFor-time.Minute || isUp() {
		t.Fatalf("held %q until %v", why, to)
	}
	if m := ping(context.Background()); m["held"] != why || m["connected"] != false {
		t.Fatalf("ping: %v", m)
	}
}

// One answer that did not come is asked for once more, before the connection is given up.
func TestAskedTwice(t *testing.T) {
	c := testClient(t)
	asked, from := 0, 2
	old := keepAlive
	keepAlive = func(context.Context, *whatsmeow.Client) bool { asked++; return asked >= from }
	t.Cleanup(func() { keepAlive = old })
	if _, ok := answers(context.Background(), c); !ok || asked != 2 {
		t.Fatalf("late once: %v, asked %d times", ok, asked)
	}
	asked, from = 0, 9
	if _, ok := answers(context.Background(), c); ok || asked != 2 {
		t.Fatalf("no answer: %v, asked %d times", ok, asked)
	}
}

// keepUp ends with the client, so none is left behind by a sign-out.
func TestKeepUpEnds(t *testing.T) {
	old := lookEvery
	lookEvery = time.Millisecond
	t.Cleanup(func() { lookEvery = old })
	c := testClient(t)
	inUse(t, c)
	done := make(chan struct{})
	go func() { defer close(done); keepUp(c) }()
	select {
	case <-done:
		t.Fatal("ended while the client was in use")
	case <-time.After(20 * time.Millisecond):
	}
	mu.Lock()
	cli = nil
	mu.Unlock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still looking after a client that is gone")
	}
}
