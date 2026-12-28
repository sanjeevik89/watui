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
	mockPriya     = "15550100101"
	mockMarcus    = "15550100102"
	mockStatus    = "status@broadcast"
	mockChannelID = "120363000000000099"
	mockChannel   = mockChannelID + "@newsletter"
	mockParcel    = "15550100160" // business accounts
	mockBank      = "15550100161"
)

// mockUpdates is what the mock bridge lists under Updates (key 4), newest first.
var mockUpdates = []string{"Status", "Swift Parcel", "Terminal Tips", "Northwind Bank"}

func chatNames(contacts []types.Contact) []string {
	names := make([]string, 0, len(contacts))
	for _, c := range contacts {
		names = append(names, displayName(c))
	}
	return names
}

func TestUpdatesHaveTheirOwnFilter(t *testing.T) {
	contacts := []types.Contact{
		{JID: "15550100101@s.whatsapp.net", Name: "Ann"},
		{JID: "120363000000000001@g.us", Name: "Team", IsGroup: true},
		{JID: statusChatJID, Name: "Status"},
		{JID: mockChannel, Name: "Terminal Tips"},
		{JID: "120363000000000098@newsletter"},
	}
	for filter, want := range map[ChatFilter][]string{
		FilterAll:      {"Ann", "Team"},
		FilterDirect:   {"Ann"},
		FilterGroups:   {"Team"},
		FilterUpdates:  {"Status", "Terminal Tips", unnamedChannel},
		FilterMentions: {"Team"},
	} {
		assert.Equal(t, want, chatNames(FilterSortChats(contacts, ChatListOptions{Filter: filter})), filter.String())
	}
	assert.Equal(t, FilterUpdates, filterKeys["4"])
	assert.Equal(t, "Updates", FilterUpdates.String())
	assert.Equal(t, FilterMentions, filterKeys["5"])
	assert.Equal(t, "Mentions", FilterMentions.String())

	status := contacts[2]
	assert.Equal(t, "status", kindTag(status))
	assert.Equal(t, "status", chatKind(status))
	assert.Equal(t, "status updates", kindLabel(status))
	assert.True(t, manyAuthors(status))
	assert.Empty(t, chatPhone(status), "status@broadcast is not a phone number")

	channel, unnamed := contacts[3], contacts[4]
	assert.Equal(t, "channel", kindTag(channel))
	assert.Equal(t, "channel", chatKind(channel))
	assert.Equal(t, "channel", kindLabel(channel))
	assert.False(t, manyAuthors(channel), "a channel posts as itself")
	assert.Empty(t, chatPhone(channel), "a channel's ID is not a phone number")
	assert.Empty(t, chatPhone(unnamed))
	assert.Empty(t, FormatPeerLabel(mockChannel))
	assert.Equal(t, unnamedChannel, displayName(unnamed))
	assert.Equal(t, []string{"dm", "grp"}, []string{kindTag(contacts[0]), kindTag(contacts[1])})
}

func TestKeyFourListsStatusUpdatesAndChannels(t *testing.T) {
	h := newHarness(t, 120, 34)
	for _, k := range []string{"1", "2", "3"} {
		h.keys(k)
		names := chatNames(h.m.visibleChats())
		assert.NotContains(t, names, "Status", "filter %s leaves out status updates", k)
		assert.NotContains(t, names, "Terminal Tips", "filter %s leaves out channels", k)
		assert.NotContains(t, names, "Swift Parcel", "filter %s leaves out business accounts", k)
	}

	h.keys("4")
	require.Equal(t, mockUpdates, chatNames(h.m.visibleChats()))
	screen := h.screen()
	assert.Contains(t, screen, "filter: updates")
	assert.Contains(t, screen, "[status]")
	assert.Contains(t, screen, "[channel]")
	assert.Contains(t, screen, "Priya Raman: [image]", "the Status row says whose update is newest")
	assert.NotContains(t, screen, "+"+mockChannelID, "a channel's ID is not a phone number")

	h.keys("enter") // opens the status updates to read
	require.Equal(t, statusChatJID, h.m.activeChat)
	screen = h.screen()
	for _, poster := range []string{"Marcus Chen", "Elena García", "Priya Raman"} {
		assert.Contains(t, screen, "] "+poster, "each update shows who posted it")
	}
	assert.NotContains(t, screen, "] Status", "the chat's name is not anyone's")
	assert.Contains(t, screen, "status updates")
	assert.Contains(t, screen, "Unread: 8", "updates aren't counted as unread messages")

	h.open("Terminal Tips")
	screen = h.screen()
	assert.Contains(t, screen, "] Terminal Tips", "a channel's posts are the channel's")
	assert.Contains(t, screen, "ten git aliases")
	assert.NotContains(t, screen, "+"+mockChannelID)
	assert.NotContains(t, screen, unknownContact)
	assert.Contains(t, screen, "Unread: 8")
}

