package ui

import (
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sanjeevik89/watui/internal/mockbridge"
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
	now := time.Now()
	soon := now.Add(3 * time.Hour)
	assert.Equal(t, "on", notificationLabel(types.Contact{JID: "a@s.whatsapp.net"}, now))
	assert.Equal(t, "muted on your phone (always)", notificationLabel(types.Contact{JID: "g@g.us", Muted: true}, now))
	assert.Equal(t, "muted on your phone until "+formatTime(soon),
		notificationLabel(types.Contact{JID: "g@g.us", Muted: true, MutedUntil: soon}, now))
	assert.Equal(t, "on", notificationLabel(types.Contact{JID: "g@g.us", Muted: true, MutedUntil: soon}, soon),
		"a timed mute ends on time")
	assert.Equal(t, "off (status updates)", notificationLabel(types.Contact{JID: statusChatJID}, now))
	assert.Equal(t, "off (channel posts)", notificationLabel(types.Contact{JID: "120363000000000098@newsletter"}, now))
}

// An older watbridge sends no mute at all: the side panes don't pretend to know.
func TestNotificationStateWithAnOlderBridge(t *testing.T) {
	m := Model{live: true}
	assert.Equal(t, "on (watbridge too old to report mutes)", m.notificationState(types.Contact{JID: "a@s.whatsapp.net"}))
	assert.Equal(t, "on", m.notificationState(types.Contact{JID: "a@s.whatsapp.net", MuteKnown: true}))
	assert.Equal(t, "off (status updates)", m.notificationState(types.Contact{JID: statusChatJID}))
	m.live = false
	assert.Equal(t, "on", m.notificationState(types.Contact{JID: "a@s.whatsapp.net"}), "sample data")
}

// stubNotify records sounds and desktop notifications instead of making them.
func stubNotify(t *testing.T) (sounds *int, toasts *[]string) {
	sounds, toasts = new(int), new([]string)
	origSound, origDesktop := notifySound, notifyDesktop
	t.Cleanup(func() { notifySound, notifyDesktop = origSound, origDesktop })
	notifySound = func() { *sounds++ }
	notifyDesktop = func(title, subtitle, body string) bool {
		*toasts = append(*toasts, title+": "+body)
		return true
	}
	return sounds, toasts
}

// fakeClock is the mock bridge's clock in tests that move time on. The harness
// calls the bridge from several goroutines, so it is atomic.
type fakeClock struct{ ns atomic.Int64 }

func newFakeClock(t time.Time) *fakeClock {
	c := &fakeClock{}
	c.ns.Store(t.UnixNano())
	return c
}

func (c *fakeClock) Now() time.Time      { return time.Unix(0, c.ns.Load()) }
func (c *fakeClock) Add(d time.Duration) { c.ns.Add(int64(d)) }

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
	soundsP, toastsP := stubNotify(t)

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

	sounds, toasts := *soundsP, *toastsP
	assert.Equal(t, 1, sounds, "one sound, for the chat that isn't muted")
	require.Len(t, toasts, 1)
	assert.Equal(t, "Family: Dinner at 7?", toasts[0])

	// Muted chats still count unread messages, like on the phone
	assert.Equal(t, unreadBefore+1, h.m.contacts[hikers].Unread)
	// The chat list doesn't tag muted chats: the side pane and search say so
	screen := h.screen()
	for _, name := range []string{"Weekend Hikers", "Book Club", "Family"} {
		line := lineWith(screen, name)
		require.NotEmpty(t, line, "%s isn't in the chat list", name)
		assert.NotContains(t, line, "muted", name)
	}
}

func TestSearchMarksMutedChats(t *testing.T) {
	h := newHarness(t, 140, 40)
	h.keys("ctrl+k")
	h.typeText("Book Club")
	assert.Contains(t, h.screen(), "Book Club grp muted")
	h.keys("ctrl+u")
	h.typeText("Family")
	screen := h.screen()
	assert.Contains(t, screen, "Family grp")
	assert.NotContains(t, screen, "Family grp muted")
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
	assert.Contains(t, screen, "notifications")
	assert.NotContains(t, screen, "too old", "the mock reports mutes like a current watbridge")
}

