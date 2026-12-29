package mockbridge

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/sanjeevik89/watui/internal/whatsapp"
)

// SendFileRecord is a file WaTUI asked the bridge to send.
type SendFileRecord struct {
	Recipient  string
	Filename   string
	Caption    string
	ReplyToID  string
	AsDocument bool
	Size       int64 // bytes received
}

// SentFiles lists the files WaTUI sent, in order.
func (s *Server) SentFiles() []SendFileRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SendFileRecord(nil), s.files...)
}

// maxMockFileBytes is WhatsApp's limit, as the bridge enforces it.
const maxMockFileBytes int64 = 2 << 30

// fileKind is how the bridge stores a file it sent: image, video, audio or
// document, from the name's extension.
func fileKind(name string, asDocument bool) string {
	if asDocument {
		return "document"
	}
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) {
	case "jpg", "jpeg", "png", "gif", "webp":
		return "image"
	case "mp4":
		return "video"
	case "ogg", "opus", "mp3", "m4a", "aac":
		return "audio"
	}
	return "document"
}

func (s *Server) handleSendFile(w http.ResponseWriter, r *http.Request) {
	fail := func(code int, msg string) {
		writeJSON(w, code, whatsapp.SendFileResponse{Success: false, Message: msg})
	}
	if r.Method != http.MethodPost {
		fail(http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/octet-stream" {
		fail(http.StatusForbidden, "the body must be the file's bytes (Content-Type: application/octet-stream)")
		return
	}
	q := r.URL.Query()
	rec := SendFileRecord{
		Recipient:  q.Get("recipient"),
		Filename:   filepath.Base(q.Get("filename")),
		Caption:    q.Get("caption"),
		ReplyToID:  q.Get("reply_to_id"),
		AsDocument: q.Get("as") == "document",
	}
	switch {
	case rec.Recipient == "":
		fail(http.StatusBadRequest, "recipient is required")
		return
	case q.Get("filename") == "":
		fail(http.StatusBadRequest, "filename is required")
		return
	}
	jid := rec.Recipient
	if !strings.Contains(jid, "@") {
		jid += "@s.whatsapp.net"
	}
	if reason := refusal(jid); reason != "" {
		fail(http.StatusForbidden, reason)
		return
	}
	switch {
	case r.ContentLength < 0:
		fail(http.StatusLengthRequired, "the request needs a Content-Length")
		return
	case r.ContentLength == 0:
		fail(http.StatusBadRequest, "the file is empty")
		return
	case r.ContentLength > maxMockFileBytes:
		fail(http.StatusRequestEntityTooLarge, "the file is larger than WhatsApp's 2 GB limit")
		return
	}
	n, err := io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, r.ContentLength))
	if err != nil || n != r.ContentLength {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(http.StatusRequestEntityTooLarge, "the file is larger than it said")
			return
		}
		fail(http.StatusBadRequest, "the file was cut short")
		return
	}
	rec.Size = n

	s.mu.Lock()
	s.files = append(s.files, rec)
	if _, ok := s.chats[jid]; !ok {
		s.chats[jid] = &Chat{JID: jid}
	}
	sent := Message{
		ChatJID: jid, Text: rec.Caption, Time: s.opts.Now(), FromMe: true,
		MediaType: fileKind(rec.Filename, rec.AsDocument), Filename: rec.Filename,
	}
	for _, m := range s.msgs[jid] {
		if rec.ReplyToID != "" && m.ID == rec.ReplyToID {
			sent.QuotedText, sent.QuotedFrom, sent.QuotedFromMe = preview(m), m.From, m.FromMe
		}
	}
	added := *s.add(sent)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, whatsapp.SendFileResponse{
		Success: true, Message: "Sent " + rec.Filename + " to " + rec.Recipient,
		ID: added.ID, Timestamp: added.Time.Unix(),
	})
}

// refusal says why nothing may be sent to jid, like the bridge's sendRefusal.
func refusal(jid string) string {
	switch {
	case jid == statusBroadcast:
		return "Status updates are read-only: reply to someone in your chat with them"
	case strings.HasSuffix(jid, "@broadcast"):
		return "Broadcast lists aren't supported"
	case strings.HasSuffix(jid, "@newsletter"):
		return "Channels are read-only: only the channel's admins can post"
	}
	return ""
}
