package main

import (
	"context"
	"strings"
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

// fakeSelf is a contact source that also knows who you are.
type fakeSelf struct {
	*fakeContacts
	own []types.JID
}

func (f fakeSelf) OwnJIDs() []types.JID { return f.own }

var (
	pnMe  = types.NewJID("15550100999", types.DefaultUserServer)
	lidMe = types.NewJID("208000000000999", types.HiddenUserServer)
)

func TestIsSelfUnderEitherJID(t *testing.T) {
	r := newNameResolver(fakeSelf{newFakeContacts(), []types.JID{pnMe, lidMe}})
	for _, jid := range []types.JID{pnMe, lidMe, types.NewADJID(pnMe.User, 0, 7)} {
		if !r.IsSelf(jid) {
			t.Errorf("IsSelf(%s) = false", jid)
		}
	}
	if r.IsSelf(pnPriya) || r.IsSelf(types.EmptyJID) {
		t.Error("someone else is not you")
	}
	if newNameResolver(newFakeContacts()).IsSelf(pnMe) {
		t.Error("a source that doesn't know you never says it is you")
	}
	var none *NameResolver
	if none.IsSelf(pnMe) {
		t.Error("a nil resolver knows nobody")
	}
}

func mentionText(ci *waProto.ContextInfo) *waProto.Message {
	return &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{Text: proto.String("hi"), ContextInfo: ci}}
}

func TestMentionsOfYouUnderEitherJID(t *testing.T) {
	resolver := newNameResolver(fakeSelf{newFakeContacts(), []types.JID{pnMe, lidMe}})
	for _, jid := range []string{pnMe.String(), lidMe.String(), types.NewADJID(pnMe.User, 0, 7).String()} {
		got := extractMentions(mentionText(&waProto.ContextInfo{MentionedJID: []string{jid}}), resolver)
		if !got.Me || len(got.JIDs) != 1 || strings.Contains(got.JIDs[0], ":") {
			t.Errorf("extractMentions(%s) = %+v, want you, as a non-AD JID", jid, got)
		}
	}
	other := extractMentions(mentionText(&waProto.ContextInfo{MentionedJID: []string{lidPriya.String()}}), resolver)
	if other.Me || len(other.JIDs) != 1 || other.JIDs[0] != lidPriya.String() {
		t.Errorf("mention of another participant = %+v", other)
	}
	if got := extractMentions(&waProto.Message{Conversation: proto.String("plain")}, resolver); got.Me || got.JIDs != nil {
		t.Errorf("plain message = %+v", got)
	}
	if extractMentions(nil, resolver).Me || extractMentions(mentionText(nil), nil).Me {
		t.Error("missing message or resolver counted as a mention")
	}
}

// "@all" names nobody: WhatsApp counts it in nonJIDMentions, and it is for you too.
func TestMentionOfEveryoneIsForYou(t *testing.T) {
	resolver := newNameResolver(fakeSelf{newFakeContacts(), []types.JID{pnMe, lidMe}})
	got := extractMentions(mentionText(&waProto.ContextInfo{NonJIDMentions: proto.Uint32(1)}), resolver)
	if !got.Me || len(got.JIDs) != 0 {
		t.Errorf("@all = %+v, want a mention of you naming nobody", got)
	}
}

