package ui

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/sanjeevik89/watui/internal/config"
	"github.com/sanjeevik89/watui/internal/mockbridge"
	"github.com/sanjeevik89/watui/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// offlineModel builds a model whose bridge URL points at a closed server, so it
// always falls back to sample data no matter what runs on localhost:8080.
func offlineModel(t *testing.T) Model {
	t.Helper()
	srv := httptest.NewServer(nil)
	url := srv.URL
	srv.Close()

	m, err := NewModelWithConfig(&config.Config{
		BridgeURL:    url,
		SettingsPath: filepath.Join(t.TempDir(), "settings.json"),
		DownloadDir:  t.TempDir(),
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		m.cancel()
		ApplyPalette(PaletteByID(DefaultPaletteID))
	})
	return m
}

// readyModel is an offline model past the login screen at the given size.
func readyModel(t *testing.T, w, h int) Model {
	m := offlineModel(t)
	m.mode = "normal"
	m.authenticated = true
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(Model)
}

func key(s string) tea.KeyMsg {
	special := map[string]tea.KeyType{
		"enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab, "up": tea.KeyUp, "down": tea.KeyDown,
		"ctrl+k": tea.KeyCtrlK, "ctrl+o": tea.KeyCtrlO, "ctrl+up": tea.KeyCtrlUp, "ctrl+down": tea.KeyCtrlDown,
		"f2": tea.KeyF2, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd,
		"ctrl+u": tea.KeyCtrlU, "ctrl+d": tea.KeyCtrlD, "space": tea.KeySpace,
	}
	if arrow, ok := strings.CutPrefix(s, "alt+"); ok {
		k := key(arrow)
		k.Alt = true
		return k
	}
	if t, ok := special[s]; ok {
		return tea.KeyMsg{Type: t}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func press(m Model, keys ...string) Model {
	for _, k := range keys {
		next, _ := m.Update(key(k))
		m = next.(Model)
	}
	return m
}

func TestOfflineStartStaysOnLoginWithSampleData(t *testing.T) {
	m := offlineModel(t)
	assert.Equal(t, "login", m.mode)
	assert.False(t, m.live)
	assert.False(t, m.authenticated)
	assert.Len(t, m.sidebar.contacts, 10)
}

func TestTypingQInAMessageDoesNotQuit(t *testing.T) {
	m := press(readyModel(t, 100, 30), "j", "tab", "q")
	assert.Equal(t, "input", m.mode)
	assert.Equal(t, "q", m.input.Value())
}

func TestDraftsAreKeptPerChat(t *testing.T) {
	m := press(readyModel(t, 100, 30), "j") // Bob
	bob := m.activeChat
	m = press(m, "tab", "hello bob", "esc", "j") // leave the draft, move to Carol
	assert.NotEqual(t, bob, m.activeChat)
	assert.Equal(t, "", m.input.Value(), "Carol starts with an empty box")

	m = press(m, "k") // back to Bob
	assert.Equal(t, bob, m.activeChat)
	assert.Equal(t, "hello bob", m.input.Value())
}

func TestFilterUnreadAndSortKeys(t *testing.T) {
	m := readyModel(t, 100, 30)

	m = press(m, "3")
	assert.Equal(t, []string{"123456789@g.us"}, jids(m.visibleChats()))

	m = press(m, "2")
	assert.Len(t, m.visibleChats(), 9)

	m = press(m, "1", "u")
	for _, c := range m.visibleChats() {
		assert.Positive(t, c.Unread)
	}
	assert.Len(t, m.visibleChats(), 6)

	m = press(m, "o", "o")
	assert.Equal(t, SortAlpha, m.listOpts.Sort)
	assert.Equal(t, "Alice Johnson", m.visibleChats()[0].Name)
	view := m.View()
	assert.Contains(t, view, "sort: alpha")
	assert.Contains(t, view, "unread_only on")
	assert.Contains(t, view, "CHATS (all · unread · A-Z)")
}

func TestPaginationOpensTheChatOnTheNewPage(t *testing.T) {
	m := readyModel(t, 100, 30)
	var many []types.Contact
	now := time.Now()
	for i := 0; i < 25; i++ {
		many = append(many, types.Contact{
			JID:             fmt.Sprintf("%02d@s.whatsapp.net", i),
			Name:            fmt.Sprintf("Chat %02d", i),
			LastMessageTime: now.Add(-time.Duration(i) * time.Minute),
		})
	}
	m.setContacts(many)

	size := m.sidebar.pageSize
	require.Equal(t, m.dims().pageSize, size)
	require.Less(t, size, 13, "25 chats need three pages for this test")
	jid := func(i int) string { return fmt.Sprintf("%02d@s.whatsapp.net", i) }

	m = press(m, "n")
	assert.Equal(t, jid(size), m.activeChat)
	assert.Equal(t, 1, m.sidebar.currentPage)
	assert.Contains(t, m.View(), "page: 2/3")
	assert.Contains(t, m.View(), "- P2")

	m = press(m, "n")
	assert.Equal(t, jid(2*size), m.activeChat, "first chat of page 3")
	m = press(m, "k")
	assert.Equal(t, jid(2*size-1), m.activeChat, "k crosses back to the end of page 2")
	assert.Equal(t, 1, m.sidebar.currentPage)

	m = press(m, "p")
	assert.Equal(t, jid(0), m.activeChat)
}

func TestReplyPickMovesAndClears(t *testing.T) {
	m := press(readyModel(t, 100, 30), "j")
	msgs := m.messages[m.activeChat]
	require.NotEmpty(t, msgs)

	m = press(m, "K")
	assert.Equal(t, msgs[len(msgs)-1].ID, m.replyToID, "first pick is the newest message")
	m = press(m, "K")
	assert.Equal(t, msgs[len(msgs)-2].ID, m.replyToID)
	m = press(m, "J", "J")
	assert.Equal(t, "", m.replyToID, "moving past the newest clears the pick")

	// In the message box Esc clears the quote before leaving the box
	m = press(m, "tab", "up")
	assert.Contains(t, m.View(), "↪")
	m = press(m, "esc")
	assert.Equal(t, "", m.replyToID)
	assert.Equal(t, "input", m.mode)
	m = press(m, "esc")
	assert.Equal(t, "normal", m.mode)
}

func TestFinderOpensChatsAndJumpsToMessages(t *testing.T) {
	m := press(readyModel(t, 100, 30), "ctrl+k")
	require.True(t, m.finder.open)

	m = press(m, "carol", "enter")
	assert.False(t, m.finder.open)
	assert.Equal(t, "5555555555@s.whatsapp.net", m.activeChat)

	m = press(m, "/", "email")
	require.NotEmpty(t, m.finder.results)
	assert.Equal(t, finderMessage, m.finder.results[0].kind)
	want := m.finder.results[0].msgID
	m = press(m, "enter")
	assert.Equal(t, want, m.highlightID)
}

func TestFinderSelectsChatHiddenByFilter(t *testing.T) {
	m := press(readyModel(t, 100, 30), "3", "ctrl+k", "bob", "enter")
	assert.Equal(t, "9876543210@s.whatsapp.net", m.activeChat)
	assert.Equal(t, FilterAll, m.listOpts.Filter, "filter resets so the chat is selectable")
	assert.Equal(t, m.activeChat, m.selectedJID())
}

func TestThemePickerPreviewsSavesAndReverts(t *testing.T) {
	m := readyModel(t, 100, 30)

	m = press(m, "t", "down", "esc")
	assert.Equal(t, DefaultPaletteID, theme.ID, "Esc reverts the preview")
	assert.Equal(t, DefaultPaletteID, m.themeID)

	m = press(m, "t", "down", "enter")
	assert.Equal(t, Palettes[1].ID, m.themeID)
	assert.Equal(t, Palettes[1].ID, theme.ID)
	assert.Equal(t, Palettes[1].ID, config.LoadSettings(m.settingsPath).Theme)
}

// Every action has a key that Chromebook, Mac, Windows and compact (75%)
// keyboards all have, so nothing needs F-keys, PgUp/PgDn, Home/End or
// Ctrl/Alt+arrows.
func TestShortcutsWorkOnEveryKeyboard(t *testing.T) {
	m := press(readyModel(t, 80, 14), "t")
	require.True(t, m.picker.open, "t opens the theme picker")
	m = press(m, "t")
	require.False(t, m.picker.open, "t closes it again")

	// ↑ / ↓ move between chats, like j / k
	visible := m.visibleChats()
	m = press(m, "down")
	assert.Equal(t, visible[1].JID, m.activeChat)
	m = press(m, "down", "up")
	assert.Equal(t, visible[1].JID, m.activeChat)
	m = press(m, "up", "up")
	assert.Equal(t, visible[0].JID, m.activeChat)
	assert.Equal(t, 0, m.sidebar.selectedIdx, "↑ stops at the first chat")
	m = press(m, "down")

	msgs := m.messages[m.activeChat]
	require.GreaterOrEqual(t, len(msgs), 2)
	require.Greater(t, m.chatPane.TotalLineCount(), 2*m.chatPane.Height, "the transcript must scroll")

	// space / b page, ctrl+d / ctrl+u half page, g / G jump to either end
	m = press(m, "b")
	assert.False(t, m.chatPane.AtBottom(), "b pages up")
	assert.False(t, m.followBottom)
	up := m.chatPane.YOffset
	m = press(m, "ctrl+u")
	assert.Less(t, m.chatPane.YOffset, up, "ctrl+u goes up half a page")
	assert.GreaterOrEqual(t, m.chatPane.YOffset, up-m.chatPane.Height/2)
	m = press(m, "g")
	assert.True(t, m.chatPane.AtTop())
	m = press(m, "ctrl+d")
	assert.Equal(t, m.chatPane.Height/2, m.chatPane.YOffset, "ctrl+d goes down half a page")
	m = press(m, "space")
	assert.Equal(t, m.chatPane.Height/2+m.chatPane.Height, m.chatPane.YOffset, "space pages down")
	m = press(m, "G")
	assert.True(t, m.chatPane.AtBottom())
	assert.True(t, m.followBottom)

	// While typing, ↑ / ↓ pick the message to reply to and type nothing
	m = press(m, "tab", "up", "up")
	assert.Equal(t, "input", m.mode)
	assert.Equal(t, msgs[len(msgs)-2].ID, m.replyToID)
	assert.Equal(t, "", m.input.Value())
	m = press(m, "down")
	assert.Equal(t, msgs[len(msgs)-1].ID, m.replyToID)
	m = press(m, "down")
	assert.Equal(t, "", m.replyToID, "moving past the newest clears the pick")

	// Hints only advertise keys every keyboard has
	for name, view := range map[string]string{
		"list":   press(readyModel(t, 160, 30)).View(),
		"chat":   press(readyModel(t, 160, 30), "j").View(),
		"typing": press(readyModel(t, 160, 30), "j", "tab").View(),
	} {
		lines := strings.Split(view, "\n")
		footer := lines[len(lines)-1]
		for _, extra := range []string{"f2", "ctrl+↑", "alt+", "pgup", "pgdn", "home"} {
			assert.NotContains(t, footer, extra, "%s footer", name)
		}
	}
	for name, m := range map[string]Model{"list": readyModel(t, 80, 24), "chat": press(readyModel(t, 80, 24), "j")} {
		lines := strings.Split(m.View(), "\n")
		assert.Contains(t, lines[len(lines)-1], "[?]: Help", "%s footer at 80 columns", name)
	}
	help := press(readyModel(t, 80, 24), "?").View()
	for _, want := range []string{"space / b", "ctrl+d / u", "g / G", "↑ ↓  k j", helpExtras} {
		assert.Contains(t, help, want)
	}
}

// The F-key, PgUp/PgDn, Home/End and Ctrl/Alt+arrow forms still work as extras.
func TestOptionalKeysStillWork(t *testing.T) {
	m := press(readyModel(t, 80, 14), "f2")
	require.True(t, m.picker.open)
	m = press(m, "f2", "j")
	require.False(t, m.picker.open)
	msgs := m.messages[m.activeChat]

	m = press(m, "pgup")
	assert.False(t, m.chatPane.AtBottom(), "pgup pages up")
	assert.False(t, m.followBottom)
	m = press(m, "home")
	assert.True(t, m.chatPane.AtTop())
	m = press(m, "pgdown")
	assert.Equal(t, m.chatPane.Height, m.chatPane.YOffset, "pgdown pages down")
	m = press(m, "end")
	assert.True(t, m.chatPane.AtBottom())
	assert.True(t, m.followBottom)

	m = press(m, "ctrl+up")
	assert.Equal(t, msgs[len(msgs)-1].ID, m.replyToID)
	m = press(m, "tab", "alt+up")
	assert.Equal(t, msgs[len(msgs)-2].ID, m.replyToID)
	m = press(m, "ctrl+down", "alt+down")
	assert.Equal(t, "", m.replyToID)
}

func TestSavedThemeIsAppliedOnStartup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	require.NoError(t, config.SaveSettings(path, config.Settings{Theme: "nord"}))
	t.Cleanup(func() { ApplyPalette(PaletteByID(DefaultPaletteID)) })

	m, err := NewModelWithConfig(&config.Config{BridgeURL: "http://127.0.0.1:1", SettingsPath: path})
	require.NoError(t, err)
	defer m.cancel()
	assert.Equal(t, "nord", m.themeID)
	assert.Equal(t, "nord", theme.ID)
}

func TestSplitUpdates(t *testing.T) {
	now := time.Now()
	msgs := []types.Message{
		{ID: "1", ChatJID: "carol@s.whatsapp.net", Timestamp: now},                       // notify
		{ID: "2", ChatJID: "eve@s.whatsapp.net", IsOwn: true, Timestamp: now},            // own: no
		{ID: "3", ChatJID: "bob@s.whatsapp.net", Timestamp: now},                         // open chat: no
		{ID: "4", ChatJID: "frank@s.whatsapp.net", Timestamp: now.Add(-1 * time.Hour)},   // history: no
		{ID: "5", ChatJID: "g@g.us", Timestamp: now.Add(-30 * time.Second), From: "263"}, // notify
	}
	touched, incoming, notifyList := splitUpdates(msgs, "bob@c.us", now)
	assert.True(t, touched)
	assert.True(t, incoming)
	assert.Equal(t, []string{"1", "5"}, []string{notifyList[0].ID, notifyList[1].ID})
}

func TestNotifyCmdPlaysOneSoundAndCapsToasts(t *testing.T) {
	sounds := 0
	var toasts []string
	origSound, origDesktop := notifySound, notifyDesktop
	t.Cleanup(func() { notifySound, notifyDesktop = origSound, origDesktop })
	notifySound = func() { sounds++ }
	notifyDesktop = func(title, subtitle, body string) bool {
		toasts = append(toasts, title+"|"+subtitle+"|"+body)
		return true
	}

	msgs := []types.Message{
		{ChatJID: "g@g.us", ChatName: "Team", From: "263", Text: "hi all"},
		{ChatJID: "1@s.whatsapp.net", ChatName: "1@s.whatsapp.net", MediaType: "image"},
		{ChatJID: "2@s.whatsapp.net", ChatName: "Bea", Text: "x"},
		{ChatJID: "3@s.whatsapp.net", ChatName: "Cy", Text: "y"},
	}
	notifyCmd(msgs)()
	assert.Equal(t, 1, sounds)
	require.Len(t, toasts, maxDesktopToasts)
	assert.Equal(t, "Team|+263|hi all", toasts[0])
	assert.Equal(t, "+1||[image]", toasts[1], "unknown chat names fall back to the phone number")
}

func TestUpdatesAdvanceCursorAndInvalidateOtherChats(t *testing.T) {
	m := press(readyModel(t, 100, 30), "j")
	m.live = true
	other := "5555555555@s.whatsapp.net"
	require.Contains(t, m.messages, other)

	next, cmd := m.Update(updatesMsg{after: 4, cursor: 9, messages: []types.Message{
		{ID: "x", ChatJID: other, Timestamp: time.Now().Add(-time.Hour)},
	}})
	m = next.(Model)
	assert.NotNil(t, cmd)
	assert.Equal(t, int64(9), m.updateCursor)
	assert.NotContains(t, m.messages, other, "stale cache is dropped and reloads on open")
	assert.True(t, m.connected)
}

func TestMediaDownloadAndOpenFeedback(t *testing.T) {
	m := press(readyModel(t, 100, 30), "j")
	m = press(m, "d")
	assert.Contains(t, m.flash, "No media")
	m = press(m, "ctrl+o")
	assert.Contains(t, m.flash, "Nothing downloaded yet")

	m.messages[m.activeChat] = append(m.messages[m.activeChat],
		types.Message{ID: "media1", MediaType: "image", Timestamp: time.Now()})
	m = press(m, "d")
	assert.Contains(t, m.flash, "needs the bridge")
	assert.Contains(t, m.View(), "[image]")
	assert.Contains(t, m.View(), "[d to download]")

	var opened string
	orig := openFile
	t.Cleanup(func() { openFile = orig })
	openFile = func(p string) bool { opened = p; return true }

	next, _ := m.Update(mediaDownloadedMsg{msgID: "media1", path: "/tmp/watui/a.jpg"})
	m = next.(Model)
	assert.Contains(t, m.View(), "[saved · Ctrl+O to open]")
	m = press(m, "ctrl+o")
	assert.Equal(t, "/tmp/watui/a.jpg", opened)
}

func TestCopyIntoDir(t *testing.T) {
	src := filepath.Join(t.TempDir(), "bridge.jpg")
	require.NoError(t, os.WriteFile(src, []byte("jpeg"), 0o644))
	dir := filepath.Join(t.TempDir(), "downloads", "watui")

	dest, err := copyIntoDir(src, dir, "photo.jpg")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "photo.jpg"), dest)
	data, err := os.ReadFile(dest)
	require.NoError(t, err)
	assert.Equal(t, "jpeg", string(data))
}

