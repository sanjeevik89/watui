package ui

import (
	"testing"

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
			"Fg": p.Fg, "FgDim": p.FgDim, "Accent": p.Accent, "Border": p.Border, "SelfMsg": p.SelfMsg,
			"PeerMsg": p.PeerMsg, "Unread": p.Unread, "Error": p.Error, "OK": p.OK, "Warn": p.Warn,
		} {
			assert.NotEmpty(t, c, "%s.%s is empty", p.ID, name)
		}
	}
	for _, id := range []string{"classic", "ocean", "matrix", "amber", "nord", "paper"} {
		assert.True(t, seen[id], "missing palette %s", id)
	}
}

func TestApplyPaletteSwitchesActiveTheme(t *testing.T) {
	t.Cleanup(func() { ApplyPalette(PaletteByID(DefaultPaletteID)) })
	ApplyPalette(PaletteByID("matrix"))
	assert.Equal(t, "matrix", theme.ID)
	assert.NotEmpty(t, StyleMessageOwn.Render("x"))
}