func TestMentionNumbersBecomeNames(t *testing.T) {
	s := newTestStore(t)
	f := newFakeContacts()
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman"}
	s.names = newNameResolver(fakeSelf{f, []types.JID{pnMe, lidMe}})
	ctx := context.Background()
	jids := strings.Join([]string{pnPriya.String(), lidMe.String()}, " ")

	got := s.nameMentions(ctx, "@15550100101 and @208000000000999: lunch? cc @155501001019", jids)
	if want := "@Priya Raman and @You: lunch? cc @155501001019"; got != want {
		t.Errorf("nameMentions = %q, want %q", got, want)
	}
	if got := s.nameMentions(ctx, "@15550100101 hi", ""); got != "@15550100101 hi" {
		t.Errorf("a message with no stored mentions changed: %q", got)
	}
	for text, want := range map[string]bool{
		"@208000000000999": true, "hey @208000000000999!": true,
		"@2080000000009991": false, "208000000000999": false, "": false,
	} {
		if got := hasMentionOf(text, lidMe.User); got != want {
			t.Errorf("hasMentionOf(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestQuotedRepliesNameTheirAuthor(t *testing.T) {
	s := newTestStore(t)
	f := newFakeContacts()
	f.link(lidPriya, pnPriya)
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman"}
	s.names = newNameResolver(fakeSelf{f, []types.JID{pnMe, lidMe}})

	now := time.Now()
	chat := grp.String()
	s.StoreChat(chat, "Platform Team", now)
	at := func(i int) time.Time { return now.Add(time.Duration(i-40) * time.Minute) }

	type row struct {
		id, text  string
		fromMe    bool
		senderJID string
		push      string
		quote     quoteInfo
	}
	rows := []row{
		// The quoted messages, as this bridge stored them
		{id: "q-priya", text: "Can we move the standup to 10?", senderJID: lidPriya.String()},
		{id: "q-mine", text: "Port 0 and read the address back?", fromMe: true, senderJID: pnMe.String()},
		{id: "q-sam", text: "New number, save this one", senderJID: lidSam.String(), push: "Sam"},
		// Replies that name the author (ContextInfo.Participant)
		{id: "r-lid", text: "Sounds good", senderJID: lidSam.String(),
			quote: quoteInfo{Text: "Can we move the standup to 10?", ID: "q-priya", SenderJID: lidPriya.String()}},
		{id: "r-me-lid", text: "On it", senderJID: lidPriya.String(),
			quote: quoteInfo{Text: "Port 0 and read the address back?", ID: "q-mine", SenderJID: lidMe.String()}},
		{id: "r-me-pn", text: "Done", senderJID: lidPriya.String(),
			quote: quoteInfo{Text: "something older", ID: "gone", SenderJID: pnMe.String()}},
		{id: "r-unknown", text: "Who's this?", senderJID: lidPriya.String(),
			quote: quoteInfo{Text: "hello", ID: "gone-2", SenderJID: "208777777777777@lid"}},
		// Replies that don't: the stored quoted message tells
		{id: "r-stored", text: "Yes", senderJID: lidSam.String(),
			quote: quoteInfo{Text: "Can we move the standup to 10?", ID: "q-priya"}},
		{id: "r-stored-mine", text: "Agreed", senderJID: lidPriya.String(),
			quote: quoteInfo{Text: "Port 0 and read the address back?", ID: "q-mine"}},
		{id: "r-stored-push", text: "Saved", senderJID: lidPriya.String(),
			quote: quoteInfo{Text: "New number, save this one", ID: "q-sam"}},
		// An older bridge stored only the text; a plain message has no quote
		{id: "r-old", text: "ok", senderJID: lidPriya.String(), quote: quoteInfo{Text: "an old quote"}},
		{id: "plain", text: "no quote here", senderJID: lidPriya.String()},
	}
	for i, r := range rows {
		storeText(t, s, r.id, chat, r.text, at(i), r.fromMe)
		if err := s.SetMessageExtras(r.id, chat, r.quote, r.senderJID, r.push); err != nil {
			t.Fatal(err)
		}
	}

	type want struct {
		name, jid string
		fromMe    bool
	}
	wants := map[string]want{
		"r-lid":         {name: "Priya Raman", jid: lidPriya.String()},
		"r-me-lid":      {fromMe: true},
		"r-me-pn":       {fromMe: true},
		"r-unknown":     {name: unknownContact, jid: "208777777777777@lid"},
		"r-stored":      {name: "Priya Raman", jid: lidPriya.String()},
		"r-stored-mine": {fromMe: true},
		"r-stored-push": {name: "Sam", jid: lidSam.String()},
		"r-old":         {},
		"plain":         {},
		"q-priya":       {},
	}
	check := func(api string, m MessageInfo) {
		t.Helper()
		w, ok := wants[m.ID]
		if !ok {
			return
		}
		got := want{name: m.QuotedSenderName, jid: m.QuotedSenderJID, fromMe: m.QuotedFromMe}
		if got != w {
			t.Errorf("%s %s: quoted author = %+v, want %+v", api, m.ID, got, w)
		}
		if strings.Contains(m.QuotedSenderName, "208") {
			t.Errorf("%s %s: a LID is shown as a number: %q", api, m.ID, m.QuotedSenderName)
		}
	}

	msgs, err := s.ListMessages(chat, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != len(rows) {
		t.Fatalf("ListMessages returned %d messages, want %d (the quote join must not add or drop rows)", len(msgs), len(rows))
	}
	for _, m := range msgs {
		check("messages", m)
	}

	_, updates, err := s.ListUpdates(0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(updates) != len(rows) {
		t.Fatalf("ListUpdates returned %d messages, want %d", len(updates), len(rows))
	}
	for _, u := range updates {
		check("updates", u.MessageInfo)
	}
}

func TestQuotesAreKeptPerChat(t *testing.T) {
	// Message IDs are only unique within a chat: the quoted message is looked up
	// in the reply's own chat.
	s := newTestStore(t)
	s.names = newNameResolver(fakeSelf{newFakeContacts(), []types.JID{pnMe}})
	now := time.Now()
	a, b := "15550100101@s.whatsapp.net", "15550100102@s.whatsapp.net"
	s.StoreChat(a, "A", now)
	s.StoreChat(b, "B", now)
	storeText(t, s, "same-id", a, "mine, in A", now.Add(-3*time.Minute), true)
	storeText(t, s, "same-id", b, "theirs, in B", now.Add(-2*time.Minute), false)
	s.SetMessageExtras("same-id", b, quoteInfo{}, b, "Bea")
	storeText(t, s, "reply", b, "replying in B", now.Add(-time.Minute), true)
	s.SetMessageExtras("reply", b, quoteInfo{Text: "theirs, in B", ID: "same-id"}, pnMe.String(), "")

	msgs, err := s.ListMessages(b, 50)
	if err != nil {
		t.Fatal(err)
	}
	last := msgs[len(msgs)-1]
	if last.QuotedFromMe || last.QuotedSenderName != "Bea" {
		t.Fatalf("quote in B = from me %v, name %q; want Bea's message in B, not mine in A", last.QuotedFromMe, last.QuotedSenderName)
	}
}
