package main

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// fakeContacts stands in for whatsmeow's contact and LID stores.
type fakeContacts struct {
	mu       sync.Mutex // like whatsmeow's store, safe while a background lookup writes
	contacts map[types.JID]types.ContactInfo
	alt      map[types.JID]types.JID
}

func newFakeContacts() *fakeContacts {
	return &fakeContacts{contacts: map[types.JID]types.ContactInfo{}, alt: map[types.JID]types.JID{}}
}

func (f *fakeContacts) GetContact(_ context.Context, jid types.JID) (types.ContactInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.contacts[jid]
	c.Found = ok
	return c, nil
}

func (f *fakeContacts) GetAltJID(_ context.Context, jid types.JID) (types.JID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.alt[jid], nil
}

func (f *fakeContacts) link(lid, pn types.JID) {
	f.alt[lid], f.alt[pn] = pn, lid
}

var (
	pnPriya  = types.NewJID("15550100101", types.DefaultUserServer)
	lidPriya = types.NewJID("208123456789012", types.HiddenUserServer)
	lidSam   = types.NewJID("208999999999999", types.HiddenUserServer)
	grp      = types.NewJID("120363000000000001", types.GroupServer)
)

func TestPersonNamePrefersTheAddressBookAcrossLIDAndPhone(t *testing.T) {
	ctx := context.Background()
	f := newFakeContacts()
	f.link(lidPriya, pnPriya)
	// The address book is keyed by phone number; the push name arrived on the LID
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman", FirstName: "Priya"}
	f.contacts[lidPriya] = types.ContactInfo{PushName: "priya 🌸"}
	r := newNameResolver(f)

	if got := r.PersonName(ctx, lidPriya); got != "Priya Raman" {
		t.Fatalf("LID lookup = %q, want the address-book name via the phone number", got)
	}
	if got := r.PersonName(ctx, types.NewADJID(pnPriya.User, 0, 3)); got != "Priya Raman" {
		t.Fatalf("device JID = %q", got)
	}

	for _, tc := range []struct {
		info types.ContactInfo
		want string
	}{
		{types.ContactInfo{FirstName: "Priya", BusinessName: "Priya's Bakes", PushName: "p"}, "Priya"},
		{types.ContactInfo{BusinessName: "Priya's Bakes", PushName: "p"}, "Priya's Bakes"},
		{types.ContactInfo{PushName: "  p  "}, "p"},
		{types.ContactInfo{PushName: "-"}, ""},
		{types.ContactInfo{FullName: "\u200bPriya\u200b"}, "Priya"},
	} {
		f.contacts[pnPriya] = tc.info
		delete(f.contacts, lidPriya)
		if got := r.PersonName(ctx, pnPriya); got != tc.want {
			t.Errorf("PersonName(%+v) = %q, want %q", tc.info, got, tc.want)
		}
	}
}

func TestFallbackLabelsNeverShowLIDDigitsAsAPhoneNumber(t *testing.T) {
	ctx := context.Background()
	f := newFakeContacts()
	f.link(lidPriya, pnPriya)
	f.contacts[lidSam] = types.ContactInfo{RedactedPhone: "+1∙∙∙∙∙∙∙∙99"}
	r := newNameResolver(f)

	cases := map[types.JID]string{
		pnPriya:  "+15550100101",
		lidPriya: "+15550100101", // mapped to the phone number
		lidSam:   "+1∙∙∙∙∙∙∙∙99", // WhatsApp's redacted number for a group member
		types.NewJID("208000000000001", types.HiddenUserServer): unknownContact,
	}
	for jid, want := range cases {
		if got := r.ChatName(ctx, jid.String(), jid.User); got != want {
			t.Errorf("ChatName(%s) = %q, want %q", jid, got, want)
		}
	}
	if got := r.Phone(ctx, lidPriya); got != "+15550100101" {
		t.Errorf("Phone(LID) = %q", got)
	}
	if got := r.Phone(ctx, lidSam); got != "" {
		t.Errorf("Phone(unmapped LID) = %q, want none", got)
	}
}

