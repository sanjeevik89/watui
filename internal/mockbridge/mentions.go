package mockbridge

import (
	"net/http"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sanjeevik89/watui/internal/whatsapp"
)

// handleGroupMembers serves GET /api/group-members like watbridge: a group's
// members other than you, named like their messages, sorted by name.
func (s *Server) handleGroupMembers(w http.ResponseWriter, r *http.Request) {
	if s.opts.NoGroupMembers {
		writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "message": "not found"})
		return
	}
	fail := func(code int, message string) {
		writeJSON(w, code, whatsapp.GroupMembersResponse{Message: message, Members: []whatsapp.GroupMember{}})
	}
	if r.Method != http.MethodGet {
		fail(http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	jid := strings.TrimSpace(r.URL.Query().Get("chat_jid"))
	if jid == "" {
		fail(http.StatusBadRequest, "chat_jid is required")
		return
	}
	if !strings.HasSuffix(jid, "@g.us") || numberOf(jid) == "" {
		fail(http.StatusBadRequest, "chat_jid must be a group")
		return
	}

	s.mu.Lock()
	c, ok := s.chats[jid]
	if !ok || !c.IsGroup {
		s.mu.Unlock()
		fail(http.StatusBadGateway, "Couldn't get the group's members: item-not-found")
		return
	}
	members := []whatsapp.GroupMember{}
	seen := map[string]bool{}
	for _, n := range c.Members {
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		members = append(members, whatsapp.GroupMember{JID: dm(n), Name: s.nameOf(n), Phone: "+" + n})
	}
	s.mu.Unlock()

	sort.SliceStable(members, func(i, j int) bool {
		a, b := strings.ToLower(members[i].Name), strings.ToLower(members[j].Name)
		if a != b {
			return a < b
		}
		if members[i].Phone != members[j].Phone {
			return members[i].Phone < members[j].Phone
		}
		return members[i].JID < members[j].JID
	})
	writeJSON(w, http.StatusOK, whatsapp.GroupMembersResponse{Success: true, Members: members})
}

// handleSends serves GET /mock/sends, the mock's own record of what WaTUI asked
// it to send (watbridge has no such endpoint), so a scripted run can check the
// mentions that came with a message.
func (s *Server) handleSends(w http.ResponseWriter, r *http.Request) {
	type send struct {
		Recipient  string                `json:"recipient"`
		Message    string                `json:"message"`
		ReplyToID  string                `json:"reply_to_id,omitempty"`
		Mentions   []whatsapp.MentionRef `json:"mentions,omitempty"`
		MentionAll bool                  `json:"mention_all,omitempty"`
		Mentioned  []string              `json:"mentioned,omitempty"`
		Wire       string                `json:"wire"`
	}
	out := []send{}
	for _, rec := range s.Sends() {
		out = append(out, send{
			Recipient: rec.Recipient, Message: rec.Message, ReplyToID: rec.ReplyToID,
			Mentions: rec.Mentions, MentionAll: rec.MentionAll, Mentioned: rec.Mentioned, Wire: rec.Wire,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sends": out})
}

// applyMentions follows watbridge's rules for a send's mentions: each mention
// of a user (a phone number or LID JID, with a name) whose "@name" is in text as
// a whole name, not followed by a letter, digit or combining mark, becomes
// "@<number>". At each "@" the longest name that fits wins, the text is read
// once, and each JID counts once, in the order the text names them. It returns
// the text WhatsApp gets, the text the bridge reads back (each mention named
// after the person, as watbridge names them), and the JIDs mentioned. Caller
// holds s.mu.
func (s *Server) applyMentions(text string, refs []whatsapp.MentionRef) (wire, shown string, mentioned []string) {
	type mention struct{ token, jid, user string }
	var ms []mention
	for _, ref := range refs {
		jid, name := strings.TrimSpace(ref.JID), strings.TrimSpace(ref.Name)
		user, server, ok := strings.Cut(jid, "@")
		user, _, _ = strings.Cut(user, ":") // a device's JID mentions its user
		if !ok || user == "" || name == "" || (server != "s.whatsapp.net" && server != "lid") {
			continue
		}
		ms = append(ms, mention{"@" + name, user + "@" + server, user})
	}
	sort.SliceStable(ms, func(i, j int) bool { return len(ms[i].token) > len(ms[j].token) })

	var w, sh strings.Builder
	seen := map[string]bool{}
	for i := 0; i < len(text); {
		found := false
		if text[i] == '@' {
			for _, m := range ms {
				if strings.HasPrefix(text[i:], m.token) && endsName(text[i+len(m.token):]) {
					w.WriteString("@" + m.user)
					sh.WriteString("@" + s.nameOf(m.user))
					i += len(m.token)
					if !seen[m.jid] {
						seen[m.jid] = true
						mentioned = append(mentioned, m.jid)
					}
					found = true
					break
				}
			}
		}
		if !found {
			w.WriteByte(text[i])
			sh.WriteByte(text[i])
			i++
		}
	}
	return w.String(), sh.String(), mentioned
}

// endsName reports whether a name may end where rest begins: at the end of the
// text, or before anything but a letter, digit or combining mark.
func endsName(rest string) bool {
	r, size := utf8.DecodeRuneInString(rest)
	return size == 0 || !(unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r))
}
