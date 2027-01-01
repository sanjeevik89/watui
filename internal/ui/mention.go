package ui

// Mentions while writing: in a group, "@" at the start of the message or after
// a space opens a list of the group's members. ↑/↓ (or Ctrl+P/N) move, Tab or
// Enter insert "@Name ", Esc closes the list. A name inserted from the list is
// sent as a real WhatsApp mention while it is still in the message; one typed
// by hand stays plain text. Selecting Everyone sends WhatsApp's @all mention.

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sanjeevik89/watui/internal/whatsapp"
)

// mentionRows is how many members the list shows at once.
const mentionRows = 5

// mentionMember is a group member as the list shows them.
type mentionMember struct {
	JID   string
	Label string // the name inserted after "@": unique in the group, safe to draw
	Phone string // "+15550100101", or "" when the bridge doesn't know it
	All   bool
	name  string // the name before anything was added to tell it apart, lower case, for sorting
}

// mentionPick is a mention inserted from the list.
type mentionPick struct{ JID, Label string }

// mentionState backs the member list and the mentions you picked.
type mentionState struct {
	members   map[string][]mentionMember // per group, once the bridge answered
	loading   map[string]bool            // per group, while the bridge is asked
	failed    map[string]bool            // per group, the bridge couldn't say (asked again after r)
	picked    map[string][]mentionPick   // per chat, with its draft
	pickedAll map[string]bool            // per chat, when this draft picked @all
	gen       int                        // bumped by r, so an older answer is dropped
	noBridge  bool                       // the bridge can't list members (asked again after r)
	warned    bool                       // the old-bridge note was shown this session

	open     bool
	start    int    // rune index of the "@" that opened the list
	query    string // what follows the "@", up to the cursor
	matches  []mentionMember
	sel, top int
	escAt    int // 1 + the rune index of the "@" whose list Esc closed, 0 for none
}

// groupMembersMsg is the bridge's answer about a group's members.
type groupMembersMsg struct {
	chat    string
	gen     int
	members []whatsapp.GroupMember
	err     error
}

func (m Model) loadGroupMembersCmd(chat string, gen int) tea.Cmd {
	client := m.waClient
	return func() tea.Msg {
		members, err := client.GroupMembers(chat)
		return groupMembersMsg{chat: chat, gen: gen, members: members, err: err}
	}
}

// mentionLabels names the members the way the list shows them: each name made
// safe to draw, and the ones two members share told apart by the last digits
// of their numbers, or a counter when that isn't enough.
func mentionLabels(members []whatsapp.GroupMember) []mentionMember {
	out := make([]mentionMember, 0, len(members))
	count := map[string]int{}
	for _, gm := range members {
		label := strings.Join(strings.Fields(SanitizeLine(gm.Name)), " ")
		if label == "" {
			label = gm.Phone
		}
		if label == "" {
			label = "Unknown contact"
		}
		out = append(out, mentionMember{JID: gm.JID, Label: label, Phone: SanitizeLine(gm.Phone), name: strings.ToLower(label)})
		count[strings.ToLower(label)]++
	}
	for i := range out {
		if digits := digitsOf(out[i].Phone); count[strings.ToLower(out[i].Label)] > 1 && len(digits) >= 4 {
			out[i].Label += " (" + digits[len(digits)-4:] + ")"
		}
	}
	seen := map[string]bool{}
	for i := range out {
		base, label := out[i].Label, out[i].Label
		for n := 2; seen[strings.ToLower(label)]; n++ {
			label = fmt.Sprintf("%s (%d)", base, n)
		}
		out[i].Label = label
		seen[strings.ToLower(label)] = true
	}
	// A-Z by name, members who share one by their whole number
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].name != out[j].name {
			return out[i].name < out[j].name
		}
		if out[i].Phone != out[j].Phone {
			return out[i].Phone < out[j].Phone
		}
		return strings.ToLower(out[i].Label) < strings.ToLower(out[j].Label)
	})
	return out
}