func TestChatNameReResolvesStoredNumbers(t *testing.T) {
	ctx := context.Background()
	f := newFakeContacts()
	r := newNameResolver(f)

	// Stored before contacts arrived: the number, in any of the forms old bridges used
	for _, stored := range []string{"", "15550100101", "+15550100101", "15550100101@s.whatsapp.net", "+1 555-010-0101"} {
		if got := r.ChatName(ctx, pnPriya.String(), stored); got != "+15550100101" {
			t.Errorf("stored %q = %q, want the formatted number", stored, got)
		}
	}
	// A real name from history sync is kept until the contact store knows better
	if got := r.ChatName(ctx, pnPriya.String(), "Priya R"); got != "Priya R" {
		t.Errorf("stored name dropped: %q", got)
	}
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman"}
	if got := r.ChatName(ctx, pnPriya.String(), "15550100101"); got != "Priya Raman" {
		t.Errorf("after contacts synced: %q", got)
	}
	if got := r.ChatName(ctx, pnPriya.String(), "Priya R"); got != "Priya Raman" {
		t.Errorf("address book should win over a stored name: %q", got)
	}
	if got := r.ChatName(ctx, "status@broadcast", ""); got != "Status" {
		t.Errorf("status broadcast = %q", got)
	}
	var nilResolver *NameResolver
	if got := nilResolver.ChatName(ctx, pnPriya.String(), "Priya"); got != "Priya" {
		t.Errorf("nil resolver = %q", got)
	}
}

func TestGroupNames(t *testing.T) {
	ctx := context.Background()
	r := newNameResolver(newFakeContacts())

	if got := r.ChatName(ctx, grp.String(), "Group "+grp.User); got != unnamedGroup {
		t.Errorf("old placeholder = %q, want %q", got, unnamedGroup)
	}
	r.SetGroupName(grp, "  Platform Team ")
	if got := r.ChatName(ctx, grp.String(), "Group "+grp.User); got != "Platform Team" {
		t.Errorf("cached subject = %q", got)
	}
	if got := r.ChatName(ctx, grp.String(), "Platform"); got != "Platform" {
		t.Errorf("stored subject should be kept: %q", got)
	}
	if got := r.KnownChatName(ctx, grp, "ignored"); got != "Platform Team" {
		t.Errorf("KnownChatName = %q", got)
	}
}

