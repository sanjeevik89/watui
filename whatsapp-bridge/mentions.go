package main

import (
	"context"
	"strings"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
)

// MentionInfo holds information about who was mentioned in a message.
type MentionInfo struct {
	ID           string `json:"id"`
	ChatJID      string `json:"chat_jid"`
	SenderName   string `json:"sender_name"`
	Text         string `json:"text"`
	MentionedMe  bool   `json:"mentioned_me"`
	QuotedFromMe bool   `json:"quoted_from_me"`
}

// extractMentions extracts mention information from WhatsApp message.
func extractMentionInfo(msg *waProto.Message, names *NameResolver) MentionInfo {
	var info MentionInfo
	ci := contextInfo(msg)
	if ci == nil {
		return info
	}

	// Extract mentioned JIDs
	for _, mentioned := range ci.GetMentionedJID() {
		jid, err := types.ParseJID(mentioned)
		if err != nil || jid.User == "" {
			continue
		}
		jid = jid.ToNonAD()
		info.JIDs = append(info.JIDs, jid.String())
		if names.IsSelf(jid) {
			info.MentionedMe = true
		}
	}

	// Check for "@all" mentions
	if ci.GetNonJIDMentions() > 0 {
		info.MentionedMe = true
	}

	return info
}

// hasMentionOf checks if text contains a valid @mention pattern.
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

// replaceMention replaces @user with @label in text.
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
		if end < len(text) && text[end] >= '0' && text[end] <= '9' {
			b.WriteString(token)
		} else {
			b.WriteString("@" + label)
		}
		text = text[end:]
	}
}

// nameMentions replaces numeric mentions with names from contact list.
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