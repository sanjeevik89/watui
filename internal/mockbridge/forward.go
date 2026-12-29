package mockbridge

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/sanjeevik89/watui/internal/whatsapp"
)

// ForwardRecord is a message WaTUI asked the bridge to forward.
type ForwardRecord struct {
	ChatJID, MessageID string
	To                 []string
}

// Forwards lists the forwards WaTUI asked for, in order.
func (s *Server) Forwards() []ForwardRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ForwardRecord(nil), s.forwards...)
}

// FailForwardsTo makes forwards to jid fail, as when you've left a group.
func (s *Server) FailForwardsTo(jid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failForward == nil {
		s.failForward = map[string]bool{}
	}
	s.failForward[jid] = true
}

// forwardLimit is the bridge's: up to 5 chats; a forwarded message to at most
// one group; one forwarded many times (score 5 or more) to one chat.
func forwardLimit(score int, to []string) string {
	groups := 0
	for _, jid := range to {
		if strings.HasSuffix(jid, "@g.us") {
			groups++
		}
	}
	switch {
	case len(to) == 0:
		return "Choose at least one chat to forward to"
	case len(to) > 5:
		return "A message can be forwarded to up to 5 chats at once"
	case score >= 5 && len(to) > 1:
		return "A message forwarded many times can go to one chat at a time"
	case score >= 1 && groups > 1:
		return "A forwarded message can go to one group at a time"
	}
	return ""
}

func (s *Server) handleForward(w http.ResponseWriter, r *http.Request) {
	fail := func(code int, msg string) {
		writeJSON(w, code, whatsapp.ForwardResponse{Success: false, Message: msg})
	}
	var req whatsapp.ForwardRequest
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&req) != nil {
		fail(http.StatusBadRequest, "Invalid request format")
		return
	}
	if req.ChatJID == "" || req.MessageID == "" {
		fail(http.StatusBadRequest, "chat_jid and message_id are required")
		return
	}
	var to []string
	seen := map[string]bool{}
	for _, jid := range req.To {
		if !strings.Contains(jid, "@") {
			jid += "@s.whatsapp.net"
		}
		switch {
		case jid == statusBroadcast:
			fail(http.StatusForbidden, "Status updates are read-only: reply to someone in your chat with them")
			return
		case strings.HasSuffix(jid, "@broadcast"):
			fail(http.StatusForbidden, "Broadcast lists aren't supported")
			return
		case strings.HasSuffix(jid, "@newsletter"):
			fail(http.StatusForbidden, "Channels are read-only: only the channel's admins can post")
			return
		}
		if !seen[jid] {
			seen[jid] = true
			to = append(to, jid)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	var src *Message
	for _, m := range s.msgs[req.ChatJID] {
		if m.ID == req.MessageID {
			src = m
		}
	}
	switch {
	case src == nil:
		fail(http.StatusBadRequest, "That message isn't stored on the bridge")
		return
	case src.ViewOnce:
		fail(http.StatusBadRequest, "View-once media can't be forwarded")
		return
	case strings.TrimSpace(src.Text) == "" && src.MediaType == "":
		fail(http.StatusBadRequest, "This message has nothing to forward")
		return
	}
	if reason := forwardLimit(src.ForwardingScore, to); reason != "" {
		fail(http.StatusBadRequest, reason)
		return
	}
	s.forwards = append(s.forwards, ForwardRecord{ChatJID: req.ChatJID, MessageID: req.MessageID, To: to})

	// Your own message that hadn't been forwarded goes as a plain copy
	score := src.ForwardingScore + 1
	if src.FromMe && src.ForwardingScore == 0 {
		score = 0
	}
	resp := whatsapp.ForwardResponse{Success: true}
	for _, jid := range to {
		if s.failForward[jid] {
			resp.Success = false
			resp.Results = append(resp.Results, whatsapp.ForwardResult{To: jid, Error: "you're no longer in this group"})
			continue
		}
		if _, ok := s.chats[jid]; !ok {
			s.chats[jid] = &Chat{JID: jid}
		}
		copied := s.add(Message{
			ChatJID: jid, Text: src.Text, Time: s.opts.Now(), FromMe: true,
			MediaType: src.MediaType, Filename: src.Filename, ForwardingScore: score,
		})
		resp.Results = append(resp.Results, whatsapp.ForwardResult{To: jid, ID: copied.ID, Timestamp: copied.Time.Unix()})
	}
	sent := 0
	for _, res := range resp.Results {
		if res.Error == "" {
			sent++
		}
	}
	resp.Message = fmt.Sprintf("Forwarded to %d of %d chats", sent, len(to))
	writeJSON(w, http.StatusOK, resp)
}
