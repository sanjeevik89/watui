package ui

import (
	"strings"
	"unicode/utf8"
)

// SafeSubstring safely extracts a substring from UTF-8 text
// This prevents breaking multi-byte characters (important for Tamil, Devanagari, etc.)
func SafeSubstring(s string, start, end int) string {
	runes := []rune(s)
	if start > len(runes) {
		start = len(runes)
	}
	if end > len(runes) {
		end = len(runes)
	}
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	return string(runes[start:end])
}

// RuneLen returns the number of visible characters in a UTF-8 string
func RuneLen(s string) int {
	return utf8.RuneCountInString(s)
}

// TruncateString truncates a string to a maximum number of runes
// This is important for terminal rendering with multi-byte characters
func TruncateString(s string, maxWidth int) string {
	if RuneLen(s) <= maxWidth {
		return s
	}
	return SafeSubstring(s, 0, maxWidth) + "…"
}

// WrapText wraps text to a given width, preserving multi-byte characters
func WrapText(text string, width int) []string {
	if width <= 0 {
		return []string{text}
	}

	var lines []string
	runes := []rune(text)

	var currentLine strings.Builder
	for i := 0; i < len(runes); i++ {
		r := runes[i]

		// Handle newlines
		if r == '\n' {
			lines = append(lines, currentLine.String())
			currentLine.Reset()
			continue
		}

		// Check current line width
		lineLen := utf8.RuneCountInString(currentLine.String())

		// For some scripts (Tamil, Devanagari, etc.), characters can be wider in terminal
		// We estimate width conservatively
		if lineLen >= width {
			if currentLine.Len() > 0 {
				lines = append(lines, currentLine.String())
				currentLine.Reset()
			}
		}

		currentLine.WriteRune(r)
	}

	if currentLine.Len() > 0 {
		lines = append(lines, currentLine.String())
	}

	return lines
}

// IsValidUTF8 checks if a string is valid UTF-8
func IsValidUTF8(s string) bool {
	return utf8.ValidString(s)
}