func TestCopyIntoDirKeepsOtherFilesWithTheSameName(t *testing.T) {
	bridge := t.TempDir()
	dir := filepath.Join(t.TempDir(), "watui")
	first := filepath.Join(bridge, "A-image_20261224_193331.jpg")
	second := filepath.Join(bridge, "B-image_20261224_193331.jpg")
	require.NoError(t, os.WriteFile(first, []byte("first photo"), 0o644))
	require.NoError(t, os.WriteFile(second, []byte("second photo"), 0o644))

	a, err := copyIntoDir(first, dir, "image_20261224_193331.jpg")
	require.NoError(t, err)
	b, err := copyIntoDir(second, dir, "image_20261224_193331.jpg")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "image_20261224_193331.jpg"), a)
	assert.Equal(t, filepath.Join(dir, "image_20261224_193331 (1).jpg"), b)
	da, _ := os.ReadFile(a)
	db, _ := os.ReadFile(b)
	assert.Equal(t, "first photo", string(da))
	assert.Equal(t, "second photo", string(db))

	// Downloading the same media again reuses its copy
	again, err := copyIntoDir(second, dir, "image_20261224_193331.jpg")
	require.NoError(t, err)
	assert.Equal(t, b, again)
	entries, _ := os.ReadDir(dir)
	assert.Len(t, entries, 2)
}

