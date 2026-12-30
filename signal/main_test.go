package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"go.mau.fi/mautrix-signal/pkg/signalmeow"
	"go.mau.fi/mautrix-signal/pkg/signalmeow/events"
	"go.mau.fi/mautrix-signal/pkg/signalmeow/protobuf/signalpb"
	"go.mau.fi/mautrix-signal/pkg/signalmeow/types"
)

// Tests of the helper's parts that need no Signal account: reading requests, shaping answers, attachment pointers
// there and back, the words for a group's rules, and a message's mentions.

func TestParseRequestTimes(t *testing.T) {
	r, err := parseRequest([]byte(`{"id":8,"op":"read","to":"a","author":"b","ts":[1,2,3]}`))
	if err != nil || r.ID != 8 || r.Op != "read" || len(r.TS) != 3 || r.TS[2] != 3 {
		t.Fatalf("read: %+v %v", r, err)
	}
	r, err = parseRequest([]byte(`{"id":10,"op":"delete","to":"a","ts":1731700000000}`))
	if err != nil || len(r.TS) != 1 || r.TS[0] != 1731700000000 {
		t.Fatalf("delete: %+v %v", r, err)
	}
	r, err = parseRequest([]byte(`{"id":6,"op":"send","to":"a","text":"hi","quote":{"ts":5,"author":"x"}}`))
	if err != nil || r.Quote == nil || r.Quote.TS != 5 || r.Quote.Author != "x" {
		t.Fatalf("send: %+v %v", r, err)
	}
	if _, err := parseRequest([]byte(`{"id":1}`)); err == nil {
		t.Fatal("a request without op was taken")
	}
	if _, err := parseRequest([]byte(`not json`)); err == nil {
		t.Fatal("a broken line was taken")
	}
}

func TestAnswerEncoding(t *testing.T) {
	b, _ := json.Marshal(answer(1, nil, nil))
	if string(b) != `{"id":1,"ok":true,"result":null}` {
		t.Fatalf("null result: %s", b)
	}
	b, _ = json.Marshal(answer(2, map[string]any{"ts": 7}, nil))
	if string(b) != `{"id":2,"ok":true,"result":{"ts":7}}` {
		t.Fatalf("result: %s", b)
	}
	b, _ = json.Marshal(answer(3, nil, errors.New("no")))
	if string(b) != `{"error":"no","id":3,"ok":false}` {
		t.Fatalf("error: %s", b)
	}
}

func TestPointerRoundTrip(t *testing.T) {
	a := &signalpb.AttachmentPointer{
		AttachmentIdentifier: &signalpb.AttachmentPointer_CdnKey{CdnKey: "abc"},
		Key:                  []byte{1, 2, 3}, Digest: []byte{4, 5}, Size: proto.Uint32(9),
		CdnNumber: proto.Uint32(3), ContentType: proto.String("image/png"),
	}
	m := mediaOf(a)
	line, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Pointer json.RawMessage `json:"pointer"`
	}
	if err := json.Unmarshal(line, &back); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []json.RawMessage{back.Pointer, mustQuote(back.Pointer)} {
		got, err := parsePointer(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(got, a) {
			t.Fatalf("pointer changed: %v", got)
		}
	}
	if _, err := parsePointer(json.RawMessage(`{"local":"/x"}`)); err == nil {
		t.Fatal("a pointer without a key was taken")
	}
}

// mustQuote is [b] as a JSON string: a pointer as the app sends it when it kept the object as text.
func mustQuote(b []byte) json.RawMessage {
	q, _ := json.Marshal(string(b))
	return q
}

func TestParseChat(t *testing.T) {
	_, g, err := parseChat("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	if err != nil || g == "" {
		t.Fatalf("group: %v %q", err, g)
	}
	u, g, err := parseChat("8a1c2b3d-0000-4000-8000-000000000001")
	if err != nil || g != "" || u.UUID.String() != "8a1c2b3d-0000-4000-8000-000000000001" {
		t.Fatalf("person: %v %v %q", err, u, g)
	}
	if _, _, err := parseChat("nope"); err == nil {
		t.Fatal("nonsense taken as a chat")
	}
}

// Who may do what in a group, in the app's words and back (group_info, group_update).
func TestGroupAccessWords(t *testing.T) {
	if access(signalmeow.AccessControl_ADMINISTRATOR) != "admins" || access(signalmeow.AccessControl_MEMBER) != "members" || access(signalmeow.AccessControl_ANY) != "anyone" {
		t.Fatal("access words")
	}
	for _, w := range []string{"admins", "members"} {
		a, err := accessOf(w)
		if err != nil || access(*a) != w {
			t.Fatalf("%s round trip: %v %v", w, a, err)
		}
	}
	if _, err := accessOf("everyone"); err == nil {
		t.Fatal("an unknown word is refused")
	}
}

