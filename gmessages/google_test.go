package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"go.mau.fi/mautrix-gmessages/pkg/libgm"
	"go.mau.fi/mautrix-gmessages/pkg/libgm/events"
)

type scriptedGoogle struct {
	steps                          []string
	configErr, startErr, finishErr error
	session                        *libgm.PairingSession
}

func (g *scriptedGoogle) FetchConfig(context.Context) error {
	g.steps = append(g.steps, "config")
	return g.configErr
}
func (g *scriptedGoogle) StartGaiaPairing(ctx, bg context.Context, proof *libgm.BotGuardToken) (string, *libgm.PairingSession, error) {
	g.steps = append(g.steps, "start")
	if ctx.Err() != nil || bg.Err() != nil {
		return "", nil, context.Canceled
	}
	g.session = &libgm.PairingSession{}
	return "🎈", g.session, g.startErr
}
func (g *scriptedGoogle) FinishGaiaPairing(ctx context.Context, s *libgm.PairingSession) (string, error) {
	g.steps = append(g.steps, "finish")
	if s != g.session {
		return "", errors.New("wrong session")
	}
	return "", g.finishErr
}

func TestAccountPairingSequence(t *testing.T) {
	for _, tt := range []struct {
		name string
		c    scriptedGoogle
		want []string
		why  string
	}{
		{"paired", scriptedGoogle{}, []string{"config", "start", "🎈", "finish"}, ""},
		{"refresh denied", scriptedGoogle{configErr: events.ErrInvalidCredentials}, []string{"config"}, "expired"},
		{"before emoji", scriptedGoogle{startErr: events.ErrCallerNoPermission}, []string{"config", "start"}, "declined"},
		{"check requested", scriptedGoogle{startErr: events.ErrAttestationRequired}, []string{"config", "start"}, "security check"},
		{"no phone", scriptedGoogle{startErr: libgm.ErrNoDevicesFound}, []string{"config", "start"}, "Device pairing"},
		{"wrong emoji", scriptedGoogle{finishErr: libgm.ErrIncorrectEmoji}, []string{"config", "start", "🎈", "finish"}, "emoji"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := &tt.c
			err := pairAccount(t.Context(), c, func(emoji string) { c.steps = append(c.steps, emoji) })
			if !reflect.DeepEqual(c.steps, tt.want) {
				t.Fatalf("steps: %v, want %v", c.steps, tt.want)
			}
			if tt.why == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(gaiaWhy(err), tt.why) {
				t.Fatalf("reason = %v, expected %s", err, tt.why)
			}
		})
	}
}

func TestGooglePermissionDetails(t *testing.T) {
	denied, check := events.ErrCallerNoPermission, events.ErrAttestationRequired
	denied.HTTP = &events.HTTPError{Resp: &http.Response{StatusCode: http.StatusForbidden}}
	check.HTTP = denied.HTTP
	if denied.Error() != check.Error() {
		t.Fatal("fixture must reproduce indistinguishable HTTP 403 text")
	}
	for _, tt := range []struct {
		in   error
		want string
	}{
		{check, "security check"},
		{denied, "declined pairing"},
		{*denied.HTTP, "declined this sign-in"},
		{libgm.ErrPairingInitTimeout, "respond"},
		{libgm.ErrPairingSuperseded, "one device"},
		{context.Canceled, "stopped"},
		{context.DeadlineExceeded, "timed out"},
		{errors.New("private contents"), "connection"},
	} {
		got := gaiaWhy(fmt.Errorf("failed to prepare gaia pairing: confidential: %w", tt.in))
		if !strings.Contains(got, tt.want) || strings.Contains(got, "private contents") || strings.Contains(got, "confidential") || strings.Contains(got, "HTTP") {
			t.Fatalf("expected safe %q guidance, got %q", tt.want, got)
		}
	}
}

func TestCancelledAccountDoesNotStartPairing(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c := new(scriptedGoogle)
	err := pairAccount(ctx, c, func(string) { t.Fatal("stale emoji") })
	if !errors.Is(err, context.Canceled) || len(c.steps) > 1 {
		t.Fatal("cancelled pairing went ahead")
	}
}
