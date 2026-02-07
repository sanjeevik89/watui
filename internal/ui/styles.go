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

// Professional typography and spacing styles
var (
	// Status Bar
	StyleStatusBar = lipgloss.NewStyle().
			Height(1).
			Padding(0, 1).
			Background(lipgloss.Color("0")).
			BorderBottom(true).
			BorderBottomForeground(lipgloss.Color("8"))

	StyleStatusConnected = lipgloss.NewStyle().
				Foreground(lipgloss.Color("15")).
				Background(lipgloss.Color("2")).
				Bold(true).
				Padding(0, 1).
				Margin(0, 0, 0, 0)

	StyleStatusDisconnected = lipgloss.NewStyle().
				Foreground(lipgloss.Color("15")).
				Background(lipgloss.Color("1")).
				Bold(true).
				Padding(0, 1)

	// Sidebar
	StyleSidebarHeader = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("15")).
				Background(lipgloss.Color("6")).
				Padding(0, 2).
				Margin(0, 0, 1, 0).
				BorderBottom(true).
				BorderBottomForeground(lipgloss.Color("8"))

	StyleContactSelected = lipgloss.NewStyle().
				Background(lipgloss.Color("6")).
				Foreground(lipgloss.Color("15")).
				Bold(true).
				Padding(0, 1).
				Margin(0, 0, 0, 1)

	StyleContactUnselected = lipgloss.NewStyle().
				Foreground(lipgloss.Color("15")).
				Padding(0, 1).
				Margin(0, 0, 0, 1)

	StyleContactUnread = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("11")).
				Padding(0, 1).
				Margin(0, 0, 0, 1)

	// Chat Pane
	StyleChatHeader = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("6")).
			Padding(0, 2).
			Margin(0, 0, 1, 0).
			BorderBottom(true).
			BorderBottomForeground(lipgloss.Color("8"))

	StyleMessageOwn = lipgloss.NewStyle().
			Foreground(lipgloss.Color("0")).
			Background(lipgloss.Color("10")).
			Padding(0, 2).
			Align(lipgloss.Right).
			Margin(1, 0, 0, 0)

	StyleMessageOther = lipgloss.NewStyle().
				Foreground(lipgloss.Color("0")).
				Background(lipgloss.Color("7")).
				Padding(0, 2).
				Margin(1, 0, 0, 0)

	StyleMessageTimestamp = lipgloss.NewStyle().
				Foreground(lipgloss.Color("8")).
				Faint(true).
				Margin(0, 1, 0, 0)

	StyleMessageDelivery = lipgloss.NewStyle().
				Foreground(lipgloss.Color("10")).
				Faint(true).
				Margin(0, 1, 0, 0)

	// Input Area
	StyleInputBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("6")).
			Padding(1, 2).
			Margin(1, 0, 0, 0)

	StyleInput = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15"))

	// Help Bar
	StyleHelpBar = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("8")).
			Padding(0, 1).
			Margin(1, 0, 0, 0).
			BorderTop(true).
			BorderTopForeground(lipgloss.Color("8"))

	// Generic
	StyleTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("6")).
			Padding(0, 2)

	StyleSubtitle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Faint(true)

	StyleError = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("1")).
			Bold(true).
			Padding(0, 1)

	StyleDivider = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8"))
)