// A change asked for arrives as the app sends it.
func TestGroupEditParses(t *testing.T) {
	r, err := parseRequest([]byte(`{"id":3,"op":"group_update","to":"g1","change":{"title":"Crew","timer":3600,"add":["a"],"edit_info":"admins","announcements_only":true,"leave":false}}`))
	if err != nil || r.Change == nil || *r.Change.Title != "Crew" || *r.Change.Timer != 3600 || r.Change.Add[0] != "a" || *r.Change.EditInfo != "admins" || !*r.Change.AnnouncementsOnly || r.Change.Description != nil {
		t.Fatalf("parsed %+v %v", r.Change, err)
	}
}

func TestBlockRequestParses(t *testing.T) {
	var r request
	if err := json.Unmarshal([]byte(`{"id":7,"op":"block","aci":"5c6c3c8e-3b0f-4b5a-9a0e-1f2a3b4c5d6e","on":true}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.Op != "block" || !r.On || r.ACI == "" {
		t.Fatalf("parsed %+v", r)
	}
	var u request
	if err := json.Unmarshal([]byte(`{"id":8,"op":"block","aci":"x"}`), &u); err != nil || u.On {
		t.Fatalf("unblock should parse with on false: %+v %v", u, err)
	}
}

// A message's @mentions go to the app as Signal sends them: where in the words (UTF-16, the U+FFFC each stands on) and
// whose ACI, by string or by its 16 bytes; style ranges are left out, and a message with none says so with an empty list.
func TestMentionsOf(t *testing.T) {
	a := "5c6c3c8e-3b0f-4b5a-9a0e-1f2a3b4c5d6e"
	b := "8a1c2b3d-0000-4000-8000-000000000001"
	bBytes := []byte{0x8a, 0x1c, 0x2b, 0x3d, 0, 0, 0x40, 0, 0x80, 0, 0, 0, 0, 0, 0, 1}
	dm := &signalpb.DataMessage{
		Body: proto.String("hi ￼ and ￼!"),
		BodyRanges: []*signalpb.BodyRange{
			{Start: proto.Uint32(3), Length: proto.Uint32(1), AssociatedValue: &signalpb.BodyRange_MentionAci{MentionAci: a}},
			{Start: proto.Uint32(0), Length: proto.Uint32(2), AssociatedValue: &signalpb.BodyRange_Style_{Style: signalpb.BodyRange_BOLD}},
			{Start: proto.Uint32(9), Length: proto.Uint32(1), AssociatedValue: &signalpb.BodyRange_MentionAciBinary{MentionAciBinary: bBytes}},
		},
	}
	got := mentionsOf(dm)
	line, _ := json.Marshal(got)
	want := `[{"aci":"` + a + `","length":1,"start":3},{"aci":"` + b + `","length":1,"start":9}]`
	if string(line) != want {
		t.Fatalf("mentions: %s", line)
	}
	if line, _ := json.Marshal(mentionsOf(&signalpb.DataMessage{Body: proto.String("plain")})); string(line) != "[]" {
		t.Fatalf("none: %s", line)
	}
}

// who's profile flag arrives, and is off unless asked.
func TestWhoProfileFlag(t *testing.T) {
	r, err := parseRequest([]byte(`{"id":12,"op":"who","aci":"x","profile":true}`))
	if err != nil || !r.Profile {
		t.Fatalf("profile: %+v %v", r, err)
	}
	if r, _ := parseRequest([]byte(`{"id":12,"op":"who","aci":"x"}`)); r.Profile {
		t.Fatal("profile on without asking")
	}
}

func TestTypingRequestAndContent(t *testing.T) {
	r, err := parseRequest([]byte(`{"id":17,"op":"typing","to":"8a1c2b3d-0000-4000-8000-000000000001"}`))
	if err != nil || r.ID != 17 || r.Op != "typing" || r.To != "8a1c2b3d-0000-4000-8000-000000000001" {
		t.Fatalf("typing parse: %+v %v", r, err)
	}
	// Unlinked client returns an error.
	if _, err := do(r); !errors.Is(err, errNotLinked) {
		t.Fatalf("unlinked typing: %v, want %v", err, errNotLinked)
	}
	// DM typing payload.
	dm, err := typingContent("", 1731700000000)
	if err != nil {
		t.Fatal(err)
	}
	tm := dm.GetTypingMessage()
	if tm == nil || tm.GetAction() != signalpb.TypingMessage_STARTED || tm.GetTimestamp() != 1731700000000 || len(tm.GetGroupId()) != 0 {
		t.Fatalf("dm typing content: %+v", tm)
	}
	// Group typing payload carries the decoded 32-byte GroupId.
	rawGID := make([]byte, 32)
	for i := range rawGID {
		rawGID[i] = byte(i + 1)
	}
	gid := types.GroupIdentifier(base64.StdEncoding.EncodeToString(rawGID))
	gm, err := typingContent(gid, 1731700000123)
	if err != nil {
		t.Fatal(err)
	}
	gtm := gm.GetTypingMessage()
	if gtm == nil || gtm.GetAction() != signalpb.TypingMessage_STARTED || gtm.GetTimestamp() != 1731700000123 || string(gtm.GetGroupId()) != string(rawGID) {
		t.Fatalf("group typing content: %+v", gtm)
	}
	// Malformed 44-char non-base64 group id is rejected.
	if _, err := typingContent(types.GroupIdentifier("!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!"), 1); err == nil {
		t.Fatal("invalid group id accepted")
	}
}

func TestTypingEvent(t *testing.T) {
	own := uuid.MustParse("5c6c3c8e-3b0f-4b5a-9a0e-1f2a3b4c5d6e")
	other := uuid.MustParse("8a1c2b3d-0000-4000-8000-000000000001")
	rawGID := make([]byte, 32)
	rawGID[0] = 0x42
	gid := base64.StdEncoding.EncodeToString(rawGID)

	// DM started.
	m := typingEvent(own, events.MessageInfo{Sender: other, ChatID: other.String()}, &signalpb.TypingMessage{
		Action: signalpb.TypingMessage_STARTED.Enum(),
	})
	if m == nil || m["chat"] != other.String() || m["from"] != other.String() {
		t.Fatalf("dm started: %v", m)
	}
	if _, hasStop := m["stop"]; hasStop {
		t.Fatalf("dm started should not set stop: %v", m)
	}

	// DM stopped (with empty ChatID falling back to sender).
	m = typingEvent(own, events.MessageInfo{Sender: other}, &signalpb.TypingMessage{
		Action: signalpb.TypingMessage_STOPPED.Enum(),
	})
	if m == nil || m["chat"] != other.String() || m["from"] != other.String() || m["stop"] != true {
		t.Fatalf("dm stopped: %v", m)
	}

	// Group started.
	m = typingEvent(own, events.MessageInfo{Sender: other, ChatID: gid}, &signalpb.TypingMessage{
		Action:  signalpb.TypingMessage_STARTED.Enum(),
		GroupId: rawGID,
	})
	if m == nil || m["chat"] != gid || m["from"] != other.String() {
		t.Fatalf("group started: %v", m)
	}
	if _, hasStop := m["stop"]; hasStop {
		t.Fatalf("group started should not set stop: %v", m)
	}

	// Group stopped.
	m = typingEvent(own, events.MessageInfo{Sender: other, ChatID: gid}, &signalpb.TypingMessage{
		Action:  signalpb.TypingMessage_STOPPED.Enum(),
		GroupId: rawGID,
	})
	if m == nil || m["chat"] != gid || m["from"] != other.String() || m["stop"] != true {
		t.Fatalf("group stopped: %v", m)
	}

	// Own ACI is ignored (both DM and group).
	if got := typingEvent(own, events.MessageInfo{Sender: own, ChatID: own.String()}, &signalpb.TypingMessage{
		Action: signalpb.TypingMessage_STARTED.Enum(),
	}); got != nil {
		t.Fatalf("own dm typing emitted: %v", got)
	}
	if got := typingEvent(own, events.MessageInfo{Sender: own, ChatID: gid}, &signalpb.TypingMessage{
		Action:  signalpb.TypingMessage_STARTED.Enum(),
		GroupId: rawGID,
	}); got != nil {
		t.Fatalf("own group typing emitted: %v", got)
	}

	// Nil message, nil sender, or unknown action is ignored.
	if got := typingEvent(own, events.MessageInfo{Sender: other}, nil); got != nil {
		t.Fatalf("nil typing message emitted: %v", got)
	}
	if got := typingEvent(own, events.MessageInfo{}, &signalpb.TypingMessage{Action: signalpb.TypingMessage_STARTED.Enum()}); got != nil {
		t.Fatalf("empty sender typing emitted: %v", got)
	}
	unknown := signalpb.TypingMessage_Action(99)
	if got := typingEvent(own, events.MessageInfo{Sender: other}, &signalpb.TypingMessage{Action: &unknown}); got != nil {
		t.Fatalf("unknown action typing emitted: %v", got)
	}
}
