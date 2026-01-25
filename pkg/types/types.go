package types

import "time"

// Message represents a WhatsApp message
type Message struct {
	ID        string
	From      string    // JID (e.g., "1234567890@s.whatsapp.net")
	Text      string
	Timestamp time.Time
	Delivered bool
	Read      bool
	MediaURL  string
	IsOwn     bool // True if this is the user's own message
}

// Contact represents a WhatsApp contact
type Contact struct {
	JID      string // Unique identifier
	Name     string
	IsGroup  bool
	Presence bool
	Icon     string // "🟢" for online, "⚫" for offline
	LastMsg  string
	Unread   int
}

// ConnectionStatus represents the connection state
type ConnectionStatus struct {
	Connected bool
	Reason    string
}
