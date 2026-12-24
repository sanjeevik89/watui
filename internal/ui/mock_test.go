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
	"github.com/muesli/termenv"
	"github.com/sanjeevik89/watui/internal/config"
	"github.com/sanjeevik89/watui/internal/mockbridge"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// harness runs the real model against the mock bridge over HTTP, executing the
// commands Update returns the way Bubble Tea would.
type harness struct {
	t      *testing.T
	m      Model
	bridge *mockbridge.Server
}

func newHarness(t *testing.T, w, h int) *harness {
	t.Helper()
	bridge := mockbridge.New(mockbridge.Options{MediaDir: t.TempDir(), AutoReply: true, ReplyDelay: 30 * time.Millisecond})
	srv := httptest.NewServer(bridge.Handler())
	t.Cleanup(srv.Close)
	return newHarnessAt(t, w, h, srv.URL, bridge)
}

func newHarnessAt(t *testing.T, w, h int, url string, bridge *mockbridge.Server) *harness {
	t.Helper()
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
	hs := &harness{t: t, m: m, bridge: bridge}
	hs.send(tea.WindowSizeMsg{Width: w, Height: h})
	hs.run(m.Init())
	return hs
}

// run executes cmds, feeding their messages back into Update. Commands that
// have not answered within the round's deadline (ticks, long polls, channel
// listeners) are dropped, like timers a test does not wait for.
func (h *harness) run(cmds ...tea.Cmd) {
	for round := 0; round < 40 && len(cmds) > 0; round++ {
		results := make(chan tea.Msg, len(cmds))
		pending := 0
		for _, c := range cmds {
			if c == nil {
				continue
			}
			pending++
			go func(c tea.Cmd) { results <- c() }(c)
		}
		cmds = nil
		deadline := time.After(250 * time.Millisecond)
	collect:
		for pending > 0 {
			select {
			case msg := <-results:
				pending--
				switch msg := msg.(type) {
				case nil, tea.QuitMsg:
				case tea.BatchMsg:
					cmds = append(cmds, msg...)
				default:
					next, cmd := h.m.Update(msg)
					h.m = next.(Model)
					cmds = append(cmds, cmd)
				}
			case <-deadline:
				break collect
			}
		}
	}
}

func (h *harness) send(msg tea.Msg) {
	next, cmd := h.m.Update(msg)
	h.m = next.(Model)
	h.run(cmd)
}

func (h *harness) keys(keys ...string) {
	for _, k := range keys {
		h.send(key(k))
	}
}

func (h *harness) typeText(s string) {
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
}

// open selects and opens the chat with the given name.
func (h *harness) open(name string) {
	h.t.Helper()
	idx := -1
	for i, c := range h.m.visibleChats() {
		if displayName(c) == name {
			idx = i
		}
	}
	require.GreaterOrEqual(h.t, idx, 0, "no chat named %q", name)
	for h.m.sidebar.selectedIdx < idx {
		h.keys("j")
	}
	for h.m.sidebar.selectedIdx > idx {
		h.keys("k")
	}
	if h.m.activeChat == "" {
		h.keys("j", "k")
	}
	require.Equal(h.t, name, displayName(h.m.contacts[h.m.activeChat]))
}

func (h *harness) view() string { return h.m.View() }

// screen is the visible text of the frame: no colours and no cursor anchors.
func (h *harness) screen() string { return ansi.Strip(h.m.View()) }

func TestMockBridgeStartsLiveAndConnected(t *testing.T) {
	h := newHarness(t, 120, 34)
	assert.Equal(t, "chat", h.m.mode)
	assert.True(t, h.m.live)
	assert.True(t, h.m.connected)
	view := h.screen()
	assert.Contains(t, view, "● connected")
	assert.Contains(t, view, "Platform Team")
	assert.Contains(t, view, "Unread: 8")
	assert.Contains(t, view, "Move through chats to preview")
}

func TestMockBridgeConversationFlow(t *testing.T) {
	h := newHarness(t, 120, 34)
	h.open("Priya Raman")

	view := h.view()
	assert.Contains(t, view, "Booked! Saturday 7pm")
	assert.Contains(t, view, "[image] ramen-menu.jpg")
	assert.Contains(t, view, "] Priya Raman")

	// Writing marks the chat read on the bridge
	h.keys("tab")
	assert.Contains(t, h.bridge.Reads(), "15550100101@s.whatsapp.net")
	assert.Equal(t, 0, h.bridge.Unread("15550100101@s.whatsapp.net"))

	// Reply to the newest message; the bridge gets reply_to_id, then auto-replies
	h.keys("up")
	assert.Contains(t, h.view(), "↪ Priya Raman:")
	h.typeText("Sure, I'll tell him")
	h.keys("enter")
	sends := h.bridge.Sends()
	require.Len(t, sends, 1)
	assert.Equal(t, "Sure, I'll tell him", sends[0].Message)
	assert.NotEmpty(t, sends[0].ReplyToID)
	assert.Contains(t, h.view(), "Sure, I'll tell him")

	time.Sleep(60 * time.Millisecond) // let the auto-reply land
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))
	assert.Contains(t, h.screen(), "Got it 👍")
}

