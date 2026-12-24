package main

import (
	"context"
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

var channel = types.NewJID("120363000000000099", types.NewsletterServer)

// slowChannels answers channel-info requests only once released.
type slowChannels struct {
	release chan struct{}
	calls   chan types.JID
	name    string
}

func (c *slowChannels) GetNewsletterInfo(ctx context.Context, jid types.JID) (*types.NewsletterMetadata, error) {
	c.calls <- jid
	select {
	case <-c.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	meta := &types.NewsletterMetadata{ID: jid}
	meta.ThreadMeta.Name.Text = c.name
	return meta, nil
}

func channelPost(id, text string) *events.Message {
	return &events.Message{
		Info: types.MessageInfo{
			// WhatsApp delivers a channel's posts with the channel as both the
			// chat and the sender, and no push name
			MessageSource: types.MessageSource{Chat: channel, Sender: channel},
			ID:            id,
			Timestamp:     time.Now(),
		},
		Message: &waProto.Message{Conversation: proto.String(text)},
	}
}

func chatByJID(t *testing.T, s *MessageStore, jid string) ChatInfo {
	t.Helper()
	chats, err := s.ListChats(0)
	if err != nil {
		t.Fatalf("ListChats: %v", err)
	}
	for _, c := range chats {
		if c.JID == jid {
			return c
		}
	}
	t.Fatalf("chat %s not listed", jid)
	return ChatInfo{}
}

// A channel's ID is a long number: it used to be shown as if it were a phone
// number, as the chat's name and as the author of every post.
func TestAChannelIsNamedAfterItselfNotItsID(t *testing.T) {
	s := newTestStore(t)
	s.names = newNameResolver(newFakeContacts())

	handleMessage(nil, s, channelPost("C1", "This week in Go"), waLog.Noop)
	c := chatByJID(t, s, channel.String())
	if c.Name != unnamedChannel {
		t.Errorf("unnamed channel listed as %q, want %q", c.Name, unnamedChannel)
	}
	if c.Phone != "" || c.IsGroup {
		t.Errorf("channel has phone %q, is_group %v", c.Phone, c.IsGroup)
	}

	setChatTitle(s, channel, "Tech Weekly")
	if got := chatByJID(t, s, channel.String()).Name; got != "Tech Weekly" {
		t.Errorf("channel listed as %q after its name arrived", got)
	}
	msgs, err := s.ListMessages(channel.String(), 10)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("ListMessages = %v, %v", msgs, err)
	}
	if msgs[0].SenderName != "Tech Weekly" {
		t.Errorf("post's author = %q, want the channel", msgs[0].SenderName)
	}

	// Later posts keep the name
	handleMessage(nil, s, channelPost("C2", "Release notes"), waLog.Noop)
	if got := s.storedChatName(channel.String()); got != "Tech Weekly" {
		t.Errorf("stored name = %q after another post", got)
	}
}

func TestAChannelsNameIsFetchedOnceWithoutWaiting(t *testing.T) {
	s := newTestStore(t)
	s.names = newNameResolver(newFakeContacts())
	s.StoreChat(channel.String(), "", time.Now())
	src := &slowChannels{release: make(chan struct{}), calls: make(chan types.JID, 8), name: "Tech Weekly"}

	start := time.Now()
	if got := channelName(s, src, channel, ""); got != "" {
		t.Fatalf("unknown channel = %q, want no name yet", got)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("channelName waited %s for WhatsApp", elapsed)
	}
	select {
	case <-src.calls:
	case <-time.After(2 * time.Second):
		t.Fatal("the channel was never looked up")
	}
	if got := channelName(s, src, channel, ""); got != "" {
		t.Fatalf("second call = %q", got)
	}

	close(src.release)
	deadline := time.Now().Add(2 * time.Second)
	for s.storedChatName(channel.String()) != "Tech Weekly" {
		if time.Now().After(deadline) {
			t.Fatalf("name never stored: %q", s.storedChatName(channel.String()))
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case jid := <-src.calls:
		t.Errorf("looked up %s twice", jid)
	default:
	}

	// Only channels are looked up this way
	for _, jid := range []types.JID{grp, pnPriya, types.StatusBroadcastJID} {
		if got := channelName(s, src, jid, ""); got != "" {
			t.Errorf("channelName(%s) = %q", jid, got)
		}
	}
	if got := groupSubject(s, newSlowGroups("x"), channel, ""); got != "" {
		t.Errorf("groupSubject(channel) = %q", got)
	}
}
