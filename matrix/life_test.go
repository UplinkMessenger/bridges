package main

import (
	"testing"
	"time"
)

func TestLifeTells(t *testing.T) {
	var l life
	if m := l.tell(true, true); m["linked"] != true || m["connected"] != true || m["answered"] != false || m["heard"] != nil || m["ms"] != nil {
		t.Fatalf("nothing heard yet: %v", m)
	}
	l.heard(42 * time.Millisecond)
	if m := l.tell(true, false); m["connected"] != false || m["answered"] != true || m["ms"] != int64(42) || m["heard"] == nil {
		t.Fatalf("answered while the live connection is down: %v", m)
	}
	// Nobody signed in: nothing of the account that was.
	if m := l.tell(false, true); m["connected"] != false || m["answered"] != false || m["heard"] != nil {
		t.Fatalf("signed out: %v", m)
	}
	// A time not known is left out, and one that cannot be is never said.
	l.heard(-time.Second)
	if m := l.tell(true, true); m["answered"] != true || m["ms"] != nil {
		t.Fatalf("no time known: %v", m)
	}
	l.heard(time.Microsecond)
	if m := l.tell(true, true); m["ms"] != int64(1) {
		t.Fatalf("quicker than a millisecond: %v", m)
	}
	l.forget()
	if m := l.tell(true, true); m["answered"] != false || m["heard"] != nil {
		t.Fatalf("forgotten: %v", m)
	}
	// An answer from a while ago no longer stands, and does not take the place of a newer one.
	old := time.Now().Add(-lately - time.Second)
	l.heardAt(old, time.Second)
	if m := l.tell(true, true); m["answered"] != false || m["heard"] != old.UnixMilli() {
		t.Fatalf("answered long ago: %v", m)
	}
	l.heard(0)
	l.heardAt(old, time.Second)
	if m := l.tell(true, true); m["answered"] != true {
		t.Fatalf("an older answer took the newer one's place: %v", m)
	}
	// Asked since without an answer, the last one does not stand, but when it was is still said.
	l.missed()
	if m := l.tell(true, true); m["answered"] != false || m["heard"] == nil {
		t.Fatalf("a question missed: %v", m)
	}
	l.heard(0)
	if !l.within(lately) {
		t.Fatal("answered again")
	}
}

func TestConnectAgain(t *testing.T) {
	var a again
	now := time.Now()
	step := func(d time.Duration, up bool) bool { now = now.Add(d); return a.due(up, now) }
	if step(0, true) || step(time.Minute, false) || step(firstWait-time.Second, false) {
		t.Fatal("asked for before the library had its time")
	}
	if !step(time.Second, false) {
		t.Fatal("not asked for once the first wait was over")
	}
	if step(firstWait, false) || !step(firstWait, false) {
		t.Fatal("the second wait is twice the first")
	}
	for range 6 {
		step(time.Hour, false)
	}
	if step(mostWait-time.Second, false) || !step(time.Second, false) {
		t.Fatal("the longest wait")
	}
	// Up for a moment only: the wait stays as long as it was.
	if step(time.Second, true) || step(time.Minute, false) || step(mostWait-time.Second, false) || !step(time.Second, false) {
		t.Fatal("begun again after a connection that did not stand")
	}
	// Up, and it stood: it begins from the first wait.
	if step(time.Second, true) || step(mostWait, true) || step(time.Second, false) || !step(firstWait, false) {
		t.Fatal("not begun again after a connection that stood")
	}
}
