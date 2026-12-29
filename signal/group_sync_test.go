package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"go.mau.fi/mautrix-signal/pkg/signalmeow"
	"go.mau.fi/mautrix-signal/pkg/signalmeow/protobuf/signalpb"
	"go.mau.fi/mautrix-signal/pkg/signalmeow/store"
	"go.mau.fi/mautrix-signal/pkg/signalmeow/types"
)

type missingGroup struct {
	store.GroupStore
	reads int
}

func (m *missingGroup) MasterKeyFromGroupIdentifier(context.Context, types.GroupIdentifier) (types.SerializedGroupMasterKey, error) {
	m.reads++
	return "", nil
}

func TestMissingGroupRecord(t *testing.T) {
	records := &missingGroup{}
	device := &store.Device{GroupStore: records}
	c := &signalmeow.Client{Store: device, GroupCache: signalmeow.NewGroupCache(device.ACIServiceID())}
	oldClient, oldConnected, oldStorage := cli, connected, groupStorage
	defer func() { cli, connected, groupStorage = oldClient, oldConnected, oldStorage }()
	syncs := 0
	cli, connected, groupStorage = c, true, &groupSync{refresh: func(context.Context) { syncs++ }}
	id := strings.Repeat("A", 43) + "="
	err := send(context.Background(), c, id, &signalpb.DataMessage{})
	if syncs != 1 || records.reads != 2 {
		t.Fatalf("got %d syncs and %d lookups", syncs, records.reads)
	}
	if err == nil || strings.Contains(err.Error(), id) || !strings.Contains(err.Error(), "sync") {
		t.Fatalf("group send: %v", err)
	}
}

func TestGroupSendRecovery(t *testing.T) {
	missing := fmt.Errorf("%w for example", signalmeow.ErrGroupMasterKeyNotFound)
	ordinary := errors.New("connection closed")
	partial := &signalmeow.GroupMessageSendResult{}
	for _, tc := range []struct {
		name                string
		result              *signalmeow.GroupMessageSendResult
		err                 error
		cancel              bool
		wantSync, wantCalls int
	}{
		{"first send succeeded", partial, nil, false, 0, 1},
		{"ambiguous failure", nil, ordinary, false, 0, 1},
		{"partial result", partial, missing, false, 0, 1},
		{"missing before delivery", nil, missing, false, 1, 2},
		{"canceled during sync", nil, missing, true, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls, syncs := 0, 0
			result, err := sendGroupWithSync(ctx, func() (*signalmeow.GroupMessageSendResult, error) {
				calls++
				if syncs == 1 {
					return partial, nil
				}
				return tc.result, tc.err
			}, func(context.Context) {
				syncs++
				if tc.cancel {
					cancel()
				}
			})
			if calls != tc.wantCalls || syncs != tc.wantSync {
				t.Fatalf("calls=%d syncs=%d", calls, syncs)
			}
			if tc.wantCalls == 2 && (result != partial || err != nil) {
				t.Fatalf("recovery: %v %v", result, err)
			}
			if tc.wantSync == 0 && (result != tc.result || err != tc.err) {
				t.Fatalf("changed initial result: %v %v", result, err)
			}
			if tc.cancel && !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
		})
	}
}

func TestGroupsWaitForProvisionedStorage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := &signalmeow.Client{Store: &store.Device{}}
		if newGroupSync(client) != nil {
			t.Fatal("the phone will send the credential later")
		}
		client.Store.MasterKey = make([]byte, 32)
		syncer := newGroupSync(client)
		if syncer == nil {
			t.Fatal("expected initial storage sync")
		}
		var refreshed, listed bool
		syncer.refresh = func(context.Context) { refreshed = true }
		go func() { syncer.wait(t.Context()); listed = true }()
		synctest.Wait()
		if listed {
			t.Fatal("groups listed before connection")
		}
		syncer.initial(t.Context())
		synctest.Wait()
		if !listed || !refreshed {
			t.Fatal("groups did not resume after storage sync")
		}
	})
}