// Unmuting (or muting) on the phone takes effect without restarting anything:
// notifications follow it at once, and the labels within chatsRefresh.
func TestUnmutingOnThePhoneBringsNotificationsBack(t *testing.T) {
	sounds, toasts := stubNotify(t)
	h := newHarness(t, 140, 40)
	hikers := h.jidNamed("Weekend Hikers") // muted always
	h.run(h.m.pollUpdatesCmd(-1, 0))

	// The unmute alone sends no message: the next reload of the chat list shows it
	h.bridge.SetMute(hikers, 0)
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	assert.True(t, h.m.contacts[hikers].Muted, "the list isn't reloaded on every poll")
	h.m.chatsAsked = time.Now().Add(-chatsRefresh)
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	assert.False(t, h.m.contacts[hikers].Muted, "an idle poll reloads it after chatsRefresh")
	assert.Equal(t, "on", notificationLabel(h.m.contacts[hikers], h.m.now), "the side pane follows")

	h.bridge.Inject(hikers, "4915550100303", "Trail is open again")
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	assert.Equal(t, 1, *sounds, "notifies again")
	require.Len(t, *toasts, 1)
	assert.Contains(t, (*toasts)[0], "Trail is open again")

	// Muting again is just as live, even before the list reloads
	h.bridge.SetMute(hikers, -1)
	h.bridge.Inject(hikers, "4915550100303", "Bring water")
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	assert.Equal(t, 1, *sounds, "muted again: no sound")
	assert.Len(t, *toasts, 1)
	assert.True(t, h.m.contacts[hikers].Muted, "the message reloaded the list")
}

// A timed mute ends on time: the bridge stops reporting it, and the labels drop
// it even before the next reload.
func TestATimedMuteEndsOnTime(t *testing.T) {
	sounds, toasts := stubNotify(t)
	clock := newFakeClock(time.Now())
	bridge := mockbridge.New(mockbridge.Options{MediaDir: t.TempDir(), Now: clock.Now})
	srv := httptest.NewServer(bridge.Handler())
	t.Cleanup(srv.Close)
	h := newHarnessAt(t, 140, 40, srv.URL, bridge)
	books := h.jidNamed("Book Club") // muted for 8 hours
	h.run(h.m.pollUpdatesCmd(-1, 0))

	clock.Add(8*time.Hour - time.Minute)
	bridge.Inject(books, "819012345678", "Still on for tonight?")
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	assert.Equal(t, 0, *sounds, "a minute before the end: still muted")

	clock.Add(2 * time.Minute)
	bridge.Inject(books, "819012345678", "Chapter 4 tonight")
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	assert.Equal(t, 1, *sounds, "the mute has ended")
	require.Len(t, *toasts, 1)
	assert.Contains(t, (*toasts)[0], "Chapter 4 tonight")
	assert.False(t, h.m.contacts[books].Muted)
	assert.Equal(t, "on", notificationLabel(h.m.contacts[books], h.m.now), "the side pane follows")
}

func TestMuteLabelsEndWithTheMute(t *testing.T) {
	h := newHarness(t, 140, 40)
	books := h.jidNamed("Book Club")
	h.open("Book Club")
	h.keys("esc")
	require.Contains(t, h.screen(), "muted on your phone until")

	// Seen from the TUI's clock: the mute has ended, the list hasn't reloaded yet
	var contacts []types.Contact
	for _, c := range h.m.sidebar.contacts {
		if c.JID == books {
			c.MutedUntil = h.m.now.Add(-time.Second)
		}
		contacts = append(contacts, c)
	}
	h.m.setContacts(contacts)
	h.open("Book Club")
	h.keys("esc")
	assert.NotContains(t, h.screen(), "muted on your phone")
	h.keys("ctrl+k")
	h.typeText("Book Club")
	screen := h.screen()
	assert.Contains(t, screen, "Book Club grp")
	assert.NotContains(t, screen, "Book Club grp muted")
}
