package ui

import (
	"regexp"
	"strings"

	"github.com/sanjeevik89/watui/pkg/types"
)

var digitsOnly = regexp.MustCompile(`^\d+$`)

// FormatPeerLabel turns a JID into something readable: "263771234567@s.whatsapp.net"
// becomes "+263771234567". Group JIDs and plain names are returned unchanged. A LID
// ("…@lid") is an opaque ID, not a phone number, so it gives "".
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
	if host == "lid" {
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

// SanitizeLine strips zero-width and bidi control characters that cause terminal
// rendering artefacts, and flattens newlines so a message stays one logical line.
func SanitizeLine(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 0x200B && r <= 0x200F, r >= 0x2028 && r <= 0x202F, r == 0xFEFF, r == 0x00AD:
			continue
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
