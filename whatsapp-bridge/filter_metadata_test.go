package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// fakeJoined lists your groups, counting the requests.
type fakeJoined struct {
	mu     sync.Mutex
	groups []*types.GroupInfo
	err    error
	asked  int
}

func (f *fakeJoined) GetJoinedGroups(context.Context) ([]*types.GroupInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked++
	return f.groups, f.err
}

func (f *fakeJoined) requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked
}

func waitForCommunityLookup(t *testing.T, s *MessageStore) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.communities.mu.Lock()
		running := s.communities.running
		s.communities.mu.Unlock()
		if !running {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the community lookup did not finish")
}

func chatsNamed(t *testing.T, s *MessageStore) map[string]ChatInfo {
	t.Helper()
	chats, err := s.ListChats(0)
	if err != nil {
		t.Fatal(err)
	}
	byJID := map[string]ChatInfo{}
	for _, c := range chats {
		byJID[c.JID] = c
	}
	return byJID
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

// One request for all your groups classifies every group in the chat list; a
// group you are no longer in is an ordinary group, and nothing is asked again.
func TestCommunitiesAreAskedAboutOnceForAllGroups(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()
	announcements := types.NewJID("120363000000000071", types.GroupServer)
	community := types.NewJID("120363000000000070", types.GroupServer)
	left := types.NewJID("120363000000000072", types.GroupServer)
	joined := &fakeJoined{groups: []*types.GroupInfo{
		{JID: grp},
		{JID: community, GroupParent: types.GroupParent{IsParent: true}},
		{JID: announcements, GroupLinkedParent: types.GroupLinkedParent{LinkedParentJID: community}},
	}}
	s.joined = joined
	for _, jid := range []types.JID{grp, community, announcements, left, pnPriya} {
		if err := s.StoreChat(jid.String(), "", now); err != nil {
			t.Fatal(err)
		}
	}

	chatsNamed(t, s)
	waitForCommunityLookup(t, s)
	got := chatsNamed(t, s)
	for jid, want := range map[types.JID]bool{grp: false, community: true, announcements: true, left: false, pnPriya: false} {
		if got[jid.String()].IsCommunity != want {
			t.Errorf("%s IsCommunity = %v, want %v", jid, got[jid.String()].IsCommunity, want)
		}
	}
	// A minute on, every group is classified, the one you left too: nothing to ask
	s.communities.mu.Lock()
	s.communities.askedAt = time.Now().Add(-communityAskEvery)
	s.communities.mu.Unlock()
	chatsNamed(t, s)
	waitForCommunityLookup(t, s)
	if n := joined.requests(); n != 1 {
		t.Errorf("asked for your groups %d times, want once", n)
	}
}

// A failed request is not repeated on every chat list, only after a minute.
func TestCommunityLookupIsRetriedAfterAnError(t *testing.T) {
	s := newTestStore(t)
	joined := &fakeJoined{err: errors.New("offline")}
	s.joined = joined
	if err := s.StoreChat(grp.String(), "Group", time.Now()); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		chatsNamed(t, s)
		waitForCommunityLookup(t, s)
	}
	if n := joined.requests(); n != 1 {
		t.Fatalf("asked %d times within a minute of an error, want once", n)
	}

	joined.mu.Lock()
	joined.err = nil
	joined.groups = []*types.GroupInfo{{JID: grp, GroupLinkedParent: types.GroupLinkedParent{
		LinkedParentJID: types.NewJID("120363000000000070", types.GroupServer)}}}
	joined.mu.Unlock()
	s.communities.mu.Lock()
	s.communities.askedAt = time.Now().Add(-communityAskEvery)
	s.communities.mu.Unlock()

	chatsNamed(t, s)
	waitForCommunityLookup(t, s)
	if !chatsNamed(t, s)[grp.String()].IsCommunity {
		t.Fatal("the group was not classified once the retry succeeded")
	}
}

func TestArchivedChatsFollowThePhone(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	settings := newFakeSettings()
	settings.link(lidPriya, pnPriya)
	settings.chats[lidPriya] = types.LocalChatSettings{Archived: true}
	settings.chats[grp] = types.LocalChatSettings{Archived: true, MutedUntil: time.Now().Add(time.Hour)}
	s.settings = settings
	if !s.isArchived(ctx, pnPriya.String()) {
		t.Fatal("archived state stored under the alternate LID was not found")
	}

	now := time.Now()
	other := types.NewJID("15550100102", types.DefaultUserServer)
	for _, jid := range []types.JID{pnPriya, grp, other} {
		if err := s.StoreChat(jid.String(), "", now); err != nil {
			t.Fatal(err)
		}
	}
	got := chatsNamed(t, s)
	if !got[pnPriya.String()].IsArchived || !got[grp.String()].IsArchived || got[other.String()].IsArchived {
		t.Fatalf("archived = %v %v %v, want true true false",
			got[pnPriya.String()].IsArchived, got[grp.String()].IsArchived, got[other.String()].IsArchived)
	}
	if !got[grp.String()].Muted {
		t.Error("an archived chat lost its mute")
	}
}
