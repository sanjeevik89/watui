package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/sanjeevik89/watui/internal/mockbridge"
	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/sanjeevik89/watui/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pick makes the message for which ok is true the picked one.
func (h *harness) pick(ok func(types.Message) bool) types.Message {
	h.t.Helper()
	for _, msg := range h.m.messages[h.m.activeChat] {
		if ok(msg) {
			h.m.replyToID = msg.ID
			return msg
		}
	}
	h.t.Fatal("no such message")
	return types.Message{}
}

// find types a chat's name into the Forward box, after clearing what was typed.
func (h *harness) find(name string) {
	h.t.Helper()
	h.keys("ctrl+u")
	h.typeText(name)
	require.NotEmpty(h.t, h.m.forward.results, "no chat matches %q", name)
	require.Equal(h.t, name, h.m.forward.results[0].label)
}

func TestForwardToTwoChats(t *testing.T) {
	h := newHarness(t, 140, 40)
	h.open("Priya Raman")
	priya := h.m.activeChat
	msgs := h.m.messages[priya]
	newest := msgs[len(msgs)-1]
	require.False(t, newest.IsOwn)

	h.keys("f") // no pick: the newest message
	require.True(t, h.m.forward.open)
	screen := h.screen()
	assert.Contains(t, screen, " Forward ")
	assert.Contains(t, screen, "FORWARD · Choose chats")
	assert.Contains(t, screen, "↪ Priya Raman: Can you let Sam know?")
	for _, it := range h.m.forward.items {
		assert.True(t, forwardable(it.chatJID), "%s is listed", it.label)
	}
	assert.NotContains(t, labels(h.m.forward.items), "Status")
	assert.NotContains(t, labels(h.m.forward.items), "Terminal Tips")

	h.find("Marcus Chen")
	h.keys("tab")
	h.find("Platform Team")
	h.keys("tab")
	screen = h.screen()
	assert.Contains(t, screen, "To: Marcus, Platform Team (2/5)")
	assert.Contains(t, screen, "✓ Platform Team")

	h.keys("enter")
	assert.False(t, h.m.forward.open)
	marcus, platform := h.jidNamed("Marcus Chen"), h.jidNamed("Platform Team")
	assert.Equal(t, []mockbridge.ForwardRecord{{ChatJID: priya, MessageID: newest.ID, To: []string{marcus, platform}}}, h.bridge.Forwards())
	assert.Equal(t, "✓ Forwarded to Marcus Chen, Platform Team", h.m.flash)

	// The copy is in Marcus's chat, labelled like the phone does
	h.open("Marcus Chen")
	last := h.m.messages[marcus][len(h.m.messages[marcus])-1]
	assert.Equal(t, newest.Text, last.Text)
	assert.True(t, last.IsOwn)
	assert.Equal(t, 1, last.ForwardingScore)
	assert.Contains(t, h.screen(), "[forwarded] Can you let Sam know?")
}

func labels(items []finderItem) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.label)
	}
	return out
}

func TestForwardTheHighlightedChatAndTheOpenOne(t *testing.T) {
	h := newHarness(t, 140, 40)
	h.open("Priya Raman")
	priya := h.m.activeChat
	own := h.pick(func(m types.Message) bool { return m.IsOwn && m.QuotedText == "" })

	h.keys("f")
	assert.Contains(t, h.screen(), "↪ You: "+own.Text)
	h.find("Priya Raman")
	assert.Contains(t, h.screen(), "Enter: send to this one")
	h.keys("enter") // nothing marked: the highlighted chat
	require.Len(t, h.bridge.Forwards(), 1)
	assert.Equal(t, []string{priya}, h.bridge.Forwards()[0].To)

	// Your own message goes as a plain copy, and shows in the open chat at once
	last := h.m.messages[priya][len(h.m.messages[priya])-1]
	assert.Equal(t, own.Text, last.Text)
	assert.Zero(t, last.ForwardingScore)
	assert.Equal(t, own.ID, h.m.replyToID, "the pick stays, as after d")
}

func TestForwardLimitsAsYouMark(t *testing.T) {
	h := newHarness(t, 140, 40)

	// Forwarded many times: one chat
	h.open("Lucía Romero")
	h.pick(func(m types.Message) bool { return m.ForwardingScore >= manyForwards })
	h.keys("f")
	assert.Contains(t, h.screen(), "[forwarded many times] Forward this")
	h.find("Marcus Chen")
	h.keys("tab")
	h.find("Priya Raman")
	h.keys("tab")
	assert.Equal(t, "A message forwarded many times can go to one chat at a time", h.m.forward.note)
	assert.Contains(t, h.screen(), "can go to one chat at a time")
	assert.Len(t, h.m.forward.marked, 1)
	h.find("Marcus Chen")
	h.keys("tab")
	assert.Empty(t, h.m.forward.marked, "Tab unmarks")
	h.keys("esc")
	assert.False(t, h.m.forward.open)
	assert.Empty(t, h.bridge.Forwards())

	// Forwarded once: five chats, one group among them
	h.open("Priya Raman")
	priya := h.m.activeChat
	from := strings.TrimSuffix(priya, "@s.whatsapp.net")
	h.bridge.InjectMessage(mockbridge.Message{ChatJID: priya, From: from, Text: "pass it on", ForwardingScore: 1})
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	h.pick(func(m types.Message) bool { return m.Text == "pass it on" })
	require.Equal(t, 1, h.m.messages[priya][indexOfMessage(h.m.messages[priya], h.m.replyToID)].ForwardingScore)
	h.keys("f")
	for _, name := range []string{"Platform Team", "Book Club"} {
		h.find(name)
		h.keys("tab")
	}
	assert.Equal(t, "A forwarded message can go to one group at a time", h.m.forward.note)
	for _, name := range []string{"Marcus Chen", "Mei Tanaka", "Sam Okafor", "Lucía Romero", "Jonas Weber"} {
		h.find(name)
		h.keys("tab")
	}
	assert.Len(t, h.m.forward.marked, 5)
	assert.Equal(t, "A message can be forwarded to up to 5 chats at once", h.m.forward.note)
	h.keys("enter")
	require.Len(t, h.bridge.Forwards(), 1)
	assert.Len(t, h.bridge.Forwards()[0].To, 5)
}

