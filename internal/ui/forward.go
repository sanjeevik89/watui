package ui

// Forwarding a message (f).
//
// f forwards the picked message (K/J, or → then ↑↓), or the open chat's newest
// one. The Forward box lists your chats like the finder: type to filter, Tab
// marks up to 5 chats, Enter sends to the marked ones (or the highlighted one).
// WhatsApp's limits are applied as you mark: a message that was already
// forwarded goes to one group at most, and one forwarded many times to a single
// chat. Status updates, channels and broadcast lists can't be forwarded to.

import (
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/sanjeevik89/watui/pkg/types"
)

// maxForwardChats is how many chats WhatsApp forwards one message to at once.
const maxForwardChats = 5

// forwardState backs the Forward box (f).
type forwardState struct {
	open     bool
	input    textinput.Model
	source   types.Message // the message to forward
	chat     string        // its chat
	items    []finderItem  // the chats it can go to
	results  []finderItem  // the ones matching what is typed
	selected int
	marked   []string // chat JIDs, in the order they were marked
	note     string   // why the last mark or send was refused
}

// forwardedMsg is the bridge's answer about a forward.
type forwardedMsg struct {
	to   []string
	resp whatsapp.ForwardResponse
	err  error
}

func newForwardState() forwardState {
	in := textinput.New()
	in.Prompt = ""
	in.Placeholder = "Type to find a chat"
	in.CharLimit = 200
	return forwardState{input: in}
}

// isGroupJID reports whether jid is a group, community groups included.
func isGroupJID(jid string) bool { return strings.HasSuffix(jid, "@g.us") }

// forwardLimit says why a message with this forwarding score can't go to these
// chats, or "" if it can. It follows forwardLimit in whatsapp-bridge/forward.go.
func forwardLimit(score int, to []string) string {
	groups := 0
	for _, jid := range to {
		if isGroupJID(jid) {
			groups++
		}
	}
	switch {
	case len(to) > maxForwardChats:
		return fmt.Sprintf("A message can be forwarded to up to %d chats at once", maxForwardChats)
	case score >= manyForwards && len(to) > 1:
		return "A message forwarded many times can go to one chat at a time"
	case score >= 1 && groups > 1:
		return "A forwarded message can go to one group at a time"
	}
	return ""
}

// forwardable reports whether a chat can be forwarded to.
func forwardable(jid string) bool {
	return readOnlyNote(jid) == "" && !strings.HasSuffix(jid, "@broadcast")
}

// forwardSource is the message f forwards: the picked one, else the newest one
// that has been sent.
func (m Model) forwardSource() (types.Message, bool) {
	if picked, ok := m.replyTarget(); ok {
		return picked, true
	}
	msgs := m.messages[m.activeChat]
	for i := len(msgs) - 1; i >= 0; i-- {
		if msg := msgs[i]; msg.ID != "" && !msg.Uploading && msg.SendError == "" {
			return msg, true
		}
	}
	return types.Message{}, false
}

// openForward opens the Forward box for the picked or newest message.
func (m Model) openForward() (Model, tea.Cmd) {
	switch {
	case m.activeChat == "":
		m.flash = "Open a chat first, then press f to forward a message"
		return m, nil
	case !m.live:
		m.flash = "Forwarding needs the bridge"
		return m, nil
	}
	src, ok := m.forwardSource()
	switch {
	case !ok:
		m.flash = "No message to forward"
		return m, nil
	case src.Uploading || src.SendError != "":
		m.flash = "That message hasn't been sent yet"
		return m, nil
	case src.ViewOnce:
		m.flash = "View-once media can't be forwarded"
		return m, nil
	case strings.TrimSpace(src.Text) == "" && src.MediaType == "":
		m.flash = "This message has nothing to forward"
		return m, nil
	}

	f := &m.forward
	f.open, f.source, f.chat = true, src, m.activeChat
	f.items = f.items[:0]
	for _, it := range buildFinderItems(m.sidebar.contacts, "", nil, nil) {
		if forwardable(it.chatJID) {
			f.items = append(f.items, it)
		}
	}
	f.marked, f.note, f.selected = nil, "", 0
	f.input.SetValue("")
	f.input.Focus()
	f.results = filterFinderItems(f.items, "")
	m.input.Blur()
	return m, nil
}

