// Package mockbridge is an in-memory stand-in for the WhatsApp bridge REST API.
// It serves realistic seeded chats so WaTUI can be run and tested without a
// WhatsApp account: `go run ./cmd/mock-bridge`, or httptest in Go tests.
//
// It encodes responses with the client's own JSON types, so it always speaks
// exactly what internal/whatsapp decodes.
package mockbridge

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/sanjeevik89/watui/internal/whatsapp"
)

// Options configure a Server.
type Options struct {
	// Now is the clock used for seeded and new messages, and for when a timed
	// mute ends (default time.Now).
	Now func() time.Time
	// MediaDir receives files served by /api/download (default: a new temp dir).
	MediaDir string
	// AutoReply makes the other side of a direct chat answer your messages.
	AutoReply bool
	// ReplyDelay is how long an auto-reply takes (default 1.5s).
	ReplyDelay time.Duration
	// Empty starts with no chats instead of the seeded demo data.
	Empty bool
	// NoGroupMembers answers /api/group-members with a 404, like a watbridge
	// from before mention suggestions.
	NoGroupMembers bool
}

// Chat is one conversation held by the mock.
type Chat struct {
	JID         string
	Name        string
	IsGroup     bool
	IsCommunity bool
	IsArchived  bool
	Unread      int
	// Members are the sender numbers that talk in a group (for chatter).
	Members []string
	// MutedUntil mutes the chat as if on your phone: Unix seconds, -1 for
	// "always", 0 for not muted.
	MutedUntil int64
	// IsBusiness makes a direct chat a WhatsApp Business account.
	IsBusiness bool
}

// muted reports whether the chat is muted at now.
func (c *Chat) muted(now time.Time) bool {
	return c.MutedUntil < 0 || c.MutedUntil > now.Unix()
}

// Message is one stored message.
type Message struct {
	ID         string
	ChatJID    string
	From       string // sender number (no @s.whatsapp.net), "me" for own messages
	Text       string
	Time       time.Time
	FromMe     bool
	MediaType  string
	Filename   string
	QuotedText string
	// QuotedFrom is the number of the quoted message's author, QuotedFromMe is
	// set when it is yours. The author is named when the message is added.
	QuotedFrom   string
	QuotedFromMe bool
	MentionedMe  bool
	ViewOnce     bool

	ForwardingScore int
	ForwardedFrom   string
	quotedName      string
	seq             int64 // position in the update feed
}

// SendRecord is a message WaTUI asked the bridge to send.
type SendRecord struct {
	Recipient string
	Message   string
	ReplyToID string
	// Mentions are the mentions WaTUI sent; Mentioned the JIDs that counted, and
	// Wire the text as WhatsApp gets it, with "@<number>" for each of them.
	Mentions   []whatsapp.MentionRef
	MentionAll bool
	Mentioned  []string
	Wire       string
}

// Server is the mock bridge. All methods are safe for concurrent use.
type Server struct {
	opts Options

	mu          sync.Mutex
	chats       map[string]*Chat
	msgs        map[string][]*Message
	seq         int64
	nextID      int
	reads       []string
	sends       []SendRecord
	files       []SendFileRecord
	forwards    []ForwardRecord
	failForward map[string]bool
	rng         *rand.Rand
}

// New returns a mock bridge, seeded with demo chats unless opts.Empty is set.
func New(opts Options) *Server {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.ReplyDelay == 0 {
		opts.ReplyDelay = 1500 * time.Millisecond
	}
	if opts.MediaDir == "" {
		dir, err := os.MkdirTemp("", "watui-mock-media-")
		if err == nil {
			opts.MediaDir = dir
		}
	}
	s := &Server{
		opts:  opts,
		chats: map[string]*Chat{},
		msgs:  map[string][]*Message{},
		rng:   rand.New(rand.NewSource(42)),
	}
	if !opts.Empty {
		seed(s, opts.Now())
	}
	return s
}

// MediaDir is where downloaded media files are written.
func (s *Server) MediaDir() string { return s.opts.MediaDir }

// AddChat registers a chat (replacing one with the same JID).
func (s *Server) AddChat(c Chat) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cc := c
	s.chats[c.JID] = &cc
}

