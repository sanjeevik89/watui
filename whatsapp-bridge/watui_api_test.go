package main

import (
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"google.golang.org/protobuf/proto"
)

func newTestStore(t *testing.T) *MessageStore {
	t.Helper()
	t.Chdir(t.TempDir()) // NewMessageStore writes to ./store/messages.db
	store, err := NewMessageStore()
	if err != nil {
		t.Fatalf("NewMessageStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func storeText(t *testing.T, s *MessageStore, id, chat, text string, ts time.Time, fromMe bool) {
	t.Helper()
	if err := s.StoreMessage(id, chat, "123", text, ts, fromMe, "", "", "", nil, nil, nil, 0); err != nil {
		t.Fatalf("StoreMessage: %v", err)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	s := newTestStore(t)
	if err := s.migrate(); err != nil {
		t.Fatalf("second migrate failed: %v", err)
	}
}

func TestListChatsOrderPreviewAndUnread(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()

	s.StoreChat("old@s.whatsapp.net", "Old", now.Add(-time.Hour))
	s.StoreChat("new@s.whatsapp.net", "New", now)
	s.StoreChat("grp@g.us", "", now.Add(-30*time.Minute))
	storeText(t, s, "m1", "new@s.whatsapp.net", "hello there", now, false)
	if err := s.StoreMessage("m2", "grp@g.us", "9", "", now.Add(-30*time.Minute), false, "image", "a.jpg", "", nil, nil, nil, 0); err != nil {
		t.Fatal(err)
	}
	s.AddUnread("new@s.whatsapp.net", 2)

	// Upserting the chat again must keep the unread counter and the known name
	s.StoreChat("new@s.whatsapp.net", "", now)

	chats, err := s.ListChats(0)
	if err != nil {
		t.Fatalf("ListChats: %v", err)
	}
	if len(chats) != 3 {
		t.Fatalf("want 3 chats, got %d", len(chats))
	}
	if chats[0].JID != "new@s.whatsapp.net" || chats[1].JID != "grp@g.us" || chats[2].JID != "old@s.whatsapp.net" {
		t.Fatalf("chats not newest-first: %v, %v, %v", chats[0].JID, chats[1].JID, chats[2].JID)
	}
	if chats[0].Name != "New" || chats[0].Unread != 2 || chats[0].LastMsg != "hello there" {
		t.Fatalf("unexpected first chat: %+v", chats[0])
	}
	if !chats[1].IsGroup || chats[1].LastMsg != "[image]" || chats[1].Name != unnamedGroup {
		t.Fatalf("unexpected group chat: %+v", chats[1])
	}
	if chats[0].LastMessageTime != now.Unix() {
		t.Fatalf("last_message_time = %d, want %d", chats[0].LastMessageTime, now.Unix())
	}

	limited, _ := s.ListChats(1)
	if len(limited) != 1 {
		t.Fatalf("limit ignored: got %d chats", len(limited))
	}
}

func TestListMessagesOldestFirstWithIDs(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()
	chat := "a@s.whatsapp.net"
	s.StoreChat(chat, "A", now)
	storeText(t, s, "m1", chat, "first", now.Add(-2*time.Minute), false)
	storeText(t, s, "m2", chat, "second", now.Add(-time.Minute), true)
	storeText(t, s, "within-window", chat, "within two days", now.Add(-24*time.Hour), false)
	storeText(t, s, "old", chat, "too old", now.Add(-3*24*time.Hour), false)
	s.SetMessageExtras("m2", chat, quoteInfo{Text: "first"}, "me@s.whatsapp.net", "")

	msgs, err := s.ListMessages(chat, 50)
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if len(msgs) != 3 {
		t.Fatalf("want 3 messages inside the 2d window, got %d", len(msgs))
	}
	if msgs[0].ID != "within-window" || msgs[1].ID != "m1" || msgs[2].ID != "m2" {
		t.Fatalf("not oldest-first: %s, %s, %s", msgs[0].ID, msgs[1].ID, msgs[2].ID)
	}
	if msgs[2].QuotedText != "first" || !msgs[2].IsFromMe {
		t.Fatalf("extras missing: %+v", msgs[2])
	}
}

func TestListMessagesUsesConfiguredRetentionWindow(t *testing.T) {
	t.Setenv(messageRetentionEnv, "24h")
	s := newTestStore(t)
	now := time.Now()
	chat := "a@s.whatsapp.net"
	s.StoreChat(chat, "A", now)
	storeText(t, s, "recent", chat, "recent", now.Add(-12*time.Hour), false)
	storeText(t, s, "outside-window", chat, "outside", now.Add(-36*time.Hour), false)

	msgs, err := s.ListMessages(chat, 50)
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if len(msgs) != 1 || msgs[0].ID != "recent" {
		t.Fatalf("configured 24h window returned %+v, want only recent message", msgs)
	}
}

func TestMessageRetentionWindowDefaultsTo48Hours(t *testing.T) {
	t.Setenv(messageRetentionEnv, "")
	window, err := configuredMessageRetentionWindow()
	if err != nil {
		t.Fatalf("configuredMessageRetentionWindow: %v", err)
	}
	if window != 48*time.Hour {
		t.Fatalf("default retention window = %s, want 48h", window)
	}
}

func TestInvalidMessageRetentionWindow(t *testing.T) {
	for _, value := range []string{"not-a-duration", "0s", "-1h"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv(messageRetentionEnv, value)
			if _, err := configuredMessageRetentionWindow(); err == nil {
				t.Fatalf("accepted invalid retention duration %q", value)
			}
		})
	}
}

func TestListUpdatesCursor(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()
	chat := "a@s.whatsapp.net"
	s.StoreChat(chat, "Alice", now)
	storeText(t, s, "m1", chat, "before", now, false)

	cursor, updates, err := s.ListUpdates(-1, 100)
	if err != nil || len(updates) != 0 || cursor == 0 {
		t.Fatalf("initial cursor: cursor=%d updates=%d err=%v", cursor, len(updates), err)
	}

	storeText(t, s, "m2", chat, "after", now.Add(time.Second), false)
	next, updates, err := s.ListUpdates(cursor, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(updates) != 1 || updates[0].ID != "m2" || updates[0].ChatName != "Alice" || updates[0].ChatJID != chat {
		t.Fatalf("unexpected updates: %+v", updates)
	}
	if next <= cursor {
		t.Fatalf("cursor did not advance: %d -> %d", cursor, next)
	}

	_, updates, _ = s.ListUpdates(next, 100)
	if len(updates) != 0 {
		t.Fatalf("expected no updates after the latest cursor, got %d", len(updates))
	}
}

func TestExtractQuote(t *testing.T) {
	msg := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text: proto.String("reply"),
			ContextInfo: &waProto.ContextInfo{
				StanzaID:      proto.String("abc"),
				Participant:   proto.String("208555:12@lid"),
				QuotedMessage: &waProto.Message{Conversation: proto.String("the   original\nmessage")},
			},
		},
	}
	want := quoteInfo{Text: "the original message", ID: "abc", SenderJID: "208555@lid"}
	if got := extractQuote(msg); got != want {
		t.Fatalf("extractQuote = %+v, want %+v", got, want)
	}
	if got := extractQuote(&waProto.Message{Conversation: proto.String("plain")}); got != (quoteInfo{}) {
		t.Fatalf("plain message should have no quote, got %+v", got)
	}
	image := &waProto.Message{ImageMessage: &waProto.ImageMessage{ContextInfo: &waProto.ContextInfo{
		StanzaID:      proto.String("img"),
		QuotedMessage: &waProto.Message{DocumentMessage: &waProto.DocumentMessage{FileName: proto.String("a.pdf")}},
	}}}
	if got := extractQuote(image); got.Text != "[document]" || got.ID != "img" || got.SenderJID != "" {
		t.Fatalf("a media reply's quote = %+v", got)
	}
}

func TestAttachContextConvertsConversation(t *testing.T) {
	msg := &waProto.Message{Conversation: proto.String("hi")}
	ci := &waProto.ContextInfo{StanzaID: proto.String("abc")}
	attachContext(msg, ci)
	if msg.Conversation != nil || msg.GetExtendedTextMessage().GetText() != "hi" ||
		msg.GetExtendedTextMessage().GetContextInfo().GetStanzaID() != "abc" {
		t.Fatalf("attachContext did not build an extended text reply: %+v", msg)
	}
}

func TestSnippet(t *testing.T) {
	if got := snippet("a  b\n c", 10); got != "a b c" {
		t.Fatalf("snippet collapse = %q", got)
	}
	if got := snippet("abcdefghij", 5); got != "abcd…" {
		t.Fatalf("snippet truncate = %q", got)
	}
}
