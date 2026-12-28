package main

// Media downloads.
//
// WhatsApp keeps media encrypted on its CDN. A message carries the media's direct
// path, a CDN path whose query string (oh=, oe=) signs it and sets when it expires,
// plus the key and hashes to decrypt and check it. whatsmeow downloads from
// https://<host><direct path>&hash=…, so the direct path has to be kept exactly as
// WhatsApp sent it. After a few weeks the CDN drops the file (403, 404 or 410);
// your phone can then upload it again when asked with a media retry receipt.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/proto/waMmsRetry"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

var (
	// mediaDownloadTimeout bounds one download, including asking the phone to
	// upload expired media again.
	mediaDownloadTimeout = 5 * time.Minute
	// mediaRetryWait is how long the phone gets to answer a media retry receipt.
	mediaRetryWait = 45 * time.Second
	// decryptMediaRetry reads the phone's answer; tests replace it.
	decryptMediaRetry = whatsmeow.DecryptMediaRetryNotification
)

var (
	errMessageNotFound = errors.New("message not found")
	errNotMedia        = errors.New("this message has no media")
	errMediaIncomplete = errors.New("WhatsApp did not send what is needed to download this media")
)

// mediaClient is the part of the WhatsApp client that media downloads use.
type mediaClient interface {
	Download(ctx context.Context, msg whatsmeow.DownloadableMessage) ([]byte, error)
	SendMediaRetryReceipt(ctx context.Context, message *types.MessageInfo, mediaKey []byte) error
}

// mediaClientFor is the client as a mediaClient, or nil when there is no client.
func mediaClientFor(client *whatsmeow.Client) mediaClient {
	if client == nil {
		return nil
	}
	return client
}

// mediaDownloader saves message media under dir, one folder per chat.
type mediaDownloader struct {
	client  mediaClient
	store   *MessageStore
	retries *mediaRetries
	dir     string
	log     waLog.Logger
}

// mediaFile is a downloaded file: its type, the name to show and save it as, and
// where the bridge keeps it.
type mediaFile struct {
	Type, Filename, Path string
}

// Download saves a message's media and returns where it is. A file downloaded
// before is returned without downloading it again.
func (d *mediaDownloader) Download(ctx context.Context, messageID, chatJID string) (*mediaFile, error) {
	m, err := d.store.loadMedia(messageID, chatJID)
	if err != nil {
		return nil, err
	}
	// Before the cache and before anything is asked of WhatsApp
	if m.ViewOnce {
		return nil, errViewOnce
	}
	waType, ok := waMediaTypes[m.Type]
	if !ok {
		return nil, fmt.Errorf("can't download %s media", m.Type)
	}

	name := safeFilename(m.Filename, m.Type)
	localPath := filepath.Join(d.dir, safePathPart(chatJID), safePathPart(messageID)+"-"+name)
	absPath, err := filepath.Abs(localPath)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(localPath); err == nil && info.Size() > 0 {
		return &mediaFile{Type: m.Type, Filename: name, Path: absPath}, nil
	}

	directPath := m.DirectPath
	if directPath == "" {
		directPath = directPathFromURL(m.URL) // stored by an older bridge
	}
	if directPath == "" || len(m.MediaKey) == 0 || len(m.FileSHA256) == 0 || len(m.FileEncSHA256) == 0 {
		return nil, errMediaIncomplete
	}
	if d.client == nil {
		return nil, errors.New("not connected to WhatsApp")
	}

	ctx, cancel := context.WithTimeout(ctx, mediaDownloadTimeout)
	defer cancel()
	d.log.Infof("Downloading %s for message %s in chat %s", m.Type, messageID, chatJID)
	data, err := d.client.Download(ctx, m.ref(directPath, waType))
	if mediaExpired(err) {
		d.log.Infof("The %s in message %s has expired on WhatsApp's servers: asking your phone to upload it again", m.Type, messageID)
		newPath, rerr := d.reupload(ctx, m)
		if rerr != nil {
			d.log.Warnf("Could not get message %s's %s again: %v", messageID, m.Type, rerr)
			return nil, rerr
		}
		if err := d.store.SetDirectPath(messageID, chatJID, newPath); err != nil {
			d.log.Warnf("Failed to store the new media path of message %s: %v", messageID, err)
		}
		data, err = d.client.Download(ctx, m.ref(newPath, waType))
	}
	if err != nil {
		d.log.Warnf("Failed to download the %s in message %s: %v", m.Type, messageID, err)
		return nil, describeDownloadError(err)
	}
	if err := writeFileAtomic(localPath, data); err != nil {
		return nil, fmt.Errorf("could not save the file: %w", err)
	}
	d.log.Infof("Saved %s (%d bytes)", absPath, len(data))
	return &mediaFile{Type: m.Type, Filename: name, Path: absPath}, nil
}