// SetMute mutes or unmutes a chat, as if on your phone: until is Unix seconds,
// -1 for "always", 0 to unmute. Like the real bridge, the change shows in the
// next /api/chats and /api/updates without any message being sent.
func (s *Server) SetMute(chatJID string, until int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.chats[chatJID]; ok {
		c.MutedUntil = until
	}
}

// add stores a message and returns it. Caller holds s.mu.
func (s *Server) add(m Message) *Message {
	s.nextID++
	s.seq++
	if m.ID == "" {
		m.ID = fmt.Sprintf("MOCK%05d", s.nextID)
	}
	if m.FromMe {
		m.From = "me"
	}
	if m.QuotedText != "" && m.QuotedFrom != "" && !m.QuotedFromMe {
		// Like the real bridge: the contact's name, else the number
		m.quotedName = "+" + m.QuotedFrom
		if c, ok := s.chats[m.QuotedFrom+"@s.whatsapp.net"]; ok && c.Name != "" {
			m.quotedName = c.Name
		}
	}
	m.seq = s.seq
	mm := &m
	s.msgs[m.ChatJID] = append(s.msgs[m.ChatJID], mm)
	return mm
}

// Inject delivers an incoming message, as if someone wrote it on WhatsApp: it
// shows up in the update feed and bumps the chat's unread count.
func (s *Server) Inject(chatJID, from, text string) Message {
	return s.InjectMessage(Message{ChatJID: chatJID, From: from, Text: text})
}

// InjectMessage is Inject with full control over the message (media, quotes).
func (s *Server) InjectMessage(m Message) Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m.Time.IsZero() {
		m.Time = s.opts.Now()
	}
	if c, ok := s.chats[m.ChatJID]; ok && !m.FromMe {
		c.Unread++
	}
	return *s.add(m)
}

// Reads lists the chats WaTUI marked as read, in order.
func (s *Server) Reads() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.reads...)
}

// Sends lists the messages WaTUI sent, in order.
func (s *Server) Sends() []SendRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SendRecord(nil), s.sends...)
}

// Unread returns a chat's unread count.
func (s *Server) Unread(chatJID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.chats[chatJID]; ok {
		return c.Unread
	}
	return 0
}

// Chatter injects a random message into a random chat every interval until
// stop is closed. It makes the demo feel alive.
func (s *Server) Chatter(interval time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.mu.Lock()
			jids := make([]string, 0, len(s.chats))
			for jid, c := range s.chats {
				// Chatter is people talking: not updates, and not businesses
				if jid != statusBroadcast && jid != channelTips && !c.IsBusiness {
					jids = append(jids, jid)
				}
			}
			sort.Strings(jids)
			if len(jids) == 0 {
				s.mu.Unlock()
				continue
			}
			c := s.chats[jids[s.rng.Intn(len(jids))]]
			from := numberOf(c.JID)
			if c.IsGroup && len(c.Members) > 0 {
				from = c.Members[s.rng.Intn(len(c.Members))]
			}
			text := chatterLines[s.rng.Intn(len(chatterLines))]
			s.mu.Unlock()
			s.Inject(c.JID, from, text)
		}
	}
}

// Handler serves the bridge API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			writeJSON(w, http.StatusNotFound, map[string]any{"success": false, "message": "not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "watui mock bridge"})
	})
	mux.HandleFunc("/api/chats", s.handleChats)
	mux.HandleFunc("/api/messages", s.handleMessages)
	mux.HandleFunc("/api/mentions", s.handleMentions)
	mux.HandleFunc("/api/updates", s.handleUpdates)
	mux.HandleFunc("/api/send", s.handleSend)
	mux.HandleFunc("/api/send-file", s.handleSendFile)
	mux.HandleFunc("/api/forward", s.handleForward)
	mux.HandleFunc("/api/group-members", s.handleGroupMembers)
	mux.HandleFunc("/mock/sends", s.handleSends)
	mux.HandleFunc("/api/read", s.handleRead)
	mux.HandleFunc("/api/download", s.handleDownload)
	return mux
}

