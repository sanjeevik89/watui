package ui

import (
	"sync"
	"testing"
	"time"

	"github.com/sanjeevik89/watui/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	mockPriya  = "15550100101"
	mockMarcus = "15550100102"
	mockStatus = "status@broadcast"
)

func chatNames(contacts []types.Contact) []string {
	names := make([]string, 0, len(contacts))
	for _, c := range contacts {
		names = append(names, displayName(c))
	}
	return names
}

func TestStatusUpdatesHaveTheirOwnFilter(t *testing.T) {
	contacts := []types.Contact{
		{JID: "15550100101@s.whatsapp.net", Name: "Ann"},
		{JID: "120363000000000001@g.us", Name: "Team", IsGroup: true},
		{JID: statusChatJID, Name: "Status"},
	}
	for filter, want := range map[ChatFilter][]string{
		FilterAll:    {"Ann", "Team"},
		FilterDirect: {"Ann"},
		FilterGroups: {"Team"},
		FilterStatus: {"Status"},
	} {
		assert.Equal(t, want, chatNames(FilterSortChats(contacts, ChatListOptions{Filter: filter})), filter.String())
	}
	assert.Equal(t, FilterStatus, filterKeys["4"])
	assert.Equal(t, "Status", FilterStatus.String())

	status := contacts[2]
	assert.Equal(t, "status", kindTag(status))
	assert.Equal(t, "status", chatKind(status))
	assert.Equal(t, "status updates", kindLabel(status))
	assert.True(t, manyAuthors(status))
	assert.Empty(t, chatPhone(status), "status@broadcast is not a phone number")
	assert.Equal(t, []string{"dm", "grp"}, []string{kindTag(contacts[0]), kindTag(contacts[1])})
}

func TestKeyFourListsStatusUpdatesWithWhoPostedThem(t *testing.T) {
	h := newHarness(t, 120, 34)
	assert.NotContains(t, chatNames(h.m.visibleChats()), "Status", "all leaves out status updates")
	h.keys("2")
	assert.NotContains(t, chatNames(h.m.visibleChats()), "Status", "status updates are not direct chats")
	h.keys("3")
	assert.NotContains(t, chatNames(h.m.visibleChats()), "Status")

	h.keys("4")
	require.Equal(t, []string{"Status"}, chatNames(h.m.visibleChats()))
	screen := h.screen()
	assert.Contains(t, screen, "filter: status")
	assert.Contains(t, screen, "[status]")
	assert.Contains(t, screen, "Priya Raman: [image]", "the row says whose update is newest")

	h.keys("enter") // opens the updates to read
	require.Equal(t, statusChatJID, h.m.activeChat)
	screen = h.screen()
	for _, poster := range []string{"Marcus Chen", "Elena García", "Priya Raman"} {
		assert.Contains(t, screen, "] "+poster, "each update shows who posted it")
	}
	assert.NotContains(t, screen, "] Status", "the chat's name is not anyone's")
	assert.Contains(t, screen, "status updates")
	assert.Contains(t, screen, "Unread: 8", "status updates aren't counted as unread messages")
}

func TestStatusUpdatesAreReadOnly(t *testing.T) {
	h := newHarness(t, 120, 34)
	h.keys("4")

	for _, k := range []string{"enter", "tab"} {
		h.keys(k)
		require.Equal(t, statusChatJID, h.m.activeChat, "%s opens the updates", k)
		assert.NotEqual(t, "input", h.m.mode, "%s must not start writing a status", k)
		assert.Equal(t, statusReadOnly, h.m.flash)
	}
	assert.Contains(t, h.bridge.Reads(), mockStatus, "opening the updates marks them seen")
	assert.Equal(t, 0, h.bridge.Unread(mockStatus))

	// Even if writing were reached some other way, nothing is posted
	h.m.mode = "input"
	h.typeText("oops")
	h.keys("enter")
	assert.Empty(t, h.bridge.Sends())
	assert.Equal(t, statusReadOnly, h.m.flash)
}

func TestStatusUpdatesAreNeverNotified(t *testing.T) {
	now := time.Now()
	_, _, toNotify := splitUpdates([]types.Message{
		{ID: "1", ChatJID: statusChatJID, From: mockPriya, Text: "my status", Timestamp: now},
		{ID: "2", ChatJID: mockPriya + "@s.whatsapp.net", From: mockPriya, Text: "hi", Timestamp: now},
	}, "", now)
	require.Len(t, toNotify, 1)
	assert.Equal(t, "2", toNotify[0].ID)

	var mu sync.Mutex
	sounds, toasts := 0, []string{}
	origSound, origDesktop := notifySound, notifyDesktop
	t.Cleanup(func() { notifySound, notifyDesktop = origSound, origDesktop })
	notifySound = func() { mu.Lock(); sounds++; mu.Unlock() }
	notifyDesktop = func(title, subtitle, body string) bool {
		mu.Lock()
		toasts = append(toasts, body)
		mu.Unlock()
		return true
	}

	h := newHarness(t, 120, 34)
	h.open("Platform Team")
	h.bridge.Inject(mockStatus, mockMarcus, "Off to the mountains 🏔️")
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	assert.Equal(t, 3, h.m.contacts[mockStatus].Unread, "the Status row still counts new updates")
	assert.Contains(t, h.screen(), "Unread: 8")
	mu.Lock()
	assert.Equal(t, 0, sounds)
	assert.Empty(t, toasts)
	mu.Unlock()

	h.bridge.Inject(mockMarcus+"@s.whatsapp.net", mockMarcus, "Lunch?")
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, 1, sounds)
	assert.Equal(t, []string{"Lunch?"}, toasts)
}

func TestSearchingForStatusSwitchesToTheStatusFilter(t *testing.T) {
	h := newHarness(t, 120, 34)
	items := buildFinderItems(h.m.sidebar.contacts, "", nil, nil)
	var found bool
	for _, it := range items {
		if it.chatJID == statusChatJID {
			found = true
			assert.Equal(t, "status", it.detail)
		}
	}
	require.True(t, found, "status updates can be searched")

	h.run(h.m.jumpTo(finderItem{kind: finderChat, chatJID: statusChatJID}))
	assert.Equal(t, FilterStatus, h.m.listOpts.Filter)
	assert.Equal(t, statusChatJID, h.m.activeChat)
	assert.Equal(t, []string{"Status"}, chatNames(h.m.visibleChats()))
}
