package main

// Whether the service still answers: what `ping` says (ACCOUNT_HELPERS.md), the same file in every helper that has it
// (life.go; tool/same.sh checks that it is). A connection can look open long after it has died, so what counts is when
// the service itself last answered: a request made to find out, or the library's own keep-alive.

import (
	"sync"
	"time"
)

// lately is how long an answer from the service stands: the libraries ask theirs every half a minute or so.
const lately = 2 * time.Minute

// life is when the service last answered, and how long it took to, where that is known.
type life struct {
	lock sync.Mutex
	at   time.Time
	took time.Duration
	// Asked since, and no answer came.
	silent bool
}

// heard notes that the service answered just now, [took] after it was asked; 0 where that is not known.
func (l *life) heard(took time.Duration) { l.heardAt(time.Now(), took) }

// heardAt is heard for an answer that came at [at]. An older one than the last says nothing.
func (l *life) heardAt(at time.Time, took time.Duration) {
	l.lock.Lock()
	defer l.lock.Unlock()
	if at.Before(l.at) {
		return
	}
	l.at, l.took, l.silent = at, max(took, 0), false
}

// missed notes that the service was asked just now and gave no answer: what it said before no longer stands.
func (l *life) missed() {
	l.lock.Lock()
	defer l.lock.Unlock()
	l.silent = true
}

// forget is for another account, or the same one signed in to again.
func (l *life) forget() {
	l.lock.Lock()
	defer l.lock.Unlock()
	l.at, l.took, l.silent = time.Time{}, 0, false
}

// within is whether the service answered no longer than [d] ago, and has not missed a question since, by the clock on the wall: a computer that slept has
// not heard from anyone meanwhile.
func (l *life) within(d time.Duration) bool {
	l.lock.Lock()
	defer l.lock.Unlock()
	return !l.silent && !l.at.IsZero() && time.Now().Round(0).Sub(l.at.Round(0)) <= d
}

// after is whether the service answered later than [t].
func (l *life) after(t time.Time) bool {
	l.lock.Lock()
	defer l.lock.Unlock()
	return l.at.After(t)
}

// tell is what `ping` answers: whether anyone is signed in, whether the live connection is up, whether the service
// answered lately, and when it last did (`heard`, ms) and how long it took (`ms`), where either is known.
func (l *life) tell(linked, up bool) map[string]any {
	m := map[string]any{"linked": linked, "connected": linked && up, "answered": linked && l.within(lately)}
	l.lock.Lock()
	defer l.lock.Unlock()
	if linked && !l.at.IsZero() {
		m["heard"] = l.at.UnixMilli()
		if l.took > 0 {
			m["ms"] = max(l.took.Milliseconds(), 1)
		}
	}
	return m
}

// again says when to connect again by hand, where the library has let the connection go and will not: a while after it
// was lost, then after twice as long each time, up to half an hour. It begins from the first wait once a connection has
// stood: one that is taken and lost over and over is not made again as often as at first. Its zero value is ready. Not
// for two goroutines.
type again struct {
	lost, came time.Time
	wait       time.Duration
}

// The first wait, longer than the libraries take to come back by themselves, and the longest, which is also how long a
// connection has to last to have stood.
const (
	firstWait = 3 * time.Minute
	mostWait  = 30 * time.Minute
)

// due is asked now and then with whether the connection is up: true each time it is to be made again.
func (a *again) due(up bool, now time.Time) bool {
	if up {
		if a.came.IsZero() {
			a.came = now
		}
		if now.Sub(a.came) >= mostWait {
			a.wait = 0
		}
		a.lost = time.Time{}
		return false
	}
	a.came, a.wait = time.Time{}, max(a.wait, firstWait)
	if a.lost.IsZero() {
		a.lost = now
	}
	if now.Sub(a.lost) < a.wait {
		return false
	}
	a.lost, a.wait = now, min(a.wait*2, mostWait)
	return true
}
