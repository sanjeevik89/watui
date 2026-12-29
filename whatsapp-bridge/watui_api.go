package main

// REST API extensions used by the WaTUI terminal client: ordered chat lists with
// unread counts, message IDs and media metadata, a cursor-based live update feed,
// mark-as-read, and quoted replies.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

// migrate adds the columns and indexes the WaTUI API needs to databases created
// by older bridge versions. Every step is additive and safe to re-run.
func (store *MessageStore) migrate() error {
	alters := []string{
		"ALTER TABLE chats ADD COLUMN unread_count INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE chats ADD COLUMN is_community INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE chats ADD COLUMN community_known INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE messages ADD COLUMN quoted_text TEXT",
		"ALTER TABLE messages ADD COLUMN sender_jid TEXT",
		"ALTER TABLE messages ADD COLUMN sender_name TEXT",
		"ALTER TABLE messages ADD COLUMN direct_path TEXT",
		"ALTER TABLE messages ADD COLUMN quoted_id TEXT",
		"ALTER TABLE messages ADD COLUMN quoted_sender_jid TEXT",
		"ALTER TABLE messages ADD COLUMN mentioned_me INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE messages ADD COLUMN mentioned_jids TEXT",
		"ALTER TABLE messages ADD COLUMN view_once INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE messages ADD COLUMN forwarding_score INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE messages ADD COLUMN forwarded_from TEXT",
	}
	for _, stmt := range alters {
		if _, err := store.db.Exec(stmt); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("migration %q failed: %w", stmt, err)
		}
	}
	if _, err := store.db.Exec("CREATE INDEX IF NOT EXISTS idx_messages_chat_ts ON messages(chat_jid, timestamp)"); err != nil {
		return fmt.Errorf("failed to create message index: %w", err)
	}
	return nil
}

// AddUnread increments a chat's unread counter (incoming message while unread).
func (store *MessageStore) AddUnread(chatJID string, n int) error {
	_, err := store.db.Exec("UPDATE chats SET unread_count = unread_count + ? WHERE jid = ?", n, chatJID)
	return err
}

// SetUnread overwrites a chat's unread counter (history sync, read receipts).
func (store *MessageStore) SetUnread(chatJID string, n int) error {
	_, err := store.db.Exec("UPDATE chats SET unread_count = ? WHERE jid = ?", n, chatJID)
	return err
}

// SetMessageExtras records the quote (snippet, quoted ID and author), the full
// sender JID and the push name the message carried. An empty push name keeps a
// known one.
func (store *MessageStore) SetMessageExtras(id, chatJID string, quote quoteInfo, senderJID, pushName string) error {
	_, err := store.db.Exec(
		`UPDATE messages SET quoted_text = ?, quoted_id = ?, quoted_sender_jid = ?, sender_jid = ?,
			sender_name = CASE WHEN ? <> '' THEN ? ELSE sender_name END
		WHERE id = ? AND chat_jid = ?`,
		quote.Text, quote.ID, quote.SenderJID, senderJID, pushName, pushName, id, chatJID,
	)
	return err
}

// SetMessageMentions records who a message @mentions (mentioned_jids, space
// separated) and whether that is you (mentioned_me).
func (store *MessageStore) SetMessageMentions(id, chatJID string, mentions mentionInfo) error {
	_, err := store.db.Exec(
		"UPDATE messages SET mentioned_me = ?, mentioned_jids = ? WHERE id = ? AND chat_jid = ?",
		mentions.Me, strings.Join(mentions.JIDs, " "), id, chatJID,
	)
	return err
}

