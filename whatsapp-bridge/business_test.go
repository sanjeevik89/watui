package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// fakeUsers stands in for GetUserInfo. Like whatsmeow, it stores the business
// name of each business it is asked about in the contact store.
type fakeUsers struct {
	mu         sync.Mutex
	contacts   *fakeContacts
	businesses map[types.JID]string
	asked      [][]types.JID
	fail       bool
}

func (f *fakeUsers) GetUserInfo(_ context.Context, jids []types.JID) (map[types.JID]types.UserInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, append([]types.JID(nil), jids...))
	if f.fail {
		return nil, errors.New("not connected")
	}
	out := map[types.JID]types.UserInfo{}
	f.contacts.mu.Lock()
	defer f.contacts.mu.Unlock()
	for _, jid := range jids {
		if name, ok := f.businesses[jid]; ok {
			c := f.contacts.contacts[jid]
			c.BusinessName = name
			f.contacts.contacts[jid] = c
		}
		out[jid] = types.UserInfo{}
	}
	return out, nil
}

func (f *fakeUsers) requests() [][]types.JID {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]types.JID(nil), f.asked...)
}

// waitForLookups waits until no background business lookup is running.
func waitForLookups(t *testing.T, s *MessageStore) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s.business.mu.Lock()
		running := s.business.running
		s.business.mu.Unlock()
		if !running {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("business lookup still running")
}

func chatsByJID(t *testing.T, s *MessageStore) map[string]ChatInfo {
	t.Helper()
	chats, err := s.ListChats(0)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ChatInfo{}
	for _, c := range chats {
		got[c.JID] = c
	}
	return got
}

var (
	pnShop  = types.NewJID("15550100701", types.DefaultUserServer)
	lidShop = types.NewJID("208000000000701", types.HiddenUserServer)
	pnBank  = types.NewJID("15550100702", types.DefaultUserServer)
	lidOnly = types.NewJID("208000000000703", types.HiddenUserServer) // no phone number known
)

func TestIsBusinessUnderEitherJID(t *testing.T) {
	f := newFakeContacts()
	f.link(lidShop, pnShop)
	f.contacts[lidShop] = types.ContactInfo{BusinessName: "Swift Parcel"}
	r := newNameResolver(f)
	ctx := context.Background()
	if !r.IsBusiness(ctx, pnShop) || !r.IsBusiness(ctx, lidShop) {
		t.Error("a business name under the LID makes both JIDs a business")
	}
	f.contacts[pnPriya] = types.ContactInfo{FullName: "Priya Raman", PushName: "Priya"}
	if r.IsBusiness(ctx, pnPriya) {
		t.Error("a person is not a business")
	}
	f.contacts[pnBank] = types.ContactInfo{BusinessName: " \u200b "}
	if r.IsBusiness(ctx, pnBank) {
		t.Error("a blank business name doesn't count")
	}
	var none *NameResolver
	if none.IsBusiness(ctx, pnShop) {
		t.Error("a nil resolver knows no businesses")
	}
}

// The chat list says which direct chats are businesses, and asks WhatsApp once,
// in the background, about the direct chats it doesn't know yet.
func TestChatsReportBusinessesAndAskAboutTheRest(t *testing.T) {
	s := newTestStore(t)
	f := newFakeContacts()
	f.link(lidShop, pnShop)
	f.link(lidPriya, pnPriya)
	s.names = newNameResolver(fakeSelf{f, []types.JID{pnMe, lidMe}})
	users := &fakeUsers{contacts: f, businesses: map[types.JID]string{pnShop: "Swift Parcel"}}
	s.users = users
	f.contacts[pnBank] = types.ContactInfo{BusinessName: "Northwind Bank"} // already known

	now := time.Now()
	for i, jid := range []types.JID{lidShop, pnBank, lidPriya, lidOnly, pnMe, grp, channel, types.StatusBroadcastJID} {
		s.StoreChat(jid.String(), "", now.Add(-time.Duration(i)*time.Minute))
		storeText(t, s, fmt.Sprint("M", i), jid.String(), "hi", now, false)
	}

	got := chatsByJID(t, s)
	if !got[pnBank.String()].IsBusiness {
		t.Error("a business whose name whatsmeow stored is reported at once")
	}
	for _, jid := range []types.JID{lidShop, lidPriya, grp, channel, types.StatusBroadcastJID} {
		if got[jid.String()].IsBusiness {
			t.Errorf("%s reported as a business before the lookup", jid)
		}
	}
	body, err := json.Marshal(got[lidPriya.String()])
	if err != nil || !strings.Contains(string(body), `"is_business":false`) {
		t.Errorf("chat JSON = %s, %v; want an explicit \"is_business\":false", body, err)
	}

	waitForLookups(t, s)
	reqs := users.requests()
	if len(reqs) != 1 {
		t.Fatalf("lookups = %v, want one batch", reqs)
	}
	asked := map[types.JID]bool{}
	for _, jid := range reqs[0] {
		asked[jid] = true
	}
	if len(asked) != 2 || !asked[pnShop] || !asked[pnPriya] {
		t.Errorf("asked about %v; want the phone numbers of the shop and Priya only "+
			"(not a known business, yourself, a LID without a number, groups, channels or status)", reqs[0])
	}

	got = chatsByJID(t, s)
	if !got[lidShop.String()].IsBusiness {
		t.Error("the shop is a business once WhatsApp has said so")
	}
	if got[lidPriya.String()].IsBusiness {
		t.Error("Priya is a person")
	}
	waitForLookups(t, s)
	if n := len(users.requests()); n != 1 {
		t.Errorf("%d lookups; each account is asked about once", n)
	}
}

func TestBusinessLookupsAreBatchedAndRetriedAfterAnError(t *testing.T) {
	s := newTestStore(t)
	f := newFakeContacts()
	s.names = newNameResolver(f)
	users := &fakeUsers{contacts: f, fail: true}
	s.users = users
	var jids []types.JID
	for i := 0; i < 120; i++ {
		jids = append(jids, types.NewJID(fmt.Sprintf("1555020%04d", i), types.DefaultUserServer))
	}

	s.askAboutBusinesses(jids)
	waitForLookups(t, s)
	s.askAboutBusinesses(jids)
	waitForLookups(t, s)
	if n := len(users.requests()); n != 1 {
		t.Fatalf("%d lookups; after an error, none until businessRetryAfter", n)
	}

	users.mu.Lock()
	users.fail = false
	users.mu.Unlock()
	s.business.mu.Lock()
	s.business.retryAt = time.Now().Add(-time.Second)
	s.business.mu.Unlock()
	s.askAboutBusinesses(jids)
	waitForLookups(t, s)
	reqs := users.requests()[1:]
	if len(reqs) != 3 || len(reqs[0]) != 50 || len(reqs[1]) != 50 || len(reqs[2]) != 20 {
		sizes := []int{}
		for _, r := range reqs {
			sizes = append(sizes, len(r))
		}
		t.Fatalf("batches %v, want [50 50 20]", sizes)
	}

	s.askAboutBusinesses(jids)
	waitForLookups(t, s)
	if n := len(users.requests()); n != 4 {
		t.Errorf("%d lookups; accounts asked about are not asked again", n)
	}

	s.users = nil
	s.askAboutBusinesses([]types.JID{pnShop}) // no client: nothing to ask
}
