package main

import (
	"testing"
	"time"
)

// ping reads the gateway's own heartbeats and asks Discord nothing.
func TestPing(t *testing.T) {
	h := setup(t)
	asked := func() map[string]any {
		t.Helper()
		got, err := do(request{Op: "ping"})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	if m := asked(); m["linked"] != false || m["connected"] != false || m["answered"] != false {
		t.Fatalf("nobody signed in: %v", m)
	}
	h.f.answered, h.f.took = time.Now(), 40*time.Millisecond
	mu.Lock()
	acct, connected = &account{cli: h.f, stop: make(chan struct{})}, true
	mu.Unlock()
	before := len(h.f.calls)
	if m := asked(); m["linked"] != true || m["connected"] != true || m["answered"] != true || m["ms"] != int64(40) {
		t.Fatalf("answering: %v", m)
	}
	h.f.answered = time.Now().Add(-10 * time.Minute)
	if m := asked(); m["connected"] != true || m["answered"] != false || m["heard"] == nil {
		t.Fatalf("silent for ten minutes: %v", m)
	}
	mu.Lock()
	connected = false
	mu.Unlock()
	if m := asked(); m["linked"] != true || m["connected"] != false || m["answered"] != false {
		t.Fatalf("not connected: %v", m)
	}
	if len(h.f.calls) != before {
		t.Fatalf("Discord was asked for something: %v", h.f.calls[before:])
	}
}
