package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var christmas = time.Date(2026, time.December, 25, 14, 5, 0, 0, time.Local)

const (
	christmasDate = "Fri 25 Dec 14:05"
	christmasTime = "14:05"
)

// atTime stops m's clock at t.
func atTime(m Model, t time.Time) Model {
	m.nowFn = func() time.Time { return t }
	m.now = t
	return m
}

// footerOf renders only the footer, the way View lays it out, without the
// clamp View applies afterwards: a footer that is too wide shows up here.
func footerOf(m Model) string {
	m.width, m.height = m.size()
	return ansi.Strip(m.renderFooter(m.dims()))
}

// splitClock separates the clock at the end of a footer from the key hints.
func splitClock(footer string) (hints, clock string) {
	for _, c := range []string{christmasDate, christmasTime} {
		if strings.HasSuffix(footer, c) {
			return strings.TrimSuffix(footer, c), c
		}
	}
	return footer, ""
}

func TestUntilNextMinute(t *testing.T) {
	base := time.Date(2026, time.December, 25, 14, 5, 0, 0, time.UTC)
	assert.Equal(t, time.Minute, untilNextMinute(base))
	assert.Equal(t, 30*time.Second, untilNextMinute(base.Add(30*time.Second)))
	assert.Equal(t, 100*time.Millisecond, untilNextMinute(base.Add(59*time.Second+900*time.Millisecond)))
	india := time.FixedZone("IST", 5*3600+30*60) // half-hour zones turn over on the minute too
	assert.Equal(t, 30*time.Second, untilNextMinute(base.Add(30*time.Second).In(india)))
}

func TestFooterClockFitsEveryScreenAndWidth(t *testing.T) {
	screens := []struct {
		name string
		keys []string
	}{
		{"list", nil}, {"chat", []string{"j"}}, {"typing", []string{"j", "tab"}},
		{"finder", []string{"ctrl+k"}}, {"themes", []string{"t"}}, {"help", []string{"?"}},
	}
	for _, w := range []int{18, 40, 80, 120, 160} {
		for _, s := range screens {
			t.Run(fmt.Sprintf("%s at %d", s.name, w), func(t *testing.T) {
				m := press(atTime(readyModel(t, w, 30), christmas), s.keys...)
				footer := footerOf(m)
				require.LessOrEqual(t, cellWidth(footer), w-1, "the footer leaves the last column empty: %q", footer)

				hints, clock := splitClock(footer)
				if clock != "" {
					assert.True(t, strings.HasSuffix(hints, strings.Repeat(" ", clockGap)), "a gap before the clock: %q", footer)
				}
				// Every hint is whole: none is cut to make room for the clock
				whole := map[string]bool{"Saved: " + m.settingsPath: true}
				for _, h := range m.keyHints() {
					whole[hintText(h)] = true
				}
				shown := strings.Split(strings.TrimSpace(hints), " · ")
				for _, part := range shown {
					assert.True(t, part == "" || whole[part], "cut or unknown hint %q in %q", part, footer)
				}
				// From 40 columns there is room for a hint and the time beside it
				if w >= 40 {
					assert.NotEmpty(t, shown[0], "at least one hint: %q", footer)
					assert.NotEmpty(t, clock, "no clock at %d columns: %q", w, footer)
				}
			})
		}
	}
}

func TestFooterClockDropsTheDateBeforeTheTime(t *testing.T) {
	for w, want := range map[int]string{160: christmasDate, 120: christmasDate, 80: christmasTime, 40: christmasTime, 18: ""} {
		footer := footerOf(atTime(readyModel(t, w, 30), christmas))
		_, clock := splitClock(footer)
		assert.Equal(t, want, clock, "chat list at %d columns: %q", w, footer)
	}
	// The clock never costs the help hint on an 80-column chat list or chat
	for name, m := range map[string]Model{
		"list": atTime(readyModel(t, 80, 24), christmas),
		"chat": press(atTime(readyModel(t, 80, 24), christmas), "j"),
	} {
		assert.Contains(t, footerOf(m), "[?]: Help", "%s at 80 columns", name)
	}
}

func TestFooterClockOnTheSignInScreen(t *testing.T) {
	m := atTime(offlineModel(t), christmas)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = next.(Model)
	require.Equal(t, "login", m.mode)
	footer := footerOf(m)
	assert.True(t, strings.HasPrefix(footer, " [q]: Quit"), footer)
	assert.True(t, strings.HasSuffix(footer, christmasDate), footer)

	// The clock keeps ticking before you sign in
	_, cmd := m.Update(clockMsg(christmas.Add(time.Minute)))
	assert.NotNil(t, cmd, "the next minute is scheduled")
}

func TestFooterClockWithAFlashMessage(t *testing.T) {
	flash := "✓ Saved ramen-menu.jpg to ~/Downloads"
	for w, wantClock := range map[int]bool{60: false, 80: true, 120: true} {
		m := press(atTime(readyModel(t, w, 30), christmas), "j")
		m.flash = flash
		footer := footerOf(m)
		require.LessOrEqual(t, cellWidth(footer), w-1, footer)
		assert.True(t, strings.HasPrefix(footer, " "+flash), "the flash comes first at %d: %q", w, footer)
		assert.Contains(t, footer, "[Tab]: Write", "the first hint stays at %d", w)
		// At 60 columns only one hint fits beside the flash, so the clock waits
		// until the flash clears on the next key
		_, clock := splitClock(footer)
		assert.Equal(t, wantClock, clock != "", "clock at %d: %q", w, footer)
	}
}

func TestClockMovesOnEachMinute(t *testing.T) {
	m := atTime(readyModel(t, 120, 30), christmas)
	assert.True(t, strings.HasSuffix(footerOf(m), christmasDate))

	later := christmas.Add(time.Minute)
	m.nowFn = func() time.Time { return later }
	next, cmd := m.Update(clockMsg(later))
	m = next.(Model)
	assert.NotNil(t, cmd, "the clock schedules the next minute")
	assert.True(t, strings.HasSuffix(footerOf(m), "Fri 25 Dec 14:06"), footerOf(m))

	// Every update reads the clock, so a key press after the computer wakes
	// from sleep puts it right without waiting for the next tick
	wake := time.Date(2026, time.December, 26, 9, 30, 0, 0, time.Local)
	m.nowFn = func() time.Time { return wake }
	m = press(m, "j") // opens a chat, whose longer hints leave room for the time only
	assert.True(t, strings.HasSuffix(footerOf(m), "  09:30"), footerOf(m))
}