func TestAuthCompleteKeepsYouInTheMessageBox(t *testing.T) {
	m := press(readyModel(t, 100, 30), "j", "tab")
	next, _ := m.Update(authCompleteMsg{jid: "me@s.whatsapp.net"})
	assert.Equal(t, "input", next.(Model).mode)
}

func TestChatReloadKeepsSelectionOnTheSameChat(t *testing.T) {
	m := press(readyModel(t, 100, 30), "j", "j") // Carol
	carol := m.selectedJID()

	reordered := append([]types.Contact{m.contacts[carol]}, m.sidebar.contacts...)
	reordered[0].LastMessageTime = time.Now().Add(time.Minute)
	next, _ := m.Update(chatsLoadedMsg{contacts: dedupe(reordered)})
	m = next.(Model)
	assert.Equal(t, carol, m.selectedJID())
	assert.Equal(t, 0, m.sidebar.selectedIdx)
	assert.True(t, m.live)
}

func dedupe(cs []types.Contact) []types.Contact {
	seen := map[string]bool{}
	var out []types.Contact
	for _, c := range cs {
		if !seen[c.JID] {
			seen[c.JID] = true
			out = append(out, c)
		}
	}
	return out
}

func TestMentionsFilterShowsGroupsInTheChatList(t *testing.T) {
	h := newHarness(t, 120, 34)

	h.keys("5")
	require.Equal(t, FilterMentions, h.m.listOpts.Filter)
	require.Len(t, h.m.visibleChats(), 2)
	group := h.m.visibleChats()[0]
	assert.Equal(t, "Platform Team", displayName(group))
	assert.Equal(t, "@You can take a look at the test logs?", group.LastMsg)
	family := h.m.visibleChats()[1]
	assert.Equal(t, "Family", displayName(family), "a reply to your message counts too")
	assert.Equal(t, "↪ Lovely ❤️ 1pm", family.LastMsg)

	screen := h.screen()
	assert.Contains(t, screen, "filter: mentions")
	assert.Contains(t, screen, "Platform Team")
	assert.Contains(t, screen, "@You can take a look at the tes")
	assert.Contains(t, screen, "↪ Lovely")
	assert.NotContains(t, screen, "Enter: open chat at message")

	h.keys("enter")
	assert.Equal(t, "120363000000000001@g.us", h.m.activeChat)
	assert.Empty(t, h.m.highlightID, "opening a filtered group uses normal chat navigation")
}

