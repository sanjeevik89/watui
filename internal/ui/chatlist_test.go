package ui

import (
	"testing"
	"time"

	"github.com/sanjeevik89/watui/pkg/types"
	"github.com/stretchr/testify/assert"
)

func sampleChats() []types.Contact {
	now := time.Now()
	return []types.Contact{
		{JID: "b@s.whatsapp.net", Name: "bob", LastMessageTime: now.Add(-1 * time.Minute)},
		{JID: "g@g.us", Name: "Team", IsGroup: true, Unread: 3, LastMessageTime: now.Add(-5 * time.Minute)},
		{JID: "a@s.whatsapp.net", Name: "Alice", Unread: 1, LastMessageTime: now.Add(-10 * time.Minute)},
		{JID: "c@s.whatsapp.net", Name: "Carol", LastMessageTime: now},
	}
}

func jids(cs []types.Contact) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.JID
	}
	return out
}

func TestFilterSortChats_RecentIsDefault(t *testing.T) {
	got := FilterSortChats(sampleChats(), ChatListOptions{})
	assert.Equal(t, []string{"c@s.whatsapp.net", "b@s.whatsapp.net", "g@g.us", "a@s.whatsapp.net"}, jids(got))
}

func TestFilterSortChats_Filters(t *testing.T) {
	direct := FilterSortChats(sampleChats(), ChatListOptions{Filter: FilterDirect})
	assert.NotContains(t, jids(direct), "g@g.us")
	assert.Len(t, direct, 3)

	groups := FilterSortChats(sampleChats(), ChatListOptions{Filter: FilterGroups})
	assert.Equal(t, []string{"g@g.us"}, jids(groups))

	unread := FilterSortChats(sampleChats(), ChatListOptions{UnreadOnly: true})
	assert.Equal(t, []string{"g@g.us", "a@s.whatsapp.net"}, jids(unread))

	unreadDirect := FilterSortChats(sampleChats(), ChatListOptions{Filter: FilterDirect, UnreadOnly: true})
	assert.Equal(t, []string{"a@s.whatsapp.net"}, jids(unreadDirect))
}

// Keys 1-5 keep their places; 6 lists archived chats and 7 communities. Like
// WhatsApp, an archived chat is listed under Archived only.
func TestFilterSortChats_AllSevenViews(t *testing.T) {
	contacts := []types.Contact{
		{JID: "dm@s.whatsapp.net", Name: "DM"},
		{JID: "group@g.us", Name: "Group", IsGroup: true},
		{JID: "community@g.us", Name: "Community", IsGroup: true, IsCommunity: true},
		{JID: statusChatJID, Name: "Updates"},
		{JID: "archived@g.us", Name: "Archived group", IsGroup: true, IsArchived: true},
		{JID: "archived-dm@s.whatsapp.net", Name: "Archived DM", IsArchived: true},
		{JID: "archived-community@g.us", Name: "Archived community", IsGroup: true, IsCommunity: true, IsArchived: true},
	}
	want := map[ChatFilter][]string{
		FilterAll:         {"DM", "Group", "Community"},
		FilterDirect:      {"DM"},
		FilterGroups:      {"Group"},
		FilterUpdates:     {"Updates"},
		FilterMentions:    {"Group", "Community"}, // before the groups' mentions are applied
		FilterArchived:    {"Archived group", "Archived DM", "Archived community"},
		FilterCommunities: {"Community"},
	}
	for filter, names := range want {
		assert.Equal(t, names, chatNames(FilterSortChats(contacts, ChatListOptions{Filter: filter})), filter.String())
	}
	for key, filter := range map[string]ChatFilter{
		"1": FilterAll, "2": FilterDirect, "3": FilterGroups, "4": FilterUpdates,
		"5": FilterMentions, "6": FilterArchived, "7": FilterCommunities,
	} {
		assert.Equal(t, filter, filterKeys[key], "key %s", key)
	}
	assert.Equal(t, "Archived", FilterArchived.String())
	assert.Equal(t, "Communities", FilterCommunities.String())
	assert.Equal(t, "community group", kindLabel(contacts[2]))
}

func TestFilterSortChats_UnreadFirstAndAlpha(t *testing.T) {
	unreadFirst := FilterSortChats(sampleChats(), ChatListOptions{Sort: SortUnread})
	assert.Equal(t, []string{"g@g.us", "a@s.whatsapp.net", "c@s.whatsapp.net", "b@s.whatsapp.net"}, jids(unreadFirst))

	alpha := FilterSortChats(sampleChats(), ChatListOptions{Sort: SortAlpha})
	assert.Equal(t, []string{"a@s.whatsapp.net", "b@s.whatsapp.net", "c@s.whatsapp.net", "g@g.us"}, jids(alpha),
		"A–Z sort should ignore case")
}

func TestFilterSortChats_DoesNotMutateInput(t *testing.T) {
	in := sampleChats()
	_ = FilterSortChats(in, ChatListOptions{Sort: SortAlpha})
	assert.Equal(t, "b@s.whatsapp.net", in[0].JID)
}

func TestChatSortNextCycles(t *testing.T) {
	assert.Equal(t, SortUnread, SortRecent.Next())
	assert.Equal(t, SortAlpha, SortUnread.Next())
	assert.Equal(t, SortRecent, SortAlpha.Next())
}

func TestPageBounds(t *testing.T) {
	start, end, page, total := PageBounds(25, 0, 10)
	assert.Equal(t, []int{0, 10, 0, 3}, []int{start, end, page, total})

	start, end, page, total = PageBounds(25, 2, 10)
	assert.Equal(t, []int{20, 25, 2, 3}, []int{start, end, page, total})

	// Out-of-range pages clamp, and an empty list still has one page
	start, end, page, total = PageBounds(25, 9, 10)
	assert.Equal(t, []int{20, 25, 2, 3}, []int{start, end, page, total})
	start, end, page, total = PageBounds(0, 3, 10)
	assert.Equal(t, []int{0, 0, 0, 1}, []int{start, end, page, total})
}
