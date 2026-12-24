package ui

import "github.com/charmbracelet/lipgloss"

// Modern color palette - professional and clean
const (
	// Primary Colors
	ColorBrand       = "#075E54" // WhatsApp Green (darkened for better contrast)
	ColorAccent      = "#25D366" // Bright Green for highlights
	ColorAccentLight = "#DCF8C6" // Light green for own messages

	// Neutral Colors
	ColorBackground = "#FFFFFF" // White
	ColorSurfaceAlt = "#F5F5F5" // Very light gray
	ColorBorder     = "#EEEEEE" // Border gray
	ColorText       = "#111111" // Near black text
	ColorTextMuted  = "#757575" // Gray text

	// Status Colors
	ColorSuccess = "#4CAF50" // Green
	ColorError   = "#F44336" // Red
	ColorWarning = "#FF9800" // Orange
	ColorInfo    = "#2196F3" // Blue
)

// theme is the active palette; ApplyPalette swaps it and rebuilds every style.
var theme Palette

// Professional typography and spacing styles (rebuilt by ApplyPalette)
var (
	// Status Bar
	StyleStatusBar          lipgloss.Style
	StyleStatusConnected    lipgloss.Style
	StyleStatusDisconnected lipgloss.Style

	// Sidebar
	StyleSidebarHeader     lipgloss.Style
	StyleContactSelected   lipgloss.Style
	StyleContactUnselected lipgloss.Style
	StyleContactUnread     lipgloss.Style

	// Chat Pane
	StyleChatHeader       lipgloss.Style
	StyleMessageOwn       lipgloss.Style
	StyleMessageOther     lipgloss.Style
	StyleMessageTimestamp lipgloss.Style
	StyleMessageDelivery  lipgloss.Style

	// Input Area
	StyleInputBox lipgloss.Style
	StyleInput    lipgloss.Style

	// Help Bar
	StyleHelpBar lipgloss.Style

	// Generic
	StyleTitle    lipgloss.Style
	StyleSubtitle lipgloss.Style
	StyleError    lipgloss.Style
	StyleDivider  lipgloss.Style
)

func init() {
	ApplyPalette(PaletteByID(DefaultPaletteID))
}

func fg(c string) lipgloss.Color { return lipgloss.Color(c) }

// ApplyPalette makes p the active palette and rebuilds all styles from it.
func ApplyPalette(p Palette) {
	theme = p

	StyleStatusBar = lipgloss.NewStyle().
		Height(1).
		Padding(0, 1).
		BorderBottom(true).
		BorderBottomForeground(fg(p.FgDim))
	if p.ID == DefaultPaletteID {
		StyleStatusBar = StyleStatusBar.Background(lipgloss.Color("0"))
	}

	StyleStatusConnected = lipgloss.NewStyle().
		Foreground(lipgloss.Color("15")).
		Bold(true).
		Padding(0, 1).
		Margin(0, 0, 0, 0)

	StyleStatusDisconnected = lipgloss.NewStyle().
		Foreground(lipgloss.Color("15")).
		Bold(true).
		Padding(0, 1)

	StyleSidebarHeader = lipgloss.NewStyle().
		Bold(true).
		Foreground(fg(p.Fg)).
		Padding(0, 2).
		Margin(0, 0, 1, 0).
		BorderBottom(true).
		BorderBottomForeground(fg(p.FgDim))

	StyleContactSelected = lipgloss.NewStyle().
		Foreground(fg(p.Accent)).
		Bold(true).
		Reverse(true).
		Padding(0, 1).
		Margin(0, 0, 0, 1)

	StyleContactUnselected = lipgloss.NewStyle().
		Foreground(fg(p.Fg)).
		Padding(0, 1).
		Margin(0, 0, 0, 1)

	StyleContactUnread = lipgloss.NewStyle().
		Bold(true).
		Foreground(fg(p.Unread)).
		Padding(0, 1).
		Margin(0, 0, 0, 1)

	StyleChatHeader = lipgloss.NewStyle().
		Bold(true).
		Foreground(fg(p.Fg)).
		Padding(0, 2).
		BorderBottom(true).
		BorderBottomForeground(fg(p.FgDim))

	StyleMessageOwn = lipgloss.NewStyle().
		Foreground(fg(p.SelfMsg)).
		Padding(0, 1).
		Align(lipgloss.Right)

	StyleMessageOther = lipgloss.NewStyle().
		Foreground(fg(p.PeerMsg)).
		Padding(0, 1)

	StyleMessageTimestamp = lipgloss.NewStyle().
		Foreground(fg(p.FgDim)).
		Faint(true).
		Margin(0, 1, 0, 0)

	StyleMessageDelivery = lipgloss.NewStyle().
		Foreground(fg(p.SelfMsg)).
		Faint(true).
		Margin(0, 1, 0, 0)

	StyleInputBox = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(fg(p.Border)).
		Padding(0, 2)

	StyleInput = lipgloss.NewStyle().
		Foreground(fg(p.Fg))

	StyleHelpBar = lipgloss.NewStyle().
		Foreground(fg(p.Fg)).
		Padding(0, 1).
		BorderTop(true).
		BorderTopForeground(fg(p.FgDim))

	StyleTitle = lipgloss.NewStyle().
		Bold(true).
		Foreground(fg(p.Fg)).
		Padding(0, 2)

	StyleSubtitle = lipgloss.NewStyle().
		Foreground(fg(p.FgDim)).
		Faint(true)

	StyleError = lipgloss.NewStyle().
		Foreground(lipgloss.Color("15")).
		Background(fg(p.Error)).
		Bold(true).
		Padding(0, 1)

	StyleDivider = lipgloss.NewStyle().
		Foreground(fg(p.FgDim))
}
