package ui

import (
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/stretchr/testify/assert"
)

func TestPaletteByIDFallsBackToDefault(t *testing.T) {
	assert.Equal(t, "nord", PaletteByID("nord").ID)
	assert.Equal(t, DefaultPaletteID, PaletteByID("does-not-exist").ID)
	assert.Equal(t, DefaultPaletteID, PaletteByID("default").ID, `config's legacy "default" maps to the default`)
	assert.Equal(t, 0, paletteIndex("nope"))
}

func TestPalettesAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Palettes {
		assert.False(t, seen[p.ID], "duplicate palette id %s", p.ID)
		seen[p.ID] = true
		for name, c := range map[string]string{
			"Fg": p.Fg, "FgDim": p.FgDim, "Accent": p.Accent, "SelfMsg": p.SelfMsg, "PeerMsg": p.PeerMsg,
			"Error": p.Error, "Unread": p.Unread,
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

// wa-tui's five palettes come first, with its exact colours, and ocean is the default.
func TestWaTUIPalettes(t *testing.T) {
	assert.Equal(t, "ocean", DefaultPaletteID)
	for i, id := range []string{"ocean", "matrix", "amber", "nord", "paper"} {
		assert.Equal(t, id, Palettes[i].ID)
	}
	ocean := PaletteByID("ocean")
	assert.Equal(t, []string{"#68C5DB", "#448FA3", "#0197F6", "#D7263D"}, []string{ocean.Fg, ocean.FgDim, ocean.Accent, ocean.Unread})
	assert.True(t, PaletteByID("paper").Light)
}
