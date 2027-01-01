package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

var (
	pnSam   = types.NewJID("15550100202", types.DefaultUserServer)
	pnAisha = types.NewJID("15550100303", types.DefaultUserServer)
)

func TestApplyMentions(t *testing.T) {
	priya := MentionRef{JID: pnPriya.String(), Name: "Priya Raman"}
	for _, tc := range []struct {
		name      string
		text      string
		refs      []MentionRef
		want      string
		mentioned []string
	}{
		{"one mention", "Hi @Priya Raman!", []MentionRef{priya},
			"Hi @15550100101!", []string{pnPriya.String()}},
		{"a LID mention uses the LID", "@Sam can you look?", []MentionRef{{JID: lidSam.String(), Name: "Sam"}},
			"@208999999999999 can you look?", []string{lidSam.String()}},
		{"no mentions leaves the text alone", "Hi @Priya Raman", nil, "Hi @Priya Raman", nil},
		{"a name followed by a letter or digit is someone else", "@Samuel and @Sam2 and @Sam_",
			[]MentionRef{{JID: pnSam.String(), Name: "Sam"}}, "@Samuel and @Sam2 and @15550100202_", []string{pnSam.String()}},
		{"punctuation ends a name", "@Priya Raman's turn, @Priya Raman.", []MentionRef{priya},
			"@15550100101's turn, @15550100101.", []string{pnPriya.String()}},
		{"longer names go first", "@Sam and @Sam Okafor",
			[]MentionRef{{JID: pnSam.String(), Name: "Sam"}, {JID: pnAisha.String(), Name: "Sam Okafor"}},
			"@15550100202 and @15550100303", []string{pnSam.String(), pnAisha.String()}},
		{"a number written for one mention isn't read as another's name", "@Bob hi @11",
			[]MentionRef{{JID: "11@s.whatsapp.net", Name: "Bob"}, {JID: "999@s.whatsapp.net", Name: "11"}},
			"@11 hi @999", []string{"11@s.whatsapp.net", "999@s.whatsapp.net"}},
		{"a combining mark continues the name", "@Jose\u0301 and @Jose", []MentionRef{{JID: pnSam.String(), Name: "Jose"}},
			"@Jose\u0301 and @15550100202", []string{pnSam.String()}},
		{"each JID once", "@Priya Raman @Priya Raman @Priya",
			[]MentionRef{priya, priya, {JID: pnPriya.String(), Name: "Priya"}},
			"@15550100101 @15550100101 @15550100101", []string{pnPriya.String()}},
		{"a name not in the text mentions nobody", "Hi all", []MentionRef{priya}, "Hi all", nil},
		{"a device JID mentions the user", "@Priya Raman",
			[]MentionRef{{JID: types.NewADJID(pnPriya.User, 0, 7).String(), Name: "Priya Raman"}},
			"@15550100101", []string{pnPriya.String()}},
		{"only users can be mentioned", "@Team @Status @Nobody @Bad @Blank",
			[]MentionRef{
				{JID: grp.String(), Name: "Team"},
				{JID: types.StatusBroadcastJID.String(), Name: "Status"},
				{JID: "@s.whatsapp.net", Name: "Nobody"},
				{JID: "not a jid@@", Name: "Bad"},
				{JID: pnPriya.String(), Name: "  "},
			},
			"@Team @Status @Nobody @Bad @Blank", nil},
		{"names are trimmed", "Hi @Priya Raman", []MentionRef{{JID: " " + pnPriya.String() + " ", Name: " Priya Raman "}},
			"Hi @15550100101", []string{pnPriya.String()}},
		{"names with emoji", "@priya 🌸 hi", []MentionRef{{JID: lidPriya.String(), Name: "priya 🌸"}},
			"@208123456789012 hi", []string{lidPriya.String()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, mentioned := applyMentions(tc.text, tc.refs)
			if got != tc.want {
				t.Errorf("text = %q, want %q", got, tc.want)
			}
			if !reflect.DeepEqual(mentioned, tc.mentioned) {
				t.Errorf("mentioned = %v, want %v", mentioned, tc.mentioned)
			}
		})
	}
}

