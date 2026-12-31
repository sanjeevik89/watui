package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mdp/qrterminal"

	"github.com/sanjeevik89/watui/internal/config"
	"github.com/sanjeevik89/watui/pkg/types"
)

// The look follows gtchakama/wa-tui (ISC): a one-line header in the accent
// colour, bordered panes with their name in the top edge (accent when active,
// dim otherwise), and a one-line footer of [key]: action hints. Nothing paints
// a background; the terminal's own shows through.
//
// Browsing:  chats | preview | meta
// Writing:   chats | thread  | chat info
//
// The right-hand pane is dropped below 100 columns.

const (
	headerH      = 1
	footerH      = 1
	listMetaH    = 2 // filter/sort and unread lines above the chat list
	chatItemH    = 2 // lines per chat in the list
	previewMetaH = 2 // name and type above the preview
	inputH       = 3 // the message box, as in wa-tui
	paneGap      = 1
	sideMinWidth = 100 // narrower terminals drop the right-hand pane
)

type layoutDims struct {
	width, height int
	middleH       int // rows between the header and the footer
	listW         int // chats pane, borders included
	centerW       int // preview / thread pane
	sideW         int // meta / chat info pane; 0 when hidden
	viewportW     int // transcript area inside the centre pane
	viewportH     int
	pageSize      int // chats per list page
}

// size is the terminal size, with a sane default before the first resize event.
// size is the area the layout draws in. The terminal's last column stays empty:
// a character there leaves the cursor in the last cell, where Bubble Tea's
// erase-to-end-of-line would wipe the right border.
func (m Model) size() (int, int) {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	return max(1, w-1), h
}

// columns splits the width like wa-tui: chats 31% (at least 30), meta 24% (at
// least 28) and the rest for the conversation, with a one-cell gap between.
func columns(total int) (list, center, side int) {
	if total >= sideMinWidth {
		side = max(28, total*24/100)
		list = max(30, total*31/100)
		return list, total - list - side - 2*paneGap, side
	}
	list = max(24, min(36, total*38/100))
	list = min(list, total/2)
	return list, total - list - paneGap, 0
}

func (m Model) dims() layoutDims {
	d := layoutDims{}
	d.width, d.height = m.size()
	d.middleH = max(6, d.height-headerH-footerH)
	d.listW, d.centerW, d.sideW = columns(d.width)
	inner := d.middleH - 2

	reply := 0
	if _, ok := m.replyTarget(); ok {
		reply = 1
	}
	d.viewportW = max(1, d.centerW-2)
	if m.mode == "input" {
		d.viewportH = inner - inputH - reply
	} else {
		d.viewportH = inner - previewMetaH - reply
	}
	d.viewportH = max(1, d.viewportH)
	d.pageSize = max(1, (inner-listMetaH)/chatItemH)
	return d
}

func (m *Model) updateLayout() {
	m.refreshChat()
}

// refreshChat sizes the inputs and the list page, re-renders the transcript
// into the viewport and applies scrolling. It runs after every Update.
func (m *Model) refreshChat() {
	d := m.dims()
	m.chatPane.Width = d.viewportW
	m.chatPane.Height = d.viewportH
	m.input.Width = max(4, d.viewportW-3)
	fw, _ := finderSize(d)
	m.finder.input.Width = max(10, fw-8)

	if d.pageSize != m.sidebar.pageSize {
		m.sidebar.pageSize = d.pageSize
		m.syncPage()
	}

	if m.activeChat == "" {
		m.chatPane.SetContent("")
		return
	}

	content, offsets := m.renderMessages(d.viewportW)
	m.chatPane.SetContent(content)

	switch {
	case m.scrollToID != "":
		if off, ok := offsets[m.scrollToID]; ok {
			m.chatPane.SetYOffset(max(0, off-d.viewportH/3))
		}
		m.scrollToID = ""
	case m.followBottom:
		m.chatPane.GotoBottom()
	}
}

// ---- small helpers ----

// spaces returns n blank cells.
func spaces(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}

func fit(s string, width int) string { return cutCells(s, max(0, width), "…") }

// pad cuts s to width cells and fills it up with spaces.
func pad(s string, width int) string {
	s = cutCells(s, max(0, width), "")
	return s + spaces(width-cellWidth(s))
}

// joinLR lays out left and right on one line of exactly width cells. Left is
// cut first when space runs short.
func joinLR(left, right string, width int) string {
	lw, rw := cellWidth(left), cellWidth(right)
	if lw+rw+1 > width {
		avail := width - rw - 1
		if avail < 1 {
			right, rw, avail = "", 0, width
		}
		left = cutCells(left, avail, "…")
		lw = cellWidth(left)
	}
	return left + spaces(width-lw-rw) + right
}

func sameDay(a, b time.Time) bool {
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

// stamp is wa-tui's timestamp: the time for today, otherwise the date.
func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	if sameDay(t, time.Now()) {
		return t.Format("15:04")
	}
	return t.Format("Jan 2")
}

// formatTime shows HH:MM for today and "Jan 2 15:04" for older messages.
func formatTime(t time.Time) string {
	if sameDay(t, time.Now()) {
		return t.Format("15:04")
	}
	return t.Format("Jan 2 15:04")
}

// mediaKind is wa-tui's bracket label for a media type ("" for text).
func mediaKind(t string) string {
	switch strings.ToLower(t) {
	case "":
		return ""
	case "image", "video", "audio", "sticker", "location":
		return strings.ToLower(t)
	case "document", "doc":
		return "doc"
	}
	return "media"
}

