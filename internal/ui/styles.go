package ui

import "github.com/charmbracelet/lipgloss"

// Define WhatsApp brand colors
const (
	ColorGreen     = "#25D366"  // WhatsApp Green
	ColorDarkGreen = "#128C7E"  // Dark Green
	ColorDarkGray  = "#262D31"  // Dark Gray (incoming messages)
	ColorLightGray = "#DCE5E1"  // Light Gray (background)
)

// Styles for different UI elements
var (
	// Status bar styles
	StyleStatusConnected = lipgloss.NewStyle().
		Foreground(lipgloss.Color("10")).
		Bold(true)

	StyleStatusDisconnected = lipgloss.NewStyle().
		Foreground(lipgloss.Color("1")).
		Bold(true)

	// Contact list styles
	StyleContactSelected = lipgloss.NewStyle().
		Background(lipgloss.Color("10")).
		Foreground(lipgloss.Color("0")).
		Padding(0, 1)

	StyleContactUnselected = lipgloss.NewStyle().
		Padding(0, 1)

	StyleContactUnread = lipgloss.NewStyle().
		Bold(true).
		Padding(0, 1)

	// Message styles
	StyleMessageOwn = lipgloss.NewStyle().
		Foreground(lipgloss.Color("10")).
		Align(lipgloss.Right).
		Margin(0, 0, 1, 0)

	StyleMessageOther = lipgloss.NewStyle().
		Foreground(lipgloss.Color("8")).
		Margin(0, 0, 1, 0)

	StyleMessageTimestamp = lipgloss.NewStyle().
		Foreground(lipgloss.Color("8")).
		Faint(true)

	StyleMessageDelivery = lipgloss.NewStyle().
		Foreground(lipgloss.Color("10")).
		Faint(true)

	// Input styles
	StyleInput = lipgloss.NewStyle().
		Padding(0, 1).
		Border(lipgloss.NormalBorder()).
		BorderTop(true).
		BorderForeground(lipgloss.Color("8"))

	// Header/Title styles
	StyleTitle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("10")).
		Background(lipgloss.Color("0"))

	StyleSubtitle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("8")).
		Faint(true)

	// Help text
	StyleHelp = lipgloss.NewStyle().
		Foreground(lipgloss.Color("8")).
		Padding(0, 1)

	// Error style
	StyleError = lipgloss.NewStyle().
		Foreground(lipgloss.Color("1")).
		Bold(true)
)