func (s *Server) handleChats(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]whatsapp.ChatInfo, 0, len(s.chats))
	now := s.opts.Now()
	for _, c := range s.chats {
		muted := c.muted(now)
		info := whatsapp.ChatInfo{JID: c.JID, Name: c.Name, IsGroup: c.IsGroup, Unread: c.Unread, Muted: &muted,
			IsBusiness: c.IsBusiness, IsCommunity: c.IsCommunity, IsArchived: c.IsArchived}
		if muted {
			info.MutedUntil = c.MutedUntil
		}
		if ms := s.msgs[c.JID]; len(ms) > 0 {
			last := ms[len(ms)-1]
			info.LastMsg = preview(last)
			if c.JID == statusBroadcast && !last.FromMe {
				// Like the bridge: say whose status it is
				info.LastMsg = s.nameOf(last.From) + ": " + info.LastMsg
			}
			info.LastMessageTime = last.Time.Unix()
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LastMessageTime != out[j].LastMessageTime {
			return out[i].LastMessageTime > out[j].LastMessageTime
		}
		return out[i].JID < out[j].JID
	})
	writeJSON(w, http.StatusOK, whatsapp.ChatsResponse{Success: true, Chats: out})
}

func (s *Server) handleMessages(w http.ResponseWriter, r *http.Request) {
	jid := r.URL.Query().Get("chat_jid")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ms := s.msgs[jid]
	if len(ms) > limit {
		ms = ms[len(ms)-limit:]
	}
	out := make([]whatsapp.MessageInfo, 0, len(ms))
	for _, m := range ms {
		out = append(out, info(m))
	}
	writeJSON(w, http.StatusOK, whatsapp.MessagesResponse{Success: true, Messages: out})
}

func (s *Server) handleMentions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"success": false, "message": "method not allowed"})
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var items []whatsapp.MentionInfo
	for jid, messages := range s.msgs {
		chat := s.chats[jid]
		for _, m := range messages {
			repliesToYou := m.QuotedText != "" && m.QuotedFromMe
			if !(m.MentionedMe || repliesToYou) || m.FromMe || chat == nil || !chat.IsGroup {
				continue
			}
			name := ""
			if chat != nil {
				name = chat.Name
			}
			items = append(items, whatsapp.MentionInfo{
				MessageInfo: info(m),
				ChatJID:     jid,
				ChatName:    name,
			})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Timestamp > items[j].Timestamp })
	if len(items) > limit {
		items = items[:limit]
	}
	writeJSON(w, http.StatusOK, whatsapp.MentionsResponse{Success: true, Mentions: items})
}

