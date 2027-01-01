package main

// Sending files.
//
// POST /api/send-file takes the file's bytes as the request body
// (Content-Type: application/octet-stream) and what to do with them in the query
// string, so WaTUI can send a file wherever the bridge runs: through an ssh
// tunnel, or in a container whose disk the TUI doesn't share. The body is never
// held in memory whole, except a photo (for its thumbnail) or a voice note (for its
// length and waveform), both small: everything else streams to WhatsApp through a
// temporary file, which whatsmeow needs to encrypt it.
//
// /api/send's media_path (a file on the bridge's own disk) uses the same builder.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // registers GIF for image.Decode and image.DecodeConfig
	"image/jpeg"
	_ "image/png" // registers PNG
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

const sendFilePath = "/api/send-file"

var (
	// maxSendFileBytes is the largest file the bridge accepts: WhatsApp's limit
	// for documents.
	maxSendFileBytes int64 = 2 << 30
	// maxImageInMemory is the largest photo read whole to make its thumbnail;
	// bigger ones are sent without one.
	maxImageInMemory int64 = 25 << 20
	// maxVoiceInMemory is the largest Ogg file analysed as a voice note; bigger
	// ones are sent as documents.
	maxVoiceInMemory int64 = 16 << 20
	// imageHeadBytes is how much of a photo is read to find its width and height.
	imageHeadBytes = 1 << 20
	// uploadTempDir holds the encrypted copy whatsmeow makes while uploading.
	uploadTempDir = filepath.Join("store", "uploads")
)

// thumbnailSize is the longer side of a photo's thumbnail, in pixels.
const thumbnailSize = 72

// Why a recipient can't be sent to, in the words WaTUI uses for the same chats.
const (
	statusReadOnly   = "Status updates are read-only: reply to someone in your chat with them"
	channelReadOnly  = "Channels are read-only: only the channel's admins can post"
	broadcastNoLists = "Broadcast lists aren't supported"
)

// sendRefusal says why a message can't be sent to to, or "" if it can. A message
// to status@broadcast would post a status to all your contacts, and a channel
// takes posts only from its admins.
func sendRefusal(to types.JID) string {
	switch to.Server {
	case types.BroadcastServer:
		if to.User == types.StatusBroadcastJID.User {
			return statusReadOnly
		}
		return broadcastNoLists
	case types.NewsletterServer:
		return channelReadOnly
	}
	return ""
}

// parseRecipient reads a recipient as /api/send takes it: a JID, or a phone
// number for a direct chat.
func parseRecipient(recipient string) (types.JID, error) {
	if strings.Contains(recipient, "@") {
		jid, err := types.ParseJID(recipient)
		if err != nil {
			return types.EmptyJID, fmt.Errorf("Error parsing JID: %v", err)
		}
		if jid.User == "" || jid.Server == "" {
			return types.EmptyJID, fmt.Errorf("Error parsing JID: %q names no chat", recipient)
		}
		return jid, nil
	}
	return types.JID{User: recipient, Server: types.DefaultUserServer}, nil
}

// mediaKind is how a file is sent.
type mediaKind int

const (
	kindDocument mediaKind = iota
	kindImage
	kindVideo
	kindAudio // an audio file, played in the chat
	kindVoice // a voice note (Ogg Opus), with its length and waveform
)

// waType is the media type whatsmeow encrypts and uploads the file as.
func (k mediaKind) waType() whatsmeow.MediaType {
	switch k {
	case kindImage:
		return whatsmeow.MediaImage
	case kindVideo:
		return whatsmeow.MediaVideo
	case kindAudio, kindVoice:
		return whatsmeow.MediaAudio
	}
	return whatsmeow.MediaDocument
}

// stored is the media_type the message is stored with, as for received media.
func (k mediaKind) stored() string {
	switch k {
	case kindImage:
		return "image"
	case kindVideo:
		return "video"
	case kindAudio, kindVoice:
		return "audio"
	}
	return "document"
}

// mediaPlan is how a file will be sent: its kind, mimetype and name.
type mediaPlan struct {
	Kind     mediaKind
	Mimetype string
	Filename string
}

