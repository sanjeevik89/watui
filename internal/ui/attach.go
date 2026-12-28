package ui

// Attaching files (a).
//
// a opens the Attach box for the open chat. You type, paste or drop a file's
// path, with the folder's files listed below it (Tab completes, Enter chooses),
// then add a caption and press Enter. WaTUI streams the file to the bridge,
// which sends it as a photo, video, voice note, audio file or document; Tab
// sends a photo, video or audio file as a document instead. Until the bridge
// answers, the message shows as "uploading…".

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/sanjeevik89/watui/internal/config"
	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/sanjeevik89/watui/pkg/types"
)

const (
	// maxAttachBytes is WhatsApp's limit for documents, the largest files it takes.
	maxAttachBytes int64 = 2 << 30
	// largeVideoBytes is the lowest limit WhatsApp's help pages give for videos
	// in chats: bigger videos start as documents.
	largeVideoBytes int64 = 64 << 20
	// maxAttachEntries is how many of a folder's entries the box lists.
	maxAttachEntries = 200
)

type attachStage int

const (
	attachPick    attachStage = iota // choosing the file
	attachCaption                    // writing its caption
)

// attachEntry is one file or folder in the listed folder.
type attachEntry struct {
	name string
	dir  bool
	size int64
}

// attachFile is the file chosen to send.
type attachFile struct {
	path string
	name string
	size int64
	kind string // see attachKind
}

// attachState backs the Attach box (a).
type attachState struct {
	open       bool
	stage      attachStage
	chat       string // where the file goes
	path       textinput.Model
	caption    textinput.Model
	listedDir  string        // the folder allEntries were read from
	allEntries []attachEntry // that folder's entries
	entries    []attachEntry // the ones matching what is typed
	selected   int
	note       string // why the typed path can't be listed or chosen
	file       attachFile
	asDocument bool
}

// fileSentMsg is the bridge's answer about a file being sent.
type fileSentMsg struct {
	localID, jid, name string
	resp               whatsapp.SendFileResponse
	err                error
}

func newAttachState() attachState {
	path := textinput.New()
	path.Prompt = ""
	path.Placeholder = "Type, paste or drop a file's path"
	path.CharLimit = 4096
	caption := textinput.New()
	caption.Prompt = ""
	caption.Placeholder = "Add a caption (optional)"
	return attachState{path: path, caption: caption}
}

// attachKind is how the bridge sends a file of this name: "image", "video",
// "voice" (a voice note), "audio" (a file played in the chat) or "document".
// It follows planMedia in whatsapp-bridge/sendfile.go.
func attachKind(name string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) {
	case "jpg", "jpeg", "png", "gif", "webp":
		return "image"
	case "mp4":
		return "video"
	case "ogg", "opus":
		return "voice"
	case "mp3", "m4a", "aac":
		return "audio"
	}
	return "document"
}

// attachKindLabel names a kind for people.
func attachKindLabel(kind string) string {
	switch kind {
	case "image":
		return "photo"
	case "video":
		return "video"
	case "voice":
		return "voice note"
	case "audio":
		return "audio file"
	}
	return "document"
}

// mediaType is the media type the sent message has, as the bridge stores it.
func (f attachFile) mediaType(asDocument bool) string {
	switch {
	case asDocument:
		return "document"
	case f.kind == "image", f.kind == "video":
		return f.kind
	case f.kind == "voice", f.kind == "audio":
		return "audio"
	}
	return "document"
}

// fileSize is a byte count for people: 512 B, 340 KB, 2.1 MB, 2 GB.
func fileSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	s := strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/float64(div)), ".0")
	return s + " " + string("KMGTPE"[exp]) + "B"
}

// homeDir is your home folder, or "" when unknown.
func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

const sep = string(filepath.Separator)

// expandTyped turns a typed path into an absolute one, keeping a trailing
// separator: ~ is your home folder, and so is the start of a relative path.
func expandTyped(p string) string {
	switch {
	case p == "~":
		return homeDir() + sep
	case strings.HasPrefix(p, "~"+sep) || strings.HasPrefix(p, "~/"):
		return homeDir() + sep + p[2:]
	case filepath.IsAbs(p):
		return p
	}
	return homeDir() + sep + p
}

// lastSep is the index of the last path separator in p, or -1.
func lastSep(p string) int {
	return strings.LastIndexAny(p, "/"+sep)
}