const (
	mockBookClub = "120363000000000004@g.us"
	mockFlat     = "120363000000000005@g.us"
)

// A new mention of you, or reply to you, joins the filter as soon as it arrives,
// before the bridge is asked again.
func TestMentionsAndRepliesToYouJoinTheFilterLive(t *testing.T) {
	m := readyModel(t, 120, 34)
	m.sidebar.contacts = []types.Contact{
		{JID: mockBookClub, Name: "Book Club", IsGroup: true},
		{JID: mockFlat, Name: "Flat 4B", IsGroup: true},
		{JID: "family@g.us", Name: "Family", IsGroup: true},
		{JID: "15550100107@s.whatsapp.net", Name: "Mei"},
	}
	m.listOpts.Filter = FilterMentions
	now := time.Now()
	next, _ := m.Update(updatesMsg{after: 4, cursor: 9, messages: []types.Message{
		{ID: "reply", ChatJID: mockBookClub, Text: "Good pick!", QuotedText: "Piranesi?", QuotedOwn: true, Timestamp: now},
		{ID: "mention", ChatJID: mockFlat, Text: "@You bins tonight?", MentionedMe: true, Timestamp: now},
		{ID: "theirs", ChatJID: "family@g.us", Text: "Nice", QuotedText: "Count me in!", Timestamp: now},
		{ID: "mine", ChatJID: "family@g.us", Text: "Thanks", QuotedOwn: true, IsOwn: true, Timestamp: now},
		{ID: "direct", ChatJID: "15550100107@s.whatsapp.net", Text: "Sure", QuotedOwn: true, Timestamp: now},
	}})
	m = next.(Model)

	previews := map[string]string{}
	for _, c := range m.visibleChats() {
		previews[displayName(c)] = c.LastMsg
	}
	assert.Equal(t, map[string]string{"Book Club": "↪ Good pick!", "Flat 4B": "@You bins tonight?"}, previews,
		"replies to others, your own messages and direct chats stay out")

	// A redelivered update is not listed twice
	next, _ = m.Update(updatesMsg{after: 9, cursor: 10, messages: []types.Message{
		{ID: "mention", ChatJID: mockFlat, Text: "@You bins tonight?", MentionedMe: true, Timestamp: now},
	}})
	assert.Len(t, next.(Model).mentions.items, 2)
}