// handleDownload serves POST /api/download. The download carries on when the
// client stops waiting (older TUIs gave up after 30 seconds), so asking again
// returns the finished file.
func (d *mediaDownloader) handleDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req DownloadMediaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request format", http.StatusBadRequest)
		return
	}
	if req.MessageID == "" || req.ChatJID == "" {
		http.Error(w, "Message ID and Chat JID are required", http.StatusBadRequest)
		return
	}

	file, err := d.Download(context.WithoutCancel(r.Context()), req.MessageID, req.ChatJID)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errMessageNotFound) || errors.Is(err, errNotMedia) {
			status = http.StatusNotFound
		}
		if errors.Is(err, errViewOnce) {
			status = http.StatusForbidden
		}
		writeJSON(w, status, DownloadMediaResponse{Success: false, Message: "Failed to download media: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, DownloadMediaResponse{
		Success:  true,
		Message:  fmt.Sprintf("Successfully downloaded %s media", file.Type),
		Filename: file.Filename,
		Path:     file.Path,
	})
}

// reupload asks the phone to upload expired media again and returns its new
// direct path.
func (d *mediaDownloader) reupload(ctx context.Context, m *storedMedia) (string, error) {
	if d.retries == nil {
		return "", describeDownloadError(whatsmeow.ErrMediaDownloadFailedWith404)
	}
	info, err := m.messageInfo()
	if err != nil {
		return "", err
	}
	answer, stop := d.retries.wait(types.MessageID(m.ID))
	defer stop()
	if err := d.client.SendMediaRetryReceipt(ctx, info, m.MediaKey); err != nil {
		return "", fmt.Errorf("this media has expired, and asking your phone for it failed: %w", err)
	}

	timer := time.NewTimer(mediaRetryWait)
	defer timer.Stop()
	select {
	case evt := <-answer:
		notif, err := decryptMediaRetry(evt, m.MediaKey)
		switch {
		case errors.Is(err, whatsmeow.ErrMediaNotAvailableOnPhone):
			return "", errors.New("this media has expired, and your phone no longer has it")
		case err != nil:
			return "", fmt.Errorf("this media has expired, and your phone's answer could not be read: %w", err)
		case notif.GetResult() != waMmsRetry.MediaRetryNotification_SUCCESS || notif.GetDirectPath() == "":
			if notif.GetResult() == waMmsRetry.MediaRetryNotification_NOT_FOUND {
				return "", errors.New("this media has expired, and your phone no longer has it")
			}
			return "", fmt.Errorf("this media has expired, and your phone could not upload it again (%s)",
				strings.ToLower(notif.GetResult().String()))
		}
		return notif.GetDirectPath(), nil
	case <-timer.C:
		return "", errors.New("this media has expired, and your phone did not answer: make sure it is online, then try again")
	case <-ctx.Done():
		return "", describeDownloadError(ctx.Err())
	}
}

// mediaExpired reports the CDN answers that mean the file is gone from it.
func mediaExpired(err error) bool {
	return errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith403) ||
		errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith404) ||
		errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith410)
}

// describeDownloadError turns a download error into a short reason for the TUI.
func describeDownloadError(err error) error {
	switch {
	case mediaExpired(err):
		return errors.New("this media has expired on WhatsApp's servers")
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("the download took longer than %s", mediaDownloadTimeout)
	case errors.Is(err, whatsmeow.ErrInvalidMediaHMAC), errors.Is(err, whatsmeow.ErrInvalidMediaEncSHA256),
		errors.Is(err, whatsmeow.ErrInvalidMediaSHA256):
		return errors.New("the downloaded file failed its integrity check")
	}
	return err
}

