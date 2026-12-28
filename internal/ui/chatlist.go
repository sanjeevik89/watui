package ui

import (
	"sort"
	"strings"

	"github.com/sanjeevik89/watui/pkg/types"
)

// ChatFilter limits the chat list to a kind of chat (keys 1-7). Like WhatsApp,
// only Archived lists the chats you archived on your phone.
type ChatFilter int

const (
	FilterAll         ChatFilter = iota // every chat except updates
	FilterDirect                        // direct chats with people
	FilterGroups                        // groups outside communities
	FilterUpdates                       // status updates, channels and business accounts
	FilterMentions                      // groups with messages that mention or reply to you
	FilterArchived                      // chats archived on your phone
	FilterCommunities                   // communities and the groups in them
)

func (f ChatFilter) String() string {
	switch f {
	case FilterDirect:
		return "Direct"
	case FilterGroups:
		return "Groups"
	case FilterUpdates:
		return "Updates"
	case FilterMentions:
		return "Mentions"
	case FilterArchived:
		return "Archived"
	case FilterCommunities:
		return "Communities"
	default:
		return "All"
	}
}

// filterKeys maps the number keys to the chat filters.
var filterKeys = map[string]ChatFilter{
	"1": FilterAll, "2": FilterDirect, "3": FilterGroups, "4": FilterUpdates, "5": FilterMentions,
	"6": FilterArchived, "7": FilterCommunities,
}

// statusChatJID is the chat WhatsApp delivers status updates in. Each message
// in it is someone's status; none of them is a conversation with you.
const statusChatJID = "status@broadcast"

// isStatusChat reports the status updates chat.
func isStatusChat(jid string) bool { return jid == statusChatJID }

// isChannelChat reports a WhatsApp channel (an "…@newsletter" chat): posts its
// admins broadcast to followers, with no conversation and no contact behind it.
func isChannelChat(jid string) bool {
	return strings.HasSuffix(strings.ToLower(jid), "@newsletter")
}

// isUpdatesChat reports the chats WhatsApp keeps in its Updates tab, status
// updates and channels: things to read, not conversations with you. They have
// their own filter (key 4), are left out of "all", are never notified and
// can't be written in.
func isUpdatesChat(jid string) bool { return isStatusChat(jid) || isChannelChat(jid) }

// isBusinessChat reports a direct chat with a WhatsApp Business account (a shop,
// a bank, a delivery service), as the bridge reports it.
func isBusinessChat(c types.Contact) bool {
	return c.IsBusiness && !c.IsGroup && !isUpdatesChat(c.JID)
}

// inUpdatesList reports the chats listed under Updates (key 4) instead of with
// all, direct and groups: status updates, channels and business accounts. Unlike
// the other two, a business chat is still a conversation: it notifies, counts as
// unread and can be written in, so only where it is listed follows this.
func inUpdatesList(c types.Contact) bool { return isUpdatesChat(c.JID) || isBusinessChat(c) }

// manyAuthors reports chats whose messages come from different people, so each
// message is shown with its author: groups and status updates. A channel posts
// as itself.
func manyAuthors(c types.Contact) bool { return c.IsGroup || isStatusChat(c.JID) }

// chatKind names a chat's kind: "direct", "business", "group", "status" or
// "channel".
func chatKind(c types.Contact) string {
	switch {
	case isStatusChat(c.JID):
		return "status"
	case isChannelChat(c.JID):
		return "channel"
	case c.IsGroup:
		return "group"
	case isBusinessChat(c):
		return "business"
	}
	return "direct"
}

// kindTag is the short kind shown next to a chat's name: dm, biz, grp, status
// or channel.
func kindTag(c types.Contact) string {
	switch {
	case isStatusChat(c.JID):
		return "status"
	case isChannelChat(c.JID):
		return "channel"
	case c.IsGroup:
		return "grp"
	case isBusinessChat(c):
		return "biz"
	}
	return "dm"
}

// kindLabel is a chat's kind as the side panes spell it out.
func kindLabel(c types.Contact) string {
	switch {
	case isStatusChat(c.JID):
		return "status updates"
	case isChannelChat(c.JID):
		return "channel"
	case c.IsGroup && c.IsCommunity:
		return "community group"
	case c.IsGroup:
		return "group"
	case isBusinessChat(c):
		return "business account"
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
		updates := inUpdatesList(c)
		if c.IsArchived != (opts.Filter == FilterArchived) {
			continue // archived chats are listed under Archived only, and all of them there
		}
		switch opts.Filter {
		case FilterAll:
			if updates {
				continue
			}
		case FilterDirect:
			if c.IsGroup || updates {
				continue
			}
		case FilterGroups:
			if !c.IsGroup || c.IsCommunity || updates {
				continue
			}
		case FilterUpdates:
			if !updates {
				continue
			}
		case FilterMentions:
			if !c.IsGroup || updates {
				continue
			}
		case FilterCommunities:
			if !c.IsCommunity || updates {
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

// unnamedChannel labels a channel whose name hasn't arrived yet.
const unnamedChannel = "Unnamed channel"

func displayName(c types.Contact) string {
	if strings.TrimSpace(c.Name) != "" {
		return c.Name
	}
	if label := FormatPeerLabel(c.JID); label != "" {
		return label
	}
	if isChannelChat(c.JID) {
		return unnamedChannel
	}
	return unknownContact
}
