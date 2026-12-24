package ui

import (
	"strings"

	"github.com/sanjeevik89/watui/pkg/types"
)

// finderKind tells chat results apart from message results.
type finderKind int

const (
	finderChat finderKind = iota
	finderMessage
)

// finderItem is one searchable entry in the fuzzy finder (Ctrl+K or /).
type finderItem struct {
	kind    finderKind
	chatJID string
	msgID   string
	label   string // main line
	detail  string // secondary text (chat type, timestamp)
	search  string // lower-cased haystack
}

// maxFinderResults caps the result list so rendering stays fast on big accounts.
const maxFinderResults = 50

// MatchesAllTerms reports whether every whitespace-separated term in query occurs
// in haystack (case-insensitive). An empty query matches everything.
func MatchesAllTerms(haystack, query string) bool {
	h := strings.ToLower(haystack)
	for _, term := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(h, term) {
			return false
		}
	}
	return true
}

// buildFinderItems indexes every chat plus the messages of the active chat
// (newest first, so recent hits rank higher). sender labels message authors; nil
// uses "You" or the formatted phone number.
func buildFinderItems(contacts []types.Contact, activeChat string, messages []types.Message, sender func(types.Message) string) []finderItem {
	items := make([]finderItem, 0, len(contacts)+len(messages))
	for _, c := range contacts {
		kind := "direct"
		if c.IsGroup {
			kind = "group"
		}
		name := displayName(c)
		items = append(items, finderItem{
			kind:    finderChat,
			chatJID: c.JID,
			label:   name,
			detail:  kind,
			search:  strings.ToLower(name + " " + c.JID + " " + kind + " " + c.LastMsg),
		})
	}
	if activeChat == "" {
		return items
	}
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		who := "You"
		if sender != nil {
			who = sender(msg)
		} else if !msg.IsOwn {
			who = FormatPeerLabel(msg.From)
		}
		body := SanitizeLine(MessageBody(msg))
		items = append(items, finderItem{
			kind:    finderMessage,
			chatJID: activeChat,
			msgID:   msg.ID,
			label:   who + ": " + body,
			detail:  msg.Timestamp.Format("Jan 2 15:04"),
			search:  strings.ToLower(who + " " + body + " " + quoteAuthor(msg) + " " + msg.QuotedText),
		})
	}
	return items
}

// filterFinderItems returns the items matching query, chats before messages,
// capped at maxFinderResults.
func filterFinderItems(items []finderItem, query string) []finderItem {
	out := make([]finderItem, 0, maxFinderResults)
	for _, it := range items {
		if MatchesAllTerms(it.search, query) {
			out = append(out, it)
			if len(out) == maxFinderResults {
				break
			}
		}
	}
	return out
}
