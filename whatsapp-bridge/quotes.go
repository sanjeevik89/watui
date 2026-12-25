package main

// Quoted replies: who wrote the message a reply quotes.
//
// WhatsApp sends a reply's quote in its ContextInfo: the quoted text, the quoted
// message's ID (StanzaID) and its author (Participant, a phone-number or LID JID).
// The bridge stores all three, and names the author when messages are read, the
// same way it names senders. When a reply carries no author, the quoted message
// itself is used if this bridge stored it.

import (
	"context"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
)

// quoteInfo is what a reply says about the message it quotes.
type quoteInfo struct {
	Text      string // snippet of the quoted message; "" when this is not a reply
	ID        string // the quoted message's ID
	SenderJID string // the quoted message's author; "" when the reply doesn't say
}

// contextInfo is the ContextInfo of whichever content field msg carries.
func contextInfo(msg *waProto.Message) *waProto.ContextInfo {
	switch {
	case msg == nil:
		return nil
	case msg.GetExtendedTextMessage() != nil:
		return msg.GetExtendedTextMessage().GetContextInfo()
	case msg.GetImageMessage() != nil:
		return msg.GetImageMessage().GetContextInfo()
	case msg.GetVideoMessage() != nil:
		return msg.GetVideoMessage().GetContextInfo()
	case msg.GetAudioMessage() != nil:
		return msg.GetAudioMessage().GetContextInfo()
	case msg.GetDocumentMessage() != nil:
		return msg.GetDocumentMessage().GetContextInfo()
	case msg.GetStickerMessage() != nil:
		return msg.GetStickerMessage().GetContextInfo()
	}
	return nil
}

// mentionsAnyJID reports whether the message explicitly mentions one of the
// supplied WhatsApp identities.
func mentionsAnyJID(msg *waProto.Message, own []types.JID) bool {
	ci := contextInfo(msg)
	if ci == nil {
		return false
	}
	for _, raw := range ci.GetMentionedJID() {
		jid, err := types.ParseJID(raw)
		if err != nil {
			continue
		}
		jid = jid.ToNonAD()
		for _, self := range own {
			self = self.ToNonAD()
			if jid.User == self.User && jid.Server == self.Server {
				return true
			}
		}
	}
	return false
}

// extractQuote returns the quote of a reply, or a zero quoteInfo.
func extractQuote(msg *waProto.Message) quoteInfo {
	ci := contextInfo(msg)
	if ci == nil || ci.GetQuotedMessage() == nil {
		return quoteInfo{}
	}
	return quoteFromContext(ci)
}

// quoteFromContext is the quote a ContextInfo holds.
func quoteFromContext(ci *waProto.ContextInfo) quoteInfo {
	q := quoteInfo{ID: ci.GetStanzaID(), SenderJID: ci.GetParticipant(), Text: "[message]"}
	quoted := ci.GetQuotedMessage()
	if text := extractTextContent(quoted); text != "" {
		q.Text = snippet(text, 80)
	} else if mediaType, _, _, _, _, _, _ := extractMediaInfo(quoted); mediaType != "" {
		q.Text = "[" + mediaType + "]"
	}
	if jid, err := types.ParseJID(q.SenderJID); err == nil && q.SenderJID != "" {
		q.SenderJID = jid.ToNonAD().String()
	}
	return q
}

// selfSource reports your own JIDs: your phone number and your LID.
type selfSource interface {
	OwnJIDs() []types.JID
}

// OwnJIDs returns this device's phone-number JID and LID, as far as they are known.
func (d deviceContacts) OwnJIDs() []types.JID {
	dev := d.device()
	if dev == nil {
		return nil
	}
	var own []types.JID
	if dev.ID != nil {
		own = append(own, dev.ID.ToNonAD())
	}
	if !dev.LID.IsEmpty() {
		own = append(own, dev.LID.ToNonAD())
	}
	return own
}

// IsSelf reports whether jid is you, under your phone number or your LID.
func (r *NameResolver) IsSelf(jid types.JID) bool {
	if r == nil || jid.IsEmpty() {
		return false
	}
	self, ok := r.src.(selfSource)
	if !ok {
		return false
	}
	jid = jid.ToNonAD()
	for _, own := range self.OwnJIDs() {
		if own.User == jid.User && own.Server == jid.Server {
			return true
		}
	}
	return false
}

// quoteColumns and quoteJoin read a reply's quote author and, when the bridge
// stored it, the quoted message itself. The messages table must be aliased m.
const (
	quoteColumns = `COALESCE(m.quoted_sender_jid, ''), q.id IS NOT NULL,
			COALESCE(q.sender_jid, ''), COALESCE(q.sender, ''), COALESCE(q.sender_name, ''), COALESCE(q.is_from_me, 0)`
	quoteJoin = `LEFT JOIN messages q ON q.id = m.quoted_id AND q.chat_jid = m.chat_jid AND m.quoted_id <> ''`
)

// storedQuote is a quote as read with quoteColumns.
type storedQuote struct {
	senderJID string // the reply's quoted_sender_jid

	found           bool // the quoted message is stored
	quotedSenderJID string
	quotedSender    string
	quotedPushName  string
	quotedFromMe    bool
}

// scanDest is where rows.Scan puts quoteColumns.
func (q *storedQuote) scanDest() []any {
	return []any{&q.senderJID, &q.found, &q.quotedSenderJID, &q.quotedSender, &q.quotedPushName, &q.quotedFromMe}
}

// nameQuote fills in who wrote the message m quotes: QuotedFromMe for you,
// otherwise the author's JID and name. Old rows with no author are left alone.
func (store *MessageStore) nameQuote(ctx context.Context, m *MessageInfo, q storedQuote) {
	if m.QuotedText == "" {
		return
	}
	jid := senderJIDFrom(q.senderJID, "")
	pushName := ""
	if jid.IsEmpty() && q.found {
		if q.quotedFromMe {
			m.QuotedFromMe = true
			return
		}
		jid = senderJIDFrom(q.quotedSenderJID, q.quotedSender)
	}
	if jid.IsEmpty() {
		return
	}
	if q.found && !q.quotedFromMe && sameUser(jid, senderJIDFrom(q.quotedSenderJID, q.quotedSender)) {
		pushName = q.quotedPushName
	}
	if store.names.IsSelf(jid) {
		m.QuotedFromMe = true
		return
	}
	m.QuotedSenderJID = jid.String()
	m.QuotedSenderName = store.names.SenderName(ctx, jid.String(), "", pushName)
}

func sameUser(a, b types.JID) bool {
	return !a.IsEmpty() && a.User == b.User && a.Server == b.Server
}