func TestMockBridgeLiveMessageInAnotherChat(t *testing.T) {
	h := newHarness(t, 120, 34)
	h.open("Marcus Chen")
	h.bridge.Inject("120363000000000003@g.us", "15550100104", "Weather looks perfect for Saturday ☀️")
	h.run(h.m.pollUpdatesCmd(h.m.updateCursor, 0))

	assert.Equal(t, 1, h.m.contacts["120363000000000003@g.us"].Unread)
	view := h.view()
	assert.Contains(t, view, "Weather looks perfect")
	assert.Contains(t, view, "Unread: 9")
	assert.Equal(t, "Marcus Chen", displayName(h.m.contacts[h.m.activeChat]), "the open chat stays open")
}

func TestMockBridgeDownloadMedia(t *testing.T) {
	h := newHarness(t, 120, 34)
	h.open("Marcus Chen")
	h.keys("d")
	assert.Contains(t, h.m.flash, "Q1-roadmap-v3.pdf")
	assert.Contains(t, h.view(), "[saved · Ctrl+O to open]")
}

// TestEveryScreenFitsWithMockData walks every screen at several sizes and checks
// the frame is exactly the terminal size.
func TestEveryScreenFitsWithMockData(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 34}, {160, 48}, {60, 18}} {
		w, hgt := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", w, hgt), func(t *testing.T) {
			h := newHarness(t, w, hgt)
			screens := map[string]string{"welcome": h.view()}
			h.open("Platform Team")
			screens["group"] = h.view()
			h.keys("tab", "up")
			h.typeText("On it — will post the retro notes after")
			screens["replying"] = h.view()
			h.keys("ctrl+k")
			h.typeText("ro")
			screens["search"] = h.view()
			h.keys("esc", "esc", "esc", "t")
			screens["themes"] = h.view()
			h.keys("esc", "?")
			screens["help"] = h.view()
			for name, view := range screens {
				lines := strings.Split(view, "\n")
				assert.Equal(t, hgt, len(lines), "%s: frame height", name)
				for i, line := range lines {
					assert.LessOrEqual(t, ansi.StringWidth(line), w, "%s: line %d too wide: %q", name, i, line)
				}
			}
		})
	}
}

// TestRenderSnapshots writes ANSI frames of every screen for visual review:
//
//	WATUI_SNAPSHOT_DIR=/tmp/shots go test ./internal/ui -run TestRenderSnapshots
func TestRenderSnapshots(t *testing.T) {
	dir := os.Getenv("WATUI_SNAPSHOT_DIR")
	if dir == "" {
		t.Skip("set WATUI_SNAPSHOT_DIR to write snapshots")
	}
	require.NoError(t, os.MkdirAll(dir, 0o755))
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	write := func(name string, h *harness) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name+".ans"), []byte(h.view()), 0o644))
	}
	theme := func(h *harness, id string) {
		h.keys("t")
		for Palettes[h.m.picker.selected].ID != id {
			h.keys("j")
		}
		h.keys("enter")
	}

	h := newHarness(t, 120, 34)
	write("01-welcome", h)
	h.open("Priya Raman")
	write("02-direct-chat", h)
	h.keys("tab", "up")
	h.typeText("Sure, I'll tell him tonight")
	write("03-replying", h)
	h.keys("esc", "esc")
	h.open("Platform Team")
	write("04-group-chat", h)
	h.keys("ctrl+k")
	h.typeText("ro")
	write("05-search", h)
	h.keys("esc", "t", "j")
	write("06-theme-picker", h)
	h.keys("esc", "?")
	write("07-help", h)
	h.keys("esc")

	small := newHarness(t, 80, 24)
	small.open("Marcus Chen")
	write("08-80x24", small)
	small.keys("?")
	write("08-help-80x24", small)

	for _, id := range []string{"whatsapp", "nord", "paper"} {
		th := newHarness(t, 120, 34)
		theme(th, id)
		th.open("Platform Team")
		write("09-theme-"+id, th)
	}

	srv := httptest.NewServer(nil)
	url := srv.URL
	srv.Close()
	login := newHarnessAt(t, 100, 30, url, nil)
	write("10-login", login)
}