func (m *Model) closeForward() {
	m.forward.open = false
	m.forward.input.Blur()
	if m.mode == "input" {
		m.input.Focus()
	}
}

// isMarked reports whether jid is marked to forward to.
func (f *forwardState) isMarked(jid string) bool {
	for _, j := range f.marked {
		if j == jid {
			return true
		}
	}
	return false
}

// toggle marks or unmarks a chat, unless marking it breaks a limit.
func (f *forwardState) toggle(jid string) {
	f.note = ""
	for i, j := range f.marked {
		if j == jid {
			f.marked = append(f.marked[:i], f.marked[i+1:]...)
			return
		}
	}
	if reason := forwardLimit(f.source.ForwardingScore, append(append([]string(nil), f.marked...), jid)); reason != "" {
		f.note = reason
		return
	}
	f.marked = append(f.marked, jid)
}

func (m Model) handleForwardKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	f := &m.forward
	switch msg.String() {
	case "esc":
		m.closeForward()
		return m, nil
	case "up", "ctrl+p":
		if f.selected > 0 {
			f.selected--
		}
		return m, nil
	case "down", "ctrl+n":
		if f.selected < len(f.results)-1 {
			f.selected++
		}
		return m, nil
	case "tab":
		if f.selected < len(f.results) {
			f.toggle(f.results[f.selected].chatJID)
		}
		return m, nil
	case "enter":
		return m.sendForward()
	}
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	f.results = filterFinderItems(f.items, f.input.Value())
	f.selected, f.note = 0, ""
	return m, cmd
}

// sendForward forwards to the marked chats, or to the highlighted one.
func (m Model) sendForward() (Model, tea.Cmd) {
	f := &m.forward
	to := append([]string(nil), f.marked...)
	if len(to) == 0 {
		if f.selected >= len(f.results) {
			f.note = "No chat to forward to"
			return m, nil
		}
		to = []string{f.results[f.selected].chatJID}
	}
	if reason := forwardLimit(f.source.ForwardingScore, to); reason != "" {
		f.note = reason
		return m, nil
	}
	chat, id := f.chat, f.source.ID
	m.closeForward()
	m.flash = "↪ Forwarding to " + m.chatNames(to) + "..."
	client := m.waClient
	return m, func() tea.Msg {
		resp, err := client.ForwardMessage(chat, id, to)
		return forwardedMsg{to: to, resp: resp, err: err}
	}
}

// chatNames is "Priya Raman, Family" for a list of chat JIDs.
func (m Model) chatNames(jids []string) string {
	names := make([]string, 0, len(jids))
	for _, jid := range jids {
		names = append(names, SanitizeLine(m.chatName(jid)))
	}
	return strings.Join(names, ", ")
}

// forwarded says how a forward went, and shows the copy in the open chat.
func (m Model) forwarded(msg forwardedMsg) (Model, tea.Cmd) {
	switch {
	case errors.Is(msg.err, whatsapp.ErrForwardUnsupported):
		m.flash = "✗ This bridge can't forward messages; update watbridge"
		return m, nil
	case msg.err != nil:
		m.flash = "✗ Could not forward: " + msg.err.Error()
		return m, nil
	}
	var sent, failed []string
	reload := false
	for _, res := range msg.resp.Results {
		if res.Error != "" {
			failed = append(failed, SanitizeLine(m.chatName(res.To))+" ("+res.Error+")")
			continue
		}
		sent = append(sent, res.To)
		reload = reload || SameChat(res.To, m.activeChat)
	}
	switch {
	case len(failed) == 0:
		m.flash = "✓ Forwarded to " + m.chatNames(sent)
	case len(sent) == 0:
		m.flash = "✗ Not forwarded: " + strings.Join(failed, ", ")
	default:
		m.flash = "✓ Forwarded to " + m.chatNames(sent) + " · ✗ not to " + strings.Join(failed, ", ")
	}
	if reload && m.live {
		return m, m.loadMessagesCmd(m.activeChat)
	}
	return m, nil
}