// The bridge flags a mention just after it stores the message, so the first
// look at a new group message may miss it: the filter asks the bridge again.
func TestMentionsFilterAsksAgainWhenAGroupGetsAMessage(t *testing.T) {
	h := newHarness(t, 120, 34)
	h.keys("5")
	require.Len(t, h.m.visibleChats(), 2)

	stored := h.bridge.InjectMessage(mockbridge.Message{ChatJID: mockBookClub, From: "15550100107",
		Text: "@You what did you think?", MentionedMe: true})
	unflagged := types.Message{ID: stored.ID, ChatJID: mockBookClub, From: "15550100107",
		Text: stored.Text, Timestamp: stored.Time}
	h.send(updatesMsg{after: h.m.updateCursor, cursor: h.m.updateCursor + 1, messages: []types.Message{unflagged}})

	names := chatNames(h.m.visibleChats())
	assert.Contains(t, names, "Book Club")
}

func TestMentionsFilterSaysWhenNothingIsForYou(t *testing.T) {
	m := readyModel(t, 120, 34)
	m.sidebar.contacts = []types.Contact{{JID: "group@g.us", Name: "Team", IsGroup: true}}
	m.mentions.items = []types.Message{
		{ID: "theirs", ChatJID: "group@g.us", Text: "Nice", QuotedText: "Hi", Timestamp: time.Now()},
	}
	m.listOpts.Filter = FilterMentions
	assert.Empty(t, m.visibleChats())
	assert.Contains(t, ansi.Strip(m.View()), "No mentions or replies yet.")
}

