package main

// Communities: groups that are a WhatsApp community, or belong to one (its
// announcement group and the groups linked to it). WaTUI lists them under their
// own filter, key 7.
//
// Whether a group is in a community comes with its group info. Rather than ask
// about each group, the bridge asks once for every group you are in, a single
// request, when the chat list has groups it hasn't classified yet. A group you
// are no longer in is classified as an ordinary group. It asks at most once a
// minute, so a failed request, or a group joined later, is tried again then.

import (
	"context"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

// joinedGroupsSource lists the groups you are in, with their community links.
type joinedGroupsSource interface {
	GetJoinedGroups(ctx context.Context) ([]*types.GroupInfo, error)
}

// joinedGroups is the client as a joinedGroupsSource, or nil without a client.
func joinedGroups(client *whatsmeow.Client) joinedGroupsSource {
	if client == nil {
		return nil
	}
	return client
}

const (
	communityAskEvery   = time.Minute     // at most one request for your groups this often
	communityLookupWait = 2 * time.Minute // give up on a request after this long
)

// communityLookups keeps the requests for your groups apart.
type communityLookups struct {
	mu      sync.Mutex
	running bool
	askedAt time.Time
}

// groupIsCommunity reports whether a group is a community or is linked to one.
func groupIsCommunity(info *types.GroupInfo) bool {
	return info != nil && (info.IsParent || !info.LinkedParentJID.IsEmpty())
}

// askAboutCommunities classifies unclassified groups (chat JIDs) in the
// background, without holding up the chat list.
func (store *MessageStore) askAboutCommunities(unclassified []string) {
	if store.joined == nil || len(unclassified) == 0 {
		return
	}
	l := &store.communities
	l.mu.Lock()
	if l.running || (!l.askedAt.IsZero() && time.Since(l.askedAt) < communityAskEvery) {
		l.mu.Unlock()
		return
	}
	l.running, l.askedAt = true, time.Now()
	l.mu.Unlock()
	go store.lookupCommunities(unclassified)
}

// lookupCommunities asks for your groups and stores which are community chats:
// every group you are in, and as ordinary groups the unclassified ones you are not.
func (store *MessageStore) lookupCommunities(unclassified []string) {
	defer func() {
		store.communities.mu.Lock()
		store.communities.running = false
		store.communities.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), communityLookupWait)
	defer cancel()
	groups, err := store.joined.GetJoinedGroups(ctx)
	if err != nil {
		return // asked again a minute later
	}
	community := make(map[string]bool, len(groups))
	for _, g := range groups {
		if g != nil {
			community[g.JID.ToNonAD().String()] = groupIsCommunity(g)
		}
	}
	for _, jid := range unclassified {
		if _, joined := community[jid]; !joined {
			community[jid] = false
		}
	}
	for jid, is := range community {
		// Only chats the bridge has; unknown JIDs change nothing
		store.db.Exec("UPDATE chats SET is_community = ?, community_known = 1 WHERE jid = ?", is, jid)
	}
}
