package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mdp/qrterminal"

	"github.com/sanjeevik89/watui/pkg/types"
)

// Screen layout, top to bottom: a one-line top bar, the middle (chat list,
// a divider, the open chat) and a one-line footer of key hints. Only bars,
// bubbles, pills and the selected row are filled; everything else uses the
// terminal's own background.

const (
	topBarH      = 1
	footerH      = 1
	chatHeaderH  = 3 // avatar + name, subtitle, divider
	sidebarHeadH = 3 // title, filter tabs, gap
	sidebarFootH = 1 // page line
	chatRowH     = 2 // lines per chat in the list
	avatarW      = 4
)

type layoutDims struct {
	width, height int
	middleH       int // rows between the top bar and the footer
	sidebarW      int
	chatW         int // chat column, right of the divider
	composerH     int
	viewportH     int // transcript rows
	pageSize      int // chats per sidebar page
}

// size is the terminal size, with a sane default before the first resize event.
func (m Model) size() (int, int) {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	return w, h
}

func sidebarWidthFor(total int) int {
	w := 28
	switch {
	case total >= 140:
		w = 40
	case total >= 110:
		w = 36
	case total >= 90:
		w = 32
	}
	if limit := total / 2; w > limit {
		w = limit
	}
	if w < 16 {
		w = 16
	}
	return w
}

func (m Model) dims() layoutDims {
	d := layoutDims{}
	d.width, d.height = m.size()
	d.middleH = d.height - topBarH - footerH
	if d.middleH < 6 {
		d.middleH = 6
	}
	d.sidebarW = sidebarWidthFor(d.width)
	d.chatW = d.width - d.sidebarW - 1
	if d.chatW < 20 {
		d.chatW = 20
	}
	if m.activeChat != "" {
		d.composerH = 2
		if _, ok := m.replyTarget(); ok {
			d.composerH = 3
		}
	}
	d.viewportH = d.middleH - chatHeaderH - d.composerH
	if d.viewportH < 1 {
		d.viewportH = 1
	}
	d.pageSize = (d.middleH - sidebarHeadH - sidebarFootH) / chatRowH
	if d.pageSize < 1 {
		d.pageSize = 1
	}
	return d
}

func (m *Model) updateLayout() {
	m.refreshChat()
}

