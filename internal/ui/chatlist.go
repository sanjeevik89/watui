package ui

import (
	"sort"
	"strings"

	"github.com/sanjeevik89/watui/pkg/types"
)

// ChatFilter limits the chat list to a kind of chat (keys 1/2/3).
type ChatFilter int

const (
	FilterAll ChatFilter = iota
	FilterDirect
	FilterGroups
)

func (f ChatFilter) String() string {
	switch f {
	case FilterDirect:
		return "Direct"
	case FilterGroups:
		return "Groups"
	default:
		return "All"
	}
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
		if opts.Filter == FilterDirect && c.IsGroup {
			continue
		}
		if opts.Filter == FilterGroups && !c.IsGroup {
			continue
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