// splitTyped is the folder a typed path lists and the start of a name in it.
func splitTyped(typed string) (dir, prefix string) {
	p := expandTyped(typed)
	i := lastSep(p)
	return p[:i+1], p[i+1:]
}

// typedDir is the folder part of what was typed, as typed ("~/Pictures/").
func typedDir(typed string) string {
	if typed == "~" {
		return "~/"
	}
	return typed[:lastSep(typed)+1]
}

// abbrevHome writes your home folder as ~.
func abbrevHome(p string) string {
	if h := homeDir(); h != "" && (p == h || strings.HasPrefix(p, h+sep)) {
		return "~" + p[len(h):]
	}
	return p
}

// cleanPastedPath is the path in pasted text, or text dropped on the terminal,
// which most terminals paste as the file's path: without quotes, backslash
// escapes or a file:// prefix.
func cleanPastedPath(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '\'' && s[len(s)-1] == '\'' || s[0] == '"' && s[len(s)-1] == '"') {
		return s[1 : len(s)-1]
	}
	if rest, ok := strings.CutPrefix(s, "file://"); ok {
		rest = strings.TrimPrefix(rest, "localhost")
		if p, err := url.PathUnescape(rest); err == nil {
			return p
		}
		return rest
	}
	if runtime.GOOS != "windows" && strings.Contains(s, `\`) {
		var b strings.Builder
		for i := 0; i < len(s); i++ {
			if s[i] == '\\' && i+1 < len(s) {
				i++
			}
			b.WriteByte(s[i])
		}
		return b.String()
	}
	return s
}

// readEntries lists a folder, folders first, or says why it can't.
func readEntries(dir string) ([]attachEntry, string) {
	list, err := os.ReadDir(dir)
	if err != nil {
		switch {
		case os.IsNotExist(err):
			return nil, "No folder " + abbrevHome(dir)
		case os.IsPermission(err):
			return nil, "Can't open " + abbrevHome(dir) + ": permission denied"
		}
		return nil, "Can't open " + abbrevHome(dir)
	}
	out := make([]attachEntry, 0, len(list))
	for _, e := range list {
		entry := attachEntry{name: e.Name(), dir: e.IsDir()}
		if info, err := os.Stat(filepath.Join(dir, e.Name())); err == nil { // follows links
			entry.dir, entry.size = info.IsDir(), info.Size()
		}
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].dir != out[j].dir {
			return out[i].dir
		}
		return strings.ToLower(out[i].name) < strings.ToLower(out[j].name)
	})
	return out, ""
}

// filterEntries are the entries whose names start with prefix, then those that
// contain it, ignoring case. Hidden ones show only for a prefix starting with ".".
func filterEntries(all []attachEntry, prefix string) []attachEntry {
	lower := strings.ToLower(prefix)
	showHidden := strings.HasPrefix(prefix, ".")
	var starts, contains []attachEntry
	for _, e := range all {
		if strings.HasPrefix(e.name, ".") && !showHidden {
			continue
		}
		name := strings.ToLower(e.name)
		switch {
		case strings.HasPrefix(name, lower):
			starts = append(starts, e)
		case strings.Contains(name, lower):
			contains = append(contains, e)
		}
	}
	out := append(starts, contains...)
	if len(out) > maxAttachEntries {
		out = out[:maxAttachEntries]
	}
	return out
}

// refresh lists the folder of the typed path, reading it again only when the
// folder changes.
func (a *attachState) refresh() {
	dir, prefix := splitTyped(a.path.Value())
	if dir != a.listedDir {
		a.listedDir = dir
		a.allEntries, a.note = readEntries(dir)
	}
	a.entries = filterEntries(a.allEntries, prefix)
	if a.selected >= len(a.entries) {
		a.selected = max(0, len(a.entries)-1)
	}
}

// current is the highlighted entry.
func (a *attachState) current() (attachEntry, bool) {
	if a.selected < 0 || a.selected >= len(a.entries) {
		return attachEntry{}, false
	}
	return a.entries[a.selected], true
}

// complete types the highlighted entry's name; a folder is then listed.
func (a *attachState) complete(e attachEntry) {
	value := typedDir(a.path.Value()) + e.name
	if e.dir {
		value += "/"
	}
	a.path.SetValue(value)
	a.path.CursorEnd()
	a.selected = 0
	a.refresh()
}

// openAttach opens the Attach box for the selected chat.
func (m Model) openAttach() (Model, tea.Cmd) {
	var cmd tea.Cmd
	if sel := m.selectedJID(); sel != "" && sel != m.activeChat {
		cmd = m.openChat(sel)
	}
	switch {
	case m.activeChat == "":
		m.flash = "Open a chat first, then press a to attach a file"
		return m, cmd
	case readOnlyNote(m.activeChat) != "":
		m.flash = readOnlyNote(m.activeChat)
		return m, cmd
	case !m.live:
		m.flash = "Sending files needs the bridge"
		return m, cmd
	}
	dir := m.attachDir
	if info, err := os.Stat(dir); dir == "" || err != nil || !info.IsDir() {
		dir = homeDir()
	}
	a := &m.attach
	a.open, a.stage, a.chat = true, attachPick, m.activeChat
	a.path.SetValue(abbrevHome(strings.TrimSuffix(dir, sep)) + "/")
	a.path.CursorEnd()
	a.path.Focus()
	a.caption.Blur()
	a.listedDir, a.note, a.selected = "", "", 0
	a.refresh()
	m.input.Blur()
	return m, cmd
}

func (m *Model) closeAttach() {
	m.attach.open = false
	m.attach.path.Blur()
	m.attach.caption.Blur()
	if m.mode == "input" {
		m.input.Focus()
	}
}

func (m Model) handleAttachKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	a := &m.attach
	if a.stage == attachCaption {
		return m.handleCaptionKey(msg)
	}
	switch msg.String() {
	case "esc":
		m.closeAttach()
		return m, nil
	case "up", "ctrl+p":
		if a.selected > 0 {
			a.selected--
		}
		return m, nil
	case "down", "ctrl+n":
		if a.selected < len(a.entries)-1 {
			a.selected++
		}
		return m, nil
	case "tab":
		if e, ok := a.current(); ok {
			a.complete(e)
		}
		return m, nil
	case "enter":
		m.chooseAttach()
		return m, nil
	}
	var cmd tea.Cmd
	if msg.Paste {
		// A pasted or dropped path replaces what was typed
		a.path.SetValue(cleanPastedPath(string(msg.Runes)))
		a.path.CursorEnd()
	} else {
		a.path, cmd = a.path.Update(msg)
	}
	a.note, a.selected = "", 0
	a.refresh()
	return m, cmd
}

// chooseAttach acts on Enter: the typed path if it is a file, else the
// highlighted entry (a folder opens, a file is chosen).
func (m *Model) chooseAttach() {
	a := &m.attach
	typed := strings.TrimSpace(a.path.Value())
	if typed != "" {
		full := expandTyped(typed)
		if info, err := os.Stat(full); err == nil {
			if !info.IsDir() {
				m.pickFile(filepath.Clean(full), info)
				return
			}
			if !strings.HasSuffix(typed, "/") && !strings.HasSuffix(typed, sep) {
				a.path.SetValue(typed + "/")
				a.path.CursorEnd()
				a.selected = 0
				a.refresh()
				return
			}
		}
	}
	e, ok := a.current()
	if !ok {
		if typed != "" {
			a.note = "No file " + abbrevHome(filepath.Clean(expandTyped(typed)))
		}
		return
	}
	if e.dir {
		a.complete(e)
		return
	}
	path := filepath.Join(a.listedDir, e.name)
	info, err := os.Stat(path)
	if err != nil {
		a.note = "Can't open " + e.name
		return
	}
	m.pickFile(path, info)
}

// pickFile moves on to the caption, unless the file can't be sent.
func (m *Model) pickFile(path string, info os.FileInfo) {
	a := &m.attach
	name := filepath.Base(path)
	switch {
	case !info.Mode().IsRegular():
		a.note = name + " isn't a file"
		return
	case info.Size() == 0:
		a.note = name + " is empty"
		return
	case info.Size() > maxAttachBytes:
		a.note = name + " is larger than WhatsApp's 2 GB limit"
		return
	}
	a.file = attachFile{path: path, name: name, size: info.Size(), kind: attachKind(name)}
	a.asDocument = a.file.kind == "video" && a.file.size > largeVideoBytes
	a.stage = attachCaption
	a.note = ""
	a.path.Blur()
	a.caption.SetValue("")
	a.caption.Focus()
	m.saveAttachDir(filepath.Dir(path))
}

// saveAttachDir remembers the folder for the next time.
func (m *Model) saveAttachDir(dir string) {
	m.attachDir = dir
	if m.settingsPath != "" {
		_ = config.SaveSettings(m.settingsPath, config.Settings{AttachDir: dir})
	}
}

func (m Model) handleCaptionKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	a := &m.attach
	switch msg.String() {
	case "esc":
		a.stage = attachPick
		a.caption.Blur()
		a.path.Focus()
		return m, nil
	case "tab":
		if a.file.kind != "document" {
			a.asDocument = !a.asDocument
		}
		return m, nil
	case "enter":
		return m.sendAttached()
	}
	var cmd tea.Cmd
	a.caption, cmd = a.caption.Update(msg)
	return m, cmd
}

// quoteOf is what a reply to the message id in chat shows of it.
func (m Model) quoteOf(chat, id string) (text, from string, own bool) {
	if idx := indexOfMessage(m.messages[chat], id); idx >= 0 {
		picked := m.messages[chat][idx]
		text, own = MessageBody(picked), picked.IsOwn
		if !picked.IsOwn {
			from = m.senderLabel(picked)
		}
	}
	return text, from, own
}

// sendAttached sends the chosen file, showing it as "uploading…" until the
// bridge answers. A picked message (K/J, or → then ↑↓) makes it a reply.
func (m Model) sendAttached() (Model, tea.Cmd) {
	a := m.attach
	chat, file, asDocument := a.chat, a.file, a.asDocument
	caption := strings.TrimSpace(a.caption.Value())
	replyToID := ""
	if chat == m.activeChat && indexOfMessage(m.messages[chat], m.replyToID) >= 0 {
		replyToID = m.replyToID
	}
	quoted, quotedFrom, quotedOwn := m.quoteOf(chat, replyToID)

	id := fmt.Sprintf("upload_%d", time.Now().UnixNano())
	msg := types.Message{
		ID: id, From: m.clientID, Text: caption, Timestamp: time.Now(), Read: true, IsOwn: true, ChatJID: chat,
		MediaType: file.mediaType(asDocument), Filename: file.name,
		QuotedText: quoted, QuotedFrom: quotedFrom, QuotedOwn: quotedOwn,
		Uploading: true,
	}
	m.messages[chat] = append(m.messages[chat], msg)
	m.uploads[id] = msg
	if replyToID != "" {
		m.replyToID = ""
	}
	m.followBottom = true
	m.closeAttach()
	m.flash = "⬆ Sending " + file.name + " (" + fileSize(file.size) + ")..."

	client := m.waClient
	opts := whatsapp.SendFileOptions{Caption: caption, ReplyToID: replyToID, AsDocument: asDocument}
	return m, func() tea.Msg {
		resp, err := client.SendLocalFile(chat, file.path, opts)
		return fileSentMsg{localID: id, jid: chat, name: file.name, resp: resp, err: err}
	}
}

// fileSent marks a sent file as sent, or says why it wasn't.
func (m Model) fileSent(msg fileSentMsg) (Model, tea.Cmd) {
	delete(m.uploads, msg.localID)
	msgs := m.messages[msg.jid]
	idx := indexOfMessage(msgs, msg.localID)
	if msg.err != nil {
		if idx >= 0 {
			msgs[idx].Uploading = false
			msgs[idx].SendError = msg.err.Error()
		}
		m.flash = "✗ Could not send " + msg.name + ": " + msg.err.Error()
		return m, nil
	}
	if idx >= 0 {
		msgs[idx].Uploading, msgs[idx].Delivered = false, true
		if msg.resp.ID != "" {
			msgs[idx].ID = msg.resp.ID
		}
		if msg.resp.Timestamp > 0 {
			msgs[idx].Timestamp = time.Unix(msg.resp.Timestamp, 0)
		}
	}
	m.flash = "✓ Sent " + msg.name
	if m.live && SameChat(msg.jid, m.activeChat) {
		return m, m.loadMessagesCmd(msg.jid)
	}
	return m, nil
}

// withUploads adds the files still being sent to chat to its freshly loaded
// messages: the bridge stores a file only once it has sent it.
func (m Model) withUploads(chat string, msgs []types.Message) []types.Message {
	var pending []types.Message
	for _, u := range m.uploads {
		if SameChat(u.ChatJID, chat) && indexOfMessage(msgs, u.ID) < 0 {
			pending = append(pending, u)
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].Timestamp.Before(pending[j].Timestamp) })
	return append(msgs, pending...)
}

// ---- view ----

func (m Model) renderAttach(d layoutDims) string {
	w, h := finderSize(d)
	contentW := w - 4
	a := m.attach
	rule := " " + st.dim.Render(strings.Repeat("─", contentW))

	if a.stage == attachCaption {
		f := a.file
		kind := f.kind
		if a.asDocument {
			kind = "document"
		}
		body := []string{
			" " + fit(st.accent.Render("["+attachKindLabel(kind)+"] ")+st.text.Render(SanitizeLine(f.name))+
				st.dim.Render(" · "+fileSize(f.size)), contentW),
		}
		to := "to " + SanitizeLine(m.chatName(a.chat))
		if quoted, ok := m.replyTarget(); ok && a.chat == m.activeChat {
			to += " · ↪ " + SanitizeLine(m.senderLabel(quoted)) + ": " + snippet(MessageBody(quoted), 40)
		}
		body = append(body, " "+st.dim.Render(fit(to, contentW)), rule)
		in := a.caption
		in.TextStyle, in.PlaceholderStyle, in.Cursor.Style = st.text, st.dim, st.accent
		body = append(body, " "+st.accent.Render("Caption > ")+cutCells(in.View(), contentW-10, ""), "")
		var how string
		switch {
		case f.kind == "document":
			how = "Sends as a document"
		case a.asDocument:
			how = "Sends as a document, uncompressed · Tab: send as a " + attachKindLabel(f.kind)
			if f.kind == "video" && f.size > largeVideoBytes {
				how = "Videos over 64 MB go as documents · Tab: send as a video"
			}
		default:
			how = "Sends as a " + attachKindLabel(f.kind) + " · Tab: send as a document"
		}
		for _, l := range textLines(how, st.dim, contentW) {
			body = append(body, " "+l)
		}
		for len(body) < h-3 {
			body = append(body, "")
		}
		body = append(body[:h-3], " "+st.dim.Render(fit("Enter: send  ·  Esc: back", contentW)))
		return boxStyled(st.accent.Bold(true).Render(" Send file "), st.accent, w, h, body)
	}

	in := a.path
	in.TextStyle, in.PlaceholderStyle, in.Cursor.Style = st.text, st.dim, st.accent
	body := []string{" " + st.accent.Render("> ") + cutCells(in.View(), contentW-2, ""), rule}

	rows := max(1, h-5)
	start := 0
	if a.selected >= rows {
		start = a.selected - rows + 1
	}
	var lines []string
	for i := start; i < len(a.entries) && i < start+rows; i++ {
		lines = append(lines, m.attachEntryLine(a.entries[i], i == a.selected, contentW))
	}
	if len(lines) == 0 {
		msg := "No files here."
		if _, prefix := splitTyped(a.path.Value()); prefix != "" {
			msg = "No matches. Enter sends a file at the typed path."
		}
		if a.note != "" && len(a.allEntries) == 0 {
			msg = ""
		}
		for _, l := range textLines(msg, st.dim, contentW-2) {
			lines = append(lines, "  "+l)
		}
	}
	for _, l := range lines {
		body = append(body, " "+l)
	}
	for len(body) < rows+2 {
		body = append(body, "")
	}
	body = body[:rows+2]
	if a.note != "" {
		body = append(body, " "+st.err.Render(fit(a.note, contentW)))
	} else {
		meta := fmt.Sprintf("%d items", len(a.entries))
		if len(a.entries) == 1 {
			meta = "1 item"
		}
		body = append(body, " "+st.dim.Render(fit(meta+"  ·  Enter: choose  ·  Tab: complete  ·  Esc: close", contentW)))
	}
	return boxStyled(st.accent.Bold(true).Render(" Attach "), st.accent, w, h, body)
}

// attachEntryLine is one listed file ("beach.jpg  2.1 MB") or folder ("Photos/").
func (m Model) attachEntryLine(e attachEntry, selected bool, width int) string {
	name := SanitizeLine(e.name)
	size := ""
	if e.dir {
		name += "/"
	} else {
		size = fileSize(e.size)
	}
	style := st.text
	if e.dir {
		style = st.accent
	}
	if selected {
		style = st.selected
	}
	nameW := width - 2 - cellWidth(size) - 2
	segs := []seg{{"  ", st.text}, {fit(name, max(1, nameW)), style}}
	if selected {
		segs = append(segs[:1], underlined(segs[1:])...)
	}
	return joinLR(renderSegs(segs), st.dim.Render(size), width)
}
