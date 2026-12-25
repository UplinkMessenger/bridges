package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"maunium.net/go/mautrix"
)

// The live connection to Matrix said nothing of itself; now the app hears as it goes and comes back, and can ask.
func TestPing(t *testing.T) {
	ask := func(now bool) map[string]any {
		t.Helper()
		got, err := do(request{Op: "ping", Now: now})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	if m := ask(true); m["linked"] != false || m["answered"] != false {
		t.Fatalf("nobody signed in: %v", m)
	}
	var asked atomic.Int32
	var broken atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/account/whoami") {
			t.Errorf("unexpected operation %s", r.URL.Path)
		}
		asked.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if broken.Load() {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"errcode":"M_UNRECOGNIZED","error":"gone"}`)
			return
		}
		fmt.Fprint(w, `{"user_id":"@me:local","device_id":"D"}`)
	}))
	defer server.Close()
	c, err := mautrix.NewClient(server.URL, "@me:local", "token")
	if err != nil {
		t.Fatal(err)
	}
	buf := &bytes.Buffer{}
	outLock.Lock()
	old := out
	out = json.NewEncoder(buf)
	outLock.Unlock()
	mu.Lock()
	cli = c
	mu.Unlock()
	alive.forget()
	t.Cleanup(func() {
		mu.Lock()
		cli, syncing = nil, false
		mu.Unlock()
		alive.forget()
		outLock.Lock()
		out = old
		outLock.Unlock()
	})
	// No sync yet: the server is asked, and once it has answered it is not asked again so soon.
	if m := ask(false); m["linked"] != true || m["connected"] != false || m["answered"] != true || m["ms"] == nil {
		t.Fatalf("answering: %v", m)
	}
	if ask(false); asked.Load() != 1 {
		t.Fatalf("asked %d times", asked.Load())
	}
	setSyncing(c, true)
	setSyncing(c, true)
	if m := ask(true); m["connected"] != true || asked.Load() != 2 {
		t.Fatalf("syncing, asked %d times: %v", asked.Load(), m)
	}
	s := &appSyncer{DefaultSyncer: mautrix.NewDefaultSyncer(), c: c}
	if wait, err := s.OnFailedSync(nil, errors.New("no network")); err != nil || wait <= 0 {
		t.Fatalf("a failed sync: %v %v", wait, err)
	}
	if _, err := s.OnFailedSync(nil, mautrix.MUnknownToken); err == nil {
		t.Fatal("a token no longer known is not tried again")
	}
	broken.Store(true)
	if m := ask(true); m["linked"] != true || m["connected"] != false || m["answered"] != false || m["heard"] == nil {
		t.Fatalf("no answer: %v", m)
	}
	// Not for a client no longer in use.
	other, _ := mautrix.NewClient(server.URL, "@me:local", "token")
	setSyncing(other, true)
	if got := buf.String(); strings.Count(got, `"connected"`) != 1 || strings.Count(got, `"disconnected"`) != 1 {
		t.Fatalf("said %s", got)
	}
}
