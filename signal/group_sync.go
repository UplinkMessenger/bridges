package main

import (
	"context"
	"errors"
	"time"

	"go.mau.fi/mautrix-signal/pkg/signalmeow"
)

// A provisioned device can already have its storage credential. In that case
// signalmeow doesn't request one from the phone, so no key event starts a sync.
// Take this snapshot before starting the receive loops. If the credential comes
// later, signalmeow already starts a sync when it arrives.
type groupSync struct {
	done    chan struct{}
	refresh func(context.Context)
}

func newGroupSync(c *signalmeow.Client) *groupSync {
	if c.Store.MasterKey == nil {
		return nil
	}
	return &groupSync{done: make(chan struct{}), refresh: c.StorageSync}
}

// Called once, after both sockets are up. The receive loop must stay free to
// handle responses, connection changes and logout during storage sync.
func (s *groupSync) initial(ctx context.Context) {
	defer close(s.done)
	defer guard("group sync")
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	s.refresh(ctx)
}

// The first groups request often arrives before the sockets connect. Keep
// cached groups available even if the device is offline or storage is slow.
func (s *groupSync) wait(ctx context.Context) {
	if s == nil {
		return
	}
	wait, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case <-s.done:
	case <-wait.Done():
	}
}

// signalmeow resolves the group before sending to any recipient. Only this
// specific lookup failure with no send result is safe to retry.
func sendGroupWithSync(ctx context.Context, send func() (*signalmeow.GroupMessageSendResult, error), refresh func(context.Context)) (*signalmeow.GroupMessageSendResult, error) {
	result, err := send()
	if result != nil || !errors.Is(err, signalmeow.ErrGroupMasterKeyNotFound) {
		return result, err
	}
	if refresh != nil && ctx.Err() == nil {
		refresh(ctx)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		result, err = send()
		if result != nil || !errors.Is(err, signalmeow.ErrGroupMasterKeyNotFound) {
			return result, err
		}
	}
	return nil, errors.New("Signal hasn't synced this group yet. Open Signal on your phone and try again after a new group message arrives.")
}
