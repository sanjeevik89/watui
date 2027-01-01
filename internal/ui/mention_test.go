package ui

import (
	"errors"
	"net/http/httptest"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/sanjeevik89/watui/internal/mockbridge"
	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Platform Team's members in the mock, as the list shows them.
const (
	jidMarcus = "15550100102@s.whatsapp.net"
	jidAisha  = "15550100105@s.whatsapp.net"
	jidJonas  = "15550100106@s.whatsapp.net"
	jidStray  = "15550100150@s.whatsapp.net"
)

// editKey is a key the message box edits with.
func (h *harness) editKey(t tea.KeyType, n int) {
	for range n {
		h.send(tea.KeyMsg{Type: t})
	}
}

func (h *harness) mentionLabels() []string {
	var out []string
	for _, mm := range h.m.mention.matches {
		out = append(out, mm.Label)
	}
	return out
}

// writeIn opens a chat and starts writing in it.
func (h *harness) writeIn(chat string) {
	h.t.Helper()
	h.open(chat)
	h.keys("tab")
	require.Equal(h.t, "input", h.m.mode)
}

func TestMentionListShowsTheGroupsMembers(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	h.typeText("Hi @")
	require.True(t, h.m.mention.open)
	assert.Equal(t, []string{"+15550100150", "Aisha Bello", "Jonas Weber", "Marcus Chen"}, h.mentionLabels(), "A-Z, without you")
	screen := h.screen()
	assert.Contains(t, screen, "▸ +15550100150")
	assert.Contains(t, screen, "Marcus Chen  +15550100102")
	assert.Contains(t, h.footer(), "[Enter/Tab]: Mention")
	assert.Contains(t, h.footer(), "[Esc]: Close")

	h.typeText("ma")
	assert.Equal(t, []string{"Marcus Chen"}, h.mentionLabels())
	h.editKey(tea.KeyBackspace, 2)
	h.typeText("WE")
	assert.Equal(t, []string{"Jonas Weber"}, h.mentionLabels(), "any word of the name, any case")
	h.editKey(tea.KeyBackspace, 2)
	h.typeText("1555010015")
	assert.Equal(t, []string{"+15550100150"}, h.mentionLabels(), "or the number")
	h.typeText("9")
	assert.False(t, h.m.mention.open, "nothing matches")
	h.editKey(tea.KeyBackspace, 11)
	assert.True(t, h.m.mention.open, "back to the bare @")
	h.editKey(tea.KeyBackspace, 1)
	assert.False(t, h.m.mention.open, "the @ is gone")

	h.typeText("me@x")
	assert.False(t, h.m.mention.open, "an @ inside a word isn't a mention")
}

func TestMentionAllSendsAGroupWideMention(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	h.typeText("Hi @all")
	require.True(t, h.m.mention.open)
	require.Len(t, h.m.mention.matches, 1)
	assert.True(t, h.m.mention.matches[0].All)
	assert.Contains(t, h.screen(), "Everyone (@all)")

	h.keys("enter")
	assert.Equal(t, "Hi @all ", h.m.input.Value())
	h.typeText("standup in 5")
	h.keys("enter")

	sends := h.bridge.Sends()
	require.Len(t, sends, 1)
	assert.True(t, sends[0].MentionAll)
	assert.Equal(t, "Hi @all standup in 5", sends[0].Wire)
	assert.Empty(t, sends[0].Mentions)
	assert.Empty(t, h.m.mention.pickedAll[h.m.activeChat], "sending forgets the @all pick")
}

func TestTypedAllWithoutSelectingIsPlainText(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	h.typeText("Hi @all")
	h.keys("esc")
	h.keys("enter")

	sends := h.bridge.Sends()
	require.Len(t, sends, 1)
	assert.False(t, sends[0].MentionAll)
}

func TestMentionKeysMoveTheListNotTheReply(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	h.typeText("@")
	require.True(t, h.m.mention.open)

	h.keys("down", "down")
	assert.Equal(t, 2, h.m.mention.sel)
	assert.Empty(t, h.m.replyToID, "↓ moved the list, not the reply")
	h.send(tea.KeyMsg{Type: tea.KeyCtrlP})
	assert.Equal(t, 1, h.m.mention.sel)
	h.send(tea.KeyMsg{Type: tea.KeyCtrlN})
	h.keys("down", "down", "down")
	assert.Equal(t, 3, h.m.mention.sel, "the selection stops at the last member")
	h.keys("up", "up", "up", "up", "up")
	assert.Equal(t, 0, h.m.mention.sel)
	assert.Empty(t, h.m.replyToID)

	h.keys("ctrl+up")
	assert.NotEmpty(t, h.m.replyToID, "Ctrl+↑ still picks a reply")
	assert.False(t, h.m.mention.open)

	h.typeText(" @")
	require.True(t, h.m.mention.open)
	h.keys("esc")
	assert.False(t, h.m.mention.open, "Esc closes the list")
	assert.Equal(t, "input", h.m.mode, "and stays in the box")
	assert.NotEmpty(t, h.m.replyToID, "and keeps the reply")
	h.typeText("j")
	assert.False(t, h.m.mention.open, "the same @ stays closed")
	h.typeText(" @")
	assert.True(t, h.m.mention.open, "a new @ opens it again")
}

func TestMentionInsertsTheNameAndSendsAMention(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	h.typeText("Hi @mar")
	h.keys("tab")
	assert.Equal(t, "Hi @Marcus Chen ", h.m.input.Value())
	assert.Equal(t, len([]rune("Hi @Marcus Chen ")), h.m.input.Position(), "the cursor is after the name")
	assert.False(t, h.m.mention.open)

	h.typeText("and @ai")
	h.keys("enter")
	assert.Equal(t, "Hi @Marcus Chen and @Aisha Bello ", h.m.input.Value(), "Enter inserts too")
	h.typeText("- lunch?")
	h.keys("enter")

	sends := h.bridge.Sends()
	require.Len(t, sends, 1)
	assert.Equal(t, "Hi @Marcus Chen and @Aisha Bello - lunch?", sends[0].Message)
	assert.ElementsMatch(t, []whatsapp.MentionRef{{JID: jidMarcus, Name: "Marcus Chen"}, {JID: jidAisha, Name: "Aisha Bello"}}, sends[0].Mentions)
	assert.Equal(t, "Hi @15550100102 and @15550100105 - lunch?", sends[0].Wire)
	assert.Contains(t, h.screen(), "Hi @Marcus Chen and @Aisha Bello - lunch?")
	assert.Empty(t, h.m.mention.picked[h.m.activeChat], "sending forgets the picks")
}

func TestMentionReplacesTheRestOfTheWord(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	h.typeText("Hi @marXX there")
	h.editKey(tea.KeyLeft, 8)
	require.Equal(t, []string{"Marcus Chen"}, h.mentionLabels())
	h.keys("tab")
	assert.Equal(t, "Hi @Marcus Chen there", h.m.input.Value())
	assert.Equal(t, len([]rune("Hi @Marcus Chen ")), h.m.input.Position())

	h.editKey(tea.KeyLeft, 3)
	assert.False(t, h.m.mention.open, "no list inside a picked name")
	h.editKey(tea.KeyLeft, 5)
	assert.False(t, h.m.mention.open, "nor right after its @")
}

func TestOnlyPickedMentionsStillInTheTextAreSent(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	h.typeText("@jon")
	h.keys("tab")
	h.editKey(tea.KeyBackspace, 3) // "@Jonas Web"
	h.typeText("! and @Marcus Chen by hand")
	h.keys("enter")
	sends := h.bridge.Sends()
	require.Len(t, sends, 1)
	assert.Equal(t, "@Jonas Web! and @Marcus Chen by hand", sends[0].Message)
	assert.Empty(t, sends[0].Mentions, "a cut-short pick and a typed name aren't mentions")
}

func TestAnErasedPickTypedAgainByHandIsPlainText(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	h.typeText("@mar")
	h.keys("tab")
	require.Equal(t, "@Marcus Chen ", h.m.input.Value())
	h.editKey(tea.KeyBackspace, 13)
	require.Empty(t, h.m.input.Value())
	assert.Empty(t, h.m.mention.picked[h.m.activeChat], "erasing the name forgets the pick")

	h.typeText("@Marcus")
	h.keys("esc")
	h.typeText(" Chen hi")
	h.keys("enter")
	sends := h.bridge.Sends()
	require.Len(t, sends, 1)
	assert.Empty(t, sends[0].Mentions, "a name typed by hand stays plain text")
	assert.Equal(t, "@Marcus Chen hi", sends[0].Wire)
}

func TestMentionPicksStayWithTheDraft(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	h.typeText("cc @jo")
	h.keys("tab")
	h.keys("esc")
	h.open("Priya Raman")
	h.open("Platform Team")
	h.keys("tab")
	assert.Equal(t, "cc @Jonas Weber ", h.m.input.Value())
	h.keys("enter")
	sends := h.bridge.Sends()
	require.Len(t, sends, 1)
	assert.Equal(t, []whatsapp.MentionRef{{JID: jidJonas, Name: "Jonas Weber"}}, sends[0].Mentions)
}

func TestNoMentionListOutsideGroups(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Priya Raman")
	h.typeText("@")
	assert.False(t, h.m.mention.open)
	assert.Empty(t, h.m.mention.loading, "nothing asked")
}

func TestMentionListWithAnOlderBridge(t *testing.T) {
	bridge := mockbridge.New(mockbridge.Options{MediaDir: t.TempDir(), NoGroupMembers: true})
	srv := httptest.NewServer(bridge.Handler())
	t.Cleanup(srv.Close)
	h := newHarnessAt(t, 160, 40, srv.URL, bridge)
	h.writeIn("Platform Team")
	h.typeText("Hi @")
	assert.False(t, h.m.mention.open)
	assert.Equal(t, "This bridge can't suggest group members; update watbridge", h.m.flash)

	h.typeText("x @")
	assert.Empty(t, h.m.flash, "said once")
	h.keys("enter")
	sends := bridge.Sends()
	require.Len(t, sends, 1)
	assert.Equal(t, "Hi @x @", sends[0].Message)
	assert.Empty(t, sends[0].Mentions)
}

func TestOlderBridgeDoesNotOfferUnsupportedAllMention(t *testing.T) {
	bridge := mockbridge.New(mockbridge.Options{MediaDir: t.TempDir(), NoGroupMembers: true})
	srv := httptest.NewServer(bridge.Handler())
	t.Cleanup(srv.Close)
	h := newHarnessAt(t, 160, 40, srv.URL, bridge)
	h.writeIn("Platform Team")
	h.typeText("Hi @all")

	assert.False(t, h.m.mention.open)
	assert.Empty(t, h.m.mention.pickedAll)
	h.keys("enter")
	sends := bridge.Sends()
	require.Len(t, sends, 1)
	assert.False(t, sends[0].MentionAll)
}

func TestMentionListShrinkingNeverPanics(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	h.typeText("@")
	h.keys("down", "down", "down")
	require.Equal(t, 3, h.m.mention.sel)
	h.typeText("a") // only Aisha Bello has a word starting with "a"
	assert.Equal(t, []string{"Aisha Bello"}, h.mentionLabels())
	assert.Equal(t, 0, h.m.mention.sel, "the selection stays on a row")
	h.keys("tab") // PR #39 panicked here
	assert.Equal(t, "@Aisha Bello ", h.m.input.Value())

	// Any mix of typing and list keys keeps the selection on a row
	for _, k := range []string{"@", "down", "j", "down", "down", "o", "tab", "@", "up", "m", "x", "@", "down", "tab"} {
		if len(k) == 1 {
			h.typeText(k)
		} else {
			h.keys(k)
		}
		if h.m.mention.open && len(h.m.mention.matches) > 0 {
			require.Less(t, h.m.mention.sel, len(h.m.mention.matches), "after %q", k)
		}
	}
}

func TestMentionAnswersForAnotherChatOrBeforeAReload(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	platform := h.m.activeChat
	h.typeText("@")
	require.True(t, h.m.mention.open)
	h.keys("esc", "esc")

	h.writeIn("Family")
	family := h.m.activeChat
	stale := groupMembersMsg{chat: platform, gen: h.m.mention.gen, members: []whatsapp.GroupMember{{JID: jidAisha, Name: "Someone Else"}}}
	h.send(stale)
	assert.False(t, h.m.mention.open, "another chat's members don't open a list here")

	h.keys("esc")
	h.keys("r")
	assert.Empty(t, h.m.mention.members, "r drops the members")
	h.send(groupMembersMsg{chat: family, gen: h.m.mention.gen - 1, err: errors.New("late")})
	assert.NotContains(t, h.m.flash, "late", "an answer from before the reload is dropped")
	assert.Empty(t, h.m.mention.failed)
}

func TestMentionListFitsTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {60, 18}, {160, 48}} {
		w, hgt := size[0], size[1]
		h := newHarness(t, w, hgt)
		h.writeIn("Platform Team")
		h.typeText("Hi @")
		require.True(t, h.m.mention.open)
		view := h.view()
		checkFrame(t, view, w, hgt, "mention list")
		assert.Contains(t, ansi.Strip(view), "Aisha Bello", "%dx%d", w, hgt)
		assert.Contains(t, ansi.Strip(view), "> Hi @", "%dx%d: the message box stays", w, hgt)
	}
}