func (s *Server) handleUpdates(w http.ResponseWriter, r *http.Request) {
	after, err := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	if err != nil {
		after = -1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	resp := whatsapp.UpdatesResponse{Success: true, Cursor: s.seq, Messages: []whatsapp.UpdateInfo{}}
	if after >= 0 {
		var all []*Message
		for _, ms := range s.msgs {
			for _, m := range ms {
				if m.seq > after {
					all = append(all, m)
				}
			}
		}
		sort.Slice(all, func(i, j int) bool { return all[i].seq < all[j].seq })
		if len(all) > 100 {
			all = all[:100]
			resp.Cursor = all[len(all)-1].seq
		}
		now := s.opts.Now()
		for _, m := range all {
			name, muted := "", false
			if c, ok := s.chats[m.ChatJID]; ok {
				name, muted = c.Name, c.muted(now)
			}
			resp.Messages = append(resp.Messages, whatsapp.UpdateInfo{
				MessageInfo: info(m), ChatJID: m.ChatJID, ChatName: name, ChatMuted: muted,
			})
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSend(w http.ResponseWriter, r *http.Request) {
	var req whatsapp.SendMessageRequest
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&req) != nil || req.Recipient == "" {
		writeJSON(w, http.StatusBadRequest, whatsapp.SendMessageResponse{Success: false, Message: "recipient and message are required"})
		return
	}
	jid := req.Recipient
	if !strings.Contains(jid, "@") {
		jid += "@s.whatsapp.net"
	}
	if reason := refusal(jid); reason != "" {
		writeJSON(w, http.StatusForbidden, whatsapp.SendMessageResponse{Success: false, Message: reason})
		return
	}
	s.mu.Lock()
	wire, shown, mentioned := s.applyMentions(req.Message, req.Mentions)
	s.sends = append(s.sends, SendRecord{
		Recipient: req.Recipient, Message: req.Message, ReplyToID: req.ReplyToID,
		Mentions: req.Mentions, MentionAll: req.MentionAll, Mentioned: mentioned, Wire: wire,
	})
	c, ok := s.chats[jid]
	if !ok {
		c = &Chat{JID: jid, Name: ""}
		s.chats[jid] = c
	}
	sent := Message{ChatJID: jid, Text: shown, Time: s.opts.Now(), FromMe: true}
	for _, m := range s.msgs[jid] {
		if req.ReplyToID != "" && m.ID == req.ReplyToID {
			sent.QuotedText, sent.QuotedFrom, sent.QuotedFromMe = preview(m), m.From, m.FromMe
		}
	}
	s.add(sent)
	autoReply := s.opts.AutoReply && !c.IsGroup
	s.mu.Unlock()

	if autoReply {
		reply := autoReplyFor(req.Message)
		time.AfterFunc(s.opts.ReplyDelay, func() { s.Inject(jid, numberOf(jid), reply) })
	}
	writeJSON(w, http.StatusOK, whatsapp.SendMessageResponse{Success: true, Message: "Message sent to " + req.Recipient})
}

func (s *Server) handleRead(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChatJID string `json:"chat_jid"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&req) != nil || req.ChatJID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "chat_jid is required"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads = append(s.reads, req.ChatJID)
	if c, ok := s.chats[req.ChatJID]; ok {
		c.Unread = 0
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	var req whatsapp.DownloadMediaRequest
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, whatsapp.DownloadMediaResponse{Success: false, Message: "bad request"})
		return
	}
	s.mu.Lock()
	var found *Message
	for _, m := range s.msgs[req.ChatJID] {
		if m.ID == req.MessageID {
			found = m
		}
	}
	s.mu.Unlock()
	if found == nil || found.MediaType == "" {
		writeJSON(w, http.StatusNotFound, whatsapp.DownloadMediaResponse{Success: false, Message: "no media in that message"})
		return
	}
	if found.ViewOnce {
		writeJSON(w, http.StatusForbidden, whatsapp.DownloadMediaResponse{Success: false, Message: "view-once media opens only on your phone"})
		return
	}
	name := found.Filename
	if name == "" {
		name = found.ID + extFor(found.MediaType)
	}
	path := filepath.Join(s.opts.MediaDir, filepath.Base(name))
	if err := os.WriteFile(path, []byte("watui mock "+found.MediaType+"\n"), 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, whatsapp.DownloadMediaResponse{Success: false, Message: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, whatsapp.DownloadMediaResponse{Success: true, Message: "downloaded", Filename: filepath.Base(name), Path: path})
}

func info(m *Message) whatsapp.MessageInfo {
	return whatsapp.MessageInfo{
		ID: m.ID, From: m.From, Text: m.Text, Timestamp: m.Time.Unix(), IsFromMe: m.FromMe,
		MediaType: m.MediaType, Filename: m.Filename, QuotedText: m.QuotedText,
		QuotedSenderName: m.quotedName, QuotedFromMe: m.QuotedText != "" && m.QuotedFromMe,
		MentionedMe: m.MentionedMe, ViewOnce: m.ViewOnce,
		ForwardingScore: m.ForwardingScore, ForwardedFrom: m.ForwardedFrom,
	}
}

// nameOf is a sender's name from your direct chat with them, else their number.
// Caller holds s.mu.
func (s *Server) nameOf(number string) string {
	if c, ok := s.chats[dm(number)]; ok && c.Name != "" {
		return c.Name
	}
	return "+" + number
}

func preview(m *Message) string {
	if m.Text != "" {
		return m.Text
	}
	if m.MediaType != "" {
		return "[" + m.MediaType + "]"
	}
	return ""
}

func numberOf(jid string) string {
	if i := strings.IndexByte(jid, '@'); i >= 0 {
		return jid[:i]
	}
	return jid
}

func extFor(mediaType string) string {
	switch mediaType {
	case "image":
		return ".jpg"
	case "video":
		return ".mp4"
	case "audio":
		return ".ogg"
	default:
		return ".bin"
	}
}

func autoReplyFor(text string) string {
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		words[w] = true
	}
	switch {
	case strings.Contains(text, "?"):
		return "Good question, let me check and get back to you."
	case words["thanks"] || words["thank"]:
		return "Anytime! 🙌"
	case words["hello"] || words["hi"] || words["hey"]:
		return "Hey! How's it going?"
	default:
		return "Got it 👍"
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
