package ui

import (
	"github.com/charmbracelet/lipgloss"
)

// theme is the active palette; ApplyPalette swaps it and rebuilds st.
var theme Palette

// st holds every style, derived from theme. Like wa-tui, nothing sets a
// background colour.
var st styleSet

type styleSet struct {
	text, dim, accent, bold lipgloss.Style
	unread, err             lipgloss.Style

	self, peer lipgloss.Style // names in the transcript
	selected   lipgloss.Style // list cursor: accent, bold, underlined
	header     lipgloss.Style // top line
	footer     lipgloss.Style // key hints
}

func init() {
	ApplyPalette(PaletteByID(DefaultPaletteID))
}

func col(hex string) lipgloss.Color { return lipgloss.Color(hex) }

// ApplyPalette makes p the active palette and rebuilds all styles from it.
func ApplyPalette(p Palette) {
	theme = p
	base := lipgloss.NewStyle()
	st = styleSet{
		text:   base.Foreground(col(p.Fg)),
		dim:    base.Foreground(col(p.FgDim)),
		accent: base.Foreground(col(p.Accent)),
		bold:   base.Foreground(col(p.Fg)).Bold(true),
		unread: base.Foreground(col(p.Unread)),
		err:    base.Foreground(col(p.Error)),

		self:     base.Foreground(col(p.SelfMsg)).Bold(true),
		peer:     base.Foreground(col(p.PeerMsg)).Bold(true),
		selected: base.Foreground(col(p.Accent)).Bold(true).Underline(true),
		header:   base.Foreground(col(p.Accent)),
		footer:   base.Foreground(col(p.FgDim)),
	}
}