func TestMentionLabelsAreUniqueAndSafe(t *testing.T) {
	got := mentionLabels([]whatsapp.GroupMember{
		{JID: "a@lid", Name: "Priya Raman", Phone: "+15550100101"},
		{JID: "b@lid", Name: "priya raman", Phone: "+15550100202"},
		{JID: "c@lid", Name: "Unknown contact"},
		{JID: "d@lid", Name: "Unknown contact"},
		{JID: "e@lid", Name: "Sam", Phone: "+15550109999"},
		{JID: "f@lid", Name: "Sam", Phone: "+15550119999"},
		{JID: "g@lid", Name: "Evil\x1b[31m\nName\u202e"},
		{JID: "h@lid", Name: "  ", Phone: "+15550100303"},
		{JID: "i@lid", Name: "Kim", Phone: "+19990000001"},
		{JID: "j@lid", Name: "Kim", Phone: "+12220009999"},
	})
	var labels []string
	for _, mm := range got {
		labels = append(labels, mm.Label)
	}
	assert.Equal(t, []string{
		"+15550100303", "Evil Name", "Kim (9999)", "Kim (0001)", "Priya Raman (0101)", "priya raman (0202)",
		"Sam (9999)", "Sam (9999) (2)", "Unknown contact", "Unknown contact (2)",
	}, labels)
}