// snippet shortens s to n runes, like wa-tui's quote and reply snippets.
func snippet(s string, n int) string {
	r := []rune(strings.TrimSpace(SanitizeLine(s)))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

// ---- styled text that wraps ----

// seg is a run of text in one style. Text may contain "\n" for a hard break.
type seg struct {
	s     string
	style lipgloss.Style
}

func underlined(segs []seg) []seg {
	out := make([]seg, len(segs))
	for i, s := range segs {
		out[i] = seg{s.s, s.style.Underline(true)}
	}
	return out
}

func segsWidth(segs []seg) int {
	w := 0
	for _, s := range segs {
		w += cellWidth(s.s)
	}
	return w
}

func renderSegs(segs []seg) string {
	var b strings.Builder
	for _, s := range segs {
		if s.s != "" {
			b.WriteString(s.style.Render(s.s))
		}
	}
	return b.String()
}

// wrapSegs word-wraps segments to width cells. Lines after the first are
// indented by indent spaces; words longer than a line are split.
func wrapSegs(segs []seg, width, indent int) []string {
	width = max(1, width)
	indent = min(indent, width-1)

	type tok struct {
		s     string
		owner int // index into segs
		space bool
		br    bool
	}
	var toks []tok
	for i, sg := range segs {
		sg.s = cleanText(sg.s, true) // every name, message and quote is drawn through here
		var cur []rune
		curSpace := false
		flush := func() {
			if len(cur) > 0 {
				toks = append(toks, tok{s: string(cur), owner: i, space: curSpace})
				cur = nil
			}
		}
		for _, r := range sg.s {
			if r == '\n' {
				flush()
				toks = append(toks, tok{owner: i, br: true})
				continue
			}
			sp := r == ' '
			if len(cur) > 0 && sp != curSpace {
				flush()
			}
			curSpace = sp
			cur = append(cur, r)
		}
		flush()
	}

	var lines []string
	var line []tok
	lineW, limit := 0, width
	emit := func() {
		for len(line) > 0 && line[len(line)-1].space {
			line = line[:len(line)-1]
		}
		var b strings.Builder
		if len(lines) > 0 {
			b.WriteString(spaces(indent))
		}
		for i := 0; i < len(line); {
			j, text := i, ""
			for j < len(line) && line[j].owner == line[i].owner {
				text += line[j].s
				j++
			}
			b.WriteString(segs[line[i].owner].style.Render(text))
			i = j
		}
		lines = append(lines, b.String())
		line, lineW, limit = nil, 0, width-indent
	}
	for _, t := range toks {
		if t.br {
			emit()
			continue
		}
		w := cellWidth(t.s)
		if t.space && lineW == 0 && len(lines) > 0 {
			continue // no leading spaces on wrapped lines
		}
		if lineW+w <= limit {
			line, lineW = append(line, t), lineW+w
			continue
		}
		if t.space {
			emit()
			continue
		}
		if w <= width-indent && lineW > 0 {
			emit()
			line, lineW = append(line, t), w
			continue
		}
		// A word longer than the line: split it
		var part []rune
		partW := 0
		for _, r := range t.s {
			rw := cellWidth(string(r))
			if lineW+partW+rw > limit && (lineW > 0 || partW > 0) {
				line = append(line, tok{s: string(part), owner: t.owner})
				emit()
				part, partW = nil, 0
			}
			part, partW = append(part, r), partW+rw
		}
		line, lineW = append(line, tok{s: string(part), owner: t.owner}), lineW+partW
	}
	if len(line) > 0 || len(lines) == 0 {
		emit()
	}
	return lines
}

// ---- panes ----

// paneLabel is a pane name as wa-tui draws it: padded with two spaces each side.
func paneLabel(name string) string { return "  " + name + "  " }

// box draws a bordered pane w × h cells with title in the top edge. Body lines
// are cut or padded to the inner size.
func box(title string, active bool, w, h int, body []string) string {
	edge := st.dim
	if active {
		edge = st.accent
	}
	return boxStyled(edge.Render(title), edge, w, h, body)
}

func boxStyled(title string, edge lipgloss.Style, w, h int, body []string) string {
	w, h = max(4, w), max(2, h)
	inner := w - 2
	title = cutCells(title, max(0, inner-1), "")
	lines := make([]string, 0, h)
	lines = append(lines, edge.Render("┌─")+title+edge.Render(strings.Repeat("─", max(0, inner-1-cellWidth(title)))+"┐"))
	side := edge.Render("│")
	for i := 0; i < h-2; i++ {
		l := ""
		if i < len(body) {
			l = body[i]
		}
		lines = append(lines, side+pad(l, inner)+side)
	}
	lines = append(lines, edge.Render("└"+strings.Repeat("─", inner)+"┘"))
	return strings.Join(lines, "\n")
}

// joinColumns puts panes of equal height side by side with a one-cell gap.
func joinColumns(panes ...string) string {
	var cols [][]string
	for _, p := range panes {
		if p != "" {
			cols = append(cols, strings.Split(p, "\n"))
		}
	}
	if len(cols) == 0 {
		return ""
	}
	rows := make([]string, len(cols[0]))
	for i := range rows {
		parts := make([]string, len(cols))
		for c := range cols {
			if i < len(cols[c]) {
				parts[c] = cols[c][i]
			}
		}
		rows[i] = strings.Join(parts, spaces(paneGap))
	}
	return strings.Join(rows, "\n")
}

// textLines wraps plain text in one style to width.
func textLines(s string, style lipgloss.Style, width int) []string {
	return wrapSegs([]seg{{s, style}}, width, 0)
}

// ---- names ----

// peerName resolves a sender to a name: the name the bridge sent with their
// messages in the open chat, then a chat with them, then their number.
func (m Model) peerName(from string) string {
	msgs := m.messages[m.activeChat]
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].From == from && !msgs[i].IsOwn && strings.TrimSpace(msgs[i].SenderName) != "" {
			return msgs[i].SenderName
		}
	}
	for _, key := range []string{from, from + "@s.whatsapp.net", from + "@lid"} {
		if c, ok := m.contacts[key]; ok && strings.TrimSpace(c.Name) != "" && c.Name != c.JID {
			return c.Name
		}
	}
	if label := FormatPeerLabel(from); label != "" {
		return label
	}
	return unknownContact
}

// senderLabel is how a message's author is shown: "You", the contact's name in a
// direct chat, or the author's name/number in a group or in status updates.
func (m Model) senderLabel(msg types.Message) string {
	if msg.IsOwn {
		return "You"
	}
	if c, ok := m.contacts[m.activeChat]; ok && !manyAuthors(c) {
		return displayName(c)
	}
	if isStatusChat(m.activeChat) && strings.TrimSpace(msg.SenderName) == "" {
		// Not the chat's name: each status update is from a different person
		return m.peerName(msg.From)
	}
	if name := strings.TrimSpace(msg.SenderName); name != "" {
		return name
	}
	return m.peerName(msg.From)
}

// chatPhone is a direct chat's number as +E.164: the bridge's phone field,
// which it also fills in for LID chats, else the number in the JID. Groups,
// status updates, channels, and LID chats with no known number, have none.
func chatPhone(c types.Contact) string {
	if manyAuthors(c) {
		return ""
	}
	if p := strings.TrimSpace(c.Phone); p != "" {
		return p
	}
	return FormatPeerLabel(c.JID)
}

// notificationLabel says whether WaTUI notifies for a chat, following your phone.
func notificationLabel(c types.Contact, now time.Time) string {
	switch {
	case isStatusChat(c.JID):
		return "off (status updates)"
	case isChannelChat(c.JID):
		return "off (channel posts)"
	case !mutedAt(c, now):
		return "on"
	case c.MutedUntil.IsZero():
		return "muted on your phone (always)"
	}
	return "muted on your phone until " + formatTime(c.MutedUntil)
}

