package ui

import (
	"sort"
	"strings"

	"github.com/sanjeevik89/watui/pkg/types"
)

// ChatFilter limits the chat list to a kind of chat (keys 1-4).
type ChatFilter int

const (
	FilterAll    ChatFilter = iota // every chat except status updates
	FilterDirect                   // direct chats
	FilterGroups                   // groups
	FilterStatus                   // status updates
)

func (f ChatFilter) String() string {
	switch f {
	case FilterDirect:
		return "Direct"
	case FilterGroups:
		return "Groups"
	case FilterStatus:
		return "Status"
	default:
		return "All"
	}
}

// filterKeys maps the number keys to the chat filters.
var filterKeys = map[string]ChatFilter{"1": FilterAll, "2": FilterDirect, "3": FilterGroups, "4": FilterStatus}

// statusChatJID is the chat WhatsApp delivers status updates in. Each message
// in it is someone's status; none of them is a conversation with you.
const statusChatJID = "status@broadcast"

// isStatusChat reports the status updates chat.
func isStatusChat(jid string) bool { return jid == statusChatJID }

// manyAuthors reports chats whose messages come from different people, so each
// message is shown with its author: groups and status updates.
func manyAuthors(c types.Contact) bool { return c.IsGroup || isStatusChat(c.JID) }

// chatKind names a chat's kind: "direct", "group" or "status".
func chatKind(c types.Contact) string {
	switch {
	case isStatusChat(c.JID):
		return "status"
	case c.IsGroup:
		return "group"
	}
	return "direct"
}

// kindTag is the short kind shown next to a chat's name: dm, grp or status.
func kindTag(c types.Contact) string {
	switch {
	case isStatusChat(c.JID):
		return "status"
	case c.IsGroup:
		return "grp"
	}
	return "dm"
}

// kindLabel is a chat's kind as the side panes spell it out.
func kindLabel(c types.Contact) string {
	switch {
	case isStatusChat(c.JID):
		return "status updates"
	case c.IsGroup:
		return "group"
	}
	return "direct message"
}

// ChatSort orders the chat list (key o cycles through them).
type ChatSort int

const (
	SortRecent ChatSort = iota
	SortUnread
	SortAlpha
)

func (s ChatSort) String() string {
	switch s {
	case SortUnread:
		return "Unread first"
	case SortAlpha:
		return "A–Z"
	default:
		return "Recent"
	}
}

// Next returns the following sort mode, wrapping around.
func (s ChatSort) Next() ChatSort { return (s + 1) % 3 }

// ChatListOptions controls which chats are visible and in what order.
type ChatListOptions struct {
	Filter     ChatFilter
	Sort       ChatSort
	UnreadOnly bool
}

// FilterSortChats returns the visible chats for opts without modifying contacts.
// Recent order keeps the input order when timestamps are missing (the bridge
// already returns chats newest first).
func FilterSortChats(contacts []types.Contact, opts ChatListOptions) []types.Contact {
	out := make([]types.Contact, 0, len(contacts))
	for _, c := range contacts {
		status := isStatusChat(c.JID)
		switch opts.Filter {
		case FilterAll:
			if status {
				continue
			}
		case FilterDirect:
			if c.IsGroup || status {
				continue
			}
		case FilterGroups:
			if !c.IsGroup {
				continue
			}
		case FilterStatus:
			if !status {
				continue
			}
		}
		if opts.UnreadOnly && c.Unread <= 0 {
			continue
		}
		out = append(out, c)
	}

	switch opts.Sort {
	case SortRecent:
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].LastMessageTime.After(out[j].LastMessageTime)
		})
	case SortUnread:
		sort.SliceStable(out, func(i, j int) bool {
			ui, uj := out[i].Unread > 0, out[j].Unread > 0
			if ui != uj {
				return ui
			}
			return out[i].LastMessageTime.After(out[j].LastMessageTime)
		})
	case SortAlpha:
		sort.SliceStable(out, func(i, j int) bool {
			return strings.ToLower(displayName(out[i])) < strings.ToLower(displayName(out[j]))
		})
	}
	return out
}

// PageBounds returns the [start, end) slice bounds of page (0-indexed) and the
// clamped page and total page count. There is always at least one page.
func PageBounds(total, page, pageSize int) (start, end, safePage, totalPages int) {
	if pageSize <= 0 {
		pageSize = 10
	}
	totalPages = (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	safePage = page
	if safePage < 0 {
		safePage = 0
	}
	if safePage > totalPages-1 {
		safePage = totalPages - 1
	}
	start = safePage * pageSize
	end = start + pageSize
	if end > total {
		end = total
	}
	if start > end {
		start = end
	}
	return start, end, safePage, totalPages
}

// indexOfJID returns the index of jid in contacts, or -1.
func indexOfJID(contacts []types.Contact, jid string) int {
	for i, c := range contacts {
		if c.JID == jid {
			return i
		}
	}
	return -1
}

// unknownContact labels someone WhatsApp has given no name or number for.
const unknownContact = "Unknown contact"

func displayName(c types.Contact) string {
	if strings.TrimSpace(c.Name) != "" {
		return c.Name
	}
	if label := FormatPeerLabel(c.JID); label != "" {
		return label
	}
	return unknownContact
}