func TestHasAllMention(t *testing.T) {
	for text, want := range map[string]bool{
		"@all": true, "Hi @all!": true, "@all and @all": true,
		"@alligator": false, "@all2": false, "all": false,
	} {
		if got := hasAllMention(text); got != want {
			t.Errorf("hasAllMention(%q) = %v, want %v", text, got, want)
		}
	}
}

// buildSend builds a message the way sendWhatsAppMessage does: text or a media
// message, then one ContextInfo with the reply's quote (if any) and the mentions.
func buildSend(msg *waProto.Message, reply *waProto.ContextInfo, mentioned []string, mentionAll bool) *waProto.Message {
	attachContext(msg, withMentions(reply, mentioned, mentionAll))
	return msg
}

func TestMentionsTravelInTheMessagesContextInfo(t *testing.T) {
	names := newNameResolver(fakeSelf{newFakeContacts(), []types.JID{pnMe, lidMe}})
	text, mentioned := applyMentions("Hi @Priya Raman", []MentionRef{{JID: pnPriya.String(), Name: "Priya Raman"}})

	t.Run("text", func(t *testing.T) {
		msg := buildSend(&waProto.Message{Conversation: proto.String(text)}, nil, mentioned, false)
		ext := msg.GetExtendedTextMessage()
		if msg.Conversation != nil || ext.GetText() != "Hi @15550100101" {
			t.Fatalf("message = %v, want extended text with the mention's number", msg)
		}
		if got := extractMentions(msg, names).JIDs; !reflect.DeepEqual(got, []string{pnPriya.String()}) {
			t.Errorf("mentions read back = %v", got)
		}
		if ext.GetContextInfo().GetStanzaID() != "" {
			t.Errorf("a mention without a reply quotes something: %v", ext.GetContextInfo())
		}
	})

	t.Run("reply", func(t *testing.T) {
		s := newTestStore(t)
		if err := s.StoreChat(grp.String(), "", time.Now()); err != nil {
			t.Fatal(err)
		}
		storeText(t, s, "Q1", grp.String(), "lunch?", time.Now(), false)
		ci, _, err := replyContextFor(pnMe, s, grp, "Q1")
		if err != nil {
			t.Fatal(err)
		}
		msg := buildSend(&waProto.Message{Conversation: proto.String(text)}, ci, mentioned, false)
		got := msg.GetExtendedTextMessage().GetContextInfo()
		if got.GetStanzaID() != "Q1" || got.GetQuotedMessage().GetConversation() != "lunch?" {
			t.Errorf("the reply's quote was lost: %v", got)
		}
		if !reflect.DeepEqual(got.GetMentionedJID(), []string{pnPriya.String()}) {
			t.Errorf("the mentions were lost: %v", got.GetMentionedJID())
		}
	})

	t.Run("caption", func(t *testing.T) {
		msg := buildSend(&waProto.Message{ImageMessage: &waProto.ImageMessage{Caption: proto.String(text)}}, nil, mentioned, false)
		img := msg.GetImageMessage()
		if img.GetCaption() != "Hi @15550100101" || msg.ExtendedTextMessage != nil {
			t.Fatalf("message = %v, want the image with its caption", msg)
		}
		if !reflect.DeepEqual(img.GetContextInfo().GetMentionedJID(), []string{pnPriya.String()}) {
			t.Errorf("caption mentions = %v", img.GetContextInfo().GetMentionedJID())
		}
	})

	t.Run("no mentions, no reply", func(t *testing.T) {
		msg := buildSend(&waProto.Message{Conversation: proto.String("hi")}, nil, nil, false)
		if msg.GetConversation() != "hi" || msg.ExtendedTextMessage != nil {
			t.Errorf("a plain message changed: %v", msg)
		}
	})

	t.Run("everyone", func(t *testing.T) {
		msg := buildSend(&waProto.Message{Conversation: proto.String("@all")}, nil, nil, true)
		ci := msg.GetExtendedTextMessage().GetContextInfo()
		if ci.GetNonJIDMentions() != 1 || len(ci.GetMentionedJID()) != 0 {
			t.Errorf("@all context = %v, want non-JID mention count 1", ci)
		}
	})
}

