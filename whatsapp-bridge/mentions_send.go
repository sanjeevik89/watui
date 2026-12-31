package main

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
)

// MentionRef is one mention in a send request: the person, and the name the
// message's text uses for them after an "@".
type MentionRef struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
}

// applyMentions writes WhatsApp's form of each mention into text: "@Priya Raman"
// becomes "@15550100101", the user part of the mentioned JID. That is how
// WhatsApp sends a mention, and how nameMentions reads one back. It returns the
// new text and the JIDs it mentioned, for ContextInfo.MentionedJID.
//
// A mention counts only when its JID is a user (a phone number or a LID), it has
// a name, and "@name" is in the text as a whole name: not followed by a letter or
// digit, so "@Sam" isn't found inside "@Samuel". Longer names go first, so the
// "@Sam" of "@Sam Okafor" isn't taken for someone called Sam. Each JID is
// mentioned once, however often its name appears.
func applyMentions(text string, refs []MentionRef) (string, []string) {
	type mention struct {
		jid  types.JID
		name string
	}
	var ms []mention
	for _, ref := range refs {
		jid, err := types.ParseJID(strings.TrimSpace(ref.JID))
		name := strings.TrimSpace(ref.Name)
		if err != nil || jid.User == "" || name == "" || !isUserServer(jid.Server) {
			continue
		}
		ms = append(ms, mention{jid.ToNonAD(), name})
	}
	sort.SliceStable(ms, func(i, j int) bool { return len(ms[i].name) > len(ms[j].name) })

	var mentioned []string
	seen := map[string]bool{}
	for _, m := range ms {
		next, n := replaceName(text, m.name, m.jid.User)
		if n == 0 {
			continue
		}
		text = next
		if s := m.jid.String(); !seen[s] {
			seen[s] = true
			mentioned = append(mentioned, s)
		}
	}
	return text, mentioned
}

// withMentions puts the mentioned JIDs in ci, the message's ContextInfo (a
// reply's quote, or nil), and returns it: a new ContextInfo when there was none
// and someone is mentioned, nil when there is neither.
func withMentions(ci *waProto.ContextInfo, mentioned []string) *waProto.ContextInfo {
	if len(mentioned) == 0 {
		return ci
	}
	if ci == nil {
		ci = &waProto.ContextInfo{}
	}
	ci.MentionedJID = mentioned
	return ci
}

// isUserServer reports whether a JID on this server is a person: a phone number
// or a LID, not a group, channel or broadcast list.
func isUserServer(server string) bool {
	return server == types.DefaultUserServer || server == types.HiddenUserServer
}

// replaceName writes "@user" over each "@name" in text that isn't followed by a
// letter or digit, and says how many it replaced.
func replaceName(text, name, user string) (string, int) {
	token := "@" + name
	var b strings.Builder
	n := 0
	for {
		i := strings.Index(text, token)
		if i < 0 {
			b.WriteString(text)
			return b.String(), n
		}
		end := i + len(token)
		b.WriteString(text[:i])
		if r, _ := utf8.DecodeRuneInString(text[end:]); end < len(text) && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteString(token)
		} else {
			b.WriteString("@" + user)
			n++
		}
		text = text[end:]
	}
}

const groupMembersPath = "/api/group-members"

// GroupMember is one member of a group, as GET /api/group-members lists them.
type GroupMember struct {
	JID   string `json:"jid"`
	Name  string `json:"name"`
	Phone string `json:"phone,omitempty"`
}

// GroupMembersResponse is the answer of GET /api/group-members.
type GroupMembersResponse struct {
	Success bool          `json:"success"`
	Message string        `json:"message,omitempty"`
	Members []GroupMember `json:"members"`
}

// groupMembers serves GET /api/group-members?chat_jid=<group>: the group's
// members other than you, named the way mentions of them are named, so WaTUI can
// suggest them after an "@".
type groupMembers struct {
	src       groupInfoSource // nil when there is no client
	connected func() bool
	store     *MessageStore
}

func newGroupMembers(client *whatsmeow.Client, store *MessageStore) *groupMembers {
	g := &groupMembers{store: store, connected: func() bool { return false }}
	if client != nil {
		g.src = client
		g.connected = client.IsConnected
	}
	return g
}

func (g *groupMembers) handle(w http.ResponseWriter, r *http.Request) {
	answer := func(status int, resp GroupMembersResponse) {
		if resp.Members == nil {
			resp.Members = []GroupMember{}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(resp)
	}
	fail := func(status int, message string) { answer(status, GroupMembersResponse{Message: message}) }

	if r.Method != http.MethodGet {
		fail(http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	raw := strings.TrimSpace(r.URL.Query().Get("chat_jid"))
	if raw == "" {
		fail(http.StatusBadRequest, "chat_jid is required")
		return
	}
	jid, err := types.ParseJID(raw)
	if err != nil || jid.User == "" || jid.Server != types.GroupServer {
		fail(http.StatusBadRequest, "chat_jid must be a group")
		return
	}
	if g.src == nil || !g.connected() || g.store == nil || g.store.names == nil {
		fail(http.StatusServiceUnavailable, "Not connected to WhatsApp")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), groupLookupTimeout)
	defer cancel()
	info, err := g.src.GetGroupInfo(ctx, jid)
	if err != nil || info == nil {
		reason := "WhatsApp didn't answer"
		if err != nil {
			reason = err.Error()
		}
		fail(http.StatusBadGateway, "Couldn't get the group's members: "+reason)
		return
	}
	answer(http.StatusOK, GroupMembersResponse{Success: true, Members: g.members(r.Context(), info)})
}

// members lists a group's participants other than you, each once, named with
// SenderName (the name a mention of them shows) and sorted by name, then number.
// A participant's JID is the one WhatsApp sends to: its LID in a LID-addressed
// group, so that is the JID a mention uses.
func (g *groupMembers) members(ctx context.Context, info *types.GroupInfo) []GroupMember {
	names := g.store.names
	isSelf := func(p types.GroupParticipant) bool {
		for _, jid := range []types.JID{p.JID, p.PhoneNumber, p.LID} {
			if !jid.IsEmpty() && names.IsSelf(jid) {
				return true
			}
		}
		return false
	}
	out := []GroupMember{}
	seen := map[types.JID]bool{}
	for _, p := range info.Participants {
		jid := p.JID.ToNonAD()
		if jid.User == "" || !isUserServer(jid.Server) || seen[jid] || isSelf(p) {
			continue
		}
		seen[jid] = true
		phone := ""
		if pn := p.PhoneNumber; !pn.IsEmpty() && digitsOnly.MatchString(pn.User) {
			phone = "+" + pn.User
		} else {
			phone = names.Phone(ctx, jid)
		}
		out = append(out, GroupMember{JID: jid.String(), Name: names.SenderName(ctx, jid.String(), "", ""), Phone: phone})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		if out[i].Phone != out[j].Phone {
			return out[i].Phone < out[j].Phone
		}
		return out[i].JID < out[j].JID
	})
	return out
}