// ListChats returns chats newest-first with a last-message preview and unread count.
// limit <= 0 returns every chat.
func (store *MessageStore) ListChats(limit int) ([]ChatInfo, error) {
	if limit <= 0 {
		limit = -1 // SQLite: no limit
	}
	rows, err := store.db.Query(`
		SELECT c.jid, COALESCE(c.name, ''), c.last_message_time, COALESCE(c.unread_count, 0),
			COALESCE(c.is_community, 0), COALESCE(c.community_known, 0),
			COALESCE((
				SELECT CASE WHEN COALESCE(m.content, '') <> '' THEN m.content ELSE '[' || m.media_type || ']' END
				FROM messages m WHERE m.chat_jid = c.jid
				ORDER BY m.timestamp DESC LIMIT 1
			), ''),
			COALESCE((
				SELECT m.mentioned_jids FROM messages m WHERE m.chat_jid = c.jid
				ORDER BY m.timestamp DESC LIMIT 1
			), '')
		FROM chats c
		ORDER BY c.last_message_time DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ctx := context.Background()
	mutes := newMuteCache(store)
	chats := []ChatInfo{}
	var askAbout []types.JID  // direct chats not known to be businesses
	var unclassified []string // groups not known to be in a community or not
	for rows.Next() {
		var c ChatInfo
		var last sql.NullTime
		var mentioned string
		var communityKnown bool
		if err := rows.Scan(&c.JID, &c.Name, &last, &c.Unread, &c.IsCommunity, &communityKnown,
			&c.LastMsg, &mentioned); err != nil {
			return nil, err
		}
		c.LastMsg = store.nameMentions(ctx, c.LastMsg, mentioned)
		c.Name = store.names.ChatName(ctx, c.JID, c.Name)
		c.IsArchived = store.isArchived(ctx, c.JID)
		if strings.HasSuffix(c.JID, "@g.us") && !communityKnown {
			unclassified = append(unclassified, c.JID)
		}
		if jid, err := types.ParseJID(c.JID); err == nil && jid.Server != types.GroupServer {
			c.Phone = store.names.Phone(ctx, jid)
			if store.names.IsBusiness(ctx, jid) {
				c.IsBusiness = true
			} else if pn, ok := store.businessCandidate(ctx, jid); ok {
				askAbout = append(askAbout, pn)
			}
		}
		if until := mutes.until(ctx, c.JID); !until.IsZero() {
			c.Muted, c.MutedUntil = true, muteEnd(until)
		}
		if last.Valid {
			c.LastMessageTime = last.Time.Unix()
		}
		c.IsGroup = strings.HasSuffix(c.JID, "@g.us")
		c.Presence = true // presence is not tracked yet
		chats = append(chats, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	store.askAboutBusinesses(askAbout)
	store.askAboutCommunities(unclassified)

	// Every status update is someone else's: say whose the latest one is
	for i := range chats {
		if chats[i].JID == types.StatusBroadcastJID.String() && chats[i].LastMsg != "" {
			if author := store.lastStatusAuthor(ctx); author != "" {
				chats[i].LastMsg = author + ": " + chats[i].LastMsg
			}
		}
	}
	return chats, nil
}

// lastStatusAuthor names whoever posted the latest status update: "You" for your
// own, else the poster's name (or number).
func (store *MessageStore) lastStatusAuthor(ctx context.Context) string {
	var sender, senderJID, pushName string
	var fromMe bool
	err := store.db.QueryRow(`
		SELECT COALESCE(sender, ''), COALESCE(sender_jid, ''), COALESCE(sender_name, ''), is_from_me
		FROM messages WHERE chat_jid = ?
		ORDER BY timestamp DESC LIMIT 1`, types.StatusBroadcastJID.String(),
	).Scan(&sender, &senderJID, &pushName, &fromMe)
	if err != nil {
		return ""
	}
	if fromMe {
		return "You"
	}
	return store.names.SenderName(ctx, senderJID, sender, pushName)
}

// ListMessages returns up to limit messages inside the configured retention window, oldest first,
// including IDs and media metadata so clients can quote and download them.
func (store *MessageStore) ListMessages(chatJID string, limit int) ([]MessageInfo, error) {
	windowStart := time.Now().Add(-store.retentionWindow)
	rows, err := store.db.Query(`
		SELECT COALESCE(m.id, ''), COALESCE(m.sender, ''), COALESCE(m.content, ''), m.timestamp, m.is_from_me,
			COALESCE(m.media_type, ''), COALESCE(m.filename, ''), COALESCE(m.quoted_text, ''),
			COALESCE(m.sender_jid, ''), COALESCE(m.sender_name, ''), COALESCE(m.mentioned_me, 0),
			COALESCE(m.mentioned_jids, ''), COALESCE(m.view_once, 0),
			COALESCE(m.forwarding_score, 0), COALESCE(m.forwarded_from, ''), `+quoteColumns+`
		FROM messages m `+quoteJoin+`
		WHERE m.chat_jid = ? AND m.timestamp >= ?
		ORDER BY m.timestamp DESC LIMIT ?`, chatJID, windowStart, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ctx := context.Background()
	var newestFirst []MessageInfo
	for rows.Next() {
		var m MessageInfo
		var ts time.Time
		var pushName string
		var q storedQuote
		var mentioned string
		dest := append([]any{&m.ID, &m.From, &m.Text, &ts, &m.IsFromMe, &m.MediaType, &m.Filename, &m.QuotedText,
			&m.SenderJID, &pushName, &m.MentionedMe, &mentioned, &m.ViewOnce,
			&m.ForwardingScore, &m.ForwardedFrom}, q.scanDest()...)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		m.Timestamp = ts.Unix()
		m.Text = store.nameMentions(ctx, m.Text, mentioned)
		store.nameSender(ctx, &m, pushName)
		store.nameQuote(ctx, &m, q)
		newestFirst = append(newestFirst, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	messages := make([]MessageInfo, 0, len(newestFirst))
	for i := len(newestFirst) - 1; i >= 0; i-- {
		messages = append(messages, newestFirst[i])
	}
	return messages, nil
}

// ListMessagesAround returns a bounded window centered on messageID, including
// messages older than the normal recent-history window.
func (store *MessageStore) ListMessagesAround(chatJID, messageID string, limit int) ([]MessageInfo, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := store.db.Query(`
		WITH ranked AS (
			SELECT rowid, id, ROW_NUMBER() OVER (ORDER BY timestamp, id) AS position
			FROM messages WHERE chat_jid = ?
		), target AS (
			SELECT position FROM ranked WHERE id = ? LIMIT 1
		), selected AS (
			SELECT ranked.rowid FROM ranked, target
			WHERE ranked.position BETWEEN target.position - (? - 1) / 2 AND target.position + ? / 2
		)
		SELECT COALESCE(m.id, ''), COALESCE(m.sender, ''), COALESCE(m.content, ''), m.timestamp, m.is_from_me,
			COALESCE(m.media_type, ''), COALESCE(m.filename, ''), COALESCE(m.quoted_text, ''),
			COALESCE(m.sender_jid, ''), COALESCE(m.sender_name, ''), COALESCE(m.mentioned_me, 0),
			COALESCE(m.mentioned_jids, ''), COALESCE(m.view_once, 0),
			COALESCE(m.forwarding_score, 0), COALESCE(m.forwarded_from, ''), `+quoteColumns+`
		FROM messages m `+quoteJoin+`
		WHERE m.rowid IN (SELECT rowid FROM selected)
		ORDER BY m.timestamp ASC`, chatJID, messageID, limit, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ctx := context.Background()
	var messages []MessageInfo
	for rows.Next() {
		var m MessageInfo
		var ts time.Time
		var pushName string
		var q storedQuote
		var mentioned string
		dest := append([]any{&m.ID, &m.From, &m.Text, &ts, &m.IsFromMe, &m.MediaType, &m.Filename, &m.QuotedText,
			&m.SenderJID, &pushName, &m.MentionedMe, &mentioned, &m.ViewOnce,
			&m.ForwardingScore, &m.ForwardedFrom}, q.scanDest()...)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		m.Timestamp = ts.Unix()
		m.Text = store.nameMentions(ctx, m.Text, mentioned)
		store.nameSender(ctx, &m, pushName)
		store.nameQuote(ctx, &m, q)
		messages = append(messages, m)
	}
	return messages, rows.Err()
}

type MentionInfo struct {
	MessageInfo
	ChatJID  string `json:"chat_jid"`
	ChatName string `json:"chat_name"`
}

type MentionsResponse struct {
	Success  bool          `json:"success"`
	Message  string        `json:"message"`
	Mentions []MentionInfo `json:"mentions"`
}

// ListMentions returns, newest first, the incoming group messages inside the
// retention window that are meant for you, like the @ WhatsApp puts on a group:
// ones that @mention you or everyone (mentioned_me), and replies to your messages
// (quoted_from_me). A mention stored before the bridge recorded mentions is found
// by your number in its text.
func (store *MessageStore) ListMentions(limit int) ([]MentionInfo, error) {
	if limit <= 0 {
		limit = 500
	}
	own := store.names.OwnJIDs()
	forYou := []string{"m.mentioned_me = 1", "(q.id IS NOT NULL AND q.is_from_me = 1)"}
	args := []any{time.Now().Add(-store.retentionWindow)}
	for _, jid := range own {
		forYou = append(forYou, "m.quoted_sender_jid = ?", "m.content GLOB ?", "m.content GLOB ?")
		args = append(args, jid.String(), "*@"+jid.User+"[^0-9]*", "*@"+jid.User)
	}
	args = append(args, limit)
	rows, err := store.db.Query(`
		SELECT m.chat_jid, COALESCE(c.name, ''), COALESCE(m.id, ''), COALESCE(m.sender, ''),
			COALESCE(m.content, ''), m.timestamp, COALESCE(m.media_type, ''), COALESCE(m.filename, ''),
			COALESCE(m.quoted_text, ''), COALESCE(m.sender_jid, ''), COALESCE(m.sender_name, ''),
			COALESCE(m.mentioned_me, 0), COALESCE(m.mentioned_jids, ''), COALESCE(m.view_once, 0),
			COALESCE(m.forwarding_score, 0), COALESCE(m.forwarded_from, ''), `+quoteColumns+`
		FROM messages m LEFT JOIN chats c ON c.jid = m.chat_jid `+quoteJoin+`
		WHERE m.is_from_me = 0 AND m.chat_jid LIKE '%@g.us' AND m.timestamp >= ?
			AND (`+strings.Join(forYou, " OR ")+`)
		ORDER BY m.timestamp DESC, m.rowid DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ctx := context.Background()
	mentions := make([]MentionInfo, 0)
	for rows.Next() {
		var item MentionInfo
		var ts time.Time
		var pushName, mentioned string
		var q storedQuote
		dest := append([]any{&item.ChatJID, &item.ChatName, &item.ID, &item.From, &item.Text, &ts,
			&item.MediaType, &item.Filename, &item.QuotedText, &item.SenderJID, &pushName,
			&item.MentionedMe, &mentioned, &item.ViewOnce,
			&item.ForwardingScore, &item.ForwardedFrom}, q.scanDest()...)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		item.Timestamp = ts.Unix()
		for _, jid := range own {
			if hasMentionOf(item.Text, jid.User) {
				item.MentionedMe = true
				if !strings.Contains(" "+mentioned+" ", " "+jid.String()+" ") {
					mentioned += " " + jid.String() // an old row: name the mention after all
				}
			}
		}
		item.Text = store.nameMentions(ctx, item.Text, mentioned)
		store.nameSender(ctx, &item.MessageInfo, pushName)
		store.nameQuote(ctx, &item.MessageInfo, q)
		item.ChatName = store.names.ChatName(ctx, item.ChatJID, item.ChatName)
		mentions = append(mentions, item)
	}
	return mentions, rows.Err()
}

// UpdateInfo is one stored message in the live update feed. ChatMuted is true
// while the chat is muted on your phone, so clients don't notify for it.
type UpdateInfo struct {
	MessageInfo
	ChatJID   string `json:"chat_jid"`
	ChatName  string `json:"chat_name"`
	ChatMuted bool   `json:"chat_muted,omitempty"`
}

// UpdatesResponse is the payload of GET /api/updates.
type UpdatesResponse struct {
	Success  bool         `json:"success"`
	Message  string       `json:"message"`
	Cursor   int64        `json:"cursor"`
	Messages []UpdateInfo `json:"messages"`
}

// ListUpdates returns messages stored after the given cursor (SQLite rowid), oldest first.
// A negative cursor returns no messages and the current cursor, so clients can start
// following from "now" without replaying history.
func (store *MessageStore) ListUpdates(after int64, limit int) (int64, []UpdateInfo, error) {
	updates := []UpdateInfo{}
	if after < 0 {
		var cursor int64
		err := store.db.QueryRow("SELECT COALESCE(MAX(rowid), 0) FROM messages").Scan(&cursor)
		return cursor, updates, err
	}

	rows, err := store.db.Query(`
		SELECT m.rowid, COALESCE(m.id, ''), m.chat_jid, COALESCE(c.name, ''), COALESCE(m.sender, ''),
			COALESCE(m.content, ''), m.timestamp, m.is_from_me, COALESCE(m.media_type, ''),
			COALESCE(m.filename, ''), COALESCE(m.quoted_text, ''),
			COALESCE(m.sender_jid, ''), COALESCE(m.sender_name, ''), COALESCE(m.mentioned_me, 0),
			COALESCE(m.mentioned_jids, ''), COALESCE(m.view_once, 0),
			COALESCE(m.forwarding_score, 0), COALESCE(m.forwarded_from, ''), `+quoteColumns+`
		FROM messages m LEFT JOIN chats c ON c.jid = m.chat_jid `+quoteJoin+`
		WHERE m.rowid > ?
		ORDER BY m.rowid ASC LIMIT ?`, after, limit)
	if err != nil {
		return after, nil, err
	}
	defer rows.Close()

	ctx := context.Background()
	mutes := newMuteCache(store)
	cursor := after
	for rows.Next() {
		var u UpdateInfo
		var rowid int64
		var ts time.Time
		var pushName string
		var q storedQuote
		var mentioned string
		dest := append([]any{&rowid, &u.ID, &u.ChatJID, &u.ChatName, &u.From, &u.Text, &ts, &u.IsFromMe,
			&u.MediaType, &u.Filename, &u.QuotedText, &u.SenderJID, &pushName, &u.MentionedMe, &mentioned, &u.ViewOnce,
			&u.ForwardingScore, &u.ForwardedFrom}, q.scanDest()...)
		if err := rows.Scan(dest...); err != nil {
			return after, nil, err
		}
		u.Timestamp = ts.Unix()
		u.Text = store.nameMentions(ctx, u.Text, mentioned)
		u.ChatName = store.names.ChatName(ctx, u.ChatJID, u.ChatName)
		u.ChatMuted = !mutes.until(ctx, u.ChatJID).IsZero()
		store.nameSender(ctx, &u.MessageInfo, pushName)
		store.nameQuote(ctx, &u.MessageInfo, q)
		if rowid > cursor {
			cursor = rowid
		}
		updates = append(updates, u)
	}
	return cursor, updates, rows.Err()
}

// nameSender fills in the author's name of a message someone else sent.
func (store *MessageStore) nameSender(ctx context.Context, m *MessageInfo, pushName string) {
	if m.IsFromMe {
		return
	}
	m.SenderName = store.names.SenderName(ctx, m.SenderJID, m.From, pushName)
}

// snippet collapses whitespace and truncates s to at most n runes.
func snippet(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// replyContext looks up a stored message and builds the ContextInfo that quotes it.
func replyContext(client *whatsmeow.Client, store *MessageStore, chat types.JID, replyToID string) (*waProto.ContextInfo, string, error) {
	own := types.EmptyJID
	if client.Store.ID != nil {
		own = *client.Store.ID
	}
	return replyContextFor(own, store, chat, replyToID)
}

// replyContextFor is replyContext for your own JID own (empty when unknown).
func replyContextFor(own types.JID, store *MessageStore, chat types.JID, replyToID string) (*waProto.ContextInfo, string, error) {
	var sender, senderJID, content, mediaType string
	var isFromMe bool
	err := store.db.QueryRow(`
		SELECT COALESCE(sender, ''), COALESCE(sender_jid, ''), COALESCE(content, ''), COALESCE(media_type, ''), is_from_me
		FROM messages WHERE id = ? AND chat_jid = ?`, replyToID, chat.String(),
	).Scan(&sender, &senderJID, &content, &mediaType, &isFromMe)
	if err != nil {
		return nil, "", fmt.Errorf("quoted message %s not found: %w", replyToID, err)
	}

	participant := senderJID
	switch {
	case participant != "":
	case isFromMe && !own.IsEmpty():
		participant = own.ToNonAD().String()
	case chat.Server != types.GroupServer:
		participant = chat.ToNonAD().String()
	case strings.Contains(sender, "@"):
		participant = sender
	default:
		participant = types.NewJID(sender, types.DefaultUserServer).String()
	}

	quotedText := content
	if quotedText == "" && mediaType != "" {
		quotedText = "[" + mediaType + "]"
	}

	return &waProto.ContextInfo{
		StanzaID:      proto.String(replyToID),
		Participant:   proto.String(participant),
		QuotedMessage: &waProto.Message{Conversation: proto.String(quotedText)},
	}, snippet(quotedText, 80), nil
}

// attachContext sets ContextInfo on whichever content field msg carries, turning a
// plain Conversation into an ExtendedTextMessage so it can hold the quote.
func attachContext(msg *waProto.Message, ci *waProto.ContextInfo) {
	if msg == nil || ci == nil {
		return
	}
	switch {
	case msg.ImageMessage != nil:
		msg.ImageMessage.ContextInfo = ci
	case msg.VideoMessage != nil:
		msg.VideoMessage.ContextInfo = ci
	case msg.AudioMessage != nil:
		msg.AudioMessage.ContextInfo = ci
	case msg.DocumentMessage != nil:
		msg.DocumentMessage.ContextInfo = ci
	default:
		text := msg.GetConversation()
		msg.Conversation = nil
		msg.ExtendedTextMessage = &waProto.ExtendedTextMessage{Text: proto.String(text), ContextInfo: ci}
	}
}

// markChatRead clears a chat's unread counter and, unless disabled with
// WATUI_BRIDGE_NO_READ_RECEIPTS=1, sends read receipts for its recent incoming
// messages. Receipts are only sent for direct chats: group receipts need each
// sender's full JID, which older rows do not store.
func markChatRead(client *whatsmeow.Client, store *MessageStore, chatJID string) error {
	if err := store.SetUnread(chatJID, 0); err != nil {
		return err
	}
	if os.Getenv("WATUI_BRIDGE_NO_READ_RECEIPTS") == "1" || !client.IsConnected() {
		return nil
	}
	chat, err := types.ParseJID(chatJID)
	if err != nil || !readReceiptsFor(chat) {
		return nil
	}

	rows, err := store.db.Query(`
		SELECT id FROM messages
		WHERE chat_jid = ? AND is_from_me = 0 AND COALESCE(id, '') <> ''
		ORDER BY timestamp DESC LIMIT 20`, chatJID)
	if err != nil {
		return err
	}
	var ids []types.MessageID
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) == 0 {
		return nil
	}
	return client.MarkRead(context.Background(), ids, time.Now(), chat, types.EmptyJID)
}

// readReceiptsFor reports the chats markChatRead sends read receipts in: direct
// chats only. Not groups (see markChatRead), not status updates or broadcast
// lists, where a receipt would tell people you viewed their status, and not
// channels, which don't take a person's read receipts.
func readReceiptsFor(chat types.JID) bool {
	switch chat.Server {
	case types.GroupServer, types.BroadcastServer, types.NewsletterServer:
		return false
	}
	return true
}

// ReadRequest is the body of POST /api/read.
type ReadRequest struct {
	ChatJID string `json:"chat_jid"`
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// registerWatuiHandlers adds the WaTUI-specific endpoints to the default mux.
func registerWatuiHandlers(client *whatsmeow.Client, store *MessageStore) {
	http.HandleFunc("/api/mentions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		limit := 500
		if s := r.URL.Query().Get("limit"); s != "" {
			if parsed, err := stringToInt(s); err == nil && parsed > 0 {
				limit = min(parsed, 500)
			}
		}
		mentions, err := store.ListMentions(limit)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, MentionsResponse{Success: false, Message: fmt.Sprintf("Failed to get mentions: %v", err)})
			return
		}
		writeJSON(w, http.StatusOK, MentionsResponse{Success: true, Message: fmt.Sprintf("Retrieved %d mentions", len(mentions)), Mentions: mentions})
	})

	// GET /api/updates?after=<cursor>&limit=<n>
	http.HandleFunc("/api/updates", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		after := int64(-1)
		if s := r.URL.Query().Get("after"); s != "" {
			if n, err := stringToInt(s); err == nil {
				after = int64(n)
			}
		}
		limit := 200
		if s := r.URL.Query().Get("limit"); s != "" {
			if n, err := stringToInt(s); err == nil && n > 0 {
				limit = n
			}
		}
		cursor, updates, err := store.ListUpdates(after, limit)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, UpdatesResponse{
				Success: false, Message: fmt.Sprintf("Failed to get updates: %v", err), Cursor: after, Messages: []UpdateInfo{},
			})
			return
		}
		writeJSON(w, http.StatusOK, UpdatesResponse{
			Success: true, Message: fmt.Sprintf("Retrieved %d updates", len(updates)), Cursor: cursor, Messages: updates,
		})
	})

	// POST /api/read {"chat_jid": "..."}
	http.HandleFunc("/api/read", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req ReadRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ChatJID == "" {
			http.Error(w, "chat_jid is required", http.StatusBadRequest)
			return
		}
		if err := markChatRead(client, store, req.ChatJID); err != nil {
			writeJSON(w, http.StatusInternalServerError, SendMessageResponse{Success: false, Message: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, SendMessageResponse{Success: true, Message: "Chat marked as read"})
	})
}