func TestSentMentionsReadBackAsNames(t *testing.T) {
	s := newTestStore(t)
	f := newFakeContacts()
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman"}
	s.names = newNameResolver(fakeSelf{f, []types.JID{pnMe, lidMe}})
	ts := time.Now().Add(-time.Minute)

	text, mentioned := applyMentions("Hi @Priya Raman and @Me", []MentionRef{
		{JID: pnPriya.String(), Name: "Priya Raman"}, {JID: lidMe.String(), Name: "Me"},
	})
	if err := s.storeSent(pnMe, grp, "SENT1", ts, text, nil, quoteInfo{}, mentioned); err != nil {
		t.Fatal(err)
	}
	if err := s.storeSent(pnMe, grp, "SENT2", ts.Add(time.Second), "@15550100101 unmentioned", nil, quoteInfo{}, nil); err != nil {
		t.Fatal(err)
	}

	msgs, err := s.ListMessages(grp.String(), 10)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, m := range msgs {
		got[m.ID] = m.Text
	}
	if want := "Hi @Priya Raman and @You"; got["SENT1"] != want {
		t.Errorf("sent mention reads back as %q, want %q", got["SENT1"], want)
	}
	if want := "@15550100101 unmentioned"; got["SENT2"] != want {
		t.Errorf("a message with no mentions reads back as %q, want %q", got["SENT2"], want)
	}

	var stored string
	if err := s.db.QueryRow("SELECT mentioned_jids FROM messages WHERE id = 'SENT1'").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if want := pnPriya.String() + " " + lidMe.String(); stored != want {
		t.Errorf("mentioned_jids = %q, want %q", stored, want)
	}
}

// fakeGroups answers group-info requests with a fixed group or error.
type fakeGroups struct {
	info  *types.GroupInfo
	err   error
	asked []types.JID
}

func (g *fakeGroups) GetGroupInfo(_ context.Context, jid types.JID) (*types.GroupInfo, error) {
	g.asked = append(g.asked, jid)
	return g.info, g.err
}

func getMembers(t *testing.T, g *groupMembers, method, query string) (int, GroupMembersResponse, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	g.handle(rec, httptest.NewRequest(method, groupMembersPath+query, nil))
	var resp GroupMembersResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("%s %s: body %q isn't JSON: %v", method, query, rec.Body.String(), err)
	}
	return rec.Code, resp, rec.Body.String()
}

