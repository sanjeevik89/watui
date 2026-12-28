package main

// Quoted replies: who wrote the message a reply quotes.
//
// WhatsApp sends a reply's quote in its ContextInfo: the quoted text, the quoted
// message's ID (StanzaID) and its author (Participant, a phone-number or LID JID).
// The bridge stores all three, and names the author when messages are read, the
// same way it names senders. When a reply carries no author, the quoted message
// itself is used if this bridge stored it.
//
// Mentions travel in the same ContextInfo: mentionedJID lists the users a message
// @mentions (their numbers are written into its text), and nonJIDMentions counts
// mentions of everyone ("@all").

import (
	"context"
	"strings"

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

// extractQuote returns the quote of a reply, or a zero quoteInfo.
func extractQuote(msg *waProto.Message) quoteInfo {
	ci := contextInfo(msg)
	if ci == nil || ci.GetQuotedMessage() == nil {
		return quoteInfo{}
	}
	return quoteFromContext(ci)
}

// mentionInfo is who a message @mentions: the users it names, and whether that
// includes you.
type mentionInfo struct {
	Me   bool     // the message mentions you, or everyone in the group
	JIDs []string // the users it mentions, as non-AD JIDs
}

// extractMentions reads a message's @mentions. A mention of everyone ("@all")
// names nobody: WhatsApp counts it in nonJIDMentions instead of mentionedJID.
func extractMentions(msg *waProto.Message, names *NameResolver) mentionInfo {
	ci := contextInfo(msg)
	var info mentionInfo
	for _, mentioned := range ci.GetMentionedJID() {
		jid, err := types.ParseJID(mentioned)
		if err != nil || jid.User == "" {
			continue
		}
		jid = jid.ToNonAD()
		info.JIDs = append(info.JIDs, jid.String())
		if names.IsSelf(jid) {
			info.Me = true
		}
	}
	if ci.GetNonJIDMentions() > 0 {
		info.Me = true
	}
	return info
}

// hasMentionOf reports whether text holds "@user" with no more digits after it,
// the way WhatsApp writes a mention into a message's text.
func hasMentionOf(text, user string) bool {
	token := "@" + user
	for rest := text; ; {
		i := strings.Index(rest, token)
		if i < 0 {
			return false
		}
		rest = rest[i+len(token):]
		if rest == "" || rest[0] < '0' || rest[0] > '9' {
			return true
		}
	}
}

// replaceMention writes "@label" over each "@user" in text that has no more
// digits after it, so "@1555" leaves "@15550" alone.
func replaceMention(text, user, label string) string {
	token := "@" + user
	var b strings.Builder
	for {
		i := strings.Index(text, token)
		if i < 0 {
			b.WriteString(text)
			return b.String()
		}
		end := i + len(token)
		b.WriteString(text[:i])
		if end < len(text) && text[end] >= '0' && text[end] <= '9' {
			b.WriteString(token)
		} else {
			b.WriteString("@" + label)
		}
		text = text[end:]
	}
}

// nameMentions puts names in place of the numbers WhatsApp writes for mentions:
// "@15550100101" becomes "@Priya Raman", and a mention of you "@You". jids is a
// message's stored mentioned_jids.
func (store *MessageStore) nameMentions(ctx context.Context, text, jids string) string {
	if text == "" || jids == "" || store.names == nil {
		return text
	}
	for _, s := range strings.Fields(jids) {
		jid, err := types.ParseJID(s)
		if err != nil || jid.User == "" {
			continue
		}
		label := "You"
		if !store.names.IsSelf(jid) {
			label = store.names.SenderName(ctx, jid.String(), "", "")
		}
		if label != "" {
			text = replaceMention(text, jid.User, label)
		}
	}
	return text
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

// OwnJIDs returns your phone-number JID and LID, as far as they are known.
func (r *NameResolver) OwnJIDs() []types.JID {
	if r == nil {
		return nil
	}
	self, ok := r.src.(selfSource)
	if !ok {
		return nil
	}
	return self.OwnJIDs()
}

// IsSelf reports whether jid is you, under your phone number or your LID.
func (r *NameResolver) IsSelf(jid types.JID) bool {
	if jid.IsEmpty() {
		return false
	}
	jid = jid.ToNonAD()
	for _, own := range r.OwnJIDs() {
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