func digitsOf(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// matchMembers keeps the members whose name has a word starting with query (any
// case), or whose number starts with it.
func matchMembers(members []mentionMember, query string) []mentionMember {
	q := strings.ToLower(query)
	digits := ""
	if d := strings.TrimPrefix(q, "+"); d != "" && digitsOf(d) == d {
		digits = d
	}
	var out []mentionMember
	for _, mm := range members {
		if q == "" {
			out = append(out, mm)
			continue
		}
		label := strings.ToLower(mm.Label)
		ok := strings.HasPrefix(label, q)
		for _, word := range strings.Fields(label) {
			ok = ok || strings.HasPrefix(word, q)
		}
		if digits != "" && strings.HasPrefix(digitsOf(mm.Phone), digits) {
			ok = true
		}
		if ok {
			out = append(out, mm)
		}
	}
	if len(q) >= 2 && (strings.HasPrefix("all", q) || strings.HasPrefix("everyone", q)) {
		out = append(out, mentionMember{Label: "all", All: true})
	}
	return out
}

// mentionToken finds the "@name" being typed: the "@" before the cursor with no
// space between, at the start of the text or after a space. It returns the
// "@"'s rune index and what follows it up to the cursor.
func mentionToken(text []rune, cursor int) (int, string, bool) {
	cursor = min(max(cursor, 0), len(text))
	for i := cursor - 1; i >= 0; i-- {
		switch {
		case unicode.IsSpace(text[i]):
			return 0, "", false
		case text[i] == '@':
			if i > 0 && !unicode.IsSpace(text[i-1]) {
				return 0, "", false
			}
			return i, string(text[i+1 : cursor]), true
		}
	}
	return 0, "", false
}

// wholeNameAt reports whether text holds "@"+label at rune index i, ending
// where a name may end: not followed by a letter or digit.
func wholeNameAt(text []rune, i int, label string) bool {
	token := []rune("@" + label)
	if i < 0 || i+len(token) > len(text) || string(text[i:i+len(token)]) != string(token) {
		return false
	}
	end := i + len(token)
	return end == len(text) || !inWord(text[end])
}

// inWord reports whether r continues a name: a letter, a digit, or a mark that
// combines with the letter before it (the accent of "José" typed as e + ´).
func inWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// closeMention hides the list; the mentions you picked stay.
func (m *Model) closeMention() {
	m.mention.open = false
	m.mention.matches = nil
	m.mention.sel, m.mention.top = 0, 0
}

// resetMention closes the list and forgets an Esc, for a new chat or message.
func (m *Model) resetMention() {
	m.closeMention()
	m.mention.escAt = 0
}

// dropMemberCache makes the next "@" ask the bridge again (r).
func (m *Model) dropMemberCache() {
	m.mention.members, m.mention.loading, m.mention.failed = nil, nil, nil
	m.mention.noBridge = false
	m.mention.gen++
	m.closeMention()
}

// refreshMention opens, filters or closes the list for the text and cursor in
// the message box. It returns a command when the group's members must be
// fetched first.
func (m *Model) refreshMention() tea.Cmd {
	chat := m.activeChat
	m.prunePicks()
	text := []rune(m.input.Value())
	start, query, ok := mentionToken(text, m.input.Position())
	if !ok || m.mode != "input" || !isGroupJID(chat) || readOnlyNote(chat) != "" || !m.live || m.waClient == nil {
		m.resetMention()
		return nil
	}
	if m.mention.escAt == start+1 {
		m.closeMention() // Esc closed this "@"'s list
		return nil
	}
	m.mention.escAt = 0
	if m.pickedAllMention(chat, m.input.Value()) &&
		wholeNameAt(text, start, "all") && m.input.Position() <= start+4 {
		m.closeMention()
		return nil
	}
	for _, p := range m.mention.picked[chat] {
		if wholeNameAt(text, start, p.Label) && m.input.Position() <= start+1+utf8.RuneCountInString(p.Label) {
			m.closeMention() // the cursor is in a name already picked
			return nil
		}
	}
	members, have := m.mention.members[chat]
	var cmd tea.Cmd
	canLoad := !m.mention.noBridge && !m.mention.failed[chat]
	if !have && canLoad && !m.mention.loading[chat] {
		if m.mention.loading == nil {
			m.mention.loading = map[string]bool{}
		}
		m.mention.loading[chat] = true
		cmd = m.loadGroupMembersCmd(chat, m.mention.gen)
	}
	matches := matchMembers(members, query)
	if !have || !canLoad {
		available := matches[:0]
		for _, match := range matches {
			if !match.All {
				available = append(available, match)
			}
		}
		matches = available
	}
	if !canLoad && len(matches) == 0 {
		m.closeMention()
		return nil
	}
	if have && len(matches) == 0 {
		m.closeMention()
		return cmd
	}
	if !m.mention.open || start != m.mention.start || query != m.mention.query {
		m.mention.sel, m.mention.top = 0, 0
	}
	m.mention.open, m.mention.start, m.mention.query, m.mention.matches = true, start, query, matches
	m.moveMention(0)
	return cmd
}

// moveMention moves the selection by delta, keeping it on a row and in view.
func (m *Model) moveMention(delta int) {
	n := len(m.mention.matches)
	if n == 0 {
		m.mention.sel, m.mention.top = 0, 0
		return
	}
	m.mention.sel = min(max(m.mention.sel+delta, 0), n-1)
	if m.mention.sel < m.mention.top {
		m.mention.top = m.mention.sel
	}
	if m.mention.sel >= m.mention.top+mentionRows {
		m.mention.top = m.mention.sel - mentionRows + 1
	}
	m.mention.top = min(max(m.mention.top, 0), max(0, n-mentionRows))
}

// groupMembersLoaded stores the bridge's answer and updates an open list.
func (m Model) groupMembersLoaded(msg groupMembersMsg) (Model, tea.Cmd) {
	if msg.gen != m.mention.gen {
		return m, nil
	}
	delete(m.mention.loading, msg.chat)
	switch {
	case errors.Is(msg.err, whatsapp.ErrGroupMembersUnsupported):
		m.mention.noBridge = true
		if !m.mention.warned {
			m.mention.warned = true
			m.flash = "This bridge can't suggest group members; update watbridge"
		}
	case msg.err != nil:
		if m.mention.failed == nil {
			m.mention.failed = map[string]bool{}
		}
		m.mention.failed[msg.chat] = true
		m.flash = "✗ No member suggestions: " + msg.err.Error()
	default:
		if m.mention.members == nil {
			m.mention.members = map[string][]mentionMember{}
		}
		m.mention.members[msg.chat] = mentionLabels(msg.members)
	}
	if m.activeChat != msg.chat || m.mode != "input" {
		return m, nil
	}
	m.mention.sel, m.mention.top = 0, 0
	return m, m.refreshMention()
}

// handleMentionKey handles a key while the list is open. ok is false for keys
// the list leaves to the message box.
func (m Model) handleMentionKey(key string) (Model, tea.Cmd, bool) {
	switch key {
	case "up", "ctrl+p":
		m.moveMention(-1)
	case "down", "ctrl+n":
		m.moveMention(1)
	case "tab", "enter":
		if len(m.mention.matches) == 0 {
			return m, nil, false // still loading: the key does what it always does
		}
		m.insertMention(m.mention.matches[m.mention.sel])
	case "esc":
		m.mention.escAt = m.mention.start + 1
		m.closeMention()
	default:
		return m, nil, false
	}
	return m, nil, true
}

// insertMention writes "@Label " over the "@name" being typed, and the rest of
// that word, and puts the cursor after it.
func (m *Model) insertMention(mm mentionMember) {
	text := []rune(m.input.Value())
	start := min(m.mention.start, len(text))
	end := min(max(m.input.Position(), start), len(text))
	for end < len(text) && !unicode.IsSpace(text[end]) {
		end++
	}
	insert := []rune("@" + mm.Label)
	cursor := start + len(insert) + 1
	if end >= len(text) || text[end] != ' ' {
		insert = append(insert, ' ')
	}
	out := append(append(append([]rune{}, text[:start]...), insert...), text[end:]...)
	m.input.SetValue(string(out))
	m.input.SetCursor(cursor)

	chat := m.activeChat
	if mm.All {
		if m.mention.pickedAll == nil {
			m.mention.pickedAll = map[string]bool{}
		}
		m.mention.pickedAll[chat] = true
		m.resetMention()
		return
	}
	if m.mention.picked == nil {
		m.mention.picked = map[string][]mentionPick{}
	}
	pick := mentionPick{JID: mm.JID, Label: mm.Label}
	known := false
	for _, p := range m.mention.picked[chat] {
		known = known || p == pick
	}
	if !known {
		m.mention.picked[chat] = append(m.mention.picked[chat], pick)
	}
	m.resetMention()
}

// prunePicks forgets the open chat's picks whose name is no longer in the
// message box, so typing the name again by hand doesn't make it a mention.
func (m *Model) prunePicks() {
	chat := m.activeChat
	if m.mention.pickedAll[chat] && !containsWholeName(m.input.Value(), "all") {
		delete(m.mention.pickedAll, chat)
	}
	picks := m.mention.picked[chat]
	if len(picks) == 0 {
		return
	}
	present := map[mentionPick]bool{}
	for _, r := range m.pickedMentions(chat, m.input.Value()) {
		present[mentionPick{JID: r.JID, Label: r.Name}] = true
	}
	var kept []mentionPick
	for _, p := range picks {
		if present[p] {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 {
		delete(m.mention.picked, chat)
		return
	}
	m.mention.picked[chat] = kept
}

func containsWholeName(text, label string) bool {
	runes := []rune(text)
	for i, r := range runes {
		if r == '@' && wholeNameAt(runes, i, label) {
			return true
		}
	}
	return false
}

func (m Model) pickedAllMention(chat, text string) bool {
	return m.mention.pickedAll[chat] && containsWholeName(text, "all")
}

// pickedMentions is the mentions to send with text: each one picked in this
// chat whose "@Label" is still in it as a whole name. Longer names are looked
// for first and their text set aside, so "@Sam" isn't found inside
// "@Sam Okafor", the way the bridge rewrites them.
func (m Model) pickedMentions(chat, text string) []whatsapp.MentionRef {
	picks := append([]mentionPick(nil), m.mention.picked[chat]...)
	sort.SliceStable(picks, func(i, j int) bool { return len(picks[i].Label) > len(picks[j].Label) })
	rest := []rune(text)
	var out []whatsapp.MentionRef
	for _, p := range picks {
		found := false
		n := utf8.RuneCountInString(p.Label) + 1
		for i := range rest {
			if rest[i] == '@' && wholeNameAt(rest, i, p.Label) {
				found = true
				for k := i; k < i+n; k++ {
					rest[k] = 0
				}
			}
		}
		if found {
			out = append(out, whatsapp.MentionRef{JID: p.JID, Name: p.Label})
		}
	}
	return out
}

// mentionList is the member list's rows, drawn above the message box: at most
// maxRows of them, always including the selected member.
func (m Model) mentionList(width, maxRows int) []string {
	if !m.mention.open || maxRows < 1 {
		return nil
	}
	if len(m.mention.matches) == 0 {
		return []string{" " + st.dim.Render(fit("Loading members…", width-1))}
	}
	n := min(mentionRows, maxRows, len(m.mention.matches))
	top := min(max(m.mention.top, m.mention.sel-n+1), m.mention.sel)
	end := top + n
	rows := make([]string, 0, n)
	for i := top; i < end; i++ {
		mm := m.mention.matches[i]
		label := mm.Label
		if mm.All {
			label = "Everyone (@all)"
		}
		mark, name := seg{"  ", st.text}, []seg{{label, st.text}}
		if i == m.mention.sel {
			mark, name = seg{"▸ ", st.accent}, underlined([]seg{{label, st.selected}})
		}
		segs := append([]seg{mark}, name...)
		if mm.Phone != "" && mm.Phone != mm.Label {
			segs = append(segs, seg{"  " + mm.Phone, st.dim})
		}
		rows = append(rows, fit(renderSegs(segs), width))
	}
	return rows
}
