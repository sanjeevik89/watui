package ui

import "github.com/charmbracelet/lipgloss"

// Define WhatsApp brand colors
const (
	ColorGreen     = "#25D366" // WhatsApp Green
	ColorDarkGreen = "#128C7E" // Dark Green
	ColorDarkGray  = "#262D31" // Dark Gray (incoming messages)
	ColorLightGray = "#DCE5E1" // Light Gray (background)
)

// Styles for different UI elements
var (
	// Status bar styles - enhanced colors
	StyleStatusConnected = lipgloss.NewStyle().
				Foreground(lipgloss.Color("15")).
				Background(lipgloss.Color("2")).
				Bold(true).
				Padding(0, 1)

	StyleStatusDisconnected = lipgloss.NewStyle().
				Foreground(lipgloss.Color("15")).
				Background(lipgloss.Color("1")).
				Bold(true).
				Padding(0, 1)

	// Contact list styles with better contrast
	StyleContactSelected = lipgloss.NewStyle().
				Background(lipgloss.Color("6")).
				Foreground(lipgloss.Color("15")).
				Bold(true).
				Padding(0, 1)

	StyleContactUnselected = lipgloss.NewStyle().
				Foreground(lipgloss.Color("15")).
				Padding(0, 1)

	StyleContactUnread = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("11")).
				Padding(0, 1)

	// Message styles with improved readability
	StyleMessageOwn = lipgloss.NewStyle().
			Foreground(lipgloss.Color("10")).
			Background(lipgloss.Color("8")).
			Padding(0, 1).
			Align(lipgloss.Right).
			Margin(0, 0, 1, 0)

	StyleMessageOther = lipgloss.NewStyle().
				Foreground(lipgloss.Color("15")).
				Background(lipgloss.Color("8")).
				Padding(0, 1).
				Margin(0, 0, 1, 0)

	StyleMessageTimestamp = lipgloss.NewStyle().
				Foreground(lipgloss.Color("8")).
				Faint(true)

	StyleMessageDelivery = lipgloss.NewStyle().
				Foreground(lipgloss.Color("10")).
				Faint(true)

	// Input styles - more prominent
	StyleInput = lipgloss.NewStyle().
			Padding(0, 1).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("6")).
			Foreground(lipgloss.Color("15"))

	// Header/Title styles - WhatsApp theme
	StyleTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("2")).
			Padding(0, 1)

	StyleSubtitle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Faint(true)

	// Help text - subtle but visible
	StyleHelp = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Padding(0, 1).
			Italic(true)

	// Error style - more prominent
	StyleError = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("1")).
			Bold(true).
			Padding(0, 1)

	// Sidebar header
	StyleSidebarHeader = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("15")).
				Background(lipgloss.Color("4")).
				Padding(0, 1).
				Width(25)

	// Chat header
	StyleChatHeader = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("4")).
			Padding(0, 1)

	// Divider
	StyleDivider = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8"))
)
