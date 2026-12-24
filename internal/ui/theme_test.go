package ui

import (
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/stretchr/testify/assert"
)

func TestPaletteByIDFallsBackToDefault(t *testing.T) {
	assert.Equal(t, "nord", PaletteByID("nord").ID)
	assert.Equal(t, DefaultPaletteID, PaletteByID("does-not-exist").ID)
	assert.Equal(t, DefaultPaletteID, PaletteByID("default").ID, `config's legacy "default" maps to classic`)
	assert.Equal(t, 0, paletteIndex("nope"))
}

func TestPalettesAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Palettes {
		assert.False(t, seen[p.ID], "duplicate palette id %s", p.ID)
		seen[p.ID] = true
		for name, c := range map[string]string{
			"Fg": p.Fg, "Muted": p.Muted, "Subtle": p.Subtle, "Surface": p.Surface, "Accent": p.Accent,
			"AccentFg": p.AccentFg, "SelfBg": p.SelfBg, "SelfFg": p.SelfFg, "PeerBg": p.PeerBg, "PeerFg": p.PeerFg,
			"Unread": p.Unread, "OK": p.OK, "Warn": p.Warn, "Error": p.Error,
		} {
			assert.NotEmpty(t, c, "%s.%s is empty", p.ID, name)
		}
	}
	for _, id := range []string{"classic", "whatsapp", "ocean", "matrix", "amber", "nord", "paper"} {
		assert.True(t, seen[id], "missing palette %s", id)
	}
}

func TestApplyPaletteSwitchesActiveTheme(t *testing.T) {
	t.Cleanup(func() { ApplyPalette(PaletteByID(DefaultPaletteID)) })
	ApplyPalette(PaletteByID("matrix"))
	assert.Equal(t, "matrix", theme.ID)
	assert.Equal(t, lipgloss.Color(PaletteByID("matrix").Accent), st.accent.GetForeground())
}

func TestInitials(t *testing.T) {
	for in, want := range map[string]string{
		"Priya Raman": "PR", "Platform Team": "PT", "Family": "FA", "Flat 4B": "FB",
		"+15550100199": "#", "élodie durand": "ÉD", "x": "X", "": "#",
	} {
		assert.Equal(t, want, initials(in), in)
	}
	assert.Equal(t, hueFor("Priya"), hueFor("priya"), "colour is stable and case-insensitive")
}