func TestUpdatesAreReadOnly(t *testing.T) {
	for _, tc := range []struct{ name, jid, note string }{
		{"Status", mockStatus, statusReadOnly},
		{"Terminal Tips", mockChannel, channelReadOnly},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, 120, 34)
			h.keys("4")
			h.open(tc.name)

			for _, k := range []string{"enter", "tab"} {
				h.keys(k)
				require.Equal(t, tc.jid, h.m.activeChat, "%s keeps the chat open", k)
				assert.NotEqual(t, "input", h.m.mode, "%s must not start writing", k)
				assert.Equal(t, tc.note, h.m.flash)
			}
			assert.Contains(t, h.bridge.Reads(), tc.jid, "opening it marks it seen")
			assert.Equal(t, 0, h.bridge.Unread(tc.jid))

			// Even if writing were reached some other way, nothing is posted
			h.m.mode = "input"
			h.typeText("oops")
			h.keys("enter")
			assert.Empty(t, h.bridge.Sends())
			assert.Equal(t, tc.note, h.m.flash)
		})
	}
	assert.Empty(t, readOnlyNote(mockPriya+"@s.whatsapp.net"))
	assert.Empty(t, readOnlyNote("120363000000000001@g.us"))
}

func TestUpdatesAreNeverNotified(t *testing.T) {
	now := time.Now()
	_, _, toNotify := splitUpdates([]types.Message{
		{ID: "1", ChatJID: statusChatJID, From: mockPriya, Text: "my status", Timestamp: now},
		{ID: "2", ChatJID: mockPriya + "@s.whatsapp.net", From: mockPriya, Text: "hi", Timestamp: now},
		{ID: "3", ChatJID: mockChannel, From: mockChannelID, Text: "new post", Timestamp: now},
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
	h.bridge.Inject(mockChannel, mockChannelID, "Tip: git switch - goes back to the last branch")
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	assert.Equal(t, 3, h.m.contacts[mockStatus].Unread, "the Status row still counts new updates")
	assert.Equal(t, 4, h.m.contacts[mockChannel].Unread, "the channel's row still counts new posts")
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

func TestSearchingForAnUpdateSwitchesToTheUpdatesFilter(t *testing.T) {
	h := newHarness(t, 120, 34)
	items := buildFinderItems(h.m.sidebar.contacts, "", nil, nil)
	details := map[string]string{}
	for _, it := range items {
		details[it.chatJID] = it.detail
	}
	assert.Equal(t, "status", details[statusChatJID], "status updates can be searched")
	assert.Equal(t, "channel", details[mockChannel], "channels can be searched")

	for _, jid := range []string{statusChatJID, mockChannel} {
		h.keys("1")
		h.run(h.m.jumpTo(finderItem{kind: finderChat, chatJID: jid}))
		assert.Equal(t, FilterUpdates, h.m.listOpts.Filter)
		assert.Equal(t, jid, h.m.activeChat)
		assert.Equal(t, mockUpdates, chatNames(h.m.visibleChats()))
	}
}
