package main

import (
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

// groupMessage is a message in the test group, as whatsmeow delivers it.
func groupMessage(id string, sender types.JID, fromMe bool, msg *waProto.Message, at time.Time) *events.Message {
	return &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: grp, Sender: sender, IsGroup: true, IsFromMe: fromMe},
			ID:            id, PushName: "Priya", Timestamp: at,
		},
		Message: msg,
	}
}

func textWith(body string, ci *waProto.ContextInfo) *waProto.Message {
	return &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{Text: proto.String(body), ContextInfo: ci}}
}

// quoting is the ContextInfo of a reply to the stored message id.
func quoting(id, text string, author types.JID) *waProto.ContextInfo {
	ci := &waProto.ContextInfo{StanzaID: proto.String(id), QuotedMessage: &waProto.Message{Conversation: proto.String(text)}}
	if !author.IsEmpty() {
		ci.Participant = proto.String(author.String())
	}
	return ci
}

func mentionsByID(t *testing.T, s *MessageStore) map[string]MentionInfo {
	t.Helper()
	mentions, err := s.ListMentions(500)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]MentionInfo{}
	for _, m := range mentions {
		byID[m.ID] = m
	}
	return byID
}

// Like the @ WhatsApp puts on a group: a message is for you when it @mentions
// you or everyone, or replies to one of your messages.
func TestMentionsListHasMentionsOfYouAndRepliesToYou(t *testing.T) {
	s := newTestStore(t)
	f := newFakeContacts()
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman"}
	f.contacts[lidPriya] = types.ContactInfo{PushName: "Priya"}
	f.alt[lidPriya], f.alt[pnPriya] = pnPriya, lidPriya
	s.names = newNameResolver(fakeSelf{f, []types.JID{pnMe, lidMe}})
	lidSam := types.NewJID("208000000000555", types.HiddenUserServer)
	now := time.Now()
	at := func(minutesAgo int) time.Time { return now.Add(-time.Duration(minutesAgo) * time.Minute) }
	for _, evt := range []*events.Message{
		groupMessage("MINE", lidMe, true, &waProto.Message{Conversation: proto.String("Who has the keys?")}, at(10)),
		groupMessage("BY-LID", lidPriya, false, textWith("@208000000000999 can you check?",
			&waProto.ContextInfo{MentionedJID: []string{lidMe.String()}}), at(9)),
		groupMessage("BY-PHONE", lidPriya, false, textWith("@15550100999 too",
			&waProto.ContextInfo{MentionedJID: []string{types.NewADJID(pnMe.User, 0, 4).String()}}), at(8)),
		groupMessage("EVERYONE", lidPriya, false, textWith("@all standup in 5",
			&waProto.ContextInfo{NonJIDMentions: proto.Uint32(1)}), at(7)),
		groupMessage("REPLY", lidPriya, false, textWith("I do", quoting("MINE", "Who has the keys?", lidMe)), at(6)),
		groupMessage("REPLY-NO-AUTHOR", lidPriya, false, textWith("Me too", quoting("MINE", "Who has the keys?", types.EmptyJID)), at(5)),
		groupMessage("REPLY-TO-UNSTORED", lidPriya, false, textWith("Still true", quoting("GONE", "An old message", pnMe)), at(5)),
		groupMessage("OTHERS", lidSam, false, textWith("@15550100101 over to you",
			&waProto.ContextInfo{MentionedJID: []string{pnPriya.String()}}), at(4)),
		groupMessage("REPLY-TO-OTHERS", lidPriya, false, textWith("ok", quoting("OTHERS", "over to you", lidSam)), at(3)),
		groupMessage("MINE-MENTIONING", lidMe, true, textWith("@15550100101 thanks",
			&waProto.ContextInfo{MentionedJID: []string{pnPriya.String()}}), at(2)),
	} {
		handleMessage(nil, s, evt, waLog.Noop)
	}

	// Stored by a bridge that didn't record mentions yet, and one too old to show
	storeText(t, s, "OLD", grp.String(), "@15550100999 are you there?", at(20), false)
	storeText(t, s, "STALE", grp.String(), "@15550100999 last month", now.Add(-s.retentionWindow-time.Hour), false)
	if err := s.SetMessageMentions("STALE", grp.String(), mentionInfo{Me: true}); err != nil {
		t.Fatal(err)
	}
	// A direct message is never in the list
	if err := s.StoreChat(pnPriya.String(), "Priya", at(1)); err != nil {
		t.Fatal(err)
	}
	storeText(t, s, "DM", pnPriya.String(), "@15550100999 hi", at(1), false)

	got := mentionsByID(t, s)
	for _, id := range []string{"BY-LID", "BY-PHONE", "EVERYONE", "OLD"} {
		if m, ok := got[id]; !ok || !m.MentionedMe || m.ChatJID != grp.String() {
			t.Errorf("%s = %+v (listed %v), want a mention of you", id, m, ok)
		}
	}
	for _, id := range []string{"REPLY", "REPLY-NO-AUTHOR", "REPLY-TO-UNSTORED"} {
		if m, ok := got[id]; !ok || m.MentionedMe || !m.QuotedFromMe {
			t.Errorf("%s = %+v (listed %v), want a reply to you", id, m, ok)
		}
	}
	for _, id := range []string{"MINE", "OTHERS", "MINE-MENTIONING", "STALE", "DM"} {
		if _, ok := got[id]; ok {
			t.Errorf("%s is listed; it is not for you", id)
		}
	}
	if len(got) != 7 {
		t.Errorf("ListMentions has %d messages, want 7", len(got))
	}
	if text := got["BY-LID"].Text; text != "@You can you check?" {
		t.Errorf("mention of you reads %q", text)
	}
	if text := got["OLD"].Text; text != "@You are you there?" {
		t.Errorf("old mention of you reads %q", text)
	}
	if name := got["REPLY"].SenderName; name != "Priya Raman" {
		t.Errorf("reply's author = %q", name)
	}
}

