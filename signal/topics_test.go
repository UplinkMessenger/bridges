package main

import (
	"testing"

	"go.mau.fi/mautrix-signal/pkg/signalmeow/protobuf/signalpb"
	"google.golang.org/protobuf/proto"
)

func TestDurableText(t *testing.T) {
	if !durableText(&signalpb.DataMessage{Body: proto.String("meet at eight")}) {
		t.Fatal("ordinary text should be eligible")
	}
	for _, dm := range []*signalpb.DataMessage{
		{Body: proto.String("temporary"), ExpireTimer: proto.Uint32(60)},
		{Body: proto.String("single"), IsViewOnce: proto.Bool(true)},
		{Body: proto.String("caption"), Attachments: []*signalpb.AttachmentPointer{{}}},
	} {
		if durableText(dm) {
			t.Fatal("temporary or media message marked durable")
		}
	}
}

func TestDurableMedia(t *testing.T) {
	file := []*signalpb.AttachmentPointer{{}}
	ordinary := &signalpb.DataMessage{Attachments: file, Body: proto.String("caption")}
	if !durableMedia(ordinary) || durableText(ordinary) {
		t.Fatal("media and topic eligibility must stay separate")
	}
	for _, dm := range []*signalpb.DataMessage{
		{Attachments: file, ExpireTimer: proto.Uint32(60)},
		{Attachments: file, IsViewOnce: proto.Bool(true)},
		{Body: proto.String("no media")},
	} {
		if durableMedia(dm) {
			t.Fatal("missing or temporary attachment marked durable")
		}
	}
}