// planMedia picks how to send a file from its name. Phones play MP4 video and
// show JPEG, PNG, GIF and WebP photos; other video (MOV, AVI, MKV) goes as a
// document, like anything unknown. asDocument sends any file as a document, so
// it keeps its name and isn't compressed.
func planMedia(filename string, asDocument bool) mediaPlan {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	if !asDocument {
		switch ext {
		case "jpg", "jpeg":
			return mediaPlan{kindImage, "image/jpeg", filename}
		case "png":
			return mediaPlan{kindImage, "image/png", filename}
		case "gif":
			return mediaPlan{kindImage, "image/gif", filename}
		case "webp":
			return mediaPlan{kindImage, "image/webp", filename}
		case "mp4":
			return mediaPlan{kindVideo, "video/mp4", filename}
		case "ogg", "opus":
			return mediaPlan{kindVoice, "audio/ogg; codecs=opus", filename}
		case "mp3":
			return mediaPlan{kindAudio, "audio/mpeg", filename}
		case "m4a":
			return mediaPlan{kindAudio, "audio/mp4", filename}
		case "aac":
			return mediaPlan{kindAudio, "audio/aac", filename}
		}
	}
	return mediaPlan{kindDocument, documentMimetype(ext), filename}
}

// documentMimetype is the type a phone uses to pick an app for a document, from
// its extension, without parameters such as a charset.
func documentMimetype(ext string) string {
	if ext != "" {
		if t := mime.TypeByExtension("." + ext); t != "" {
			if i := strings.IndexByte(t, ';'); i >= 0 {
				t = t[:i]
			}
			if t = strings.TrimSpace(t); t != "" {
				return t
			}
		}
	}
	return "application/octet-stream"
}

// mediaExtras are what is learned from a file's bytes for its message.
type mediaExtras struct {
	Width, Height uint32
	Thumbnail     []byte // JPEG
	Seconds       uint32
	Waveform      []byte
}

// mediaUploader is the part of the WhatsApp client that uploads media.
type mediaUploader interface {
	Upload(ctx context.Context, plaintext []byte, appInfo whatsmeow.MediaType) (whatsmeow.UploadResponse, error)
	UploadReader(ctx context.Context, plaintext io.Reader, tempFile io.ReadWriteSeeker, appInfo whatsmeow.MediaType) (whatsmeow.UploadResponse, error)
}

// errShortFile is a body that ended before its Content-Length.
var errShortFile = errors.New("the file was cut short")

// uploadMedia uploads size bytes read from r as plan says. A photo up to
// maxImageInMemory is read whole for its thumbnail; a larger one still gets its
// width and height from its first bytes. A voice note is read whole for its
// length and waveform, and goes as a document if it's too big or isn't Ogg Opus.
// Everything else streams through a temporary file in tmpDir. plan.Kind may
// change.
func uploadMedia(ctx context.Context, up mediaUploader, plan *mediaPlan, r io.Reader, size int64, tmpDir string) (whatsmeow.UploadResponse, mediaExtras, error) {
	var extras mediaExtras
	switch plan.Kind {
	case kindVoice:
		if size > maxVoiceInMemory {
			*plan = mediaPlan{kindDocument, "audio/ogg", plan.Filename}
			break
		}
		data, err := readExactly(r, size)
		if err != nil {
			return whatsmeow.UploadResponse{}, extras, err
		}
		seconds, waveform, err := analyzeOggOpus(data)
		if err != nil {
			*plan = mediaPlan{kindDocument, "audio/ogg", plan.Filename}
		} else {
			extras.Seconds, extras.Waveform = seconds, waveform
		}
		resp, err := up.Upload(ctx, data, plan.Kind.waType())
		return resp, extras, err
	case kindImage:
		br := bufio.NewReaderSize(r, imageHeadBytes)
		head, _ := br.Peek(imageHeadBytes) // fewer bytes when the photo is smaller
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(head)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
			extras.Width, extras.Height = uint32(cfg.Width), uint32(cfg.Height)
		}
		if size <= maxImageInMemory {
			data, err := readExactly(br, size)
			if err != nil {
				return whatsmeow.UploadResponse{}, extras, err
			}
			extras.Thumbnail = jpegThumbnail(data)
			resp, err := up.Upload(ctx, data, plan.Kind.waType())
			return resp, extras, err
		}
		r = br
	}
	resp, err := streamUpload(ctx, up, r, size, plan.Kind.waType(), tmpDir)
	return resp, extras, err
}

