package ui

import (
	"strings"
	"testing"

	"github.com/sanjeevik89/watui/internal/mockbridge"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// footer is the frame's last line, the key hints.
func (h *harness) footer() string {
	lines := strings.Split(h.screen(), "\n")
	return lines[len(lines)-1]
}

// → moves the focus from the chat list to the open chat's messages, where ↑ ↓
// pick a message and d downloads that one, even when it isn't the newest media
// in the chat. ← goes back to the chat list (issue #13).
func TestRightArrowFocusesTheMessages(t *testing.T) {
	h := newHarness(t, 140, 40)
	h.open("Priya Raman")
	jid := h.m.activeChat
	from := strings.TrimSuffix(jid, "@s.whatsapp.net")
	h.run(h.m.pollUpdatesCmd(-1, 0))
	older := h.bridge.InjectMessage(mockbridge.Message{ChatJID: jid, From: from, MediaType: "image", Filename: "trail.jpg"})
	caption := h.bridge.Inject(jid, from, "and the map")
	newer := h.bridge.InjectMessage(mockbridge.Message{ChatJID: jid, From: from, MediaType: "document", Filename: "route.pdf"})
	last := h.bridge.Inject(jid, from, "see you there")
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	msgs := h.m.messages[jid]
	require.Equal(t, last.ID, msgs[len(msgs)-1].ID)
	assert.Contains(t, h.footer(), "[→]: Messages", "the chat list says how to get there")

	h.keys("right")
	assert.True(t, h.m.previewFocus)
	assert.Equal(t, last.ID, h.m.replyToID, "→ picks the newest message")
	assert.Contains(t, h.footer(), "[←]: Chats")
	assert.Contains(t, h.footer(), "[↑↓]: Messages")
	assert.Contains(t, h.screen(), "Esc clear · ↑↓", "the pick bar names the keys that move it")

	h.keys("up", "up", "up")
	require.Equal(t, older.ID, h.m.replyToID)
	assert.Equal(t, jid, h.m.activeChat, "↑ moves through messages, not chats")
	h.keys("d")
	assert.Contains(t, h.m.mediaPaths, older.ID, "d downloads the picked message")
	assert.NotContains(t, h.m.mediaPaths, newer.ID, "not the newest media")
	assert.Contains(t, h.m.flash, "trail.jpg")

	h.keys("down")
	require.Equal(t, caption.ID, h.m.replyToID)
	h.keys("d")
	assert.Equal(t, "No media in this message", h.m.flash, "no fallback to some other media")

	h.keys("down", "down", "down", "down")
	assert.Equal(t, last.ID, h.m.replyToID, "↓ stops at the newest message")

	h.keys("left")
	assert.False(t, h.m.previewFocus)
	assert.Equal(t, last.ID, h.m.replyToID, "the pick stays, for Tab or d")
	assert.Contains(t, h.footer(), "[↑↓]: Chats")
	idx := h.m.sidebar.selectedIdx
	h.keys("down")
	assert.NotEqual(t, idx, h.m.sidebar.selectedIdx, "↓ moves through chats again")
	assert.NotEqual(t, jid, h.m.activeChat)
	assert.False(t, h.m.previewFocus)
}

func TestMessageFocusEscTabAndTyping(t *testing.T) {
	h := newHarness(t, 140, 40)
	h.keys("right")
	assert.False(t, h.m.previewFocus, "no chat open: → does nothing")

	h.open("Priya Raman")
	h.keys("right", "up")
	picked := h.m.replyToID
	require.NotEmpty(t, picked)

	// Esc leaves the messages and drops the pick
	h.keys("esc")
	assert.False(t, h.m.previewFocus)
	assert.Empty(t, h.m.replyToID)

	// Tab writes a reply to the picked message
	h.keys("right", "up")
	picked = h.m.replyToID
	h.keys("tab")
	assert.Equal(t, "input", h.m.mode)
	assert.False(t, h.m.previewFocus)
	assert.Equal(t, picked, h.m.replyToID, "Tab keeps the pick as the reply target")

	// While typing, ← and → move the cursor as before
	h.typeText("ab")
	h.keys("left", "right")
	assert.Equal(t, "input", h.m.mode)
	assert.False(t, h.m.previewFocus)
	assert.Equal(t, "ab", h.m.input.Value())

	// Esc clears the reply, then stops writing; → is back to focusing the messages
	h.keys("esc", "esc")
	require.NotEqual(t, "input", h.m.mode)
	h.keys("right")
	assert.True(t, h.m.previewFocus)

	// Opening another chat starts in the chat list again
	h.keys("left")
	h.open("Marcus Chen")
	assert.False(t, h.m.previewFocus)
}

// Status updates can't be replied to: the hints don't offer Tab, but → and d work.
func TestMessageFocusInAReadOnlyChat(t *testing.T) {
	h := newHarness(t, 140, 40)
	h.keys("4")
	h.open("Status")
	h.keys("right")
	assert.True(t, h.m.previewFocus)
	assert.NotContains(t, h.footer(), "Reply")
	assert.Contains(t, h.footer(), "[d]: Download")
}

func TestMessageFocusHintsFitAt80Columns(t *testing.T) {
	h := newHarness(t, 80, 24)
	h.open("Priya Raman")
	h.keys("right")
	assert.Contains(t, h.footer(), "[?]: Help")
	help := press(h.m, "?").View()
	assert.Contains(t, help, "pick a message (← back)")
}
