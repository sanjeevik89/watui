package ui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/sanjeevik89/watui/pkg/types"
)

var digitsOnly = regexp.MustCompile(`^\d+$`)

// FormatPeerLabel turns a JID into something readable: "263771234567@s.whatsapp.net"
// becomes "+263771234567". Group JIDs and plain names are returned unchanged. A LID
// ("…@lid") or a channel ("…@newsletter") is an opaque ID, not a phone number, so
// it gives "".
func FormatPeerLabel(jidOrName string) string {
	s := strings.TrimSpace(jidOrName)
	at := strings.LastIndex(s, "@")
	if at == -1 {
		if digitsOnly.MatchString(s) {
			return "+" + s
		}
		return s
	}
	user, host := s[:at], strings.ToLower(s[at+1:])
	if host == "g.us" {
		return s
	}
	if host == "lid" || host == "newsletter" {
		return ""
	}
	if digitsOnly.MatchString(user) {
		return "+" + user
	}
	return user
}

// SameChat compares chat JIDs, treating @c.us and @s.whatsapp.net as equivalent.
func SameChat(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return canonicalJID(a) == canonicalJID(b)
}

func canonicalJID(id string) string {
	lower := strings.ToLower(id)
	at := strings.LastIndex(lower, "@")
	if at == -1 {
		return lower
	}
	user, host := lower[:at], lower[at+1:]
	if host == "c.us" || host == "s.whatsapp.net" {
		return user + "@s.whatsapp.net"
	}
	return lower
}

// MediaLabel is the bracketed placeholder shown for a media type, e.g. "[image]".
func MediaLabel(mediaType string) string {
	switch strings.ToLower(mediaType) {
	case "":
		return ""
	case "image", "video", "audio", "sticker", "location":
		return "[" + strings.ToLower(mediaType) + "]"
	case "document":
		return "[doc]"
	default:
		return "[media]"
	}
}

// MessageBody is the primary text of a message: its text/caption, or a media
// placeholder for media-only messages.
func MessageBody(msg types.Message) string {
	if text := strings.TrimSpace(msg.Text); text != "" {
		if msg.MediaType != "" {
			return MediaLabel(msg.MediaType) + " " + text
		}
		return text
	}
	if label := MediaLabel(msg.MediaType); label != "" {
		return label
	}
	return "—"
}

// SanitizeLine makes s safe to draw on one terminal line: see cleanText.
// Newlines, carriage returns and tabs become spaces.
func SanitizeLine(s string) string {
	return cleanText(s, false)
}

// cleanText makes chat text safe to draw in a terminal. It removes escape
// sequences, control characters and invisible format characters (zero-width
// spaces and joiners, bidi marks and overrides, soft hyphens), which either
// reach the terminal raw or reorder and hide text. It also drops the emoji
// modifiers that terminals disagree about: variation selectors, skin tones,
// keycap marks and tag characters. Per-code-point terminals (ChromeOS
// Terminal, xterm.js) draw "👍🏽" four cells wide where the layout counted two,
// which wrapped the line and garbled the screen. The emoji themselves stay.
// keepNewlines keeps '\n' (and drops '\r') for multi-line message bodies.
func cleanText(s string, keepNewlines bool) string {
	s = ansi.Strip(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' && keepNewlines:
			b.WriteRune('\n')
		case r == '\r' && keepNewlines:
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteRune(' ')
		case r < 0x20, r >= 0x7f && r <= 0x9f: // C0, DEL, C1 controls
		case r == 0x00ad, r == 0x061c, r == 0x180e, r == 0xfeff, // soft hyphen, ALM, MVS, BOM
			r >= 0x200b && r <= 0x200f, // zero-width space, (non-)joiner, LRM, RLM
			r >= 0x2028 && r <= 0x202e, // separators, bidi embeddings and overrides
			r >= 0x2060 && r <= 0x206f, // word joiner, invisible operators, bidi isolates
			r >= 0xfff9 && r <= 0xfffb: // interlinear annotations
		case r >= 0xfe00 && r <= 0xfe0f, r >= 0xe0100 && r <= 0xe01ef: // variation selectors
		case r >= 0x1f3fb && r <= 0x1f3ff: // emoji skin-tone modifiers
		case r == 0x20e3, r >= 0xe0000 && r <= 0xe007f: // keycap mark, tag characters
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