// readExactly reads size bytes, the whole file.
func readExactly(r io.Reader, size int64) ([]byte, error) {
	data := make([]byte, size)
	if _, err := io.ReadFull(r, data); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			return nil, errShortFile
		}
		return nil, err
	}
	return data, nil
}

// streamUpload uploads r through a temporary file for the encrypted copy, which
// is removed afterwards. The upload must be size bytes long.
func streamUpload(ctx context.Context, up mediaUploader, r io.Reader, size int64, waType whatsmeow.MediaType, tmpDir string) (whatsmeow.UploadResponse, error) {
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return whatsmeow.UploadResponse{}, err
	}
	tmp, err := os.CreateTemp(tmpDir, "upload-*")
	if err != nil {
		return whatsmeow.UploadResponse{}, err
	}
	defer func() {
		tmp.Close()
		os.Remove(tmp.Name())
	}()
	counted := &countingReader{r: r}
	resp, err := up.UploadReader(ctx, counted, tmp, waType)
	if err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return resp, errShortFile
		}
		return resp, err
	}
	if counted.n != size {
		return resp, errShortFile
	}
	return resp, nil
}

// countingReader counts the bytes read through it.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// jpegThumbnail is a small JPEG of a photo, its longer side thumbnailSize pixels
// (smaller photos keep their size), with transparency on white. nil when the
// photo can't be decoded, such as WebP, which Go's standard library doesn't read.
func jpegThumbnail(data []byte) []byte {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	tw, th := w, h
	if w > thumbnailSize || h > thumbnailSize {
		if w >= h {
			tw, th = thumbnailSize, max(1, h*thumbnailSize/w)
		} else {
			tw, th = max(1, w*thumbnailSize/h), thumbnailSize
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	for y := 0; y < th; y++ {
		y0, y1 := b.Min.Y+y*h/th, b.Min.Y+(y+1)*h/th
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < tw; x++ {
			x0, x1 := b.Min.X+x*w/tw, b.Min.X+(x+1)*w/tw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			dst.Set(x, y, averageOnWhite(src, x0, y0, x1, y1))
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 70}); err != nil {
		return nil
	}
	return buf.Bytes()
}

// averageOnWhite is the average colour of up to 8×8 pixels spread over the
// rectangle, drawn on white.
func averageOnWhite(src image.Image, x0, y0, x1, y1 int) color.Color {
	stepX, stepY := max(1, (x1-x0)/8), max(1, (y1-y0)/8)
	var r, g, b, n uint64
	for y := y0; y < y1; y += stepY {
		for x := x0; x < x1; x += stepX {
			cr, cg, cb, ca := src.At(x, y).RGBA() // alpha-premultiplied
			white := uint64(0xffff - ca)
			r += uint64(cr) + white
			g += uint64(cg) + white
			b += uint64(cb) + white
			n++
		}
	}
	return color.RGBA64{R: uint16(r / n), G: uint16(g / n), B: uint16(b / n), A: 0xffff}
}

// buildMediaMessage is the message that sends an uploaded file, with its caption.
func buildMediaMessage(plan mediaPlan, up whatsmeow.UploadResponse, caption string, extras mediaExtras) *waProto.Message {
	optional := func(s string) *string {
		if s == "" {
			return nil
		}
		return proto.String(s)
	}
	dims := func(v uint32) *uint32 {
		if v == 0 {
			return nil
		}
		return proto.Uint32(v)
	}
	switch plan.Kind {
	case kindImage:
		return &waProto.Message{ImageMessage: &waProto.ImageMessage{
			Caption: optional(caption), Mimetype: proto.String(plan.Mimetype),
			URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
			FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
			Width: dims(extras.Width), Height: dims(extras.Height), JPEGThumbnail: extras.Thumbnail,
		}}
	case kindVideo:
		return &waProto.Message{VideoMessage: &waProto.VideoMessage{
			Caption: optional(caption), Mimetype: proto.String(plan.Mimetype),
			URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
			FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
			StreamingSidecar: up.StreamingSidecar,
		}}
	case kindAudio, kindVoice:
		voice := plan.Kind == kindVoice
		msg := &waProto.AudioMessage{
			Mimetype: proto.String(plan.Mimetype),
			URL:      proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
			FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
			PTT: proto.Bool(voice),
		}
		if voice {
			msg.Seconds = proto.Uint32(extras.Seconds)
			msg.Waveform = extras.Waveform
		}
		return &waProto.Message{AudioMessage: msg}
	}
	return &waProto.Message{DocumentMessage: &waProto.DocumentMessage{
		FileName: proto.String(plan.Filename), Title: proto.String(plan.Filename),
		Caption: optional(caption), Mimetype: proto.String(plan.Mimetype),
		URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
	}}
}

// sentMedia is the media of a message you sent, kept so it can be downloaded later.
type sentMedia struct {
	Type, Filename string
	Upload         whatsmeow.UploadResponse
}

// storeSent keeps a message you sent so it shows in /api/messages and
// /api/updates (whatsmeow doesn't echo your own sends back), with its media's
// keys and direct path so `d` can download it, and who it mentioned, so the
// "@<number>" in its text reads back as "@Name". Sending from here means the chat
// has been read.
func (store *MessageStore) storeSent(own, chat types.JID, id types.MessageID, ts time.Time, text string, media *sentMedia, quote quoteInfo, mentioned []string) error {
	chatJID := chat.String()
	if err := store.StoreChat(chatJID, "", ts); err != nil {
		return fmt.Errorf("store chat: %w", err)
	}
	var mediaType, filename, url string
	var key, sha, encSHA []byte
	var length uint64
	if media != nil {
		mediaType, filename = media.Type, media.Filename
		url, key, sha, encSHA, length = media.Upload.URL, media.Upload.MediaKey, media.Upload.FileSHA256, media.Upload.FileEncSHA256, media.Upload.FileLength
	}
	if err := store.StoreMessage(id, chatJID, own.User, text, ts, true, mediaType, filename, url, key, sha, encSHA, length); err != nil {
		return fmt.Errorf("store message: %w", err)
	}
	if err := store.SetMessageExtras(id, chatJID, quote, own.ToNonAD().String(), ""); err != nil {
		return fmt.Errorf("store quote: %w", err)
	}
	if len(mentioned) > 0 {
		if err := store.SetMessageMentions(id, chatJID, mentionInfo{JIDs: mentioned}); err != nil {
			return fmt.Errorf("store mentions: %w", err)
		}
	}
	if media != nil && media.Upload.DirectPath != "" {
		if err := store.SetDirectPath(id, chatJID, media.Upload.DirectPath); err != nil {
			return fmt.Errorf("store direct path: %w", err)
		}
	}
	return store.SetUnread(chatJID, 0)
}

// messageSender is the part of the WhatsApp client that sends files.
type messageSender interface {
	mediaUploader
	IsConnected() bool
	SendMessage(ctx context.Context, to types.JID, message *waProto.Message, extra ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error)
}

// fileSender serves POST /api/send-file.
type fileSender struct {
	client messageSender // nil when there is no client
	own    func() types.JID
	store  *MessageStore
	tmpDir string
	log    waLog.Logger
}

func newFileSender(client *whatsmeow.Client, store *MessageStore, log waLog.Logger) *fileSender {
	s := &fileSender{store: store, tmpDir: uploadTempDir, log: log, own: func() types.JID { return types.EmptyJID }}
	if client != nil {
		s.client = client
		s.own = func() types.JID {
			if client.Store.ID == nil {
				return types.EmptyJID
			}
			return *client.Store.ID
		}
	}
	return s
}

// SendFileResponse is /api/send-file's answer: the new message's ID and time
// when it was sent.
type SendFileResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	ID        string `json:"id,omitempty"`
	Timestamp int64  `json:"timestamp,omitempty"`
}

// cleanFilename is the name a file is sent with: the last part of what was given,
// trimmed. "" when nothing usable is left.
func cleanFilename(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	if name == "." || name == ".." || name == "/" {
		return ""
	}
	return name
}

// handleSendFile serves POST /api/send-file?recipient=…&filename=…[&caption=…]
// [&reply_to_id=…][&as=auto|document] with the file's bytes as the body.
func (s *fileSender) handleSendFile(w http.ResponseWriter, r *http.Request) {
	answer := func(status int, msg string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(SendFileResponse{Success: false, Message: msg})
	}
	if r.Method != http.MethodPost {
		answer(http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	q := r.URL.Query()
	recipient := strings.TrimSpace(q.Get("recipient"))
	filename := cleanFilename(q.Get("filename"))
	caption := q.Get("caption")
	replyToID := q.Get("reply_to_id")
	as := q.Get("as")
	switch {
	case recipient == "":
		answer(http.StatusBadRequest, "recipient is required")
		return
	case filename == "":
		answer(http.StatusBadRequest, "filename is required")
		return
	case as != "" && as != "auto" && as != "document":
		answer(http.StatusBadRequest, `as must be "auto" or "document"`)
		return
	}
	to, err := parseRecipient(recipient)
	if err != nil {
		answer(http.StatusBadRequest, err.Error())
		return
	}
	if reason := sendRefusal(to); reason != "" {
		s.log.Warnf("Refused sending %s to %s: %s", filename, to, reason)
		answer(http.StatusForbidden, reason)
		return
	}
	switch {
	case r.ContentLength < 0:
		answer(http.StatusLengthRequired, "Content-Length is required")
		return
	case r.ContentLength == 0:
		answer(http.StatusBadRequest, "the file is empty")
		return
	case r.ContentLength > maxSendFileBytes:
		answer(http.StatusRequestEntityTooLarge, fmt.Sprintf("the file is larger than WhatsApp's %s limit", humanSize(maxSendFileBytes)))
		return
	}
	if s.client == nil || !s.client.IsConnected() {
		answer(http.StatusServiceUnavailable, "Not connected to WhatsApp")
		return
	}

	ctx := r.Context()
	var quote quoteInfo
	var reply *waProto.ContextInfo
	if replyToID != "" {
		ci, text, err := replyContextFor(s.own(), s.store, to, replyToID)
		if err != nil {
			answer(http.StatusBadRequest, fmt.Sprintf("Error building reply: %v", err))
			return
		}
		reply = ci
		quote = quoteInfo{Text: text, ID: replyToID, SenderJID: ci.GetParticipant()}
	}

	plan := planMedia(filename, as == "document")
	size := r.ContentLength
	body := http.MaxBytesReader(w, r.Body, maxSendFileBytes)
	up, extras, err := uploadMedia(ctx, s.client, &plan, body, size, s.tmpDir)
	if err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			answer(http.StatusRequestEntityTooLarge, fmt.Sprintf("the file is larger than WhatsApp's %s limit", humanSize(maxSendFileBytes)))
		case errors.Is(err, errShortFile):
			answer(http.StatusBadRequest, errShortFile.Error())
		default:
			s.log.Warnf("Failed to upload %s for %s: %v", filename, to, err)
			answer(http.StatusInternalServerError, fmt.Sprintf("Error uploading media: %v", err))
		}
		return
	}
	msg := buildMediaMessage(plan, up, caption, extras)
	attachContext(msg, reply)

	resp, err := s.client.SendMessage(ctx, to, msg)
	if err != nil {
		s.log.Warnf("Failed to send %s to %s: %v", filename, to, err)
		answer(http.StatusInternalServerError, fmt.Sprintf("Error sending message: %v", err))
		return
	}
	s.log.Infof("Sent %s %s (%s) to %s", plan.Kind.stored(), filename, humanSize(size), to)
	if own := s.own(); !own.IsEmpty() && s.store != nil {
		media := &sentMedia{Type: plan.Kind.stored(), Filename: filename, Upload: up}
		if err := s.store.storeSent(own, to, resp.ID, resp.Timestamp, caption, media, quote, nil); err != nil {
			s.log.Warnf("Failed to store sent message %s: %v", resp.ID, err)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(SendFileResponse{
		Success: true, Message: fmt.Sprintf("Sent %s to %s", filename, recipient),
		ID: resp.ID, Timestamp: resp.Timestamp.Unix(),
	})
}

// humanSize is a byte count for people: 512 B, 2.1 MB, 2 GB.
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	v := float64(n) / float64(div)
	s := fmt.Sprintf("%.1f", v)
	s = strings.TrimSuffix(s, ".0")
	return s + " " + string("KMGTPE"[exp]) + "B"
}