// mutedAt reports whether the chat is muted at now: a timed mute ends on time,
// even before the next chat list reload says so. The view passes m.now, which
// the footer clock's tick refreshes every minute.
func mutedAt(c types.Contact, now time.Time) bool {
	return c.Muted && (c.MutedUntil.IsZero() || c.MutedUntil.After(now))
}

// notificationState is the side panes' notifications row. A watbridge older
// than WaTUI doesn't report mutes, so "on" would only be a guess: say so.
func (m Model) notificationState(c types.Contact) string {
	if m.live && !c.MuteKnown && !isUpdatesChat(c.JID) {
		return "on (watbridge too old to report mutes)"
	}
	return notificationLabel(c, m.now)
}

// chatName is the open chat's display name.
func (m Model) chatName(jid string) string {
	if c, ok := m.contacts[jid]; ok {
		return displayName(c)
	}
	if isChannelChat(jid) {
		return unnamedChannel
	}
	return FormatPeerLabel(jid)
}

// quoteAuthor is who wrote the message msg quotes: "You", the author's name as
// the bridge resolved it, or "" when the bridge doesn't say (older bridges).
func quoteAuthor(msg types.Message) string {
	if msg.QuotedText == "" {
		return ""
	}
	if msg.QuotedOwn {
		return "You"
	}
	return snippet(SanitizeLine(msg.QuotedFrom), 32)
}

// replyTarget is the message the next send will quote, if one is picked.
func (m Model) replyTarget() (types.Message, bool) {
	msgs := m.messages[m.activeChat]
	if idx := indexOfMessage(msgs, m.replyToID); idx >= 0 {
		return msgs[idx], true
	}
	return types.Message{}, false
}

// ---- transcript ----

// manyForwards is the score from which WhatsApp says "Forwarded many times".
const manyForwards = 5

// forwardTag labels a forwarded message, or is "" for any other.
func forwardTag(msg types.Message) string {
	switch {
	case msg.ForwardedFrom != "":
		return "[forwarded from " + snippet(msg.ForwardedFrom, 32) + "]"
	case msg.ForwardingScore >= manyForwards:
		return "[forwarded many times]"
	case msg.ForwardingScore > 0:
		return "[forwarded]"
	}
	return ""
}

// bodySegs is a message's text the way wa-tui's augmentDisplayPlain builds it:
// [kind] for media, the text, "(re: …)" for a quoted reply and a media hint.
func (m Model) bodySegs(msg types.Message) []seg {
	var parts []string
	if k := mediaKind(msg.MediaType); k != "" {
		label := "[" + k + "]"
		if msg.ViewOnce {
			label += " [view once]"
		} else if msg.Filename != "" {
			label += " " + SanitizeLine(msg.Filename)
		}
		parts = append(parts, label)
	}
	text := strings.TrimSpace(msg.Text)
	if text != "" && !IsValidUTF8(text) {
		text = "[Unable to decode message - invalid UTF-8]"
	}
	if text != "" {
		paras := strings.Split(text, "\n")
		for i, p := range paras {
			paras[i] = SanitizeLine(p)
		}
		parts = append(parts, strings.Join(paras, "\n"))
	}
	if len(parts) == 0 {
		parts = append(parts, "—")
	}
	var out []seg
	if tag := forwardTag(msg); tag != "" {
		out = append(out, seg{tag + " ", st.dim})
	}
	out = append(out, seg{strings.Join(parts, " "), st.text})
	if q := snippet(msg.QuotedText, 48); q != "" {
		if who := quoteAuthor(msg); who != "" {
			q = who + ": " + q
		}
		out = append(out, seg{" (re: " + q + ")", st.text})
	}
	switch {
	case msg.Uploading:
		out = append(out, seg{" [uploading…]", st.dim})
	case msg.SendError != "":
		out = append(out, seg{" [not sent]", st.err})
	case msg.MediaType != "" && !msg.ViewOnce:
		if m.mediaPaths[msg.ID] != "" {
			out = append(out, seg{" [saved · Ctrl+O to open]", st.text})
		} else {
			out = append(out, seg{" [d to download]", st.text})
		}
	}
	return out
}

// headSegs is "[time] ▶ Name" for a message.
func (m Model) headSegs(msg types.Message) []seg {
	out := []seg{{"[" + stamp(msg.Timestamp) + "] ", st.text}}
	switch {
	case msg.ID != "" && msg.ID == m.replyToID:
		out = append(out, seg{"▶ ", st.accent})
	case msg.ID != "" && msg.ID == m.highlightID:
		out = append(out, seg{"◆ ", st.accent})
	}
	if msg.IsOwn {
		return append(out, seg{"You", st.self})
	}
	return append(out, seg{m.senderLabel(msg), st.peer})
}

// ackSegs are the delivery ticks after your own messages.
func ackSegs(msg types.Message) []seg {
	if !msg.IsOwn || msg.Uploading || msg.SendError != "" {
		return nil // the body says it's uploading or wasn't sent
	}
	if msg.Delivered {
		return []seg{{" ✓✓", st.dim}}
	}
	return []seg{{" ✓", st.dim}}
}

// messageLines renders one message: in the thread as wa-tui's
// "[time] Name: text ✓✓" line, in the preview as "[time] Name" over the text.
func (m Model) messageLines(msg types.Message, width int) []string {
	if m.mode == "input" {
		segs := append(m.headSegs(msg), seg{": ", st.text})
		segs = append(segs, m.bodySegs(msg)...)
		return wrapSegs(append(segs, ackSegs(msg)...), width, 0)
	}
	lines := wrapSegs(m.headSegs(msg), width, 0)
	body := append([]seg{{"  ", st.text}}, m.bodySegs(msg)...)
	return append(lines, wrapSegs(body, width, 2)...)
}

// renderMessages renders the active chat and returns the first line of each
// message (for scrolling to it).
func (m Model) renderMessages(width int) (string, map[string]int) {
	offsets := map[string]int{}
	msgs, loaded := m.messages[m.activeChat]
	if !loaded {
		return st.dim.Render("Loading messages…"), offsets
	}
	if len(msgs) == 0 {
		if m.mode == "input" {
			return st.dim.Render("No messages yet. Say hello."), offsets
		}
		return st.dim.Render("No preview messages available."), offsets
	}
	var lines []string
	for _, msg := range msgs {
		if msg.ID != "" {
			offsets[msg.ID] = len(lines)
		}
		lines = append(lines, m.messageLines(msg, width)...)
	}
	return strings.Join(lines, "\n"), offsets
}

// ---- view ----

