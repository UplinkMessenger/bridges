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
	verified                       *libgm.BotGuardToken
}

func (g *scriptedGoogle) FetchConfig(context.Context) error {
	g.steps = append(g.steps, "config")
	return g.configErr
}
func (g *scriptedGoogle) StartGaiaPairing(ctx, bg context.Context, proof *libgm.BotGuardToken) (string, *libgm.PairingSession, error) {
	g.steps = append(g.steps, "start")
	g.verified = proof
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
			err := pairAccount(t.Context(), c, nil, func(emoji string) { c.steps = append(c.steps, emoji) })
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
		{check, "security check before it can show a pairing emoji"},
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
	err := pairAccount(ctx, c, nil, func(string) { t.Fatal("stale emoji") })
	if !errors.Is(err, context.Canceled) || len(c.steps) > 1 {
		t.Fatal("cancelled pairing went ahead")
	}
}

func TestVerificationPrecedesEmoji(t *testing.T) {
	for _, denied := range []bool{false, true} {
		c := new(scriptedGoogle)
		if denied {
			c.startErr = events.ErrAttestationRequired
		}
		verification := new(libgm.BotGuardToken)
		err := pairAccount(t.Context(), c, verification, func(emoji string) { c.steps = append(c.steps, emoji) })
		if c.verified != verification {
			t.Fatal("lost browser verification")
		}
		if denied {
			if !errors.Is(err, events.ErrAttestationRequired) || !reflect.DeepEqual(c.steps, []string{"config", "start"}) {
				t.Fatal("denied verification must stop without a retry or emoji")
			}
		} else if err != nil || !reflect.DeepEqual(c.steps, []string{"config", "start", "🎈", "finish"}) {
			t.Fatal("verification must still require the phone")
		}
	}
}

func TestInvalidVerificationIsPrivate(t *testing.T) {
	for _, input := range []string{"", "private", `{"error":"private"}`, "{}"} {
		_, err := do(request{Op: "pair_google_verified", Verification: input})
		if err == nil || strings.Contains(err.Error(), "private") || !strings.Contains(err.Error(), "No pairing request") {
			t.Fatal("invalid verification must fail closed without disclosing details")
		}
	}
}
