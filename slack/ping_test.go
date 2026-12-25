package main

import (
	"context"
	"testing"
	"time"

	"github.com/slack-go/slack"
)

// workspace is what a ping says of one workspace.
func workspacePing(m map[string]any, team string) map[string]any {
	list, _ := m["workspaces"].([]any)
	for _, v := range list {
		if w, _ := v.(map[string]any); w["id"] == team {
			return w
		}
	}
	return nil
}

func TestPing(t *testing.T) {
	s := newStandIn(t)
	h := start1(t, t.TempDir())
	h.ev("ready", nil)
	if m := h.ask("ping", nil).(map[string]any); m["linked"] != false || m["answered"] != false {
		t.Fatalf("nobody signed in: %v", m)
	}
	for _, token := range []string{testToken, testToken2} {
		h.ask("sign_in", map[string]any{"cookies": map[string]string{"token": token, "d": "xoxd-a%2Fb%3D"}})
	}
	s.streaming("T1")
	s.streaming("T2")
	list := accounts()
	if len(list) != 2 {
		t.Fatalf("%d workspaces", len(list))
	}
	// Up, and heard from lately: Slack is not asked.
	for _, a := range list {
		a.onEvent(context.Background(), &slack.HelloEvent{})
		a.onEvent(context.Background(), &slack.LatencyReport{Value: 0})
	}
	before := len(s.called("auth.test"))
	m := h.ask("ping", nil).(map[string]any)
	if m["linked"] != true || m["connected"] != true || m["answered"] != true || m["heard"] == nil || len(s.called("auth.test")) != before {
		t.Fatalf("both answering: %v", m)
	}
	// Asked for by the person: Slack is, in each workspace, and says how long it took.
	m = h.ask("ping", map[string]any{"now": true}).(map[string]any)
	if m["answered"] != true || m["ms"] == nil || len(s.called("auth.test")) != before+2 {
		t.Fatalf("asked %d times: %v", len(s.called("auth.test"))-before, m)
	}
	// One workspace's session has ended: that is found by asking, and it goes; the other stays.
	s.signOut("T2")
	m = h.ask("ping", map[string]any{"now": true}).(map[string]any)
	if m["linked"] != true || workspacePing(m, "T2") != nil || workspacePing(m, "T1")["answered"] != true {
		t.Fatalf("one ended: %v", m)
	}
}

// The library takes any page not found for a session refused, and Uplink signed out of Slack on its word alone.
func TestInvalidAuthIsLookedInto(t *testing.T) {
	old := reconnectAfterFatal
	reconnectAfterFatal = time.Millisecond
	t.Cleanup(func() { reconnectAfterFatal = old })
	s := newStandIn(t)
	h := start1(t, t.TempDir())
	h.ev("ready", nil)
	h.ask("sign_in", map[string]any{"cookies": map[string]string{"token": testToken, "d": "xoxd-a%2Fb%3D"}})
	s.streaming("T1")
	h.ev("connected", nil)
	a := byTeam("T1")
	a.onEvent(context.Background(), &slack.InvalidAuthEvent{})
	h.ev("disconnected", nil)
	h.ev("connected", nil) // opened again, still signed in
	if !live(a) {
		t.Fatal("signed out though Slack takes the session")
	}
	s.signOut("T1")
	a.onEvent(context.Background(), &slack.InvalidAuthEvent{})
	h.ev("unlinked", nil)
}
