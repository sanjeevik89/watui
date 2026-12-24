package main

import (
	"context"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
)

// fakeSettings stands in for whatsmeow's chat settings and LID stores.
type fakeSettings struct {
	*fakeContacts
	chats map[types.JID]types.LocalChatSettings
}

func newFakeSettings() *fakeSettings {
	return &fakeSettings{fakeContacts: newFakeContacts(), chats: map[types.JID]types.LocalChatSettings{}}
}

func (f *fakeSettings) GetChatSettings(_ context.Context, jid types.JID) (types.LocalChatSettings, error) {
	cs, ok := f.chats[jid]
	cs.Found = ok
	return cs, nil
}

func (f *fakeSettings) mute(jid types.JID, until time.Time) {
	f.chats[jid] = types.LocalChatSettings{MutedUntil: until}
}

func TestMutedUntilFollowsThePhone(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	s := newTestStore(t)
	f := newFakeSettings()
	f.link(lidPriya, pnPriya)
	s.settings = f

	eightHours := now.Add(8 * time.Hour)
	f.mute(grp, eightHours)
	f.mute(lidPriya, store.MutedForever) // muted under the LID, chat stored by number
	f.mute(lidSam, now.Add(-time.Minute))
	other := types.NewJID("120363000000000009", types.GroupServer)
	f.chats[other] = types.LocalChatSettings{Pinned: true} // settings, but no mute

	cases := []struct {
		chat string
		want time.Time
	}{
		{grp.String(), eightHours},
		{pnPriya.String(), store.MutedForever},
		{lidPriya.String(), store.MutedForever},
		{lidPriya.User + ":3@lid", store.MutedForever}, // a device JID
		{lidSam.String(), time.Time{}},                 // the mute has ended
		{other.String(), time.Time{}},
		{"15550100999@s.whatsapp.net", time.Time{}},
		{types.StatusBroadcastJID.String(), time.Time{}},
		{"not a jid@@", time.Time{}},
	}
	for _, c := range cases {
		if got := s.mutedUntil(ctx, c.chat, now); !got.Equal(c.want) {
			t.Errorf("mutedUntil(%s) = %v, want %v", c.chat, got, c.want)
		}
	}

	if got := muteEnd(store.MutedForever); got != -1 {
		t.Errorf("muteEnd(always) = %d", got)
	}
	if got := muteEnd(eightHours); got != eightHours.Unix() {
		t.Errorf("muteEnd(8h) = %d", got)
	}

	s.settings = nil
	if got := s.mutedUntil(ctx, grp.String(), now); !got.IsZero() {
		t.Errorf("no settings store: %v", got)
	}
}

func TestChatsAndUpdatesReportMutes(t *testing.T) {
	s := newTestStore(t)
	s.names = newNameResolver(newFakeContacts())
	f := newFakeSettings()
	s.settings = f
	now := time.Now()
	until := now.Add(time.Hour).Truncate(time.Second)
	f.mute(grp, until)
	f.mute(pnPriya, store.MutedForever)

	_, _, _ = s.ListUpdates(-1, 10)
	s.StoreChat(grp.String(), "Platform Team", now)
	s.StoreChat(pnPriya.String(), "Priya", now.Add(-time.Minute))
	s.StoreChat(lidSam.String(), "Sam", now.Add(-2*time.Minute))
	storeText(t, s, "G1", grp.String(), "standup in 5", now, false)
	storeText(t, s, "P1", pnPriya.String(), "call me", now, false)
	storeText(t, s, "S1", lidSam.String(), "hi", now, false)

	chats, err := s.ListChats(0)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ChatInfo{}
	for _, c := range chats {
		got[c.JID] = c
	}
	if c := got[grp.String()]; !c.Muted || c.MutedUntil != until.Unix() {
		t.Errorf("group: muted %v until %d, want until %d", c.Muted, c.MutedUntil, until.Unix())
	}
	if c := got[pnPriya.String()]; !c.Muted || c.MutedUntil != -1 {
		t.Errorf("muted always: %+v", c)
	}
	if c := got[lidSam.String()]; c.Muted || c.MutedUntil != 0 {
		t.Errorf("not muted: %+v", c)
	}

	_, updates, err := s.ListUpdates(0, 10)
	if err != nil {
		t.Fatal(err)
	}
	muted := map[string]bool{}
	for _, u := range updates {
		muted[u.ID] = u.ChatMuted
	}
	if !muted["G1"] || !muted["P1"] || muted["S1"] || len(muted) != 3 {
		t.Errorf("chat_muted per message = %v", muted)
	}
}
