package main

// Forwarding a stored message to other chats (POST /api/forward), with
// WhatsApp's limits: up to 5 chats; a message that was already forwarded to at
// most one group among them; one "forwarded many times" to a single chat. A copy
// of your own message goes without the forwarded label, as on the phone.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

const forwardPath = "/api/forward"

const (
	// maxForwardChats is how many chats one message can be forwarded to at once.
	maxForwardChats = 5
	// manyForwardsScore is the score from which WhatsApp says "Forwarded many
	// times" and lets the message go to one chat at a time.
	manyForwardsScore = 5
)

// ForwardRequest is /api/forward's body: the message, and where it goes.
type ForwardRequest struct {
	ChatJID   string   `json:"chat_jid"`
	MessageID string   `json:"message_id"`
	To        []string `json:"to"`
}

// ForwardResult is how forwarding to one chat went.
type ForwardResult struct {
	To        string `json:"to"`
	ID        string `json:"id,omitempty"`
	Timestamp int64  `json:"timestamp,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ForwardResponse is /api/forward's answer: one result per chat. Success is
// true only when every chat got the message.
type ForwardResponse struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Results []ForwardResult `json:"results,omitempty"`
}

// forwardable is what forwarding needs to know about a stored message.
type forwardable struct {
	Text                string // mentions written as names
	MediaType, Filename string
	IsFromMe            bool
	Score               int
	ViewOnce            bool
}

// loadForwardable reads a stored message for forwarding.
func (store *MessageStore) loadForwardable(ctx context.Context, id, chatJID string) (*forwardable, error) {
	var content, mediaType, filename, mentioned sql.NullString
	var isFromMe sql.NullBool
	f := &forwardable{}
	err := store.db.QueryRowContext(ctx,
		`SELECT content, media_type, filename, is_from_me, COALESCE(forwarding_score, 0),
			COALESCE(view_once, 0), COALESCE(mentioned_jids, '')
		FROM messages WHERE id = ? AND chat_jid = ?`, id, chatJID,
	).Scan(&content, &mediaType, &filename, &isFromMe, &f.Score, &f.ViewOnce, &mentioned)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errMessageNotFound
	} else if err != nil {
		return nil, err
	}
	f.Text = store.nameMentions(ctx, content.String, mentioned.String)
	f.MediaType, f.Filename, f.IsFromMe = mediaType.String, filename.String, isFromMe.Bool
	return f, nil
}

// forwardLimit says why a message with this forwarding score can't go to these
// chats, or "" if it can.
func forwardLimit(score int, to []types.JID) string {
	groups := 0
	for _, jid := range to {
		if jid.Server == types.GroupServer {
			groups++
		}
	}
	switch {
	case len(to) == 0:
		return "Choose at least one chat to forward to"
	case len(to) > maxForwardChats:
		return fmt.Sprintf("A message can be forwarded to up to %d chats at once", maxForwardChats)
	case score >= manyForwardsScore && len(to) > 1:
		return "A message forwarded many times can go to one chat at a time"
	case score >= 1 && groups > 1:
		return "A forwarded message can go to one group at a time"
	}
	return ""
}

// forwardContext is what marks the copy as forwarded, and the copy's score: nil
// and 0 for your own message that hadn't been forwarded, as WhatsApp labels only
// messages that aren't your own.
func forwardContext(f *forwardable) (*waProto.ContextInfo, int) {
	if f.IsFromMe && f.Score == 0 {
		return nil, 0
	}
	score := f.Score + 1
	return &waProto.ContextInfo{IsForwarded: proto.Bool(true), ForwardingScore: proto.Uint32(uint32(score))}, score
}

// mediaSource gets a stored message's media as a local file.
type mediaSource interface {
	Download(ctx context.Context, messageID, chatJID string) (*mediaFile, error)
}

// forwarder serves POST /api/forward.
type forwarder struct {
	client messageSender // nil when there is no client
	media  mediaSource
	own    func() types.JID
	store  *MessageStore
	tmpDir string
	log    waLog.Logger
}

func newForwarder(client *whatsmeow.Client, store *MessageStore, media *mediaDownloader) *forwarder {
	files := newFileSender(client, store, media.log)
	return &forwarder{client: files.client, media: media, own: files.own, store: store, tmpDir: uploadTempDir, log: media.log}
}

// prepared is a forward ready to send: build makes a fresh message for each chat.
type prepared struct {
	build func() *waProto.Message
	media *sentMedia
}

// prepare uploads the media, if any, once for every chat.
func (fw *forwarder) prepare(ctx context.Context, f *forwardable, chatJID, messageID string) (*prepared, error) {
	if f.MediaType == "" {
		text := f.Text
		return &prepared{build: func() *waProto.Message { return &waProto.Message{Conversation: proto.String(text)} }}, nil
	}
	file, err := fw.media.Download(ctx, messageID, chatJID)
	if err != nil {
		return nil, fmt.Errorf("could not get the %s: %w", f.MediaType, err)
	}
	in, err := os.Open(file.Path)
	if err != nil {
		return nil, fmt.Errorf("could not read the %s: %w", f.MediaType, err)
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return nil, err
	}
	name := f.Filename
	if name == "" {
		name = file.Filename
	}
	plan := planMedia(name, f.MediaType == "document")
	up, extras, err := uploadMedia(ctx, fw.client, &plan, in, info.Size(), fw.tmpDir)
	if err != nil {
		return nil, fmt.Errorf("could not upload the %s: %w", f.MediaType, err)
	}
	caption := f.Text
	return &prepared{
		build: func() *waProto.Message { return buildMediaMessage(plan, up, caption, extras) },
		media: &sentMedia{Type: plan.Kind.stored(), Filename: name, Upload: up},
	}, nil
}

func (fw *forwarder) handleForward(w http.ResponseWriter, r *http.Request) {
	answer := func(status int, msg string) {
		writeJSON(w, status, ForwardResponse{Success: false, Message: msg})
	}
	if r.Method != http.MethodPost {
		answer(http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req ForwardRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		answer(http.StatusBadRequest, "Invalid request format")
		return
	}
	if req.ChatJID == "" || req.MessageID == "" {
		answer(http.StatusBadRequest, "chat_jid and message_id are required")
		return
	}

	// Each chat once, in the order given; none that can't be sent to
	var to []types.JID
	seen := map[string]bool{}
	for _, raw := range req.To {
		jid, err := parseRecipient(strings.TrimSpace(raw))
		if err != nil {
			answer(http.StatusBadRequest, err.Error())
			return
		}
		if reason := sendRefusal(jid); reason != "" {
			answer(http.StatusForbidden, reason)
			return
		}
		if !seen[jid.String()] {
			seen[jid.String()] = true
			to = append(to, jid)
		}
	}

	ctx := r.Context()
	f, err := fw.store.loadForwardable(ctx, req.MessageID, req.ChatJID)
	switch {
	case errors.Is(err, errMessageNotFound):
		answer(http.StatusBadRequest, "That message isn't stored on the bridge")
		return
	case err != nil:
		answer(http.StatusInternalServerError, err.Error())
		return
	case f.ViewOnce:
		answer(http.StatusBadRequest, "View-once media can't be forwarded")
		return
	case strings.TrimSpace(f.Text) == "" && f.MediaType == "":
		answer(http.StatusBadRequest, "This message has nothing to forward")
		return
	}
	if reason := forwardLimit(f.Score, to); reason != "" {
		answer(http.StatusBadRequest, reason)
		return
	}
	if fw.client == nil || !fw.client.IsConnected() {
		answer(http.StatusServiceUnavailable, "Not connected to WhatsApp")
		return
	}

	p, err := fw.prepare(ctx, f, req.ChatJID, req.MessageID)
	if err != nil {
		fw.log.Warnf("Failed to forward message %s from %s: %v", req.MessageID, req.ChatJID, err)
		answer(http.StatusBadGateway, err.Error())
		return
	}
	ci, score := forwardContext(f)
	resp := ForwardResponse{Success: true}
	sent := 0
	for _, jid := range to {
		msg := p.build()
		if ci != nil {
			attachContext(msg, proto.Clone(ci).(*waProto.ContextInfo))
		}
		res, err := fw.client.SendMessage(ctx, jid, msg)
		if err != nil {
			fw.log.Warnf("Failed to forward message %s to %s: %v", req.MessageID, jid, err)
			resp.Success = false
			resp.Results = append(resp.Results, ForwardResult{To: jid.String(), Error: err.Error()})
			continue
		}
		sent++
		resp.Results = append(resp.Results, ForwardResult{To: jid.String(), ID: res.ID, Timestamp: res.Timestamp.Unix()})
		if own := fw.own(); !own.IsEmpty() && fw.store != nil {
			if err := fw.store.storeSent(own, jid, res.ID, res.Timestamp, f.Text, p.media, quoteInfo{}, nil); err != nil {
				fw.log.Warnf("Failed to store forwarded message %s: %v", res.ID, err)
			} else if err := fw.store.SetForward(res.ID, jid.String(), forwardInfo{Score: score}); err != nil {
				fw.log.Warnf("Failed to store forward label of %s: %v", res.ID, err)
			}
		}
	}
	fw.log.Infof("Forwarded message %s from %s to %d of %d chats", req.MessageID, req.ChatJID, sent, len(to))
	resp.Message = fmt.Sprintf("Forwarded to %d of %d chats", sent, len(to))
	if resp.Success {
		resp.Message = fmt.Sprintf("Forwarded to %d chats", sent)
	}
	writeJSON(w, http.StatusOK, resp)
}
