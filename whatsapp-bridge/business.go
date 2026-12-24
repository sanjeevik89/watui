package main

// Business accounts.
//
// A WhatsApp Business account (a shop, a bank, a delivery service) has a verified
// business name. whatsmeow keeps it in its contact store as BusinessName when a
// message from the business carries it, and when GetUserInfo is asked about the
// account. The bridge reports chats whose contact has one as businesses, so WaTUI
// can list them with Updates rather than with people. A direct chat with no
// business name yet is asked about once, in the background, the first time the
// chat list is read.

import (
	"context"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

// userInfoSource is the part of the WhatsApp client that says which accounts are
// businesses. whatsmeow stores the verified name of each business it reports.
type userInfoSource interface {
	GetUserInfo(ctx context.Context, jids []types.JID) (map[types.JID]types.UserInfo, error)
}

// userSource is the client as a userInfoSource, or nil when there is no client.
func userSource(client *whatsmeow.Client) userInfoSource {
	if client == nil {
		return nil
	}
	return client
}

const (
	businessLookupBatch = 50              // accounts per GetUserInfo request
	businessRetryAfter  = time.Minute     // pause after a failed lookup
	businessLookupWait  = 2 * time.Minute // bound on one background lookup run
)

// businessLookups remembers which accounts were already asked about.
type businessLookups struct {
	mu      sync.Mutex
	asked   map[types.JID]bool
	retryAt time.Time // no new lookups before this, after an error
	running bool
}

// IsBusiness reports whether WhatsApp has said the user is a business account,
// under the user's phone number or LID.
func (r *NameResolver) IsBusiness(ctx context.Context, jid types.JID) bool {
	infos, _ := r.lookup(ctx, jid)
	for _, info := range infos {
		if cleanName(info.BusinessName) != "" {
			return true
		}
	}
	return false
}

// businessCandidate is the phone-number JID to ask about for a direct chat that
// isn't known to be a business yet, or false. Only phone numbers are asked
// about: whatsmeow isn't sure WhatsApp answers this for a LID, and a LID-only
// business is still found when it writes, as its messages carry its name.
func (store *MessageStore) businessCandidate(ctx context.Context, jid types.JID) (types.JID, bool) {
	r := store.names
	if r == nil || jid.IsBot() || r.IsSelf(jid) {
		return types.EmptyJID, false
	}
	if jid.Server != types.DefaultUserServer && jid.Server != types.HiddenUserServer {
		return types.EmptyJID, false
	}
	_, phone := r.lookup(ctx, jid)
	if phone.IsEmpty() || r.IsSelf(phone) {
		return types.EmptyJID, false
	}
	return phone.ToNonAD(), true
}

// askAboutBusinesses starts a background lookup of the accounts not asked about
// yet. It never waits on WhatsApp: the chat list is answered at once, and the
// accounts found show as businesses from the next read.
func (store *MessageStore) askAboutBusinesses(candidates []types.JID) {
	src := store.users
	if src == nil || len(candidates) == 0 {
		return
	}
	b := &store.business
	b.mu.Lock()
	if b.running || time.Now().Before(b.retryAt) {
		b.mu.Unlock()
		return
	}
	if b.asked == nil {
		b.asked = map[types.JID]bool{}
	}
	var todo []types.JID
	seen := map[types.JID]bool{}
	for _, jid := range candidates {
		if !b.asked[jid] && !seen[jid] {
			seen[jid] = true
			todo = append(todo, jid)
		}
	}
	if len(todo) == 0 {
		b.mu.Unlock()
		return
	}
	b.running = true
	b.mu.Unlock()
	go store.lookupBusinesses(src, todo)
}

// lookupBusinesses asks WhatsApp about accounts in batches. whatsmeow stores the
// business name of each business; the rest are remembered as asked. A failed
// batch is asked again after businessRetryAfter.
func (store *MessageStore) lookupBusinesses(src userInfoSource, jids []types.JID) {
	b := &store.business
	defer func() {
		b.mu.Lock()
		b.running = false
		b.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), businessLookupWait)
	defer cancel()
	for start := 0; start < len(jids); start += businessLookupBatch {
		batch := jids[start:min(start+businessLookupBatch, len(jids))]
		if _, err := src.GetUserInfo(ctx, batch); err != nil {
			b.mu.Lock()
			b.retryAt = time.Now().Add(businessRetryAfter)
			b.mu.Unlock()
			return
		}
		b.mu.Lock()
		for _, jid := range batch {
			b.asked[jid] = true
		}
		b.mu.Unlock()
	}
}