// 6 lists the chats archived on your phone, and only it does; 7 lists the
// community groups, which leave 3 (groups) for it.
func TestArchivedAndCommunitiesHaveKeysSixAndSeven(t *testing.T) {
	h := newHarness(t, 120, 34)
	for _, k := range []string{"1", "2", "3", "4", "5", "7"} {
		h.keys(k)
		assert.NotContains(t, chatNames(h.m.visibleChats()), "Old Project", "filter %s leaves out archived chats", k)
	}
	h.keys("1")
	assert.Contains(t, chatNames(h.m.visibleChats()), "Riverside Residents")
	h.keys("3")
	assert.NotContains(t, chatNames(h.m.visibleChats()), "Riverside Residents", "community groups have their own filter")
	assert.Contains(t, chatNames(h.m.visibleChats()), "Family")

	h.keys("6")
	require.Equal(t, FilterArchived, h.m.listOpts.Filter)
	assert.Equal(t, []string{"Old Project"}, chatNames(h.m.visibleChats()))
	assert.Contains(t, h.screen(), "filter: archived")

	h.keys("7")
	require.Equal(t, FilterCommunities, h.m.listOpts.Filter)
	assert.Equal(t, []string{"Riverside Residents"}, chatNames(h.m.visibleChats()))
	screen := h.screen()
	assert.Contains(t, screen, "filter: communities")
	assert.Contains(t, screen, "community group")
}