// ---- the stored media ----

var waMediaTypes = map[string]whatsmeow.MediaType{
	"image":    whatsmeow.MediaImage,
	"video":    whatsmeow.MediaVideo,
	"audio":    whatsmeow.MediaAudio,
	"document": whatsmeow.MediaDocument,
}

// storedMedia is what the bridge keeps about a message's media.
type storedMedia struct {
	ID, ChatJID                         string
	Type, Filename, URL, DirectPath     string
	MediaKey, FileSHA256, FileEncSHA256 []byte
	FileLength                          uint64
	Sender, SenderJID                   string
	IsFromMe                            bool
	ViewOnce                            bool
}

func (store *MessageStore) loadMedia(id, chatJID string) (*storedMedia, error) {
	m := &storedMedia{ID: id, ChatJID: chatJID}
	var mediaType, filename, mediaURL, directPath, sender, senderJID sql.NullString
	var fileLength sql.NullInt64
	var isFromMe sql.NullBool
	err := store.db.QueryRow(
		`SELECT media_type, filename, url, direct_path, media_key, file_sha256, file_enc_sha256,
			file_length, sender, sender_jid, is_from_me, view_once
		FROM messages WHERE id = ? AND chat_jid = ?`, id, chatJID,
	).Scan(&mediaType, &filename, &mediaURL, &directPath, &m.MediaKey, &m.FileSHA256, &m.FileEncSHA256,
		&fileLength, &sender, &senderJID, &isFromMe, &m.ViewOnce)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errMessageNotFound
	} else if err != nil {
		return nil, err
	}
	if mediaType.String == "" {
		return nil, errNotMedia
	}
	m.Type, m.Filename, m.URL, m.DirectPath = mediaType.String, filename.String, mediaURL.String, directPath.String
	m.Sender, m.SenderJID, m.IsFromMe = sender.String, senderJID.String, isFromMe.Bool
	if fileLength.Int64 > 0 {
		m.FileLength = uint64(fileLength.Int64)
	}
	return m, nil
}

// SetDirectPath records the CDN path of a message's media.
func (store *MessageStore) SetDirectPath(id, chatJID, directPath string) error {
	if directPath == "" {
		return nil
	}
	_, err := store.db.Exec("UPDATE messages SET direct_path = ? WHERE id = ? AND chat_jid = ?", directPath, id, chatJID)
	return err
}

// extractDirectPath is the direct path of the media extractMediaInfo found.
func extractDirectPath(msg *waProto.Message) string {
	switch {
	case msg.GetImageMessage() != nil:
		return msg.GetImageMessage().GetDirectPath()
	case msg.GetVideoMessage() != nil:
		return msg.GetVideoMessage().GetDirectPath()
	case msg.GetAudioMessage() != nil:
		return msg.GetAudioMessage().GetDirectPath()
	case msg.GetDocumentMessage() != nil:
		return msg.GetDocumentMessage().GetDirectPath()
	}
	return ""
}

// directPathFromURL turns a media URL into a direct path, keeping the signed query
// string the CDN checks.
func directPathFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Path == "" {
		return ""
	}
	p := u.EscapedPath()
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	return p
}

// messageInfo is what a media retry receipt needs to know about the message.
func (m *storedMedia) messageInfo() (*types.MessageInfo, error) {
	chat, err := types.ParseJID(m.ChatJID)
	if err != nil {
		return nil, fmt.Errorf("invalid chat %q: %w", m.ChatJID, err)
	}
	info := &types.MessageInfo{ID: types.MessageID(m.ID)}
	info.Chat = chat
	info.IsFromMe = m.IsFromMe
	info.IsGroup = chat.Server == types.GroupServer || chat.Server == types.BroadcastServer
	if info.IsGroup {
		info.Sender = senderJIDFrom(m.SenderJID, m.Sender)
		if info.Sender.IsEmpty() {
			return nil, errors.New("this media has expired, and its sender is unknown, so your phone can't be asked for it")
		}
	}
	return info, nil
}