func TestSenderName(t *testing.T) {
	ctx := context.Background()
	f := newFakeContacts()
	f.link(lidPriya, pnPriya)
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman"}
	f.contacts[types.NewJID("208777", types.HiddenUserServer)] = types.ContactInfo{FullName: "Old LID Row"}
	r := newNameResolver(f)

	cases := []struct {
		name                        string
		senderJID, sender, pushName string
		want                        string
	}{
		{"LID sender JID", lidPriya.String(), lidPriya.User, "", "Priya Raman"},
		{"history participant", "", lidPriya.String(), "", "Priya Raman"},
		{"old row, bare phone digits", "", pnPriya.User, "", "Priya Raman"},
		{"old row, bare LID digits", "", "208777", "", "Old LID Row"},
		{"push name from the message", "208555@lid", "208555", "Dev", "Dev"},
		{"unknown LID", "208555@lid", "208555", "", unknownContact},
		{"unknown number", "15550100150@s.whatsapp.net", "15550100150", "", "+15550100150"},
		{"nothing", "", "", "", ""},
	}
	for _, tc := range cases {
		if got := r.SenderName(ctx, tc.senderJID, tc.sender, tc.pushName); got != tc.want {
			t.Errorf("%s: SenderName = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestIsPlaceholderName(t *testing.T) {
	jid := pnPriya
	for _, n := range []string{"", " ", "-", "15550100101", "+15550100101", "15550100101@s.whatsapp.net",
		"208123456789012@lid", "(555) 010-0101", "Group 15550100101", unknownContact} {
		if !isPlaceholderName(n, jid) {
			t.Errorf("%q should be a placeholder", n)
		}
	}
	for _, n := range []string{"Priya", "Mum ❤️", "Flat 4B", "Team 2026", "R2-D2"} {
		if isPlaceholderName(n, jid) {
			t.Errorf("%q is a real name", n)
		}
	}
}

func TestBackfillChatNames(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	f := newFakeContacts()
	f.link(lidPriya, pnPriya)
	s.names = newNameResolver(f)
	now := time.Now()

	s.StoreChat(pnPriya.String(), pnPriya.User, now)         // number stored before contacts synced
	s.StoreChat(lidPriya.String(), lidPriya.User, now)       // LID chat stored with its digits
	s.StoreChat(lidSam.String(), "", now)                    // nothing known yet
	s.StoreChat(grp.String(), "Group "+grp.User, now)        // old group placeholder
	s.StoreChat("120363000000000002@g.us", "Book Club", now) // real subject

	if n, err := s.BackfillChatNames(ctx); err != nil || n != 0 {
		t.Fatalf("nothing known yet: updated %d, err %v", n, err)
	}

	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman"}
	s.names.SetGroupName(grp, "Platform Team")
	n, err := s.BackfillChatNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("updated %d chats, want 3", n)
	}
	for jid, want := range map[string]string{
		pnPriya.String(): "Priya Raman", lidPriya.String(): "Priya Raman", lidSam.String(): "",
		grp.String(): "Platform Team", "120363000000000002@g.us": "Book Club",
	} {
		if got := s.storedChatName(jid); got != want {
			t.Errorf("stored name of %s = %q, want %q", jid, got, want)
		}
	}
	if n, _ := s.BackfillChatNames(ctx); n != 0 {
		t.Errorf("second backfill updated %d chats", n)
	}
}

func TestListAPIsResolveNames(t *testing.T) {
	s := newTestStore(t)
	f := newFakeContacts()
	f.link(lidPriya, pnPriya)
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman"}
	s.names = newNameResolver(f)
	s.names.SetGroupName(grp, "Platform Team")
	now := time.Now()

	cursor, _, _ := s.ListUpdates(-1, 10)
	s.StoreChat(lidPriya.String(), lidPriya.User, now)
	s.StoreChat(grp.String(), "", now.Add(-time.Minute))
	for _, m := range []struct {
		id, chat, sender, senderJID, push string
		fromMe                            bool
	}{
		{"g1", grp.String(), lidPriya.User, lidPriya.String(), "", false},
		{"g2", grp.String(), "208555", "208555@lid", "Dev", false},
		{"g3", grp.String(), "15550100000", "15550100000@s.whatsapp.net", "", true},
		{"d1", lidPriya.String(), lidPriya.User, lidPriya.String(), "priya", false},
	} {
		if err := s.StoreMessage(m.id, m.chat, m.sender, "hi", now, m.fromMe, "", "", "", nil, nil, nil, 0); err != nil {
			t.Fatal(err)
		}
		s.SetMessageExtras(m.id, m.chat, quoteInfo{}, m.senderJID, m.push)
	}

	chats, err := s.ListChats(0)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ChatInfo{}
	for _, c := range chats {
		got[c.JID] = c
	}
	if c := got[lidPriya.String()]; c.Name != "Priya Raman" || c.Phone != "+15550100101" {
		t.Errorf("LID chat = %+v", c)
	}
	if c := got[grp.String()]; c.Name != "Platform Team" || c.Phone != "" {
		t.Errorf("group chat = %+v", c)
	}

	msgs, err := s.ListMessages(grp.String(), 10)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, m := range msgs {
		names[m.ID] = m.SenderName
	}
	if names["g1"] != "Priya Raman" || names["g2"] != "Dev" || names["g3"] != "" {
		t.Errorf("sender names = %v", names)
	}

	_, updates, err := s.ListUpdates(cursor, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range updates {
		if u.ID == "d1" && (u.ChatName != "Priya Raman" || u.SenderName != "Priya Raman" || u.SenderJID != lidPriya.String()) {
			t.Errorf("update = %+v", u)
		}
	}

	// A later extras update without a push name keeps the one stored
	s.SetMessageExtras("g2", grp.String(), quoteInfo{}, "208555@lid", "")
	msgs, _ = s.ListMessages(grp.String(), 10)
	for _, m := range msgs {
		if m.ID == "g2" && m.SenderName != "Dev" {
			t.Errorf("push name lost: %+v", m)
		}
	}
}

func TestDebouncerRunsOnceAfterABurst(t *testing.T) {
	var runs atomic.Int32
	d := &debouncer{delay: 30 * time.Millisecond, fn: func() { runs.Add(1) }}
	for i := 0; i < 5; i++ {
		d.Trigger()
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if n := runs.Load(); n != 1 {
		t.Fatalf("ran %d times, want 1", n)
	}
	d.Trigger()
	time.Sleep(100 * time.Millisecond)
	if n := runs.Load(); n != 2 {
		t.Fatalf("ran %d times after a second trigger, want 2", n)
	}
}

func TestCountAddressBookNames(t *testing.T) {
	contacts := map[types.JID]types.ContactInfo{
		pnPriya: {FullName: "Priya Raman"},
		lidSam:  {PushName: "Sam"},
		grp:     {FirstName: "Fam"},
	}
	if n := countAddressBookNames(contacts); n != 2 {
		t.Fatalf("got %d, want 2", n)
	}
}