// Searching for an archived chat switches to Archived, the only filter that lists it.
func TestSearchingForAnArchivedChatSwitchesToArchived(t *testing.T) {
	h := newHarness(t, 120, 34)
	h.keys("ctrl+k")
	h.typeText("old project")
	h.keys("enter")
	assert.Equal(t, FilterArchived, h.m.listOpts.Filter)
	assert.Equal(t, "Old Project", displayName(h.m.contacts[h.m.activeChat]))
	assert.Equal(t, h.m.activeChat, h.m.selectedJID())
}

func TestFilterFiveSwitchesBetweenMentionsAndOtherChatFilters(t *testing.T) {
	h := newHarness(t, 120, 34)
	h.keys("5")
	require.Equal(t, FilterMentions, h.m.listOpts.Filter)
	assert.Contains(t, h.screen(), "filter: mentions")

	h.keys("4")
	assert.Equal(t, FilterUpdates, h.m.listOpts.Filter)
	assert.Contains(t, h.screen(), "filter: updates")

	h.keys("5")
	assert.Equal(t, FilterMentions, h.m.listOpts.Filter)
	assert.Contains(t, h.screen(), "filter: mentions")
}

func TestMentionsFilterUsesLatestMentionPerGroup(t *testing.T) {
	m := readyModel(t, 120, 34)
	older := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.Local)
	newer := older.Add(time.Hour)
	m.sidebar.contacts = []types.Contact{
		{JID: "group@g.us", Name: "Team", IsGroup: true},
		{JID: "other@g.us", Name: "Other group", IsGroup: true},
		{JID: "person@s.whatsapp.net", Name: "Person"},
	}
	m.mentions.items = []types.Message{
		{ID: "old", ChatJID: "group@g.us", Text: "Earlier mention", Timestamp: older, MentionedMe: true},
		{ID: "new", ChatJID: "group@g.us", Text: "Latest mention", Timestamp: newer, MentionedMe: true},
		{ID: "own", ChatJID: "other@g.us", Text: "My own mention", Timestamp: newer, MentionedMe: true, IsOwn: true},
	}
	m.listOpts.Filter = FilterMentions

	visible := m.visibleChats()
	require.Len(t, visible, 1)
	assert.Equal(t, "Team", displayName(visible[0]))
	assert.Equal(t, "Latest mention", visible[0].LastMsg)
	assert.True(t, visible[0].LastMessageTime.Equal(newer))
}

func TestLayoutFitsTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}, {140, 45}} {
		w, h := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", w, h), func(t *testing.T) {
			m := press(readyModel(t, w, h), "j", "tab", "up")
			next, _ := m.Update(mediaDownloadedMsg{msgID: "x", path: "/tmp/a.jpg"}) // sets a flash line
			m = next.(Model)
			require.NotEmpty(t, m.flash)
			for name, view := range map[string]string{
				"chat":   m.View(),
				"finder": press(m, "ctrl+k").View(),
				"picker": press(m, "esc", "esc", "t").View(),
				"help":   press(m, "esc", "esc", "?").View(),
				"list":   press(m, "esc", "esc", "esc").View(),
			} {
				lines := strings.Split(view, "\n")
				assert.Equal(t, h, len(lines), "%s view must fill the terminal exactly", name)
				assert.Contains(t, lines[0], "WaTUI", "%s view starts with the top bar", name)
				assert.NotEmpty(t, strings.TrimSpace(lines[len(lines)-1]), "%s view ends with the footer", name)
				for _, line := range strings.Split(view, "\n") {
					assert.LessOrEqual(t, lipgloss.Width(line), w, "%s view line too wide: %q", name, line)
				}
			}
		})
	}
}
