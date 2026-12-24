package ui

// Palette is a named colour scheme in the style of gtchakama/wa-tui (ISC):
// foreground colours only, so the terminal's own background always shows
// through. Values are hex colours; lipgloss maps them down to 256 or 16 colours
// on terminals without true colour.
type Palette struct {
	ID    string
	Label string

	Fg      string // text
	FgDim   string // inactive pane borders, meta text, hints, timestamps
	Accent  string // header, active pane, selection, markers
	SelfMsg string // "You" in the transcript
	PeerMsg string // other people's names in the transcript
	Error   string
	Unread  string // unread counts

	Light bool // made for light terminal backgrounds
}

// Palettes in picker order. IDs are stable: they are saved in settings.json.
// ocean, matrix, amber, nord and paper are wa-tui's palettes; classic and
// whatsapp are WaTUI's own, kept so saved settings still load.
var Palettes = []Palette{
	{ID: "ocean", Label: "Ocean (default)",
		Fg: "#68C5DB", FgDim: "#448FA3", Accent: "#0197F6",
		SelfMsg: "#68C5DB", PeerMsg: "#448FA3", Error: "#D7263D", Unread: "#D7263D"},
	{ID: "matrix", Label: "Matrix",
		Fg: "#3DFF7A", FgDim: "#2A8F4A", Accent: "#00FF66",
		SelfMsg: "#7DFF9A", PeerMsg: "#5FCC7A", Error: "#FF3333", Unread: "#FF4444"},
	{ID: "amber", Label: "Amber terminal",
		Fg: "#EEBB6D", FgDim: "#9A7A4A", Accent: "#FFB020",
		SelfMsg: "#FFCC77", PeerMsg: "#C9A060", Error: "#E05040", Unread: "#FF6644"},
	{ID: "nord", Label: "Nord frost",
		Fg: "#ECEFF4", FgDim: "#88C0D0", Accent: "#81A1C1",
		SelfMsg: "#8FBCBB", PeerMsg: "#D8DEE9", Error: "#BF616A", Unread: "#BF616A"},
	{ID: "paper", Label: "Paper (light)",
		Fg: "#2C2824", FgDim: "#6B6560", Accent: "#2563EB",
		SelfMsg: "#1D6B4A", PeerMsg: "#4A5568", Error: "#B91C1C", Unread: "#B91C1C", Light: true},
	{ID: "classic", Label: "Midnight",
		Fg: "#E6EDF3", FgDim: "#8B949E", Accent: "#3FB950",
		SelfMsg: "#7EE787", PeerMsg: "#79C0FF", Error: "#F85149", Unread: "#F85149"},
	{ID: "whatsapp", Label: "WhatsApp dark",
		Fg: "#E9EDEF", FgDim: "#8696A0", Accent: "#00A884",
		SelfMsg: "#25D366", PeerMsg: "#53BDEB", Error: "#F15C6D", Unread: "#25D366"},
}

// DefaultPaletteID is used when no theme (or an unknown theme) is configured.
const DefaultPaletteID = "ocean"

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
