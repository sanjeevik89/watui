package main

import (
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"google.golang.org/protobuf/proto"
)

func TestForwardedMessagesAreRecorded(t *testing.T) {
	msg := &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{
		Text:        proto.String("news"),
		ContextInfo: &waProto.ContextInfo{IsForwarded: proto.Bool(true), ForwardingScore: proto.Uint32(7)},
	}}
	got := extractForward(msg)
	if got.Score != 7 {
		t.Fatalf("score = %d, want 7", got.Score)
	}
	if other := extractForward(&waProto.Message{Conversation: proto.String("hi")}); other.Score != 0 {
		t.Fatalf("plain text score = %d, want 0", other.Score)
	}

	s := newTestStore(t)
	chat := "15550100101@s.whatsapp.net"
	if err := s.StoreChat(chat, "", time.Now()); err != nil { // messages belong to a stored chat
		t.Fatal(err)
	}
	storeText(t, s, "f1", chat, "news", time.Now(), false)
	if err := s.SetForward("f1", chat, got); err != nil {
		t.Fatal(err)
	}
	msgs, err := s.ListMessages(chat, 10)
	if err != nil || len(msgs) != 1 || msgs[0].ForwardingScore != 7 {
		t.Fatalf("messages = %+v, %v; want score 7", msgs, err)
	}
}
