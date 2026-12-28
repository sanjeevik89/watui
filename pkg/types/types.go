package types

import "time"

// Message represents a WhatsApp message
type Message struct {
	ID          string
	From        string // JID (e.g., "1234567890@s.whatsapp.net")
	Text        string
	Timestamp   time.Time
	Delivered   bool
	Read        bool
	MediaURL    string
	IsOwn       bool   // True if this is the user's own message
	ChatJID     string // Chat the message belongs to (set for live updates)
	ChatName    string // Display name of that chat (set for live updates)
	MediaType   string // "image", "video", "audio", "document" or "" for text
	Filename    string // Media filename suggested by the bridge
	QuotedText  string // Snippet of the message this one replies to
	QuotedFrom  string // Name of the quoted message's author ("" if unknown or yours)
	QuotedOwn   bool   // The quoted message is yours
	SenderName  string // Author's name as resolved by the bridge ("" if unknown or own)
	ChatMuted   bool   // The chat is muted on your phone (set for live updates)
	MentionedMe bool   // This incoming message explicitly mentions the signed-in user
	ViewOnce    bool   // Media that opens only on your phone

	// How often it was forwarded (0: not forwarded), and from which channel
	ForwardingScore int
	ForwardedFrom   string
	// Uploading is set on a file you are sending until the bridge has sent it;
	// SendError says why sending it failed.
	Uploading bool
	SendError string
}

// Contact represents a WhatsApp contact
type Contact struct {
	JID             string // Unique identifier
	Name            string
	IsGroup         bool
	IsCommunity     bool // a community, or a group in one (listed under key 7)
	IsArchived      bool // archived on your phone (listed only under key 6)
	Presence        bool
	Icon            string // "🟢" for online, "⚫" for offline
	LastMsg         string
	LastMessageTime time.Time
	Unread          int
	Phone           string // +E.164 number of a direct chat, when known
	// Muted is true while the chat is muted on your phone: WaTUI then plays no
	// sound and shows no notification for it. MutedUntil is when the mute ends,
	// or the zero time when it is muted "always". MuteKnown is false when the
	// bridge doesn't report mutes at all (watbridge before v0.7.1).
	Muted      bool
	MutedUntil time.Time
	MuteKnown  bool
	// IsBusiness is true for a direct chat with a WhatsApp Business account. It
	// is listed under Updates, but notifies and can be written in like any chat.
	IsBusiness bool
}

// ConnectionStatus represents the connection state
type ConnectionStatus struct {
	Connected bool
	Reason    string
}
