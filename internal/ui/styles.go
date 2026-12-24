package ui

import (
	"hash/fnv"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
)

// theme is the active palette; ApplyPalette swaps it and rebuilds st.
var theme Palette

// st holds every style, derived from theme.
var st styleSet

type styleSet struct {
	text, muted, subtle, accent, bold lipgloss.Style
	unread, ok, warn, err             lipgloss.Style

	topBar   lipgloss.Style // full-width bar on Surface
	brand    lipgloss.Style // "WaTUI" pill
	divider  lipgloss.Style
	pill     lipgloss.Style // unread count
	key      lipgloss.Style // footer key name
	keyLabel lipgloss.Style // footer key description

	tabOn, tabOff lipgloss.Style
	modal         lipgloss.Style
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
		muted:  base.Foreground(col(p.Muted)),
		subtle: base.Foreground(col(p.Subtle)),
		accent: base.Foreground(col(p.Accent)),
		bold:   base.Foreground(col(p.Fg)).Bold(true),
		unread: base.Foreground(col(p.Unread)).Bold(true),
		ok:     base.Foreground(col(p.OK)),
		warn:   base.Foreground(col(p.Warn)),
		err:    base.Foreground(col(p.Error)).Bold(true),

		topBar:   base.Background(col(p.Surface)).Foreground(col(p.Fg)),
		brand:    base.Background(col(p.Accent)).Foreground(col(p.AccentFg)).Bold(true).Padding(0, 1),
		divider:  base.Foreground(col(p.Subtle)),
		pill:     base.Background(col(p.Unread)).Foreground(col(p.AccentFg)).Bold(true).Padding(0, 1),
		key:      base.Foreground(col(p.Accent)).Bold(true),
		keyLabel: base.Foreground(col(p.Muted)),

		tabOn:  base.Foreground(col(p.Accent)).Bold(true),
		tabOff: base.Foreground(col(p.Muted)),
		modal: base.Border(lipgloss.RoundedBorder()).BorderForeground(col(p.Accent)).
			Padding(1, 2),
	}
}

// on returns s drawn over background bg (empty bg leaves s unchanged). Every
// segment inside a filled area needs it, or its reset code punches a hole.
func on(s lipgloss.Style, bg string) lipgloss.Style {
	if bg == "" {
		return s
	}
	return s.Background(col(bg))
}

// hueFor picks a stable avatar colour for a name or JID.
func hueFor(key string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(key)))
	return avatarColors[h.Sum32()%uint32(len(avatarColors))]
}

// senderHue colours a group sender's name; same slot as hueFor, but darker on
// light themes so it stays readable on pale bubbles.
func senderHue(key string) string {
	if !theme.Light {
		return hueFor(key)
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(key)))
	return senderColorsLight[h.Sum32()%uint32(len(senderColorsLight))]
}

// initials returns up to two letters for an avatar: "Priya Raman" -> "PR",
// "Platform Team" -> "PT", "Family" -> "FA", a phone number -> "#".
func initials(name string) string {
	var letters []rune
	for _, word := range strings.Fields(name) {
		for _, r := range word {
			if unicode.IsLetter(r) {
				letters = append(letters, unicode.ToUpper(r))
				break
			}
		}
		if len(letters) == 2 {
			break
		}
	}
	switch len(letters) {
	case 0:
		return "#"
	case 1:
		// Single word: first two letters ("Family" -> "FA")
		for _, word := range strings.Fields(name) {
			rs := []rune(word)
			if len(rs) > 1 && unicode.IsLetter(rs[1]) {
				return string(letters[0]) + string(unicode.ToUpper(rs[1]))
			}
		}
		return string(letters[0])
	}
	return string(letters)
}
