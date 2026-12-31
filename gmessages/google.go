package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.mau.fi/mautrix-gmessages/pkg/libgm"
	"go.mau.fi/mautrix-gmessages/pkg/libgm/events"
	"go.mau.fi/mautrix-gmessages/pkg/libgm/gmproto"
	"go.mau.fi/util/exhttp"
)

// The browser's config belongs to the sign-in, not to a previous attempt.
// Fetch it with this client's session before Google chooses the phone.
type googlePairer interface {
	FetchConfig(context.Context) error
	StartGaiaPairing(context.Context, context.Context, *libgm.BotGuardToken) (string, *libgm.PairingSession, error)
	FinishGaiaPairing(context.Context, *libgm.PairingSession) (string, error)
}

func pairAccount(ctx context.Context, c googlePairer, verification *libgm.BotGuardToken, show func(string)) error {
	if err := c.FetchConfig(ctx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	emoji, session, err := c.StartGaiaPairing(ctx, ctx, verification)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	show(emoji)
	_, err = c.FinishGaiaPairing(ctx, session)
	return err
}

// This is the pre-pairing browser verification supported by libgm. Its
// result belongs only to this interactive attempt, never the saved cookies.
// Reject missing or failed verification without retrying as an ordinary login.
func pairGoogleVerified(cookies map[string]string, response string) error {
	verification, err := libgm.ParseBotGuardToken(response)
	if err != nil || verification == nil {
		return errors.New("Google couldn’t complete verification in the sign-in window. No pairing request was sent.")
	}
	return pairGoogle(cookies, verification)
}

func pairGoogle(cookies map[string]string, verification *libgm.BotGuardToken) error {
	for _, name := range libgm.RequiredCookies {
		if cookies[name] == "" {
			return fmt.Errorf("the sign-in is missing the %s cookie: copy the whole request again", name)
		}
	}

	a := libgm.NewAuthData()
	a.SetCookies(cookies)
	c := libgm.NewClient(a, nil, log, exhttp.SensibleClientSettings)
	// Never let an unconfirmed login clear or overwrite the existing session.
	c.SetEventHandler(func(any) {})
	ctx, cancel := context.WithCancel(context.Background())
	mu.Lock()
	if pairing != nil {
		pairing()
	}
	pairing = cancel
	mu.Unlock()

	go func() {
		defer guard("pairGoogle")
		defer cancel()
		wait, stop := context.WithTimeout(ctx, 3*time.Minute)
		defer stop()
		err := pairAccount(wait, c, verification, func(emoji string) {
			mu.Lock()
			defer mu.Unlock()
			if ctx.Err() == nil {
				say(map[string]any{"ev": "emoji", "emoji": emoji})
			}
		})
		stop()
		c.Disconnect()
		mu.Lock()
		defer mu.Unlock()
		if ctx.Err() != nil {
			return // Replaced by another attempt or explicitly unpaired.
		}
		pairing = nil
		if err != nil {
			why := gaiaWhy(err)
			if verification != nil && errors.Is(err, events.ErrAttestationRequired) {
				why = "Google didn’t accept the security check. It stopped pairing before the emoji. You can still use Google Messages for web in your browser."
			}
			say(map[string]any{"ev": "pair_failed", "why": why})
			return
		}
		if cli != nil {
			cli.Disconnect()
		}
		sims = nil
		convs = map[string]*gmproto.Conversation{}
		auth = a
		saveSession()
		event("paired", nil)
		connect()
	}()
	return nil
}

// Code 49 is also a permission error. Inspect its structured detail first.
// Never send the server response, cookies or an arbitrary error to the UI.
func gaiaWhy(err error) string {
	var httpErr events.HTTPError
	switch {
	case errors.Is(err, events.ErrAttestationRequired):
		return "Google requires a security check before it can show a pairing emoji. Uplink can’t complete this check. You can still use Google Messages for web in your browser. That pairs the browser separately."
	case errors.Is(err, events.ErrCallerNoPermission):
		return "Google declined pairing with Uplink. Check the account under Device pairing in Google Messages. If it works in Messages for web, use that session for now."
	case errors.Is(err, events.ErrInvalidCredentials):
		return "This Google sign-in expired. Sign in again with the account shown under Device pairing in Google Messages."
	case errors.Is(err, libgm.ErrNoDevicesFound), errors.Is(err, libgm.ErrPhoneNotFound):
		return "Google found no paired phone. Open Google Messages on your phone, tap your profile picture, then Device pairing. Check that it uses the same account."
	case errors.Is(err, libgm.ErrPhoneInactive), errors.Is(err, libgm.ErrPairingInitTimeout):
		return "Your phone didn’t respond. Open Google Messages on your phone, check its connection and try again."
	case errors.Is(err, libgm.ErrIncorrectEmoji):
		return "That emoji didn’t match. Pair again and choose the emoji shown in Uplink."
	case errors.Is(err, libgm.ErrPairingTimeout), errors.Is(err, context.DeadlineExceeded):
		return "Pairing timed out. Keep Google Messages open on your phone and try again."
	case errors.Is(err, libgm.ErrPairingSuperseded):
		return "Another pairing request started. Finish pairing on one device at a time."
	case errors.Is(err, libgm.ErrPairingCancelled), errors.Is(err, context.Canceled):
		return "Pairing was stopped"
	case errors.As(err, &httpErr) && httpErr.Resp != nil && httpErr.Resp.StatusCode == http.StatusForbidden:
		return "Google declined this sign-in. Check Device pairing in Google Messages and try Messages for web."
	default:
		return "Couldn’t pair with Google Messages. Check your connection and try again."
	}
}