// The number WhatsApp writes for a mention reads as the person's name everywhere.
func TestMentionsAreNamedInMessagesUpdatesAndPreviews(t *testing.T) {
	s := newTestStore(t)
	f := newFakeContacts()
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman"}
	s.names = newNameResolver(fakeSelf{f, []types.JID{pnMe, lidMe}})
	handleMessage(nil, s, groupMessage("M1", lidMe, true, textWith("@15550100101 over to you",
		&waProto.ContextInfo{MentionedJID: []string{pnPriya.String()}}), time.Now()), waLog.Noop)

	const want = "@Priya Raman over to you"
	messages, err := s.ListMessages(grp.String(), 10)
	if err != nil || len(messages) != 1 || messages[0].Text != want {
		t.Errorf("ListMessages = %+v, %v; want %q", messages, err, want)
	}
	_, updates, err := s.ListUpdates(0, 10)
	if err != nil || len(updates) != 1 || updates[0].Text != want {
		t.Errorf("ListUpdates = %+v, %v; want %q", updates, err, want)
	}
	chats, err := s.ListChats(0)
	if err != nil || len(chats) != 1 || chats[0].LastMsg != want {
		t.Errorf("ListChats = %+v, %v; want preview %q", chats, err, want)
	}
}

// A disappearing chat wraps every message; history sync used to drop them all.
func TestHistorySyncKeepsMentionsInDisappearingChats(t *testing.T) {
	s := newTestStore(t)
	s.names = newNameResolver(fakeSelf{newFakeContacts(), []types.JID{pnMe, lidMe}})
	wrapped := &waProto.Message{EphemeralMessage: &waProto.FutureProofMessage{Message: textWith(
		"@208000000000999 can you review?", &waProto.ContextInfo{MentionedJID: []string{lidMe.String()}})}}
	sync := &events.HistorySync{Data: &waProto.HistorySync{Conversations: []*waProto.Conversation{{
		ID: proto.String(grp.String()),
		Messages: []*waProto.HistorySyncMsg{{Message: &waProto.WebMessageInfo{
			Key: &waProto.MessageKey{RemoteJID: proto.String(grp.String()), FromMe: proto.Bool(false),
				ID: proto.String("SYNCED"), Participant: proto.String(lidPriya.String())},
			Message:          wrapped,
			MessageTimestamp: proto.Uint64(uint64(time.Now().Add(-time.Minute).Unix())),
		}}},
	}}}}
	handleHistorySync(nil, s, sync, waLog.Noop)

	got := mentionsByID(t, s)
	if m, ok := got["SYNCED"]; !ok || !m.MentionedMe || m.Text != "@You can you review?" {
		t.Fatalf("synced mention = %+v (listed %v)", m, ok)
	}
}