func TestGroupMembersListsTheGroupWithoutYou(t *testing.T) {
	s := newTestStore(t)
	f := newFakeContacts()
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman"}
	f.link(lidPriya, pnPriya)
	f.contacts[lidSam] = types.ContactInfo{RedactedPhone: "+1∙∙∙∙∙∙∙∙99"}
	f.contacts[pnAisha] = types.ContactInfo{FullName: "aisha Khan"}
	f.contacts[pnSam] = types.ContactInfo{FullName: "Aisha Khan"}
	s.names = newNameResolver(fakeSelf{f, []types.JID{pnMe, lidMe}})

	src := &fakeGroups{info: &types.GroupInfo{JID: grp, Participants: []types.GroupParticipant{
		{JID: lidMe, PhoneNumber: pnMe, LID: lidMe, IsAdmin: true},
		{JID: lidPriya, PhoneNumber: pnPriya, LID: lidPriya},
		{JID: lidPriya, PhoneNumber: pnPriya, LID: lidPriya}, // listed twice
		{JID: lidSam, LID: lidSam},
		{JID: pnSam},
		{JID: types.NewADJID(pnAisha.User, 0, 3)},
		{JID: types.NewJID("123", types.GroupServer)}, // not a person
		{JID: pnMe}, // you, by phone number
	}}}
	g := &groupMembers{src: src, connected: func() bool { return true }, store: s}

	code, resp, _ := getMembers(t, g, http.MethodGet, "?chat_jid="+grp.String())
	if code != http.StatusOK || !resp.Success {
		t.Fatalf("status %d, %+v", code, resp)
	}
	want := []GroupMember{
		{JID: lidSam.String(), Name: "+1∙∙∙∙∙∙∙∙99"},
		{JID: pnSam.String(), Name: "Aisha Khan", Phone: "+15550100202"},
		{JID: pnAisha.String(), Name: "aisha Khan", Phone: "+15550100303"},
		{JID: lidPriya.String(), Name: "Priya Raman", Phone: "+15550100101"},
	}
	if !reflect.DeepEqual(resp.Members, want) {
		t.Errorf("members =\n %+v\nwant\n %+v", resp.Members, want)
	}
	if len(src.asked) != 1 || src.asked[0] != grp {
		t.Errorf("asked WhatsApp about %v, want %v once", src.asked, grp)
	}
}

func TestGroupMembersRefusals(t *testing.T) {
	s := newTestStore(t)
	s.names = newNameResolver(fakeSelf{newFakeContacts(), []types.JID{pnMe}})
	up := func() bool { return true }
	down := func() bool { return false }
	broken := &fakeGroups{err: errors.New("item-not-found")}
	empty := &fakeGroups{}
	noNames := newTestStore(t)

	for _, tc := range []struct {
		name   string
		g      *groupMembers
		method string
		query  string
		code   int
		msg    string
	}{
		{"POST", &groupMembers{src: empty, connected: up, store: s}, http.MethodPost, "?chat_jid=" + grp.String(), http.StatusMethodNotAllowed, "Method not allowed"},
		{"no chat", &groupMembers{src: empty, connected: up, store: s}, http.MethodGet, "", http.StatusBadRequest, "chat_jid is required"},
		{"a DM", &groupMembers{src: empty, connected: up, store: s}, http.MethodGet, "?chat_jid=" + pnPriya.String(), http.StatusBadRequest, "chat_jid must be a group"},
		{"garbage", &groupMembers{src: empty, connected: up, store: s}, http.MethodGet, "?chat_jid=%40%40", http.StatusBadRequest, "chat_jid must be a group"},
		{"no client", newGroupMembers(nil, s), http.MethodGet, "?chat_jid=" + grp.String(), http.StatusServiceUnavailable, "Not connected to WhatsApp"},
		{"offline", &groupMembers{src: empty, connected: down, store: s}, http.MethodGet, "?chat_jid=" + grp.String(), http.StatusServiceUnavailable, "Not connected to WhatsApp"},
		{"no names yet", &groupMembers{src: empty, connected: up, store: noNames}, http.MethodGet, "?chat_jid=" + grp.String(), http.StatusServiceUnavailable, "Not connected to WhatsApp"},
		{"WhatsApp fails", &groupMembers{src: broken, connected: up, store: s}, http.MethodGet, "?chat_jid=" + grp.String(), http.StatusBadGateway, "Couldn't get the group's members: item-not-found"},
		{"WhatsApp answers nothing", &groupMembers{src: empty, connected: up, store: s}, http.MethodGet, "?chat_jid=" + grp.String(), http.StatusBadGateway, "Couldn't get the group's members: WhatsApp didn't answer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, resp, body := getMembers(t, tc.g, tc.method, tc.query)
			if code != tc.code || resp.Success || resp.Message != tc.msg {
				t.Errorf("got %d %+v, want %d %q", code, resp, tc.code, tc.msg)
			}
			if !strings.Contains(body, `"members":[]`) {
				t.Errorf("members should be an empty list, not missing or null: %s", body)
			}
		})
	}
}
