package ui

import (
	"testing"

	"github.com/sanjeevik89/watui/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Business accounts are listed under Updates (key 6), not with people (#19).
func TestBusinessChatsAreListedUnderUpdates(t *testing.T) {
	contacts := []types.Contact{
		{JID: "15550100101@s.whatsapp.net", Name: "Ann"},
		{JID: "15550100160@s.whatsapp.net", Name: "Swift Parcel", IsBusiness: true},
		{JID: "120363000000000001@g.us", Name: "Team", IsGroup: true},
		{JID: "120363000000000002@g.us", Name: "Shop group", IsGroup: true, IsBusiness: true},
		{JID: statusChatJID, Name: "Status"},
	}
	for filter, want := range map[ChatFilter][]string{
		FilterAll:     {"Ann", "Team", "Shop group"},
		FilterDirect:  {"Ann"},
		FilterGroups:  {"Team", "Shop group"},
		FilterUpdates: {"Swift Parcel", "Status"},
	} {
		got := chatNames(FilterSortChats(contacts, ChatListOptions{Filter: filter, Sort: SortRecent}))
		assert.Equal(t, want, got, "filter %s", filter)
	}

	biz, group := contacts[1], contacts[3]
	assert.Equal(t, "biz", kindTag(biz))
	assert.Equal(t, "business", chatKind(biz))
	assert.Equal(t, "business account", kindLabel(biz))
	assert.Equal(t, "grp", kindTag(group), "only direct chats are businesses")
	assert.False(t, inUpdatesList(group))
	assert.Empty(t, readOnlyNote(biz.JID), "you can write to a business")
}

func TestBusinessChatsAreStillConversations(t *testing.T) {
	sounds, toasts := stubNotify(t)
	h := newHarness(t, 140, 40)
	parcel := mockParcel + "@s.whatsapp.net"
	require.True(t, h.m.contacts[parcel].IsBusiness, "the mock bridge reports is_business")

	h.keys("6")
	screen := h.screen()
	assert.Contains(t, lineWith(screen, "Swift Parcel"), "[biz]")
	assert.Contains(t, lineWith(screen, "Northwind Bank"), "[biz]")

	// A business writing to you notifies and counts, like any chat (not like
	// status updates and channels)
	h.keys("1")
	h.open("Platform Team")
	h.run(h.m.pollUpdatesCmd(-1, 0))
	before := h.m.totalUnread()
	h.bridge.Inject(parcel, mockParcel, "Your parcel SP-2941 has been delivered.")
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	assert.Equal(t, 1, *sounds)
	require.Len(t, *toasts, 1)
	assert.Contains(t, (*toasts)[0], "has been delivered")
	assert.Equal(t, before+1, h.m.totalUnread())

	// Open it: the side pane says what it is, and you can reply
	h.run(h.m.jumpTo(finderItem{kind: finderChat, chatJID: parcel}))
	require.Equal(t, parcel, h.m.activeChat)
	h.keys("esc")
	assert.Contains(t, h.screen(), "business account")
	h.keys("tab")
	require.Equal(t, "input", h.m.mode, "a business chat isn't read-only")
	h.typeText("Thanks!")
	h.keys("enter")
	sends := h.bridge.Sends()
	require.NotEmpty(t, sends)
	assert.Equal(t, parcel, sends[len(sends)-1].Recipient)
	assert.Equal(t, "Thanks!", sends[len(sends)-1].Message)

	// and download its media
	h.keys("esc", "esc")
	h.run(h.m.jumpTo(finderItem{kind: finderChat, chatJID: mockBank + "@s.whatsapp.net"}))
	h.keys("d")
	assert.Contains(t, h.m.flash, "statement-november.pdf")
}

func TestSearchingForABusinessSwitchesToUpdates(t *testing.T) {
	h := newHarness(t, 120, 34)
	bank := mockBank + "@s.whatsapp.net"
	h.keys("1")
	require.NotContains(t, chatNames(h.m.visibleChats()), "Northwind Bank")
	h.run(h.m.jumpTo(finderItem{kind: finderChat, chatJID: bank}))
	assert.Equal(t, FilterUpdates, h.m.listOpts.Filter)
	assert.Equal(t, bank, h.m.activeChat)
}