// ---- view ----

// forwardPreview is the message being forwarded, on one line.
func (m Model) forwardPreview(width int) string {
	src := m.forward.source
	who := "You"
	if !src.IsOwn {
		who = m.senderLabel(src)
	}
	body := MessageBody(src) // "[image] the view", or "[image]"
	if src.MediaType != "" && src.Filename != "" && strings.TrimSpace(src.Text) == "" {
		body += " " + src.Filename
	}
	segs := []seg{{"↪ " + SanitizeLine(who) + ": ", st.dim}}
	if tag := forwardTag(src); tag != "" {
		segs = append(segs, seg{tag + " ", st.dim})
	}
	segs = append(segs, seg{SanitizeLine(body), st.text})
	return fit(renderSegs(segs), width)
}

func (m Model) renderForward(d layoutDims) string {
	w, h := finderSize(d)
	contentW := w - 4
	f := m.forward

	in := f.input
	in.TextStyle, in.PlaceholderStyle, in.Cursor.Style = st.text, st.dim, st.accent
	body := []string{
		" " + m.forwardPreview(contentW),
		" " + st.accent.Render("> ") + cutCells(in.View(), contentW-2, ""),
		" " + st.dim.Render(strings.Repeat("─", contentW)),
	}

	rows := max(1, h-6)
	start := 0
	if f.selected >= rows {
		start = f.selected - rows + 1
	}
	var lines []string
	for i := start; i < len(f.results) && i < start+rows; i++ {
		lines = append(lines, m.forwardEntry(f.results[i], i == f.selected, contentW))
	}
	if len(lines) == 0 {
		lines = append(lines, "  "+st.dim.Render("No matches."))
	}
	for _, l := range lines {
		body = append(body, " "+l)
	}
	for len(body) < rows+3 {
		body = append(body, "")
	}
	body = body[:rows+3]

	var meta string
	switch {
	case f.note != "":
		body = append(body, " "+st.err.Render(fit(f.note, contentW)))
		return boxStyled(st.accent.Bold(true).Render(" Forward "), st.accent, w, h, body)
	case len(f.marked) > 0:
		meta = fmt.Sprintf("To: %s (%d/%d)  ·  Tab: mark  ·  Enter: send  ·  Esc: close",
			m.shortNames(f.marked), len(f.marked), maxForwardChats)
	default:
		meta = fmt.Sprintf("%d chats  ·  Tab: mark  ·  Enter: send to this one  ·  Esc: close", len(f.results))
	}
	body = append(body, " "+st.dim.Render(fit(meta, contentW)))
	return boxStyled(st.accent.Bold(true).Render(" Forward "), st.accent, w, h, body)
}

// shortNames is the first names of the marked chats: "Priya, Family".
func (m Model) shortNames(jids []string) string {
	names := make([]string, 0, len(jids))
	for _, jid := range jids {
		name := SanitizeLine(m.chatName(jid))
		if !isGroupJID(jid) {
			if first, _, ok := strings.Cut(name, " "); ok && !strings.HasPrefix(name, "+") {
				name = first
			}
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

// forwardEntry is one chat in the Forward box, ✓ when it's marked.
func (m Model) forwardEntry(it finderItem, selected bool, width int) string {
	c := m.contacts[it.chatJID]
	mark := seg{"  ", st.text}
	if m.forward.isMarked(it.chatJID) {
		mark = seg{"✓ ", st.accent}
	}
	nameStyle := st.text
	if selected {
		nameStyle = st.selected
	}
	name := []seg{{SanitizeLine(it.label), nameStyle}}
	if selected {
		name = underlined(name)
	}
	segs := append([]seg{mark}, name...)
	segs = append(segs, seg{" " + kindTag(c), st.dim})
	return fit(renderSegs(segs), width)
}
