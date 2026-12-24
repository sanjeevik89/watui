package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/sanjeevik89/watui/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitUpdatesFollowsThePhonesMutes(t *testing.T) {
	now := time.Now()
	msgs := []types.Message{
		{ID: "1", ChatJID: "carol@s.whatsapp.net", Timestamp: now},                              // notify
		{ID: "2", ChatJID: "g@g.us", ChatMuted: true, From: "263", Timestamp: now},              // muted on the phone: no
		{ID: "3", ChatJID: statusChatJID, From: "263", Timestamp: now},                          // status update: no
		{ID: "4", ChatJID: "bob@s.whatsapp.net", ChatMuted: true, Timestamp: now},               // open chat, muted
		{ID: "5", ChatJID: "dave@s.whatsapp.net", ChatMuted: false, Timestamp: now},             // notify
		{ID: "6", ChatJID: "erin@s.whatsapp.net", ChatMuted: true, IsOwn: true, Timestamp: now}, // own: no
		{ID: "7", ChatJID: "120363000000000098@newsletter", Timestamp: now},                     // channel post: no
	}
	touched, incoming, notifyList := splitUpdates(msgs, "bob@s.whatsapp.net", now)
	assert.True(t, touched, "a muted open chat still reloads")
	assert.True(t, incoming, "and is still marked read")
	var ids []string
	for _, m := range notifyList {
		ids = append(ids, m.ID)
	}
	assert.Equal(t, []string{"1", "5"}, ids)
}

func TestNotificationLabel(t *testing.T) {
	soon := time.Now().Add(3 * time.Hour)
	assert.Equal(t, "on", notificationLabel(types.Contact{JID: "a@s.whatsapp.net"}))
	assert.Equal(t, "muted on your phone (always)", notificationLabel(types.Contact{JID: "g@g.us", Muted: true}))
	assert.Equal(t, "muted on your phone until "+formatTime(soon),
		notificationLabel(types.Contact{JID: "g@g.us", Muted: true, MutedUntil: soon}))
	assert.Equal(t, "off (status updates)", notificationLabel(types.Contact{JID: statusChatJID}))
	assert.Equal(t, "off (channel posts)", notificationLabel(types.Contact{JID: "120363000000000098@newsletter"}))
}

// jidNamed is the JID of the chat with the given name.
func (h *harness) jidNamed(name string) string {
	h.t.Helper()
	for jid, c := range h.m.contacts {
		if displayName(c) == name {
			return jid
		}
	}
	h.t.Fatalf("no chat named %q", name)
	return ""
}

// lineWith is the first screen line that mentions s.
func lineWith(screen, s string) string {
	for _, line := range strings.Split(screen, "\n") {
		if strings.Contains(line, s) {
			return line
		}
	}
	return ""
}

func TestNoNotificationForChatsMutedOnThePhone(t *testing.T) {
	var sounds int
	var toasts []string
	origSound, origDesktop := notifySound, notifyDesktop
	t.Cleanup(func() { notifySound, notifyDesktop = origSound, origDesktop })
	notifySound = func() { sounds++ }
	notifyDesktop = func(title, subtitle, body string) bool {
		toasts = append(toasts, title+": "+body)
		return true
	}

	h := newHarness(t, 140, 40)
	hikers := h.jidNamed("Weekend Hikers") // muted always
	books := h.jidNamed("Book Club")       // muted for 8 hours
	family := h.jidNamed("Family")
	require.True(t, h.m.contacts[hikers].Muted)
	require.True(t, h.m.contacts[hikers].MutedUntil.IsZero(), "muted always")
	require.True(t, h.m.contacts[books].Muted)
	require.WithinDuration(t, time.Now().Add(8*time.Hour), h.m.contacts[books].MutedUntil, time.Minute)
	require.False(t, h.m.contacts[family].Muted)
	unreadBefore := h.m.contacts[hikers].Unread

	h.run(h.m.pollUpdatesCmd(-1, 0)) // follow from now
	h.bridge.Inject(hikers, "4915550100303", "Trail is closed tomorrow")
	h.bridge.Inject(books, "819012345678", "Chapter 3 tonight")
	h.bridge.Inject(family, "919000000001", "Dinner at 7?")
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))

	assert.Equal(t, 1, sounds, "one sound, for the chat that isn't muted")
	require.Len(t, toasts, 1)
	assert.Equal(t, "Family: Dinner at 7?", toasts[0])

	// Muted chats still count unread messages, like on the phone
	assert.Equal(t, unreadBefore+1, h.m.contacts[hikers].Unread)
	screen := h.screen()
	assert.Contains(t, lineWith(screen, "Weekend Hikers"), "[muted]")
	assert.Contains(t, lineWith(screen, "Book Club"), "[muted]")
	assert.NotContains(t, lineWith(screen, "Family"), "[muted]")
}

func TestTheSidePaneSaysAChatIsMuted(t *testing.T) {
	h := newHarness(t, 140, 40)
	h.open("Weekend Hikers")
	h.keys("esc")
	assert.Contains(t, h.screen(), "muted on your phone (always)")

	h.open("Family")
	h.keys("esc")
	screen := h.screen()
	assert.NotContains(t, screen, "muted on your phone")
	assert.Contains(t, lineWith(screen, "notifications"), "notifications")
}
