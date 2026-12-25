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
		"ALTER TABLE chats ADD COLUMN has_mention INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE chats ADD COLUMN is_community INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE chats ADD COLUMN community_known INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE messages ADD COLUMN quoted_text TEXT",
		"ALTER TABLE messages ADD COLUMN sender_jid TEXT",
		"ALTER TABLE messages ADD COLUMN sender_name TEXT",
		"ALTER TABLE messages ADD COLUMN direct_path TEXT",
		"ALTER TABLE messages ADD COLUMN quoted_id TEXT",
		"ALTER TABLE messages ADD COLUMN quoted_sender_jid TEXT",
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
	_, err := store.db.Exec(
		"UPDATE chats SET unread_count = ?, has_mention = CASE WHEN ? = 0 THEN 0 ELSE has_mention END WHERE jid = ?",
		n, n, chatJID,
	)
	return err
}

// SetMentioned marks a chat with an unread mention, or clears that marker.
func (store *MessageStore) SetMentioned(chatJID string, mentioned bool) error {
	_, err := store.db.Exec("UPDATE chats SET has_mention = ? WHERE jid = ?", mentioned, chatJID)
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

// ListChats returns chats newest-first with a last-message preview and unread count.
// limit <= 0 returns every chat.
func (store *MessageStore) ListChats(limit int) ([]ChatInfo, error) {
	if limit <= 0 {
		limit = -1 // SQLite: no limit
	}
	rows, err := store.db.Query(`
		SELECT c.jid, COALESCE(c.name, ''), c.last_message_time, COALESCE(c.unread_count, 0),
			COALESCE(c.has_mention, 0), COALESCE(c.is_community, 0), COALESCE(c.community_known, 0),
			COALESCE((
				SELECT CASE WHEN COALESCE(m.content, '') <> '' THEN m.content ELSE '[' || m.media_type || ']' END
				FROM messages m WHERE m.chat_jid = c.jid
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
	var askAbout []types.JID // direct chats not known to be businesses
	for rows.Next() {
		var c ChatInfo
		var last sql.NullTime
		var communityKnown bool
		if err := rows.Scan(&c.JID, &c.Name, &last, &c.Unread, &c.IsMention, &c.IsCommunity, &communityKnown, &c.LastMsg); err != nil {
			return nil, err
		}
		c.IsGroup = strings.HasSuffix(c.JID, "@g.us")
		c.Name = store.names.ChatName(ctx, c.JID, c.Name)
		c.IsArchived = store.isArchived(ctx, c.JID)
		if c.IsGroup && !communityKnown {
			store.lookupCommunity(c.JID)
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
		c.Presence = true // presence is not tracked yet
		chats = append(chats, c)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	store.askAboutBusinesses(askAbout)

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

// lookupCommunity requests group metadata once in the background so listing
// chats does not block on a WhatsApp network round trip.
func (store *MessageStore) lookupCommunity(chatJID string) {
	if store.groups == nil {
		return
	}
	store.communityMu.Lock()
	if store.communityTried[chatJID] {
		store.communityMu.Unlock()
		return
	}
	store.communityTried[chatJID] = true
	store.communityMu.Unlock()

	go func() {
		jid, err := types.ParseJID(chatJID)
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), groupLookupTimeout)
		defer cancel()
		info, err := store.groups.GetGroupInfo(ctx, jid)
		if err != nil || info == nil {
			store.communityMu.Lock()
			delete(store.communityTried, chatJID)
			store.communityMu.Unlock()
			return
		}
		_, err = store.db.Exec(
			"UPDATE chats SET is_community = ?, community_known = 1 WHERE jid = ?",
			groupIsCommunity(info), chatJID,
		)
		if err != nil {
			store.communityMu.Lock()
			delete(store.communityTried, chatJID)
			store.communityMu.Unlock()
		}
	}()
}

func groupIsCommunity(info *types.GroupInfo) bool {
	return info != nil && (info.GroupParent.IsParent || !info.GroupLinkedParent.LinkedParentJID.IsEmpty())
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

// ListMessages returns up to limit messages from the last two hours, oldest first,
// including IDs and media metadata so clients can quote and download them.
func (store *MessageStore) ListMessages(chatJID string, limit int) ([]MessageInfo, error) {
	twoHoursAgo := time.Now().Add(-2 * time.Hour)
	rows, err := store.db.Query(`
		SELECT COALESCE(m.id, ''), COALESCE(m.sender, ''), COALESCE(m.content, ''), m.timestamp, m.is_from_me,
			COALESCE(m.media_type, ''), COALESCE(m.filename, ''), COALESCE(m.quoted_text, ''),
			COALESCE(m.sender_jid, ''), COALESCE(m.sender_name, ''), `+quoteColumns+`
		FROM messages m `+quoteJoin+`
		WHERE m.chat_jid = ? AND m.timestamp >= ?
		ORDER BY m.timestamp DESC LIMIT ?`, chatJID, twoHoursAgo, limit)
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
		dest := append([]any{&m.ID, &m.From, &m.Text, &ts, &m.IsFromMe, &m.MediaType, &m.Filename, &m.QuotedText,
			&m.SenderJID, &pushName}, q.scanDest()...)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		m.Timestamp = ts.Unix()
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
			COALESCE(m.sender_jid, ''), COALESCE(m.sender_name, ''), `+quoteColumns+`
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
		dest := append([]any{&rowid, &u.ID, &u.ChatJID, &u.ChatName, &u.From, &u.Text, &ts,
			&u.IsFromMe, &u.MediaType, &u.Filename, &u.QuotedText, &u.SenderJID, &pushName}, q.scanDest()...)
		if err := rows.Scan(dest...); err != nil {
			return after, nil, err
		}
		u.Timestamp = ts.Unix()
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
	case isFromMe && client.Store.ID != nil:
		participant = client.Store.ID.ToNonAD().String()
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
