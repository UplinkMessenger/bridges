package main

import "testing"

func TestPingSignedOut(t *testing.T) {
	alone(t)
	got, err := do(request{Op: "ping"})
	if m, _ := got.(map[string]any); err != nil || m["linked"] != false || m["connected"] != false || m["answered"] != false {
		t.Fatalf("%v %v", got, err)
	}
}

// Signed in, but with no live connection yet: it is not said to answer.
func TestPingNotConnected(t *testing.T) {
	_, page := alone(t)
	signedIn(t, page, me, 0)
	got, err := do(request{Op: "ping"})
	if m, _ := got.(map[string]any); err != nil || m["linked"] != true || m["connected"] != false || m["answered"] != false {
		t.Fatalf("%v %v", got, err)
	}
}