// ref is the media as whatsmeow downloads it.
func (m *storedMedia) ref(directPath string, mediaType whatsmeow.MediaType) *mediaRef {
	return &mediaRef{
		directPath: directPath, mediaType: mediaType, mediaKey: m.MediaKey,
		fileSHA256: m.FileSHA256, fileEncSHA256: m.FileEncSHA256, fileLength: m.FileLength,
	}
}

// mediaRef implements whatsmeow.DownloadableMessage and MediaTypeable.
type mediaRef struct {
	directPath                          string
	mediaType                           whatsmeow.MediaType
	mediaKey, fileSHA256, fileEncSHA256 []byte
	fileLength                          uint64
}

func (r *mediaRef) GetDirectPath() string             { return r.directPath }
func (r *mediaRef) GetMediaKey() []byte               { return r.mediaKey }
func (r *mediaRef) GetFileSHA256() []byte             { return r.fileSHA256 }
func (r *mediaRef) GetFileEncSHA256() []byte          { return r.fileEncSHA256 }
func (r *mediaRef) GetFileLength() uint64             { return r.fileLength }
func (r *mediaRef) GetMediaType() whatsmeow.MediaType { return r.mediaType }

// ---- media retry answers ----

// mediaRetries hands the phone's answers to media retry receipts to the downloads
// waiting for them.
type mediaRetries struct {
	mu      sync.Mutex
	waiting map[types.MessageID][]chan *events.MediaRetry
}

// wait registers for the answer about a message; call stop when done.
func (r *mediaRetries) wait(id types.MessageID) (answer <-chan *events.MediaRetry, stop func()) {
	ch := make(chan *events.MediaRetry, 1)
	r.mu.Lock()
	if r.waiting == nil {
		r.waiting = map[types.MessageID][]chan *events.MediaRetry{}
	}
	r.waiting[id] = append(r.waiting[id], ch)
	r.mu.Unlock()
	return ch, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		list := r.waiting[id]
		for i, c := range list {
			if c == ch {
				list = append(list[:i], list[i+1:]...)
				break
			}
		}
		if len(list) == 0 {
			delete(r.waiting, id)
		} else {
			r.waiting[id] = list
		}
	}
}

// deliver passes an answer to every download waiting for it. It never blocks: it
// runs in whatsmeow's event handler.
func (r *mediaRetries) deliver(evt *events.MediaRetry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ch := range r.waiting[evt.MessageID] {
		select {
		case ch <- evt:
		default:
		}
	}
}

// ---- files ----

// maxFilenameBytes keeps saved names well under the usual 255-byte limit.
const maxFilenameBytes = 120

// safeFilename makes a file name chosen by the sender safe to save: no folders,
// no control or path characters, not hidden, and not too long. The extension is
// kept.
func safeFilename(name, mediaType string) string {
	name = invisibleRe.ReplaceAllString(name, "")
	name = strings.Map(func(r rune) rune {
		switch {
		case r < 0x20, r == 0x7f, r >= 0x80 && r < 0xa0, r == 0x202e, r == 0x202d,
			strings.ContainsRune(`/\:*?"<>|`, r):
			return '_'
		}
		return r
	}, name)
	name = strings.TrimLeft(strings.TrimSpace(name), ". ")
	if name == "" {
		name = mediaType
	}
	if len(name) <= maxFilenameBytes {
		return name
	}
	ext := filepath.Ext(name)
	if len(ext) > 16 {
		ext = ""
	}
	base := name[:len(name)-len(ext)]
	for len(base)+len(ext) > maxFilenameBytes || !utf8.ValidString(base) {
		base = base[:len(base)-1]
	}
	return base + ext
}

// safePathPart makes a chat or message ID usable as one path element.
func safePathPart(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', strings.ContainsRune("@.-_", r):
			return r
		}
		return '_'
	}, s)
	if s == "" || strings.HasPrefix(s, ".") {
		s = "_" + s
	}
	return s
}

// writeFileAtomic writes the file under a temporary name and renames it, so a
// download cut short never looks finished.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp.Name(), 0o644)
	}
	if werr == nil {
		werr = os.Rename(tmp.Name(), path)
	}
	if werr != nil {
		os.Remove(tmp.Name())
	}
	return werr
}
