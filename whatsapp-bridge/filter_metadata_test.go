package main

import (
	"context"
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
)

type communityGroups map[types.JID]*types.GroupInfo

func (g communityGroups) GetGroupInfo(_ context.Context, jid types.JID) (*types.GroupInfo, error) {
	return g[jid], nil
}

func TestGroupIsCommunity(t *testing.T) {
	parent := &types.GroupInfo{GroupParent: types.GroupParent{IsParent: true}}
	child := &types.GroupInfo{GroupLinkedParent: types.GroupLinkedParent{
		LinkedParentJID: types.NewJID("community", types.GroupServer),
	}}
	ordinary := &types.GroupInfo{}
	if !groupIsCommunity(parent) || !groupIsCommunity(child) || groupIsCommunity(ordinary) || groupIsCommunity(nil) {
		t.Fatal("community detection did not distinguish parent, linked, ordinary, and missing group info")
	}
}

func TestMentionsAnyJIDMatchesPhoneAndLID(t *testing.T) {
	own := []types.JID{pnPriya, lidPriya}
	for _, mention := range []types.JID{pnPriya, lidPriya} {
		msg := &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{
			ContextInfo: &waProto.ContextInfo{MentionedJID: []string{mention.String()}},
		}}
		if !mentionsAnyJID(msg, own) {
			t.Errorf("mention of own identity %s was not found", mention)
		}
	}
	other := &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{
		ContextInfo: &waProto.ContextInfo{MentionedJID: []string{grp.String()}},
	}}
	if mentionsAnyJID(other, own) {
		t.Fatal("unrelated JID was reported as a mention")
	}
}

func TestListChatsReportsCommunityMetadata(t *testing.T) {
	s := newTestStore(t)
	s.groups = communityGroups{
		grp: {GroupLinkedParent: types.GroupLinkedParent{LinkedParentJID: types.NewJID("parent", types.GroupServer)}},
	}
	now := time.Now()
	if err := s.StoreChat(grp.String(), "Group", now); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		chats, err := s.ListChats(0)
		if err != nil {
			t.Fatal(err)
		}
		if len(chats) == 1 && chats[0].IsCommunity {
			return
		}
		time.Sleep(time.Millisecond * 10)
	}
	t.Fatal("community metadata was not reflected in the chat list")
}

func TestArchivedChatsAndUnreadMentions(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	settings := newFakeSettings()
	settings.link(lidPriya, pnPriya)
	settings.chats[lidPriya] = types.LocalChatSettings{Archived: true}
	s.settings = settings
	if !s.isArchived(ctx, pnPriya.String()) {
		t.Fatal("archived state stored under the alternate LID was not found")
	}

	now := time.Now()
	if err := s.StoreChat(pnPriya.String(), "Priya", now); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUnread(pnPriya.String(), 1); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMentioned(pnPriya.String(), true); err != nil {
		t.Fatal(err)
	}
	chats, err := s.ListChats(0)
	if err != nil || len(chats) != 1 {
		t.Fatalf("ListChats = %v, %v", chats, err)
	}
	if !chats[0].IsArchived || !chats[0].IsMention {
		t.Fatalf("chat filter metadata = %+v", chats[0])
	}

	if err := s.SetUnread(pnPriya.String(), 0); err != nil {
		t.Fatal(err)
	}
	chats, err = s.ListChats(0)
	if err != nil || len(chats) != 1 {
		t.Fatalf("ListChats after read = %v, %v", chats, err)
	}
	if chats[0].IsMention {
		t.Fatal("reading the chat did not clear the mention marker")
	}
}
