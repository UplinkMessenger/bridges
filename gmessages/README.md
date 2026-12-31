# Uplink's Google Messages sidecar

A small program the Uplink desktop app (Mac, Windows) runs beside itself to reach the person's Google
Messages the way messages.google.com does: paired once by a QR code in Google Messages on the phone, then the
conversations, their messages and pictures, sending, reactions and read marks.

It is built on [libgm](https://github.com/mautrix/gmessages/tree/main/pkg/libgm) from mautrix-gmessages, by Tulir
Asokan and contributors, and is under the same licence, the GNU Affero General Public License v3 (LICENSE). Its
source, and any change made to libgm for it, is published with every release of Uplink that ships it.

Uplink itself is a separate program: it starts this one and talks to it over its standard input and output,
one JSON object a line (see main.go for the requests and the events). Nothing of Uplink is linked into it.

The session (the keys from pairing) is kept in the folder Uplink gives it (`--dir`), readable by the person alone.
Everything stays on the computer: nothing is sent anywhere but to Google, as messages.google.com does.

Build: `go build -o gmsidecar .` (Go 1.26.12 or later, which go.mod names).

## Google account pairing

The app requests verification through the browser step bundled with the
pinned version of [libgm](https://github.com/mautrix/gmessages/tree/9c9295b99c3d/pkg/libgm).
The browser result belongs to the current attempt. It stays separate from saved
cookies, synchronized sign-ins and logs. A failed check stops that attempt.
On success the user must still approve the matching emoji in Google Messages on
their phone. On devices without the browser step, an account requiring that
check can use Uplink's Android phone link after pairing on the phone.

Build the companion resource with the app's
`tool/build/gmessages-verification.sh`. Its source is the unmodified
`pkg/libgm/botguard.js` in the module named by go.mod. It is covered by the
same AGPL-3.0 license as the connector.