// refreshChat sizes the inputs and the sidebar page, re-renders the transcript
// into the viewport and applies scrolling. It runs after every Update.
func (m *Model) refreshChat() {
	d := m.dims()
	m.chatPane.Width = d.chatW
	m.chatPane.Height = d.viewportH
	m.input.Width = max(4, d.chatW-6)
	m.finder.input.Width = max(10, finderWidth(d.width)-12)

	if d.pageSize != m.sidebar.pageSize {
		m.sidebar.pageSize = d.pageSize
		m.syncPage()
	}

	if m.activeChat == "" {
		m.chatPane.SetContent("")
		return
	}

	content, offsets := m.renderMessages(d.chatW)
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

// joinLR lays out left and right on one line of exactly width cells, filling
// the gap with spaces drawn on bg. Left is cut first when space runs short.
func joinLR(left, right string, width int, bg string) string {
	lw, rw := ansi.StringWidth(left), ansi.StringWidth(right)
	if lw+rw+1 > width {
		avail := width - rw - 1
		if avail < 1 {
			right, rw, avail = "", 0, width
		}
		left = ansi.Truncate(left, avail, "…")
		lw = ansi.StringWidth(left)
	}
	return left + spaces(width-lw-rw, bg) + right
}

// spaces returns n blank cells drawn on bg.
func spaces(n int, bg string) string {
	if n <= 0 {
		return ""
	}
	return on(lipgloss.NewStyle(), bg).Render(strings.Repeat(" ", n))
}

func fit(s string, width int) string { return ansi.Truncate(s, max(0, width), "…") }

func rule(width int) string { return st.divider.Render(strings.Repeat("─", max(0, width))) }

func sameDay(a, b time.Time) bool {
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

// formatTime shows HH:MM for today and "Jan 2 15:04" for older messages.
func formatTime(t time.Time) string {
	if sameDay(t, time.Now()) {
		return t.Format("15:04")
	}
	return t.Format("Jan 2 15:04")
}

// listTime is the chat list timestamp: a time today, then "Yesterday", a
// weekday within the week, and a date after that.
func listTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	now := time.Now()
	switch {
	case sameDay(t, now):
		return t.Format("15:04")
	case sameDay(t, now.AddDate(0, 0, -1)):
		return "Yesterday"
	case now.Sub(t) < 6*24*time.Hour:
		return t.Format("Mon")
	case t.Year() == now.Year():
		return t.Format("2 Jan")
	default:
		return t.Format("2 Jan 06")
	}
}

// dayLabel names a day in the transcript's separators.
func dayLabel(t time.Time) string {
	now := time.Now()
	switch {
	case sameDay(t, now):
		return "Today"
	case sameDay(t, now.AddDate(0, 0, -1)):
		return "Yesterday"
	case now.Sub(t) < 6*24*time.Hour:
		return t.Format("Monday")
	case t.Year() == now.Year():
		return t.Format("Mon 2 Jan")
	default:
		return t.Format("2 Jan 2006")
	}
}

// media describes a media type for display: a one-cell glyph and a name.
func media(kind string) (glyph, name string, ok bool) {
	switch strings.ToLower(kind) {
	case "image":
		return "▣", "Photo", true
	case "video":
		return "▶", "Video", true
	case "audio":
		return "♪", "Voice message", true
	case "document", "doc":
		return "▤", "Document", true
	case "sticker":
		return "◈", "Sticker", true
	case "location":
		return "⌖", "Location", true
	case "media":
		return "◆", "Media", true
	}
	return "", "", false
}

// previewText turns a chat's last message into a one-line preview, replacing
// the bridge's "[image] caption" placeholders with "▣ Photo · caption".
func previewText(s string) string {
	s = strings.TrimSpace(SanitizeLine(s))
	if strings.HasPrefix(s, "[") {
		if end := strings.Index(s, "]"); end > 0 {
			if glyph, name, ok := media(s[1:end]); ok {
				label := glyph + " " + name
				if rest := strings.TrimSpace(s[end+1:]); rest != "" {
					label += " · " + rest
				}
				return label
			}
		}
	}
	return s
}

// avatar renders a one-line initials chip, avatarW cells wide, in the name's colour.
func avatar(key, name string) string {
	style := lipgloss.NewStyle().Background(col(hueFor(key))).Foreground(col("#14171A")).Bold(true)
	ini := initials(name)
	left := (avatarW - ansi.StringWidth(ini)) / 2
	right := avatarW - ansi.StringWidth(ini) - left
	return style.Render(strings.Repeat(" ", left) + ini + strings.Repeat(" ", right))
}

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
// direct chat, or the participant's name/number in a group.
func (m Model) senderLabel(msg types.Message) string {
	if msg.IsOwn {
		return "You"
	}
	if c, ok := m.contacts[m.activeChat]; ok && !c.IsGroup {
		return displayName(c)
	}
	if name := strings.TrimSpace(msg.SenderName); name != "" {
		return name
	}
	return m.peerName(msg.From)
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

// renderMessages renders the active chat as bubbles and returns the first line
// of each message (for scrolling to it).
func (m Model) renderMessages(width int) (string, map[string]int) {
	offsets := map[string]int{}
	msgs, loaded := m.messages[m.activeChat]
	if !loaded {
		return "\n" + lipgloss.PlaceHorizontal(width, lipgloss.Center, st.muted.Render("Loading messages…")), offsets
	}
	if len(msgs) == 0 {
		return "\n" + lipgloss.PlaceHorizontal(width, lipgloss.Center,
			st.muted.Render("No recent messages. Press tab to say hello.")), offsets
	}

	isGroup := false
	if c, ok := m.contacts[m.activeChat]; ok {
		isGroup = c.IsGroup
	}
	maxBubble := min(64, (width-2)*3/4)
	maxBubble = max(16, min(maxBubble, width-2))

	var lines []string
	for i, msg := range msgs {
		newDay := i == 0 || !sameDay(msgs[i-1].Timestamp, msg.Timestamp)
		startsRun := newDay || msgs[i-1].IsOwn != msg.IsOwn || msgs[i-1].From != msg.From ||
			msg.Timestamp.Sub(msgs[i-1].Timestamp) > 10*time.Minute
		if newDay {
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, daySeparator(msg.Timestamp, width), "")
		} else if startsRun {
			lines = append(lines, "")
		}
		if msg.ID != "" {
			offsets[msg.ID] = len(lines)
		}
		lines = append(lines, m.renderBubble(msg, width, maxBubble, isGroup && !msg.IsOwn && startsRun)...)
	}
	return strings.Join(lines, "\n"), offsets
}

func daySeparator(t time.Time, width int) string {
	label := st.muted.Render("  " + dayLabel(t) + "  ")
	return lipgloss.PlaceHorizontal(width, lipgloss.Center, label,
		lipgloss.WithWhitespaceChars("─"), lipgloss.WithWhitespaceForeground(col(theme.Subtle)))
}

type bubbleLine struct {
	s string // styled
	w int    // display width
}

// renderBubble draws one message: optional sender, quote, media line, wrapped
// text, a download hint and the time (inline when it fits).
func (m Model) renderBubble(msg types.Message, width, maxBubble int, showSender bool) []string {
	bg, fg := theme.PeerBg, theme.PeerFg
	if msg.IsOwn {
		bg, fg = theme.SelfBg, theme.SelfFg
	}
	text := on(lipgloss.NewStyle().Foreground(col(fg)), bg)
	muted := on(st.muted, bg)
	maxInner := maxBubble - 2

	var content []bubbleLine
	add := func(styled string) {
		content = append(content, bubbleLine{styled, ansi.StringWidth(styled)})
	}

	if showSender {
		add(on(lipgloss.NewStyle().Foreground(col(senderHue(msg.From))).Bold(true), bg).
			Render(fit(m.peerName(msg.From), maxInner)))
	}
	if q := strings.TrimSpace(SanitizeLine(msg.QuotedText)); q != "" {
		add(on(st.accent, bg).Render("▎") + muted.Render(" "+fit(q, maxInner-2)))
	}
	if glyph, name, ok := media(msg.MediaType); ok {
		label := glyph + " " + name
		if msg.Filename != "" {
			label += " · " + SanitizeLine(msg.Filename)
		}
		add(text.Bold(true).Render(fit(label, maxInner)))
	}
	body := strings.TrimSpace(msg.Text)
	if body == "" && msg.MediaType == "" {
		body = "—"
	}
	if body != "" && !IsValidUTF8(body) {
		body = "[Unable to decode message - invalid UTF-8]"
	}
	for _, para := range strings.Split(body, "\n") {
		if body == "" {
			break
		}
		wrapped := ansi.Wrap(SanitizeLine(para), maxInner, "")
		for _, l := range strings.Split(wrapped, "\n") {
			add(text.Render(fit(l, maxInner)))
		}
	}
	if msg.MediaType != "" {
		if path := m.mediaPaths[msg.ID]; path != "" {
			add(on(st.accent, bg).Render("✓ saved · ctrl+o to open"))
		} else {
			add(muted.Render("d to download"))
		}
	}

	meta := muted.Render(msg.Timestamp.Format("15:04"))
	if msg.IsOwn {
		tick := "✓"
		if msg.Delivered {
			tick = "✓✓"
		}
		meta += muted.Render(" " + tick)
	}
	metaW := ansi.StringWidth(meta)

	inner := metaW
	for _, c := range content {
		inner = max(inner, c.w)
	}
	last := &content[len(content)-1]
	switch {
	case last.w+2+metaW <= inner:
		last.s += spaces(inner-last.w-metaW, bg) + meta
		last.w = inner
	case last.w+2+metaW <= maxInner:
		inner = last.w + 2 + metaW
		last.s += spaces(2, bg) + meta
		last.w = inner
	default:
		content = append(content, bubbleLine{spaces(inner-metaW, bg) + meta, inner})
	}

	marker := " "
	if msg.ID != "" && (msg.ID == m.replyToID || msg.ID == m.highlightID) {
		marker = st.accent.Render("▌")
	}
	bubbleW := inner + 2
	out := make([]string, len(content))
	for i, c := range content {
		line := spaces(1, bg) + c.s + spaces(inner-c.w, bg) + spaces(1, bg)
		if msg.IsOwn {
			out[i] = strings.Repeat(" ", max(0, width-1-bubbleW)) + line + marker
		} else {
			out[i] = marker + line
		}
	}
	return out
}

// ---- view ----

func (m Model) View() string {
	m.width, m.height = m.size()
	if m.mode == "login" {
		return m.renderLoginView()
	}
	d := m.dims()

	middle := lipgloss.JoinHorizontal(lipgloss.Top, m.renderSidebar(d), m.renderDivider(d), m.renderChatPane(d))
	switch {
	case m.help:
		middle = overlay(middle, m.renderHelp(d), d.width, d.middleH)
	case m.finder.open:
		middle = overlay(middle, m.renderFinder(d), d.width, d.middleH)
	case m.picker.open:
		middle = overlay(middle, m.renderPicker(), d.width, d.middleH)
	}

	frame := lipgloss.JoinVertical(lipgloss.Left, m.renderTopBar(d), middle, m.renderFooter(d))
	return lipgloss.NewStyle().MaxWidth(d.width).MaxHeight(d.height).Render(frame)
}

// overlay draws box centred over base (width × height cells), keeping base
// visible around it. The box is filled so nothing shows through it.
func overlay(base, box string, width, height int) string {
	baseLines := strings.Split(base, "\n")
	for len(baseLines) < height {
		baseLines = append(baseLines, "")
	}
	boxLines := strings.Split(box, "\n")
	boxW := 0
	for _, l := range boxLines {
		boxW = max(boxW, ansi.StringWidth(l))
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
		pad := boxW - ansi.StringWidth(l)
		l = ansi.Truncate(l, boxW, "") + spaces(pad, "")
		before := ansi.Truncate(bl, left, "")
		before += strings.Repeat(" ", max(0, left-ansi.StringWidth(before)))
		baseLines[row] = before + l + ansi.TruncateLeft(bl, left+boxW, "")
	}
	return strings.Join(baseLines, "\n")
}

func (m Model) renderTopBar(d layoutDims) string {
	bg := theme.Surface
	left := st.brand.Render("WaTUI") + spaces(2, bg)
	switch {
	case m.connected:
		left += on(st.ok, bg).Render("●") + on(st.text, bg).Render(" Connected")
	case m.live:
		left += on(st.warn, bg).Render("●") + on(st.text, bg).Render(" Reconnecting…")
	default:
		left += on(st.warn, bg).Render("●") + on(st.muted, bg).Render(" Offline")
	}

	unread := 0
	for _, c := range m.sidebar.contacts {
		unread += c.Unread
	}
	right := ""
	if unread > 0 {
		right = on(st.unread, bg).Render(fmt.Sprintf("%d unread", unread)) + on(st.subtle, bg).Render("  │  ")
	}
	right += on(st.muted, bg).Render(appVersion) + spaces(1, bg)
	return joinLR(left, right, d.width, bg)
}

type keyHint struct{ key, label string }

func (m Model) keyHints() []keyHint {
	switch {
	case m.help:
		return []keyHint{{"esc", "close"}}
	case m.finder.open:
		return []keyHint{{"↑/↓", "move"}, {"enter", "open"}, {"esc", "close"}}
	case m.picker.open:
		return []keyHint{{"↑/↓", "preview"}, {"enter", "apply"}, {"esc", "cancel"}}
	case m.mode == "input":
		return []keyHint{{"enter", "send"}, {"esc", "back"}, {"↑/↓", "reply to"}, {"ctrl+k", "search"}, {"ctrl+o", "open file"}}
	// Hints that don't fit are dropped from the end, so "? help" comes early
	case m.activeChat != "":
		return []keyHint{{"tab", "write"}, {"↑/↓", "chats"}, {"space/b", "scroll"}, {"?", "help"},
			{"K/J", "reply to"}, {"d", "download"}, {"/", "search"}, {"t", "theme"}, {"q", "quit"}}
	default:
		return []keyHint{{"↑/↓", "move"}, {"enter", "open"}, {"/", "search"}, {"t", "theme"}, {"?", "help"},
			{"1/2/3", "filter"}, {"u", "unread"}, {"o", "sort"}, {"q", "quit"}}
	}
}

func (m Model) renderFooter(d layoutDims) string {
	left := ""
	if m.flash != "" {
		style := st.accent
		if strings.HasPrefix(m.flash, "✗") {
			style = st.err
		}
		left = " " + style.Render(SanitizeLine(m.flash))
	}
	avail := d.width - ansi.StringWidth(left) - 3
	sep := st.subtle.Render(" · ")
	var parts []string
	used := 0
	for _, h := range m.keyHints() {
		part := st.key.Render(h.key) + " " + st.keyLabel.Render(h.label)
		w := ansi.StringWidth(part) + 3
		if used+w > avail {
			break
		}
		parts = append(parts, part)
		used += w
	}
	hints := strings.Join(parts, sep)
	if left == "" {
		return " " + hints
	}
	return joinLR(left, hints+" ", d.width, "")
}

func (m Model) renderDivider(d layoutDims) string {
	return st.divider.Render(strings.TrimSuffix(strings.Repeat("│\n", d.middleH), "\n"))
}

// ---- chat list ----

func (m Model) renderSidebar(d layoutDims) string {
	w := d.sidebarW
	visible := m.visibleChats()
	start, end, page, totalPages := PageBounds(len(visible), m.sidebar.currentPage, m.sidebar.pageSize)

	state := st.muted.Render(m.listOpts.Sort.String())
	if m.listOpts.UnreadOnly {
		state = st.unread.Render("Unread") + st.subtle.Render(" · ") + state
	}
	lines := []string{
		joinLR(" "+st.bold.Render("Chats")+" "+st.muted.Render(fmt.Sprint(len(visible))), state+" ", w, ""),
		m.renderTabs(w),
		"",
	}

	if len(visible) == 0 {
		lines = append(lines, "",
			lipgloss.PlaceHorizontal(w, lipgloss.Center, st.muted.Render("No chats match")),
			lipgloss.PlaceHorizontal(w, lipgloss.Center, st.muted.Render("1/2/3 filter · u unread")))
	}
	for i := start; i < end; i++ {
		lines = append(lines, m.renderChatRow(visible[i], w, i == m.sidebar.selectedIdx)...)
	}

	bodyH := d.middleH - sidebarFootH
	for len(lines) < bodyH {
		lines = append(lines, "")
	}
	lines = lines[:bodyH]

	footer := ""
	if totalPages > 1 {
		footer = joinLR(" "+st.muted.Render(fmt.Sprintf("%d–%d of %d", start+1, end, len(visible))),
			st.muted.Render(fmt.Sprintf("page %d/%d · n/p", page+1, totalPages))+" ", w, "")
	}
	lines = append(lines, footer)
	return lipgloss.NewStyle().Width(w).MaxWidth(w).Render(strings.Join(lines, "\n"))
}

func (m Model) renderTabs(w int) string {
	tabs := []struct {
		filter ChatFilter
		label  string
	}{{FilterAll, "All"}, {FilterDirect, "Direct"}, {FilterGroups, "Groups"}}
	var b strings.Builder
	b.WriteString(" ")
	for i, t := range tabs {
		if i > 0 {
			b.WriteString("  ")
		}
		if m.listOpts.Filter == t.filter {
			b.WriteString(st.tabOn.Render("● " + t.label))
		} else {
			b.WriteString(st.tabOff.Render(t.label))
		}
	}
	return fit(b.String(), w)
}

// renderChatRow draws one chat as two lines: avatar, name and time; then the
// last message and the unread count. The cursor row is filled.
func (m Model) renderChatRow(c types.Contact, w int, selected bool) []string {
	bg := ""
	bar := " "
	if selected {
		bg = theme.Surface
		bar = on(st.accent, bg).Render("▌")
	}
	name := displayName(c)
	chip := avatar(c.JID, name)
	contentW := w - avatarW - 4 // bar, gap, avatar, gap, right margin

	nameStyle, timeStyle := on(st.text, bg), on(st.muted, bg)
	if c.Unread > 0 {
		nameStyle, timeStyle = on(st.bold, bg), on(st.unread, bg)
	}
	if c.JID == m.activeChat {
		nameStyle = on(st.accent.Bold(true), bg)
	}
	when := listTime(c.LastMessageTime)
	nameText := fit(name, max(1, contentW-ansi.StringWidth(when)-1))
	line1 := nameStyle.Render(nameText) +
		spaces(contentW-ansi.StringWidth(nameText)-ansi.StringWidth(when), bg) + timeStyle.Render(when)

	pill := ""
	if c.Unread > 0 {
		n := fmt.Sprint(c.Unread)
		if c.Unread > 99 {
			n = "99+"
		}
		pill = st.pill.Render(n)
	}
	preview := previewText(c.LastMsg)
	if c.IsGroup && preview == "" {
		preview = "Group"
	}
	previewText := fit(preview, max(1, contentW-ansi.StringWidth(pill)-1))
	line2 := on(st.muted, bg).Render(previewText) +
		spaces(contentW-ansi.StringWidth(previewText)-ansi.StringWidth(pill), bg) + pill

	return []string{
		bar + spaces(1, bg) + chip + spaces(1, bg) + line1 + spaces(1, bg),
		bar + spaces(avatarW+2, bg) + line2 + spaces(1, bg),
	}
}

// ---- open chat ----

func (m Model) renderChatPane(d layoutDims) string {
	w := d.chatW
	box := lipgloss.NewStyle().Width(w).MaxWidth(w).Height(d.middleH).MaxHeight(d.middleH)
	if m.activeChat == "" {
		return box.Render(lipgloss.Place(w, d.middleH, lipgloss.Center, lipgloss.Center, m.renderWelcome()))
	}
	vp := m.chatPane
	vp.Width, vp.Height = w, d.viewportH
	parts := append(m.renderChatHeader(w, !vp.AtBottom()), vp.View())
	parts = append(parts, m.renderComposer(w)...)
	return box.Render(strings.Join(parts, "\n"))
}

func (m Model) renderChatHeader(w int, scrolledUp bool) []string {
	name, sub := FormatPeerLabel(m.activeChat), ""
	if c, ok := m.contacts[m.activeChat]; ok {
		name = displayName(c)
		switch {
		case c.IsGroup:
			sub = "Group chat"
		case strings.TrimSpace(c.Name) == "":
			sub = "Not in your contacts"
		default:
			sub = FormatPeerLabel(c.JID)
		}
	}
	chip := avatar(m.activeChat, name)
	right := ""
	if scrolledUp {
		right = st.accent.Render("↓ newer messages") + " "
	}
	return []string{
		joinLR(" "+chip+" "+st.bold.Render(name), right, w, ""),
		fit(strings.Repeat(" ", avatarW+2)+st.muted.Render(sub), w),
		rule(w),
	}
}

func (m Model) renderComposer(w int) []string {
	lines := []string{rule(w)}
	if quoted, ok := m.replyTarget(); ok {
		who := "yourself"
		if !quoted.IsOwn {
			who = m.senderLabel(quoted)
		}
		left := " " + st.accent.Render("▎") + st.muted.Render(" Replying to ") + st.bold.Render(who) +
			st.muted.Render("  "+SanitizeLine(MessageBody(quoted)))
		lines = append(lines, joinLR(left, st.key.Render("esc")+st.keyLabel.Render(" cancel")+" ", w, ""))
	}
	if m.mode == "input" {
		in := m.input
		in.Prompt = "› "
		in.PromptStyle = st.accent
		in.TextStyle = st.text
		in.PlaceholderStyle = st.muted
		in.Cursor.Style = st.accent
		lines = append(lines, ansi.Truncate(" "+in.View(), w, ""))
	} else {
		hint := st.muted.Render("Press ") + st.key.Render("tab") + st.muted.Render(" to write a message")
		if draft := m.drafts[m.activeChat]; draft != "" {
			hint = st.muted.Render("Draft: ") + st.text.Render(SanitizeLine(draft)) + st.muted.Render("  (tab to continue)")
		}
		lines = append(lines, fit(" "+hint, w))
	}
	return lines
}

func (m Model) renderWelcome() string {
	title := lipgloss.JoinVertical(lipgloss.Center,
		st.brand.Render("WaTUI"),
		"",
		st.bold.Render("WhatsApp in your terminal"),
		st.muted.Render("Pick a chat on the left to start"),
	)
	var keys []string
	for _, k := range []keyHint{
		{"↑ / ↓", "move between chats"}, {"enter", "open a chat"}, {"/", "search everything"},
		{"t", "change the theme"}, {"?", "all shortcuts"},
	} {
		keys = append(keys, st.key.Render(fmt.Sprintf("%-8s", k.key))+st.muted.Render(k.label))
	}
	return lipgloss.JoinVertical(lipgloss.Center, title, "", lipgloss.JoinVertical(lipgloss.Left, keys...))
}

// ---- overlays ----

func finderWidth(total int) int {
	return max(30, min(76, total-6))
}

func (m Model) renderFinder(d layoutDims) string {
	outer := finderWidth(d.width)
	inner := outer - 6 // border 2 + padding 4

	in := m.finder.input
	in.Prompt = "› "
	in.PromptStyle = st.accent
	in.TextStyle = st.text
	in.PlaceholderStyle = st.muted
	in.Cursor.Style = st.accent

	lines := []string{
		joinLR(st.bold.Render("Search"), st.muted.Render(fmt.Sprintf("%d results", len(m.finder.results))), inner, ""),
		"",
		ansi.Truncate(in.View(), inner, ""),
		rule(inner),
	}

	maxRows := max(3, min(14, d.middleH-12))
	start := 0
	if m.finder.selected >= maxRows {
		start = m.finder.selected - maxRows + 1
	}
	if len(m.finder.results) == 0 {
		lines = append(lines, st.muted.Render("No matches"))
	}
	for i := start; i < len(m.finder.results) && i < start+maxRows; i++ {
		it := m.finder.results[i]
		bg, bar := "", " "
		if i == m.finder.selected {
			bg = theme.Surface
			bar = on(st.accent, bg).Render("▌")
		}
		tag := "CHAT"
		if it.kind == finderMessage {
			tag = "MSG "
		}
		detail := on(st.muted, bg).Render(SanitizeLine(it.detail))
		left := bar + spaces(1, bg) + on(st.muted, bg).Render(tag) + spaces(2, bg) +
			on(st.text, bg).Render(SanitizeLine(it.label))
		lines = append(lines, joinLR(left, detail+spaces(1, bg), inner, bg))
	}
	lines = append(lines, "", st.muted.Render("Chats, plus messages in the open chat"))
	return st.modal.Width(outer - 2).Render(strings.Join(lines, "\n"))
}

func (m Model) renderPicker() string {
	inner := 44
	lines := []string{joinLR(st.bold.Render("Theme"), st.muted.Render("live preview · enter saves"), inner, ""), ""}
	for i, p := range Palettes {
		bg, bar := "", " "
		if i == m.picker.selected {
			bg = theme.Surface
			bar = on(st.accent, bg).Render("▌")
		}
		var swatch string
		for _, c := range []string{p.Accent, p.SelfBg, p.PeerBg, p.Unread} {
			swatch += lipgloss.NewStyle().Background(col(c)).Render("  ") + spaces(1, bg)
		}
		label := on(st.text, bg).Render(p.Label)
		if p.ID == m.themeID {
			label += on(st.muted, bg).Render("  current")
		}
		lines = append(lines, joinLR(bar+spaces(1, bg)+label, swatch, inner, bg))
	}
	return st.modal.Width(inner + 4).Render(strings.Join(lines, "\n"))
}

// helpSections lists only keys that every keyboard has (Chromebook, Mac,
// Windows, compact 75% and 65% boards); helpExtras names the optional ones.
var helpSections = []struct {
	title string
	keys  []keyHint
}{
	{"Chats", []keyHint{{"↑ ↓  k j", "previous / next chat"}, {"n / p", "next / previous page"},
		{"1 2 3", "all, direct, groups"}, {"u", "unread only"}, {"o", "sort order"}, {"r", "reload"}}},
	{"Conversation", []keyHint{{"tab  enter", "write a message"}, {"space / b", "page down / up"},
		{"ctrl+d / u", "half page down / up"}, {"g / G", "oldest / newest"},
		{"K / J", "choose what to reply to"}, {"d", "download media"}, {"ctrl+o", "open the download"}}},
	{"General", []keyHint{{"/", "search"}, {"t", "theme"}, {"?", "this help"}, {"q", "quit"},
		{"ctrl+c", "quit, anytime"}}},
	{"Writing", []keyHint{{"enter", "send"}, {"↑ / ↓", "choose what to reply to"},
		{"esc", "cancel the reply, then stop"}, {"ctrl+k", "search"}}},
}

const helpExtras = "f2, pgup/pgdn, home/end and ctrl+↑/↓ also work"

func (m Model) renderHelp(d layoutDims) string {
	section := func(i int) string {
		s := helpSections[i]
		keyW := 0
		for _, k := range s.keys {
			keyW = max(keyW, ansi.StringWidth(k.key))
		}
		rows := []string{st.accent.Bold(true).Render(s.title)}
		for _, k := range s.keys {
			pad := keyW + 3 - ansi.StringWidth(k.key)
			rows = append(rows, st.key.Render(k.key+strings.Repeat(" ", pad))+st.text.Render(k.label))
		}
		return strings.Join(rows, "\n")
	}
	render := func(body string) string {
		return st.modal.Render(st.bold.Render("Keyboard shortcuts") + "\n\n" + body + "\n\n" + st.muted.Render(helpExtras))
	}
	left := lipgloss.JoinVertical(lipgloss.Left, section(0), "", section(2))
	right := lipgloss.JoinVertical(lipgloss.Left, section(1), "", section(3))
	if box := render(lipgloss.JoinHorizontal(lipgloss.Top, left, "    ", right)); lipgloss.Width(box) <= d.width {
		return box
	}
	return render(lipgloss.JoinVertical(lipgloss.Left, section(0), "", section(1), "", section(3), "", section(2)))
}

// ---- login ----

func (m Model) renderLoginView() string {
	w, h := m.size()
	cardW := max(30, min(66, w-4))
	inner := cardW - 6

	rows := []string{st.brand.Render("WaTUI") + "  " + st.muted.Render("WhatsApp in your terminal"), ""}
	if m.qrCode != "" {
		var buf strings.Builder
		qrterminal.GenerateHalfBlock(m.qrCode, qrterminal.L, &buf)
		rows = append(rows,
			st.bold.Render("Link this device"), "",
			lipgloss.PlaceHorizontal(inner, lipgloss.Center, strings.TrimRight(buf.String(), "\n")), "",
			st.text.Render("Scan the QR code above with WhatsApp on your phone"),
			st.muted.Render("Settings › Linked devices › Link a device"))
	} else {
		status := "Waiting for the WhatsApp bridge…"
		if m.waClient != nil && m.waClient.HasExistingSession() {
			status = "Reconnecting with your saved session…"
		}
		url := m.bridgeURL
		if url == "" {
			url = "http://localhost:8080"
		}
		rows = append(rows,
			st.warn.Render("●")+" "+st.bold.Render(status),
			st.muted.Render("Bridge  ")+st.text.Render(url),
			"",
			st.muted.Render("Start the bridge in another terminal:"),
			"  "+st.accent.Render("cd whatsapp-bridge && go run ."),
			"",
			st.muted.Render("No WhatsApp account handy? Try the demo:"),
			"  "+st.accent.Render("make mock"),
		)
	}
	if m.authErr != "" {
		rows = append(rows, "", st.err.Render("✗ ")+lipgloss.NewStyle().Width(inner-2).Foreground(col(theme.Fg)).
			Render(SanitizeLine(m.authErr)))
	}
	card := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(col(theme.Subtle)).
		Padding(1, 2).Width(cardW - 2).Render(strings.Join(rows, "\n"))
	footer := st.key.Render("q") + st.keyLabel.Render(" quit")
	page := lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center, card, "", footer))
	return lipgloss.NewStyle().MaxWidth(w).MaxHeight(h).Render(page)
}
