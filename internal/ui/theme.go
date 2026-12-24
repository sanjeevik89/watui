package ui

// Palette is a named colour scheme. Values are hex colours; lipgloss maps them
// down to 256 or 16 colours on terminals without true colour. The terminal's
// own background stays visible: only bars, bubbles, pills and the selected row
// are filled.
type Palette struct {
	ID    string
	Label string

	Fg      string // primary text
	Muted   string // secondary text: previews, timestamps, hints
	Subtle  string // dividers, borders, inactive tabs
	Surface string // top bar, selected row, modal background

	Accent   string // brand, focus, active tab, links
	AccentFg string // text drawn on Accent or Unread

	SelfBg string // your message bubbles
	SelfFg string
	PeerBg string // other people's bubbles
	PeerFg string

	Unread string // unread pill and unread timestamps
	OK     string // connected
	Warn   string // offline, reconnecting
	Error  string // errors

	Light bool // light background: darker sender-name colours
}

// Palettes in picker order. IDs are stable: they are saved in settings.json.
// ocean, matrix, amber, nord and paper follow the moods of gtchakama/wa-tui's
// themes (ISC).
var Palettes = []Palette{
	{ID: "classic", Label: "Midnight (default)",
		Fg: "#E6EDF3", Muted: "#8B949E", Subtle: "#30363D", Surface: "#161B22",
		Accent: "#3FB950", AccentFg: "#0D1117",
		SelfBg: "#1B4332", SelfFg: "#E6EDF3", PeerBg: "#21262D", PeerFg: "#E6EDF3",
		Unread: "#3FB950", OK: "#3FB950", Warn: "#D29922", Error: "#F85149"},
	{ID: "whatsapp", Label: "WhatsApp dark",
		Fg: "#E9EDEF", Muted: "#8696A0", Subtle: "#2A3942", Surface: "#202C33",
		Accent: "#00A884", AccentFg: "#111B21",
		SelfBg: "#005C4B", SelfFg: "#E9EDEF", PeerBg: "#202C33", PeerFg: "#E9EDEF",
		Unread: "#00A884", OK: "#00A884", Warn: "#FFB02E", Error: "#F15C6D"},
	{ID: "ocean", Label: "Ocean",
		Fg: "#D8E9F0", Muted: "#7393A7", Subtle: "#1E3A4C", Surface: "#0F2533",
		Accent: "#38B6FF", AccentFg: "#04131D",
		SelfBg: "#0B4F75", SelfFg: "#E6F4FB", PeerBg: "#16324A", PeerFg: "#D8E9F0",
		Unread: "#F25F5C", OK: "#2EC4B6", Warn: "#F6AE2D", Error: "#F25F5C"},
	{ID: "matrix", Label: "Matrix",
		Fg: "#B6FFC8", Muted: "#4FA866", Subtle: "#1B3A24", Surface: "#0B1A10",
		Accent: "#00FF66", AccentFg: "#001A0A",
		SelfBg: "#0F3D1E", SelfFg: "#C8FFD6", PeerBg: "#122A18", PeerFg: "#9BE8AE",
		Unread: "#00FF66", OK: "#00CC55", Warn: "#CCCC33", Error: "#FF4444"},
	{ID: "amber", Label: "Amber terminal",
		Fg: "#F2D3A0", Muted: "#A88654", Subtle: "#3D2E18", Surface: "#1E160B",
		Accent: "#FFB020", AccentFg: "#1E1405",
		SelfBg: "#4A3412", SelfFg: "#FFE2B0", PeerBg: "#2B2010", PeerFg: "#F2D3A0",
		Unread: "#FF7A45", OK: "#C9A060", Warn: "#FFB020", Error: "#E05040"},
	{ID: "nord", Label: "Nord frost",
		Fg: "#ECEFF4", Muted: "#8C97AD", Subtle: "#434C5E", Surface: "#3B4252",
		Accent: "#88C0D0", AccentFg: "#2E3440",
		SelfBg: "#5E81AC", SelfFg: "#ECEFF4", PeerBg: "#3B4252", PeerFg: "#E5E9F0",
		Unread: "#A3BE8C", OK: "#A3BE8C", Warn: "#EBCB8B", Error: "#BF616A"},
	{ID: "paper", Label: "Paper (light)",
		Fg: "#1F2328", Muted: "#656D76", Subtle: "#D0D7DE", Surface: "#EAEEF2",
		Accent: "#0969DA", AccentFg: "#FFFFFF",
		SelfBg: "#D3F5DD", SelfFg: "#1F2328", PeerBg: "#EAEEF2", PeerFg: "#1F2328",
		Unread: "#0969DA", OK: "#1A7F37", Warn: "#9A6700", Error: "#CF222E", Light: true},
}

// avatarColors tint initials chips and group sender names. Mid-tone hues that
// read on both dark and light terminals, with dark text on top.
var avatarColors = []string{
	"#E57373", "#F06292", "#BA68C8", "#9575CD", "#7986CB", "#4FC3F7",
	"#4DB6AC", "#81C784", "#DCE775", "#FFD54F", "#FFB74D", "#A1887F",
}

// senderColorsLight are darker versions of avatarColors for group sender
// names on light themes.
var senderColorsLight = []string{
	"#C62828", "#AD1457", "#6A1B9A", "#4527A0", "#283593", "#0277BD",
	"#00695C", "#2E7D32", "#827717", "#B26A00", "#E65100", "#4E342E",
}

// DefaultPaletteID is used when no theme (or an unknown theme) is configured.
const DefaultPaletteID = "classic"

// PaletteByID returns the named palette, falling back to the default.
func PaletteByID(id string) Palette {
	for _, p := range Palettes {
		if p.ID == id {
			return p
		}
	}
	return Palettes[0]
}

// paletteIndex returns the position of id in Palettes (0 if unknown).
func paletteIndex(id string) int {
	for i, p := range Palettes {
		if p.ID == id {
			return i
		}
	}
	return 0
}
