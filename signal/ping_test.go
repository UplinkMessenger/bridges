package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.mau.fi/mautrix-signal/pkg/signalmeow"
)

// fakeLoops stands in for signalmeow's client: each start answers with the next of [runs].
type fakeLoops struct {
	sync.Mutex
	runs    []func() (chan signalmeow.SignalConnectionStatus, error)
	starts  int
	stops   int
	noKeys  bool
	started chan int
}

func (f *fakeLoops) StartReceiveLoops(context.Context) (chan signalmeow.SignalConnectionStatus, error) {
	f.Lock()
	defer f.Unlock()
	if f.starts > f.stops {
		return nil, errors.New("already connected") // as signalmeow says where the old sockets were not let go
	}
	n := f.starts
	f.starts++
	if f.started != nil {
		f.started <- f.starts
	}
	if n < len(f.runs) {
		return f.runs[n]()
	}
	return make(chan signalmeow.SignalConnectionStatus), nil
}

func (f *fakeLoops) StopReceiveLoops() error {
	f.Lock()
	defer f.Unlock()
	f.stops = f.starts
	return nil
}

func (f *fakeLoops) IsLoggedIn() bool {
	f.Lock()
	defer f.Unlock()
	return !f.noKeys
}

// told is a status channel that says [evs], then closes.
func told(evs ...signalmeow.SignalConnectionEvent) func() (chan signalmeow.SignalConnectionStatus, error) {
	return func() (chan signalmeow.SignalConnectionStatus, error) {
		ch := make(chan signalmeow.SignalConnectionStatus, len(evs))
		for _, e := range evs {
			ch <- signalmeow.SignalConnectionStatus{Event: e}
		}
		close(ch)
		return ch, nil
	}
}

func atOnce(t *testing.T) {
	old := startWait
	startWait = func(int) time.Duration { return time.Millisecond }
	t.Cleanup(func() { startWait = old })
}

// signalmeow gives a connection up for good after many failures: Signal was then gone until Uplink was started again.
func TestLoopsStartAgain(t *testing.T) {
	atOnce(t)
	up, down := signalmeow.SignalConnectionEventConnected, signalmeow.SignalConnectionEventDisconnected
	f := &fakeLoops{started: make(chan int, 8), runs: []func() (chan signalmeow.SignalConnectionStatus, error){
		told(up, down, up, signalmeow.SignalConnectionEventFatalError),
		func() (chan signalmeow.SignalConnectionStatus, error) { return nil, errors.New("no network") },
		told(up),
	}}
	ctx, cancel := context.WithCancel(context.Background())
	var lock sync.Mutex
	var heard []bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		followLoops(ctx, f, func(now bool) { lock.Lock(); heard = append(heard, now); lock.Unlock() }, func() { t.Error("signed out") })
	}()
	for n := 0; n < 4; {
		select {
		case n = <-f.started:
		case <-time.After(5 * time.Second):
			t.Fatalf("not started again after start %d", n)
		}
	}
	cancel()
	// The fourth start's channel never closes here; signalmeow closes its own once the context ends.
	select {
	case <-done:
	case <-time.After(50 * time.Millisecond):
	}
	lock.Lock()
	defer lock.Unlock()
	want := []bool{true, false, true, false, true, false}
	if len(heard) != len(want) {
		t.Fatalf("heard %v", heard)
	}
	for i := range want {
		if heard[i] != want[i] {
			t.Fatalf("heard %v", heard)
		}
	}
}

// A device Signal let go is not connected again, nor one that is no longer in use.
func TestLoopsStop(t *testing.T) {
	atOnce(t)
	out := 0
	f := &fakeLoops{runs: []func() (chan signalmeow.SignalConnectionStatus, error){told(signalmeow.SignalConnectionEventLoggedOut)}}
	followLoops(context.Background(), f, func(bool) {}, func() { out++ })
	if out != 1 || f.starts != 1 {
		t.Fatalf("signed out: said %d times, started %d times", out, f.starts)
	}
	f = &fakeLoops{noKeys: true, runs: []func() (chan signalmeow.SignalConnectionStatus, error){told()}}
	followLoops(context.Background(), f, func(bool) {}, func() { t.Error("signed out") })
	if f.starts != 1 {
		t.Fatalf("no keys left: started %d times", f.starts)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f = &fakeLoops{runs: []func() (chan signalmeow.SignalConnectionStatus, error){told()}}
	followLoops(ctx, f, func(bool) {}, func() { t.Error("signed out") })
	if f.starts != 1 || f.stops != 0 {
		t.Fatalf("no longer in use: started %d times, stopped %d", f.starts, f.stops)
	}
}

func TestStartWait(t *testing.T) {
	if startWait(0) != 2*time.Second || startWait(3) != 16*time.Second || startWait(40) != 150*time.Second {
		t.Fatalf("%v %v %v", startWait(0), startWait(3), startWait(40))
	}
}

func TestPingSignedOut(t *testing.T) {
	got, err := do(request{Op: "ping"})
	if m, _ := got.(map[string]any); err != nil || m["linked"] != false || m["connected"] != false || m["answered"] != false {
		t.Fatalf("%v %v", got, err)
	}
}