func (m Model) View() string {
	m.width, m.height = m.size()
	d := m.dims()

	var middle string
	switch {
	case m.mode == "login":
		middle = m.renderLogin(d)
	case m.picker.open:
		middle = m.renderSettings(d)
	default:
		middle = m.renderBrowser(d)
		switch {
		case m.help:
			middle = overlay(middle, m.renderHelp(d), d.width, d.middleH)
		case m.finder.open:
			middle = overlay(middle, m.renderFinder(d), d.width, d.middleH)
		case m.attach.open:
			middle = overlay(middle, m.renderAttach(d), d.width, d.middleH)
		case m.forward.open:
			middle = overlay(middle, m.renderForward(d), d.width, d.middleH)
		}
	}

	frame := m.renderHeader(d) + "\n" + middle + "\n" + m.renderFooter(d)
	return anchorFrame(clampFrame(frame, d.width, d.height))
}

// clampFrame cuts the frame to width × height cells, measuring each code point
// the way ChromeOS Terminal and xterm.js do. A line that is even one cell too
// wide wraps in the terminal and shifts every row below it, so this is the last
// guard against a garbled screen.
func clampFrame(frame string, width, height int) string {
	lines := strings.Split(frame, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i, l := range lines {
		if cellWidth(l) > width {
			if onClamp != nil {
				onClamp(l)
			}
			lines[i] = cutCells(l, width, "")
		}
	}
	return strings.Join(lines, "\n")
}

// onClamp, when set (by tests), sees every line clampFrame had to cut: the
// layout itself should never produce one.
var onClamp func(line string)

// overlay draws box centred over base (width × height cells), keeping base
// visible around it. The box is opaque.
func overlay(base, box string, width, height int) string {
	baseLines := strings.Split(base, "\n")
	for len(baseLines) < height {
		baseLines = append(baseLines, "")
	}
	boxLines := strings.Split(box, "\n")
	boxW := 0
	for _, l := range boxLines {
		boxW = max(boxW, cellWidth(l))
	}
	boxW = min(boxW, width)
	top := max(0, (height-len(boxLines))/2)
	left := max(0, (width-boxW)/2)
	for i, l := range boxLines {
		row := top + i
		if row >= len(baseLines) {
			break
		}
		bl := baseLines[row]
		before := cutCells(bl, left, "")
		before += spaces(left - cellWidth(before))
		baseLines[row] = before + pad(l, boxW) + cutCellsLeft(bl, left+boxW)
	}
	return strings.Join(baseLines, "\n")
}

// ---- header and footer ----

// totalUnread counts unread messages in every chat but updates (status and
// channels), which aren't messages to you (their rows keep their own counts).
func (m Model) totalUnread() int {
	n := 0
	for _, c := range m.sidebar.contacts {
		if !isUpdatesChat(c.JID) {
			n += c.Unread
		}
	}
	return n
}

// modeText is the middle of the header, as in wa-tui's updateTitle.
func (m Model) modeText() string {
	switch {
	case m.mode == "login":
		switch {
		case m.qrCode != "":
			return "QR"
		case m.waClient != nil && m.waClient.HasExistingSession():
			return "RECONNECTING"
		}
		return "WAITING FOR BRIDGE"
	case m.help:
		return "HELP · Keyboard shortcuts"
	case m.finder.open:
		return "SEARCH · Fuzzy finder"
	case m.attach.open && m.attach.stage == attachCaption:
		return "ATTACH · Add a caption"
	case m.attach.open:
		return "ATTACH · Choose a file"
	case m.forward.open:
		return "FORWARD · Choose chats"
	case m.picker.open:
		return "SETTINGS · Colour palette"
	case m.mode == "input":
		return "CHAT: " + SanitizeLine(m.chatName(m.activeChat))
	}
	u := ""
	if m.listOpts.UnreadOnly {
		u = " · unread"
	}
	sortLabel := map[ChatSort]string{SortRecent: "recent", SortUnread: "unread⬆", SortAlpha: "A-Z"}[m.listOpts.Sort]
	_, _, page, _ := PageBounds(len(m.visibleChats()), m.sidebar.currentPage, m.sidebar.pageSize)
	return fmt.Sprintf("CHATS (%s%s · %s) - P%d", strings.ToLower(m.listOpts.Filter.String()), u, sortLabel, page+1)
}

func (m Model) renderHeader(d layoutDims) string {
	line := st.header.Bold(true).Render("WaTUI") +
		st.header.Render(fmt.Sprintf(" | %s | Unread: %d | ", m.modeText(), m.totalUnread()))
	switch {
	case m.connected:
		line += st.header.Render("● connected")
	case m.live:
		line += st.dim.Render("◌ reconnecting…")
	default:
		line += st.err.Render("○ offline")
	}
	return fit(line, d.width)
}

type keyHint struct{ key, label string }

// keyHints are the footer's [key]: action pairs for what you are doing. Hints
// that don't fit are dropped from the end, so "? help" comes early.
func (m Model) keyHints() []keyHint {
	switch {
	case m.mode == "login":
		return []keyHint{{"q", "Quit"}}
	case m.help:
		return []keyHint{{"Esc", "close"}}
	case m.finder.open:
		return []keyHint{{"Enter", "open"}, {"↑↓", "move"}, {"Esc", "close"}, {"Ctrl+K", "toggle finder"}}
	case m.attach.open && m.attach.stage == attachCaption:
		if m.attach.file.kind == "document" {
			return []keyHint{{"Enter", "Send"}, {"Esc", "Back"}}
		}
		label := attachKindLabel(m.attach.file.kind) // "photo", "voice note"...
		return []keyHint{{"Enter", "Send"}, {"Tab", strings.ToUpper(label[:1]) + label[1:] + " / document"}, {"Esc", "Back"}}
	case m.attach.open:
		return []keyHint{{"Enter", "Choose"}, {"Tab", "Complete"}, {"↑↓", "Move"}, {"Esc", "Close"}}
	case m.forward.open:
		return []keyHint{{"Enter", "Send"}, {"Tab", "Mark"}, {"↑↓", "Move"}, {"Esc", "Close"}}
	case m.picker.open:
		return []keyHint{{"Enter", "apply palette"}, {"↑↓", "preview"}, {"Esc", "back"}}
	case m.mode == "input" && m.mention.open:
		return []keyHint{{"Enter/Tab", "Mention"}, {"↑↓", "Move"}, {"Esc", "Close"}}
	case m.mode == "input":
		return []keyHint{{"Enter", "Send"}, {"Esc", "clr quote / back"}, {"↑↓", "Quote"},
			{"Ctrl+K", "Search"}, {"Ctrl+O", "Open"}}
	case m.activeChat != "" && m.previewFocus:
		hints := []keyHint{{"←", "Chats"}, {"↑↓", "Messages"}, {"d", "Download"}, {"?", "Help"}, {"f", "Forward"}}
		if readOnlyNote(m.activeChat) == "" {
			hints = append(hints, keyHint{"Tab", "Reply"}, keyHint{"a", "Attach"})
		}
		return append(hints, keyHint{"Space/b", "Scroll"}, keyHint{"Ctrl+O", "Open"}, keyHint{"Esc", "Back"},
			keyHint{"/", "Search"}, keyHint{"q", "Quit"})
	case m.activeChat != "":
		hints := []keyHint{{"Tab", "Write"}, {"↑↓", "Chats"}, {"Space/b", "Scroll"}, {"?", "Help"},
			{"→", "Messages"}, {"K/J", "Quote"}, {"d", "Download"}}
		if readOnlyNote(m.activeChat) == "" {
			hints = append(hints, keyHint{"a", "Attach"})
		}
		return append(hints, keyHint{"/", "Search"}, keyHint{"5", "Mentions"}, keyHint{"t", "Colours"}, keyHint{"q", "Quit"})
	}
	return []keyHint{{"↑↓", "Move"}, {"Enter", "Open"}, {"/", "Search"}, {"t", "Theme"}, {"?", "Help"},
		{"1-7", "views"}, {"u", "Unread"}}
}

func (m Model) renderFooter(d layoutDims) string {
	left := ""
	if m.flash != "" {
		style := st.accent
		if strings.HasPrefix(m.flash, "✗") {
			style = st.err
		}
		left = " " + style.Render(SanitizeLine(m.flash)) + " "
	}
	extra := ""
	if m.picker.open && m.settingsPath != "" {
		extra = "Saved: " + m.settingsPath
	}
	avail := d.width - cellWidth(left) - 1
	keys := m.keyHints()
	first := 0
	if len(keys) > 0 {
		first = cellWidth(hintText(keys[0])) + 3
	}
	// The clock's time keeps its room while one hint fits beside it
	room := avail - clockHintCells(m.now, avail, first)
	var parts []string
	used := 0
	for _, h := range keys {
		part := hintText(h)
		w := cellWidth(part) + 3
		if used+w > room {
			break
		}
		parts, used = append(parts, part), used+w
	}
	if extra != "" && used+cellWidth(extra)+3 <= room {
		parts = append(parts, extra)
	}
	line := " " + strings.Join(parts, " · ")
	hints := st.footer.Render(line)
	if room == avail {
		if left == "" {
			return fit(hints, d.width)
		}
		return joinLR(left, hints, d.width)
	}
	// The date only takes room the hints leave
	clock := st.footer.Render(clockText(m.now, d.width-cellWidth(left)-cellWidth(line)-1))
	if left == "" {
		return joinLR(hints, clock, d.width)
	}
	return joinLR(left, hints+spaces(clockGap)+clock, d.width)
}

func hintText(h keyHint) string { return "[" + h.key + "]: " + h.label }

// ---- browsing and writing ----

func (m Model) renderBrowser(d layoutDims) string {
	list := m.renderChatList(d)
	if m.mode == "input" {
		return joinColumns(list, m.renderThread(d), m.renderChatInfo(d))
	}
	return joinColumns(list, m.renderPreview(d), m.renderMeta(d))
}

// sortID and filterID are the words wa-tui shows in the chat list's meta line.
func sortID(s ChatSort) string {
	return map[ChatSort]string{SortRecent: "recent", SortUnread: "unread", SortAlpha: "alpha"}[s]
}

func (m Model) renderChatList(d layoutDims) string {
	inner := d.listW - 2
	visible := m.visibleChats()
	start, end, page, totalPages := PageBounds(len(visible), m.sidebar.currentPage, m.sidebar.pageSize)
	end = min(end, len(visible))

	unread := "unread_only off"
	if m.listOpts.UnreadOnly {
		unread = "unread_only on"
	}
	// wa-tui's two meta lines; narrow lists move the page to the second line
	filter := fmt.Sprintf("filter: %s   sort: %s", strings.ToLower(m.listOpts.Filter.String()), sortID(m.listOpts.Sort))
	pageText := fmt.Sprintf("page: %d/%d", page+1, totalPages)
	line1, line2 := filter+"   "+pageText, fmt.Sprintf("%s   chats: %d", unread, len(visible))
	if cellWidth(line1) > inner {
		line1, line2 = filter, pageText+"   "+unread
	}
	body := []string{st.dim.Render(fit(line1, inner)), st.dim.Render(fit(line2, inner))}
	if len(visible) == 0 && m.listOpts.Filter == FilterMentions {
		message := "No mentions or replies yet."
		if m.mentions.loading {
			message = "Loading mentions…"
		}
		body = append(body, st.dim.Render(fit(message, inner)))
	}
	for i := start; i < end; i++ {
		body = append(body, m.renderChatItem(visible[i], inner, i == m.sidebar.selectedIdx)...)
	}
	return box(paneLabel("chats"), m.mode != "input" && !m.previewFocus, d.listW, d.middleH, body)
}

// renderChatItem is wa-tui's two-line list item: "Name [3] [dm] 16:21", then
// the last message, indented. The cursor item is accent, bold and underlined.
func (m Model) renderChatItem(c types.Contact, inner int, selected bool) []string {
	var tail []seg
	if c.Unread > 0 {
		tail = append(tail, seg{fmt.Sprintf(" [%d]", c.Unread), st.unread})
	}
	tail = append(tail, seg{" [" + kindTag(c) + "]", st.dim})
	if t := stamp(c.LastMessageTime); t != "" {
		tail = append(tail, seg{" " + t, st.dim})
	}
	nameStyle := st.text
	if c.Unread > 0 {
		nameStyle = st.bold
	}
	if selected {
		nameStyle = st.selected
	}
	name := fit(SanitizeLine(displayName(c)), max(4, inner-segsWidth(tail)))
	last := strings.TrimSpace(SanitizeLine(c.LastMsg))
	if last == "" {
		last = "—"
	}
	line1 := append([]seg{{name, nameStyle}}, tail...)
	line2 := []seg{{"  " + fit(last, inner-2), st.dim}}
	if selected {
		line1, line2 = underlined(line1), underlined(line2)
	}
	return []string{renderSegs(line1), renderSegs(line2)}
}

// transcript is the viewport's lines, sized for the centre pane.
func (m Model) transcript(d layoutDims) []string {
	vp := m.chatPane
	vp.Width, vp.Height = d.viewportW, d.viewportH
	lines := strings.Split(vp.View(), "\n")
	return lines[:min(len(lines), d.viewportH)]
}

// replyBar is wa-tui's quote line: "↪ Author: snippet  Esc clear · keys". The
// snippet is cut first so the hint stays visible; the hint goes only when even
// a short snippet would not fit.
func (m Model) replyBar(keys string, width int) (string, bool) {
	quoted, ok := m.replyTarget()
	if !ok {
		return "", false
	}
	quote := " " + SanitizeLine(m.senderLabel(quoted)) + ": " + snippet(MessageBody(quoted), 48)
	hint := "  Esc clear · " + keys
	if room := width - 1 - cellWidth(hint); room >= 16 {
		return st.accent.Render("↪") + st.text.Render(fit(quote, room)) + st.dim.Render(hint), true
	}
	return st.accent.Render("↪") + st.text.Render(fit(quote, width-1)), true
}

func (m Model) renderPreview(d layoutDims) string {
	inner := d.centerW - 2
	var body []string
	if m.activeChat == "" {
		meta := []string{"", ""}
		if jid := m.selectedJID(); jid != "" {
			c := m.contacts[jid]
			meta = []string{SanitizeLine(m.chatName(jid)), chatKind(c) + " · " + stamp(c.LastMessageTime)}
		}
		body = append(body, st.dim.Render(fit(meta[0], inner)), st.dim.Render(fit(meta[1], inner)))
		body = append(body, textLines("Move through chats to preview the latest messages.", st.dim, inner)...)
		return box(paneLabel("preview"), false, d.centerW, d.middleH, body)
	}

	c := m.contacts[m.activeChat]
	more := ""
	if !m.chatPane.AtBottom() {
		more = st.accent.Render("[more ↓]")
	}
	body = append(body,
		st.dim.Render(fit(SanitizeLine(m.chatName(m.activeChat)), inner)),
		joinLR(st.dim.Render(chatKind(c)+" · "+stamp(c.LastMessageTime)), more, inner))
	body = append(body, m.transcript(d)...)
	keys := "K/J"
	if m.previewFocus {
		keys = "↑↓"
	}
	if bar, ok := m.replyBar(keys, inner); ok {
		body = append(body, bar)
	}
	return box(paneLabel("preview"), m.previewFocus, d.centerW, d.middleH, body)
}

func (m Model) renderThread(d layoutDims) string {
	body := m.transcript(d)
	// The member list takes its rows from the top of the transcript, so the
	// newest messages stay in view just above it
	if rows := m.mentionList(d.centerW-2, len(body)); len(rows) > 0 {
		body = append(body[len(rows):], rows...)
	}
	if bar, ok := m.replyBar("↑↓", d.centerW-2); ok {
		body = append(body, bar)
	}
	in := m.input
	in.Prompt = "> "
	in.PromptStyle = st.accent
	in.TextStyle = st.text
	in.PlaceholderStyle = st.dim
	in.Cursor.Style = st.accent
	body = append(body, in.View(), "", "")
	return box(paneLabel("thread"), true, d.centerW, d.middleH, body)
}

// infoLines renders wa-tui's side-pane sections: a bold title, then lines.
func infoLines(inner int, sections ...[]seg) []string {
	var out []string
	for i, s := range sections {
		if i > 0 {
			out = append(out, "")
		}
		out = append(out, wrapSegs(s[:1], inner, 0)...)
		for _, l := range s[1:] {
			out = append(out, wrapSegs([]seg{l}, inner, 0)...)
		}
	}
	return out
}

func title(s string) seg { return seg{s, st.bold} }
func plain(s string) seg { return seg{s, st.text} }

func (m Model) renderMeta(d layoutDims) string {
	if d.sideW == 0 {
		return ""
	}
	inner := d.sideW - 2
	jid := m.selectedJID()
	c, ok := m.contacts[jid]
	if jid == "" || !ok {
		return box(paneLabel("meta"), false, d.sideW, d.middleH, textLines("No chat selected.", st.dim, inner))
	}
	rows := [][]seg{{title("type"), plain(kindLabel(c))}}
	if phone := chatPhone(c); phone != "" {
		rows = append(rows, []seg{title("phone"), plain(phone)})
	}
	rows = append(rows,
		[]seg{title("notifications"), plain(m.notificationState(c))},
		[]seg{title("unread"), plain(fmt.Sprint(c.Unread))},
		[]seg{title("last activity"), plain(stamp(c.LastMessageTime))},
		[]seg{title("actions"), plain("Enter open chat"), plain("↑↓ / j k move"), plain("/ search · t colours"),
			plain("r reload list"), plain("n/p page")},
		[]seg{{"filters: 1 all · 2 direct · 3 groups · 4 updates · 5 mentions · 6 archived · 7 communities · u unread", st.accent}},
	)
	return box(paneLabel("meta"), false, d.sideW, d.middleH, infoLines(inner, rows...))
}

func (m Model) renderChatInfo(d layoutDims) string {
	if d.sideW == 0 {
		return ""
	}
	inner := d.sideW - 2
	c := m.contacts[m.activeChat]
	kind := kindLabel(c)
	target := "none"
	if quoted, ok := m.replyTarget(); ok {
		target = SanitizeLine(m.senderLabel(quoted)) + ": " + snippet(MessageBody(quoted), 48)
	}
	rows := [][]seg{{title("type"), plain(kind)}, {title("chat"), plain(SanitizeLine(m.chatName(m.activeChat)))}}
	if phone := chatPhone(c); phone != "" {
		rows = append(rows, []seg{title("phone"), plain(phone)})
	}
	body := infoLines(inner, append(rows,
		[]seg{title("notifications"), plain(m.notificationState(c))},
		[]seg{title("reply target"), plain(target)},
		[]seg{title("your messages"), plain("✓ sent · ✓✓ delivered")},
		[]seg{title("actions"), plain("Esc clear quote / back"), plain("Enter send"), plain("↑↓ move quote"),
			plain("Ctrl+K search"), plain("Ctrl+O open media")},
		[]seg{{"Esc, then d: download media", st.accent}},
	)...)
	return box(paneLabel("chat info"), false, d.sideW, d.middleH, body)
}

// ---- search ----

// finderSize is wa-tui's search box: 55% of the width (50–72 columns) and 65%
// of the height (at least 14 rows), never larger than the screen.
func finderSize(d layoutDims) (w, h int) {
	w = min(max(50, min(72, d.width*55/100)), d.width-2)
	h = min(max(14, min(d.middleH-4, d.middleH*65/100)), d.middleH)
	return w, h
}

type finderLine struct {
	text   string
	result int // index into finder.results, -1 for a section title
}

func (m Model) finderEntry(it finderItem, selected bool, width int) string {
	var segs []seg
	if it.kind == finderChat {
		c := m.contacts[it.chatJID]
		kind := kindTag(c)
		nameStyle := st.text
		if selected {
			nameStyle = st.selected
		}
		segs = []seg{{"  ", st.text}, {SanitizeLine(it.label), nameStyle}, {" " + kind, st.dim}}
		if mutedAt(c, m.now) {
			segs = append(segs, seg{" muted", st.dim})
		}
		if c.Unread > 0 {
			segs = append(segs, seg{fmt.Sprintf(" %d", c.Unread), st.unread})
		}
		segs = append(segs, seg{" " + stamp(c.LastMessageTime), st.dim})
	} else {
		msgs := m.messages[it.chatJID]
		author, body, when := it.label, "", ""
		authorStyle := st.peer.UnsetBold()
		if idx := indexOfMessage(msgs, it.msgID); idx >= 0 {
			msg := msgs[idx]
			author, body, when = m.senderLabel(msg), MessageBody(msg), stamp(msg.Timestamp)
			if msg.IsOwn {
				authorStyle = st.self.UnsetBold()
			}
		}
		if selected {
			authorStyle = st.selected
		}
		segs = []seg{{"  ", st.text}, {SanitizeLine(author), authorStyle}, {" " + when, st.dim},
			{" " + snippet(body, 42), st.text}}
	}
	if selected {
		segs = append(segs[:1], underlined(segs[1:])...) // leave the indent plain
	}
	return fit(renderSegs(segs), width)
}

func (m Model) renderFinder(d layoutDims) string {
	w, h := finderSize(d)
	contentW := w - 4

	in := m.finder.input
	in.Prompt = ""
	in.TextStyle = st.text
	in.PlaceholderStyle = st.dim
	in.Cursor.Style = st.accent

	var entries []finderLine
	chats, msgs := 0, 0
	for i, it := range m.finder.results {
		if i == 0 || it.kind != m.finder.results[i-1].kind {
			label := "Chats"
			if it.kind == finderMessage {
				label = "Messages"
			}
			entries = append(entries, finderLine{st.dim.Render("── " + label + " ──"), -1})
		}
		if it.kind == finderChat {
			chats++
		} else {
			msgs++
		}
		entries = append(entries, finderLine{m.finderEntry(it, i == m.finder.selected, contentW), i})
	}
	if len(entries) == 0 {
		msg := "Type to search chats. Current-thread messages appear below when available."
		if strings.TrimSpace(m.finder.input.Value()) != "" {
			msg = "No matches."
		}
		for _, l := range textLines(msg, st.dim, contentW-2) {
			entries = append(entries, finderLine{"  " + l, -1})
		}
	}

	rows := max(1, h-5)
	start, sel := 0, 0
	for i, e := range entries {
		if e.result == m.finder.selected {
			sel = i
		}
	}
	if sel >= rows {
		start = sel - rows + 1
	}

	body := []string{
		" " + st.accent.Render("> ") + cutCells(in.View(), contentW-2, ""),
		" " + st.dim.Render(strings.Repeat("─", contentW)),
	}
	for i := start; i < len(entries) && i < start+rows; i++ {
		body = append(body, " "+entries[i].text)
	}
	for len(body) < rows+2 {
		body = append(body, "")
	}

	var counts []string
	if chats > 0 {
		counts = append(counts, fmt.Sprintf("%d chats", chats))
	}
	if msgs > 0 {
		counts = append(counts, fmt.Sprintf("%d msgs", msgs))
	}
	meta := "no results"
	if len(counts) > 0 {
		meta = strings.Join(counts, " · ")
	}
	if len(m.finder.results) > 0 {
		if m.finder.results[m.finder.selected].kind == finderChat {
			meta += "  ·  Enter: open chat"
		} else {
			meta += "  ·  Enter: jump to message"
		}
	}
	body = append(body, " "+st.dim.Render(fit(meta+"  ·  Esc: close", contentW)))
	return boxStyled(st.accent.Bold(true).Render(" Search "), st.accent, w, h, body)
}

// ---- help ----

// helpSections lists only keys that every keyboard has (Chromebook, Mac,
// Windows, compact 75% and 65% boards); helpExtras names the optional ones.
var helpSections = []struct {
	title string
	keys  []keyHint
}{
	{"Chats", []keyHint{{"↑ ↓  k j", "previous / next chat"}, {"n / p", "next / previous page"},
		{"1-5", "filters incl. mentions"}, {"6 / 7", "archived / communities"}, {"u", "unread only"}, {"o", "sort order"}, {"r", "reload"}}},
	{"Conversation", []keyHint{{"tab  enter", "write a message"}, {"→ then ↑ ↓", "pick a message (← back)"},
		{"space / b", "page down / up"},
		{"ctrl+d / u", "half page down / up"}, {"g / G", "oldest / newest"},
		{"K / J", "choose what to reply to"}, {"d", "download media"}, {"a", "attach a photo or file"},
		{"f", "forward a message"},
		{"ctrl+o", "open the download"}}},
	{"General", []keyHint{{"/", "search"}, {"5", "mentions"}, {"t", "theme"}, {"?", "this help"}, {"q", "quit"},
		{"ctrl+c", "quit, anytime"}}},
	{"Writing", []keyHint{{"enter", "send"}, {"↑ / ↓", "choose what to reply to"},
		{"@", "mention a group member"}, {"esc", "cancel the reply, then stop"}, {"ctrl+k", "search"}}},
}

const helpExtras = "f2, pgup/pgdn, home/end and ctrl+↑/↓ also work"

func (m Model) renderHelp(d layoutDims) string {
	section := func(i int) []string {
		s := helpSections[i]
		keyW := 0
		for _, k := range s.keys {
			keyW = max(keyW, cellWidth(k.key))
		}
		rows := []string{st.bold.Render(s.title)}
		for _, k := range s.keys {
			rows = append(rows, st.accent.Render(k.key+spaces(keyW+3-cellWidth(k.key)))+st.text.Render(k.label))
		}
		return rows
	}
	stack := func(parts ...[]string) []string {
		var out []string
		for i, p := range parts {
			if i > 0 {
				out = append(out, "")
			}
			out = append(out, p...)
		}
		return out
	}
	width := func(lines []string) int {
		w := 0
		for _, l := range lines {
			w = max(w, cellWidth(l))
		}
		return w
	}
	render := func(lines []string) string {
		lines = append(lines, "", st.dim.Render(helpExtras))
		w := width(lines) + 4
		body := make([]string, len(lines))
		for i, l := range lines {
			body[i] = " " + l
		}
		return boxStyled(st.accent.Bold(true).Render(" Help "), st.accent, w, len(lines)+2, body)
	}

	left, right := stack(section(0), section(2)), stack(section(1), section(3))
	lw := width(left)
	var cols []string
	for i := 0; i < max(len(left), len(right)); i++ {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		cols = append(cols, pad(l, lw)+spaces(4)+r)
	}
	if two := render(cols); lipgloss.Width(two) <= d.width {
		return two
	}
	return render(stack(section(0), section(1), section(3), section(2)))
}

// ---- settings (theme picker) ----

func (m Model) renderSettings(d layoutDims) string {
	listW, previewW := d.width, 0
	if d.width >= 80 {
		listW = max(34, d.width*32/100)
		previewW = d.width - listW - paneGap
	}
	inner := listW - 2
	var items []string
	for i, p := range Palettes {
		segs := []seg{{p.Label, st.text}, {" · " + p.ID, st.dim}}
		if i == m.picker.selected {
			segs[0].style = st.selected
		}
		if p.ID == m.themeID {
			segs = append(segs, seg{" * active", st.accent})
		} else if i == m.picker.selected {
			segs = append(segs, seg{" (preview)", st.dim})
		}
		if i == m.picker.selected {
			segs = underlined(segs)
		}
		items = append(items, fit(renderSegs(segs), inner))
	}
	list := box(paneLabel("palettes"), true, listW, d.middleH, items)
	if previewW == 0 {
		return list
	}

	preview := []string{
		st.accent.Bold(true).Render("WaTUI") + st.text.Render(" | settings preview"),
		st.dim.Render("Unread badge: ") + st.unread.Render("[4]"),
		"",
		st.text.Render("[00:17] ") + st.peer.Render("Priya") + st.text.Render(": image attached"),
		st.text.Render("[00:19] ") + st.self.Render("You") + st.text.Render(": opening thread now"),
		"",
		st.accent.Render("> ") + st.text.Render("reply_to_priya"),
		st.dim.Render("Enter apply palette · Esc back"),
	}
	return joinColumns(list, box(paneLabel("preview"), false, previewW, d.middleH, preview))
}

// ---- login ----

var logoLines = []string{
	" ██╗    ██╗ █████╗     ████████╗██╗   ██╗██╗",
	" ██║    ██║██╔══██╗    ╚══██╔══╝██║   ██║██║",
	" ██║ █╗ ██║███████║       ██║   ██║   ██║██║",
	" ██║███╗██║██╔══██║       ██║   ██║   ██║██║",
	" ╚███╔███╔╝██║  ██║       ██║   ╚██████╔╝██║",
	"  ╚══╝╚══╝ ╚═╝  ╚═╝       ╚═╝    ╚═════╝ ╚═╝",
}

func (m Model) bridgeAddr() string {
	if m.bridgeURL == "" {
		return config.DefaultBridgeURL
	}
	return m.bridgeURL
}

func (m Model) renderLogin(d layoutDims) string {
	if m.qrCode != "" {
		return m.renderQR(d)
	}

	// wa-tui's boot screen: logo, progress bar, spinner and step dots
	logoW := 0
	for _, l := range logoLines {
		logoW = max(logoW, cellWidth(l))
	}
	blockW := logoW + 6
	center := func(s string) string {
		gap := max(0, blockW-cellWidth(s))
		return spaces(gap/2) + s + spaces(gap-gap/2)
	}

	label, detail, step := "Waiting for the WhatsApp bridge…", m.bridgeAddr(), 1
	if m.waClient != nil && m.waClient.HasExistingSession() {
		label, detail, step = "Reconnecting with your saved session…", "Session found on the bridge", 2
	}
	const steps = 4
	barW := blockW - 8
	filled := step * barW / steps
	spin := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[time.Now().UnixMilli()/160%10]
	var dots []string
	for i := 1; i <= steps; i++ {
		switch {
		case i < step:
			dots = append(dots, st.accent.Render("●"))
		case i == step:
			dots = append(dots, st.text.Render("○"))
		default:
			dots = append(dots, st.dim.Render("·"))
		}
	}

	var lines []string
	for _, l := range logoLines {
		lines = append(lines, st.text.Render(center(l)))
	}
	lines = append(lines, "", st.dim.Render(center("WhatsApp in your terminal")), "",
		"    "+st.accent.Render(strings.Repeat("█", filled))+st.dim.Render(strings.Repeat("░", barW-filled)),
		"    "+st.accent.Render(spin)+" "+st.text.Render(label)+"  "+st.dim.Render(detail),
		"    "+strings.Join(dots, " "),
		"",
		"    "+st.dim.Render("Start the bridge: ")+st.text.Render("cd whatsapp-bridge && go run ."),
		"    "+st.dim.Render("No account handy? Try the demo: ")+st.text.Render("make mock"),
	)
	if m.authErr != "" {
		lines = append(lines, "")
		for _, l := range textLines("✖ "+SanitizeLine(m.authErr), st.err, max(20, min(d.width-8, blockW+16))) {
			lines = append(lines, "    "+l)
		}
	}
	block := strings.Join(lines, "\n")
	return lipgloss.Place(d.width, d.middleH, lipgloss.Center, lipgloss.Center, block)
}

func (m Model) renderQR(d layoutDims) string {
	var buf strings.Builder
	qrterminal.GenerateHalfBlock(m.qrCode, qrterminal.L, &buf)
	qr := st.text.Render(strings.TrimRight(buf.String(), "\n"))

	stepsBody := []string{
		st.bold.Render("Link steps"),
		st.text.Render("1. Open WhatsApp on your phone."),
		st.text.Render("2. Go to Settings -> Linked devices."),
		st.text.Render("3. Tap ") + st.accent.Render("Link a device") + st.text.Render("."),
		st.text.Render("4. Scan the code with WhatsApp on your phone."),
		"",
		st.bold.Render("Bridge"),
		st.text.Render(m.bridgeAddr()),
		"",
		st.dim.Render("If the code expires, the bridge refreshes it automatically."),
	}
	if m.authErr != "" {
		stepsBody = append(stepsBody, "", st.err.Render("✖ "+SanitizeLine(m.authErr)))
	}

	if d.width < 90 {
		inner := d.width - 2
		body := append(textLines("Scan the code with WhatsApp on your phone: Settings -> Linked devices -> Link a device.",
			st.text, inner), "")
		body = append(body, strings.Split(lipgloss.PlaceHorizontal(inner, lipgloss.Center, qr), "\n")...)
		return box(paneLabel("WaTUI"), true, d.width, d.middleH, body)
	}

	leftW := max(30, d.width*30/100)
	rightW := d.width - leftW - paneGap
	var wrapped []string
	for _, l := range stepsBody {
		wrapped = append(wrapped, strings.Split(ansi.WrapWc(l, leftW-2, ""), "\n")...)
	}
	steps := box(paneLabel("link_steps"), true, leftW, d.middleH, wrapped)
	qrBody := strings.Split(lipgloss.Place(rightW-2, d.middleH-2, lipgloss.Center, lipgloss.Center, qr), "\n")
	return joinColumns(steps, box(paneLabel("WaTUI"), false, rightW, d.middleH, qrBody))
}