func TestForwardRefusals(t *testing.T) {
	h := newHarness(t, 140, 40)
	h.open("Mei Tanaka")
	h.pick(func(m types.Message) bool { return m.ViewOnce })
	h.keys("f")
	assert.False(t, h.m.forward.open)
	assert.Equal(t, "View-once media can't be forwarded", h.m.flash)

	// Forwarding from a status update is fine; only sending to one isn't
	h.keys("4")
	h.open("Status")
	h.keys("f")
	assert.True(t, h.m.forward.open)
	h.keys("esc")

	offline := press(readyModel(t, 100, 30), "j", "f")
	assert.False(t, offline.forward.open)
	assert.Equal(t, "Forwarding needs the bridge", offline.flash)
}

func TestForwardOneChatFailing(t *testing.T) {
	h := newHarness(t, 140, 40)
	h.bridge.FailForwardsTo(h.jidNamed("Platform Team"))
	h.open("Priya Raman")
	h.keys("f")
	h.find("Marcus Chen")
	h.keys("tab")
	h.find("Platform Team")
	h.keys("tab", "enter")
	assert.Equal(t, "✓ Forwarded to Marcus Chen · ✗ not to Platform Team (you're no longer in this group)", h.m.flash)
}

func TestForwardToAnOlderBridge(t *testing.T) {
	h := newHarness(t, 140, 40)
	mock := h.bridge.Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/forward" {
			http.NotFound(w, r) // watbridge 0.7.x
			return
		}
		mock.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	h.m.waClient = whatsapp.NewBridgeClient(srv.URL)
	h.open("Priya Raman")
	h.keys("f", "enter")
	assert.Equal(t, "✗ This bridge can't forward messages; update watbridge", h.m.flash)
}

func TestForwardHelpHintsAndFit(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.open("Priya Raman")
	h.keys("right")
	assert.Contains(t, h.footer(), "[f]: Forward")
	h.keys("?")
	assert.Contains(t, h.screen(), "forward a message")

	for _, size := range [][2]int{{80, 24}, {60, 18}, {160, 48}} {
		w, hgt := size[0], size[1]
		h := newHarness(t, w, hgt)
		h.open("Lucía Romero")
		h.pick(func(m types.Message) bool { return m.ForwardingScore > 0 })
		h.keys("f")
		screens := map[string]string{"open": h.view()}
		h.find("Marcus Chen")
		h.keys("tab")
		screens["marked"] = h.view()
		h.find("Priya Raman")
		h.keys("tab")
		screens["refused"] = h.view()
		assert.NotEmpty(t, h.m.forward.note)
		for name, view := range screens {
			lines := strings.Split(view, "\n")
			assert.Equal(t, hgt, len(lines), "%dx%d %s: frame height", w, hgt, name)
			for i, line := range lines {
				assert.LessOrEqual(t, ansi.StringWidth(line), w, "%dx%d %s: line %d too wide: %q", w, hgt, name, i, line)
			}
		}
	}
}

func TestForwardLimitRules(t *testing.T) {
	dm := func(n string) string { return n + "@s.whatsapp.net" }
	g1, g2 := "1@g.us", "2@g.us"
	assert.Equal(t, "", forwardLimit(0, []string{g1, g2, dm("1"), dm("2"), dm("3")}))
	assert.Contains(t, forwardLimit(0, []string{g1, g2, dm("1"), dm("2"), dm("3"), dm("4")}), "up to 5")
	assert.Equal(t, "", forwardLimit(4, []string{g1, dm("1"), dm("2"), dm("3"), dm("4")}))
	assert.Contains(t, forwardLimit(1, []string{g1, g2}), "one group")
	assert.Contains(t, forwardLimit(5, []string{dm("1"), dm("2")}), "one chat")
	assert.Equal(t, "", forwardLimit(9, []string{g1}))
	assert.False(t, forwardable("status@broadcast"))
	assert.False(t, forwardable("123@newsletter"))
	assert.False(t, forwardable("123@broadcast"))
	assert.True(t, forwardable(g1))
}
