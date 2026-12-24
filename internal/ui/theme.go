package ui

// Palette is a named set of foreground colours. Values are ANSI codes ("6") or hex
// ("#68C5DB"). Backgrounds stay with the terminal theme, except for status badges.
type Palette struct {
	ID      string
	Label   string
	Fg      string // primary text
	FgDim   string // timestamps, hints, separators
	Accent  string // headers, selection, active chat
	Border  string // pane borders
	SelfMsg string // your messages
	PeerMsg string // other people's messages
	Unread  string // unread chats
	Error   string // errors, "not authenticated" badge background
	OK      string // "connected" badge background
	Warn    string // "offline" badge background
}

// Palettes in picker order. "classic" reproduces the original WaTUI colours; ocean,
// matrix, amber, nord and paper follow the palettes of gtchakama/wa-tui (ISC).
var Palettes = []Palette{
	{ID: "classic", Label: "Classic (default)", Fg: "15", FgDim: "8", Accent: "6", Border: "6",
		SelfMsg: "10", PeerMsg: "15", Unread: "11", Error: "1", OK: "2", Warn: "172"},
	{ID: "whatsapp", Label: "WhatsApp green", Fg: "#E9EDEF", FgDim: "#8696A0", Accent: "#25D366", Border: "#075E54",
		SelfMsg: "#DCF8C6", PeerMsg: "#E9EDEF", Unread: "#25D366", Error: "#F44336", OK: "#075E54", Warn: "#FF9800"},
	{ID: "ocean", Label: "Ocean", Fg: "#68C5DB", FgDim: "#448FA3", Accent: "#0197F6", Border: "#0197F6",
		SelfMsg: "#68C5DB", PeerMsg: "#448FA3", Unread: "#D7263D", Error: "#D7263D", OK: "#0197F6", Warn: "#448FA3"},
	{ID: "matrix", Label: "Matrix", Fg: "#3DFF7A", FgDim: "#2A8F4A", Accent: "#00FF66", Border: "#2A8F4A",
		SelfMsg: "#7DFF9A", PeerMsg: "#5FCC7A", Unread: "#FF4444", Error: "#FF3333", OK: "#1F6F3A", Warn: "#8F8F2A"},
	{ID: "amber", Label: "Amber terminal", Fg: "#EEBB6D", FgDim: "#9A7A4A", Accent: "#FFB020", Border: "#9A7A4A",
		SelfMsg: "#FFCC77", PeerMsg: "#C9A060", Unread: "#FF6644", Error: "#E05040", OK: "#9A7A4A", Warn: "#C9A060"},
	{ID: "nord", Label: "Nord frost", Fg: "#ECEFF4", FgDim: "#88C0D0", Accent: "#81A1C1", Border: "#4C566A",
		SelfMsg: "#8FBCBB", PeerMsg: "#D8DEE9", Unread: "#BF616A", Error: "#BF616A", OK: "#5E81AC", Warn: "#D08770"},
	{ID: "paper", Label: "Paper (light)", Fg: "#2C2824", FgDim: "#6B6560", Accent: "#2563EB", Border: "#6B6560",
		SelfMsg: "#1D6B4A", PeerMsg: "#4A5568", Unread: "#B91C1C", Error: "#B91C1C", OK: "#1D6B4A", Warn: "#B45309"},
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
