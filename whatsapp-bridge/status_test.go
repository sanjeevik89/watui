package main

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

func TestTheStatusRowSaysWhosePostItIs(t *testing.T) {
	s := newTestStore(t)
	f := newFakeContacts()
	f.link(lidPriya, pnPriya)
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman"}
	s.names = newNameResolver(f)
	status := types.StatusBroadcastJID.String()
	now := time.Now()

	s.StoreChat(status, "Status", now)
	s.StoreMessage("S1", status, lidPriya.User, "", now, false, "video", "v.mp4", "", nil, nil, nil, 0)
	s.SetMessageExtras("S1", status, quoteInfo{}, lidPriya.String(), "Priya")
	s.StoreChat(pnPriya.String(), "", now.Add(-time.Minute))
	storeText(t, s, "D1", pnPriya.String(), "hi there", now.Add(-time.Minute), false)

	previews := func() map[string]string {
		chats, err := s.ListChats(0)
		if err != nil {
			t.Fatalf("ListChats: %v", err)
		}
		out := map[string]string{}
		for _, c := range chats {
			out[c.JID] = c.LastMsg
		}
		return out
	}
	got := previews()
	if got[status] != "Priya Raman: [video]" {
		t.Errorf("status preview = %q", got[status])
	}
	if got[pnPriya.String()] != "hi there" {
		t.Errorf("direct chat preview = %q, want no author", got[pnPriya.String()])
	}

	// Your own status update
	s.StoreMessage("S2", status, "me", "Back from holiday", now.Add(time.Minute), true, "", "", "", nil, nil, nil, 0)
	if got := previews()[status]; got != "You: Back from holiday" {
		t.Errorf("own status preview = %q", got)
	}
}

func TestNoReadReceiptsForStatusUpdatesOrChannels(t *testing.T) {
	cases := map[types.JID]bool{
		pnPriya:                  true,
		lidPriya:                 true,
		grp:                      false,
		types.StatusBroadcastJID: false,
		types.NewJID("1700000000", types.BroadcastServer):          false,
		types.NewJID("120363000000000099", types.NewsletterServer): false,
	}
	for jid, want := range cases {
		if got := readReceiptsFor(jid); got != want {
			t.Errorf("readReceiptsFor(%s) = %v, want %v", jid, got, want)
		}
	}
}