func TestMentionTokenAndPickedMentions(t *testing.T) {
	for _, tc := range []struct {
		text   string
		cursor int
		start  int
		query  string
		ok     bool
	}{
		{"@", 1, 0, "", true},
		{"hi @ma", 6, 3, "ma", true},
		{"hi @ma there", 5, 3, "m", true},
		{"hi @ma there", 7, 0, "", false},
		{"me@x", 4, 0, "", false},
		{"@a@b", 4, 0, "", false},
		{"", 0, 0, "", false},
	} {
		start, query, ok := mentionToken([]rune(tc.text), tc.cursor)
		assert.Equal(t, tc.ok, ok, "%q at %d", tc.text, tc.cursor)
		if ok {
			assert.Equal(t, tc.start, start, "%q", tc.text)
			assert.Equal(t, tc.query, query, "%q", tc.text)
		}
	}

	m := Model{}
	m.mention.picked = map[string][]mentionPick{"g": {{JID: "1@s.whatsapp.net", Label: "Sam"}, {JID: "2@s.whatsapp.net", Label: "Sam Okafor"}}}
	names := func(text string) []string {
		var out []string
		for _, r := range m.pickedMentions("g", text) {
			out = append(out, r.Name)
		}
		return out
	}
	assert.Equal(t, []string{"Sam Okafor"}, names("@Sam Okafor hi"), "@Sam isn't found inside @Sam Okafor")
	assert.Equal(t, []string{"Sam Okafor", "Sam"}, names("@Sam and @Sam Okafor"))
	assert.Empty(t, names("@Samuel"))
	assert.Empty(t, names("@Sam\u0301 hi"), "a combining mark continues the name")
	assert.Equal(t, []string{"Sam"}, names("ok @Sam, @Sam!"))
	assert.Empty(t, names("Sam"))
}

func TestMentionListWhenTheBridgeFails(t *testing.T) {
	h := newHarness(t, 160, 40)
	h.writeIn("Platform Team")
	chat := h.m.activeChat
	h.m.mention.loading = map[string]bool{chat: true} // as if the bridge were still asked
	h.typeText("@")
	h.send(groupMembersMsg{chat: chat, gen: h.m.mention.gen, err: errors.New("Couldn't get the group's members: item-not-found")})
	assert.Equal(t, "✗ No member suggestions: Couldn't get the group's members: item-not-found", h.m.flash)
	assert.False(t, h.m.mention.open)

	h.typeText(" @")
	assert.False(t, h.m.mention.open, "not asked again")
	assert.Empty(t, h.m.mention.loading)
	assert.Empty(t, h.m.flash, "said once")

	h.keys("esc", "r", "tab")
	h.typeText(" @")
	assert.True(t, h.m.mention.open, "asked again after r")
	assert.Len(t, h.m.mention.matches, 4)
}

func TestMentionHelpRow(t *testing.T) {
	h := newHarness(t, 160, 48)
	h.keys("?")
	assert.Contains(t, h.screen(), "mention a group member")
}
