package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"
)

// fakeSender records uploads and sends instead of talking to WhatsApp.
type fakeSender struct {
	mu        sync.Mutex
	offline   bool
	uploadErr error
	sendErr   error
	uploads   []fakeUpload
	sent      []fakeSent
}

type fakeUpload struct {
	data     []byte
	streamed bool // through UploadReader, not Upload
	waType   whatsmeow.MediaType
	tempFile string
}

type fakeSent struct {
	to  types.JID
	msg *waProto.Message
}

func uploadResponse(data []byte, waType whatsmeow.MediaType) whatsmeow.UploadResponse {
	resp := whatsmeow.UploadResponse{
		URL: "https://mmg.whatsapp.net/v/t62.7119-24/sent?oh=sig&oe=exp", DirectPath: "/v/t62.7119-24/sent?oh=sig&oe=exp",
		MediaKey: []byte("sent-key"), FileSHA256: []byte("sent-sha"), FileEncSHA256: []byte("sent-enc"),
		FileLength: uint64(len(data)),
	}
	if waType == whatsmeow.MediaVideo {
		resp.StreamingSidecar = []byte("sidecar")
	}
	return resp
}

func (f *fakeSender) IsConnected() bool { return !f.offline }

func (f *fakeSender) Upload(_ context.Context, data []byte, waType whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uploads = append(f.uploads, fakeUpload{data: data, waType: waType})
	if f.uploadErr != nil {
		return whatsmeow.UploadResponse{}, f.uploadErr
	}
	return uploadResponse(data, waType), nil
}

func (f *fakeSender) UploadReader(_ context.Context, r io.Reader, tmp io.ReadWriteSeeker, waType whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return whatsmeow.UploadResponse{}, err
	}
	tmp.Write([]byte("encrypted")) // as whatsmeow does
	name := ""
	if file, ok := tmp.(*os.File); ok {
		name = file.Name()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uploads = append(f.uploads, fakeUpload{data: data, streamed: true, waType: waType, tempFile: name})
	if f.uploadErr != nil {
		return whatsmeow.UploadResponse{}, f.uploadErr
	}
	return uploadResponse(data, waType), nil
}

func (f *fakeSender) SendMessage(_ context.Context, to types.JID, msg *waProto.Message, _ ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, fakeSent{to: to, msg: msg})
	if f.sendErr != nil {
		return whatsmeow.SendResponse{}, f.sendErr
	}
	return whatsmeow.SendResponse{ID: "SENT1", Timestamp: time.Unix(1767000000, 0)}, nil
}

var ownJID = types.NewJID("15550001111", types.DefaultUserServer)

const dmPriya = "15550002222@s.whatsapp.net"

func newSendFileTest(t *testing.T) (*fileSender, *fakeSender, *MessageStore) {
	t.Helper()
	s := newTestStore(t)
	f := &fakeSender{}
	return &fileSender{client: f, own: func() types.JID { return ownJID }, store: s, tmpDir: t.TempDir(), log: waLog.Noop}, f, s
}

// postFile sends data to /api/send-file with the given query.
func postFile(t *testing.T, s *fileSender, query url.Values, body io.Reader, length int64) (*httptest.ResponseRecorder, SendFileResponse) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, sendFilePath+"?"+query.Encode(), body)
	r.Header.Set("Content-Type", "application/octet-stream")
	r.ContentLength = length
	rec := httptest.NewRecorder()
	s.handleSendFile(rec, r)
	var resp SendFileResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response %q is not JSON: %v", rec.Body.String(), err)
	}
	return rec, resp
}

func sendQuery(recipient, filename string, extra ...string) url.Values {
	q := url.Values{"recipient": {recipient}, "filename": {filename}}
	for i := 0; i+1 < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	return q
}

// pngImage is a w×h PNG: opaque red on the left half, transparent on the right.
func pngImage(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w/2; x++ {
			img.Set(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// oggOpus is a minimal Ogg Opus file lasting seconds: an OpusHead page, then a
// page whose granule position (48 kHz samples) ends it.
func oggOpus(seconds int) []byte {
	page := func(granule uint64, seq uint32, payload []byte) []byte {
		h := make([]byte, 27)
		copy(h, "OggS")
		binary.LittleEndian.PutUint64(h[6:14], granule)
		binary.LittleEndian.PutUint32(h[18:22], seq)
		h[26] = 1
		return append(append(h, byte(len(payload))), payload...)
	}
	head := append([]byte("OpusHead"), 1, 1, 0, 0, 0x80, 0xbb, 0, 0, 0, 0, 0)
	return append(page(0, 0, head), page(uint64(seconds)*48000, 1, []byte("abc"))...)
}

// storedRow is what the store kept for a sent message.
type storedRow struct {
	mediaType, filename, url, content, directPath string
	key, sha, encSHA                              []byte
	length                                        int64
	fromMe                                        bool
}

func loadRow(t *testing.T, s *MessageStore, id, chat string) storedRow {
	t.Helper()
	var r storedRow
	err := s.db.QueryRow(`SELECT COALESCE(media_type,''), COALESCE(filename,''), COALESCE(url,''), COALESCE(content,''),
		COALESCE(direct_path,''), media_key, file_sha256, file_enc_sha256, COALESCE(file_length,0), is_from_me
		FROM messages WHERE id = ? AND chat_jid = ?`, id, chat).
		Scan(&r.mediaType, &r.filename, &r.url, &r.content, &r.directPath, &r.key, &r.sha, &r.encSHA, &r.length, &r.fromMe)
	if err != nil {
		t.Fatalf("load %s: %v", id, err)
	}
	return r
}

func dirEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestPlanMedia(t *testing.T) {
	cases := []struct {
		name       string
		asDocument bool
		kind       mediaKind
		mimetype   string
	}{
		{"beach.JPG", false, kindImage, "image/jpeg"},
		{"beach.jpeg", false, kindImage, "image/jpeg"},
		{"chart.png", false, kindImage, "image/png"},
		{"wave.gif", false, kindImage, "image/gif"},
		{"sticker.webp", false, kindImage, "image/webp"},
		{"clip.mp4", false, kindVideo, "video/mp4"},
		{"clip.mov", false, kindDocument, "video/quicktime"},
		{"note.ogg", false, kindVoice, "audio/ogg; codecs=opus"},
		{"note.opus", false, kindVoice, "audio/ogg; codecs=opus"},
		{"song.mp3", false, kindAudio, "audio/mpeg"},
		{"song.m4a", false, kindAudio, "audio/mp4"},
		{"song.aac", false, kindAudio, "audio/aac"},
		{"report.pdf", false, kindDocument, "application/pdf"},
		{"style.css", false, kindDocument, "text/css"}, // without "; charset=utf-8"
		{"archive.qqzz", false, kindDocument, "application/octet-stream"},
		{"README", false, kindDocument, "application/octet-stream"},
		{"beach.jpg", true, kindDocument, "image/jpeg"},
		{"clip.mp4", true, kindDocument, "video/mp4"},
	}
	for _, c := range cases {
		got := planMedia(c.name, c.asDocument)
		if c.name == "clip.mov" && got.Kind == kindDocument && got.Mimetype != c.mimetype {
			// .mov's type comes from the system's MIME table, which may not list it
			if got.Mimetype != "application/octet-stream" {
				t.Errorf("%s: mimetype %q", c.name, got.Mimetype)
			}
			continue
		}
		if got.Kind != c.kind || got.Mimetype != c.mimetype || got.Filename != c.name {
			t.Errorf("planMedia(%q, %v) = %+v, want kind %d %q", c.name, c.asDocument, got, c.kind, c.mimetype)
		}
	}
}

func TestSendRefusal(t *testing.T) {
	parse := func(s string) types.JID {
		jid, err := types.ParseJID(s)
		if err != nil {
			t.Fatalf("ParseJID(%q): %v", s, err)
		}
		return jid
	}
	refused := map[string]string{
		"status@broadcast":              statusReadOnly,
		"1234567890@broadcast":          broadcastNoLists,
		"120363000000000099@newsletter": channelReadOnly,
	}
	for jid, want := range refused {
		if got := sendRefusal(parse(jid)); got != want {
			t.Errorf("sendRefusal(%s) = %q, want %q", jid, got, want)
		}
	}
	for _, jid := range []string{dmPriya, "123456789@lid", "120363000000000001@g.us"} {
		if got := sendRefusal(parse(jid)); got != "" {
			t.Errorf("sendRefusal(%s) = %q, want it allowed", jid, got)
		}
	}
}

func TestJPEGThumbnail(t *testing.T) {
	thumb := jpegThumbnail(pngImage(t, 400, 200))
	img, err := jpeg.Decode(bytes.NewReader(thumb))
	if err != nil {
		t.Fatalf("thumbnail is not a JPEG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 72 || b.Dy() != 36 {
		t.Fatalf("thumbnail is %dx%d, want 72x36", b.Dx(), b.Dy())
	}
	r, g, b, _ := img.At(10, 18).RGBA()
	if r < 0xd000 || g > 0x3000 || b > 0x3000 {
		t.Errorf("left side %x %x %x, want red", r, g, b)
	}
	r, g, b, _ = img.At(60, 18).RGBA()
	if r < 0xe000 || g < 0xe000 || b < 0xe000 {
		t.Errorf("transparent side %x %x %x, want white", r, g, b)
	}

	tall := jpegThumbnail(pngImage(t, 100, 400))
	if img, _ := jpeg.Decode(bytes.NewReader(tall)); img == nil || img.Bounds().Dx() != 18 || img.Bounds().Dy() != 72 {
		t.Errorf("a tall photo's thumbnail should be 18x72")
	}
	small := jpegThumbnail(pngImage(t, 10, 6))
	if img, _ := jpeg.Decode(bytes.NewReader(small)); img == nil || img.Bounds().Dx() != 10 || img.Bounds().Dy() != 6 {
		t.Errorf("a photo smaller than a thumbnail keeps its size")
	}
	if jpegThumbnail([]byte("not an image")) != nil {
		t.Errorf("undecodable data should have no thumbnail")
	}
}

func TestSendFileSendsAPhotoWithItsSizeAndThumbnail(t *testing.T) {
	s, f, store := newSendFileTest(t)
	data := pngImage(t, 400, 200)
	rec, resp := postFile(t, s, sendQuery(dmPriya, "chart.png", "caption", "Q3 numbers"), bytes.NewReader(data), int64(len(data)))
	if rec.Code != http.StatusOK || !resp.Success || resp.ID != "SENT1" || resp.Timestamp != 1767000000 {
		t.Fatalf("status %d, response %+v", rec.Code, resp)
	}
	if len(f.uploads) != 1 || f.uploads[0].streamed || !bytes.Equal(f.uploads[0].data, data) || f.uploads[0].waType != whatsmeow.MediaImage {
		t.Fatalf("uploads %+v, want the photo uploaded whole as an image", f.uploads)
	}
	if len(f.sent) != 1 || f.sent[0].to.String() != dmPriya {
		t.Fatalf("sent %+v", f.sent)
	}
	img := f.sent[0].msg.GetImageMessage()
	if img == nil {
		t.Fatalf("sent %v, want an image message", f.sent[0].msg)
	}
	if img.GetWidth() != 400 || img.GetHeight() != 200 || len(img.GetJPEGThumbnail()) == 0 {
		t.Errorf("image %dx%d, thumbnail %d bytes", img.GetWidth(), img.GetHeight(), len(img.GetJPEGThumbnail()))
	}
	if img.GetCaption() != "Q3 numbers" || img.GetMimetype() != "image/png" || img.GetDirectPath() == "" || string(img.GetMediaKey()) != "sent-key" {
		t.Errorf("image message %v", img)
	}

	row := loadRow(t, store, "SENT1", dmPriya)
	want := storedRow{mediaType: "image", filename: "chart.png", content: "Q3 numbers", fromMe: true,
		url: "https://mmg.whatsapp.net/v/t62.7119-24/sent?oh=sig&oe=exp", directPath: "/v/t62.7119-24/sent?oh=sig&oe=exp",
		key: []byte("sent-key"), sha: []byte("sent-sha"), encSHA: []byte("sent-enc"), length: int64(len(data))}
	if row.mediaType != want.mediaType || row.filename != want.filename || row.content != want.content || !row.fromMe ||
		row.url != want.url || row.directPath != want.directPath || !bytes.Equal(row.key, want.key) ||
		!bytes.Equal(row.sha, want.sha) || !bytes.Equal(row.encSHA, want.encSHA) || row.length != want.length {
		t.Errorf("stored %+v, want %+v", row, want)
	}
}

func TestABigPhotoStreamsAndKeepsItsSize(t *testing.T) {
	s, f, _ := newSendFileTest(t)
	defer func(old int64) { maxImageInMemory = old }(maxImageInMemory)
	data := pngImage(t, 300, 150)
	maxImageInMemory = int64(len(data)) - 1
	rec, _ := postFile(t, s, sendQuery(dmPriya, "big.png"), bytes.NewReader(data), int64(len(data)))
	if rec.Code != http.StatusOK || len(f.uploads) != 1 || !f.uploads[0].streamed || !bytes.Equal(f.uploads[0].data, data) {
		t.Fatalf("status %d, uploads %+v: want the photo streamed whole", rec.Code, f.uploads)
	}
	img := f.sent[0].msg.GetImageMessage()
	if img.GetWidth() != 300 || img.GetHeight() != 150 || img.GetJPEGThumbnail() != nil {
		t.Errorf("image %dx%d with %d thumbnail bytes, want 300x150 without one", img.GetWidth(), img.GetHeight(), len(img.GetJPEGThumbnail()))
	}
}

func TestSendFileStreamsADocumentAndItCanBeDownloaded(t *testing.T) {
	s, f, store := newSendFileTest(t)
	data := []byte("%PDF-1.7 a small report")
	rec, resp := postFile(t, s, sendQuery(dmPriya, "Q3 report.pdf", "caption", "for Monday"), bytes.NewReader(data), int64(len(data)))
	if rec.Code != http.StatusOK || !resp.Success {
		t.Fatalf("status %d, response %+v", rec.Code, resp)
	}
	if len(f.uploads) != 1 || !f.uploads[0].streamed || !bytes.Equal(f.uploads[0].data, data) || f.uploads[0].waType != whatsmeow.MediaDocument {
		t.Fatalf("uploads %+v, want the document streamed", f.uploads)
	}
	if !strings.HasPrefix(f.uploads[0].tempFile, s.tmpDir) {
		t.Errorf("the encrypted copy went to %q, want it under %q", f.uploads[0].tempFile, s.tmpDir)
	}
	if left := dirEntries(t, s.tmpDir); len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
	doc := f.sent[0].msg.GetDocumentMessage()
	if doc.GetFileName() != "Q3 report.pdf" || doc.GetTitle() != "Q3 report.pdf" || doc.GetMimetype() != "application/pdf" || doc.GetCaption() != "for Monday" {
		t.Errorf("document message %v", doc)
	}

	// d downloads your own sent document with the keys the bridge kept
	media := &fakeMedia{data: map[string][]byte{"/v/t62.7119-24/sent?oh=sig&oe=exp": data}}
	d := &mediaDownloader{client: media, store: store, retries: &mediaRetries{}, dir: "store", log: waLog.Noop}
	file, err := d.Download(context.Background(), "SENT1", dmPriya)
	if err != nil {
		t.Fatalf("Download of a sent document: %v", err)
	}
	if got, _ := os.ReadFile(file.Path); !bytes.Equal(got, data) || file.Filename != "Q3 report.pdf" {
		t.Errorf("downloaded %q as %q", got, file.Filename)
	}
}

func TestSendFileVideoAndAudio(t *testing.T) {
	s, f, _ := newSendFileTest(t)
	video := []byte("....ftypisom video")
	postFile(t, s, sendQuery(dmPriya, "clip.mp4"), bytes.NewReader(video), int64(len(video)))
	if v := f.sent[0].msg.GetVideoMessage(); v == nil || v.GetMimetype() != "video/mp4" || string(v.GetStreamingSidecar()) != "sidecar" {
		t.Errorf("video message %v, want MP4 with the upload's streaming sidecar", f.sent[0].msg)
	}
	if !f.uploads[0].streamed || f.uploads[0].waType != whatsmeow.MediaVideo {
		t.Errorf("video upload %+v, want it streamed as video", f.uploads[0])
	}

	song := []byte("ID3 an mp3")
	postFile(t, s, sendQuery(dmPriya, "song.mp3"), bytes.NewReader(song), int64(len(song)))
	if a := f.sent[1].msg.GetAudioMessage(); a == nil || a.GetPTT() || a.GetMimetype() != "audio/mpeg" {
		t.Errorf("audio message %v, want an audio file (not a voice note)", f.sent[1].msg)
	}

	voice := oggOpus(5)
	postFile(t, s, sendQuery(dmPriya, "note.ogg"), bytes.NewReader(voice), int64(len(voice)))
	if a := f.sent[2].msg.GetAudioMessage(); a == nil || !a.GetPTT() || a.GetSeconds() != 5 || len(a.GetWaveform()) == 0 {
		t.Errorf("voice note %v, want PTT lasting 5 s with a waveform", f.sent[2].msg)
	}
	if f.uploads[2].streamed {
		t.Errorf("a voice note is read whole for its length")
	}

	notOpus := []byte("not an ogg file at all")
	postFile(t, s, sendQuery(dmPriya, "odd.ogg"), bytes.NewReader(notOpus), int64(len(notOpus)))
	if d := f.sent[3].msg.GetDocumentMessage(); d == nil || d.GetMimetype() != "audio/ogg" || d.GetFileName() != "odd.ogg" {
		t.Errorf("an .ogg that isn't Opus: %v, want a document", f.sent[3].msg)
	}

	defer func(old int64) { maxVoiceInMemory = old }(maxVoiceInMemory)
	maxVoiceInMemory = int64(len(voice)) - 1
	postFile(t, s, sendQuery(dmPriya, "long.ogg"), bytes.NewReader(voice), int64(len(voice)))
	if d := f.sent[4].msg.GetDocumentMessage(); d == nil || !f.uploads[4].streamed {
		t.Errorf("a voice note over the limit: %v, want a streamed document", f.sent[4].msg)
	}
}

func TestSendFileAsDocument(t *testing.T) {
	s, f, store := newSendFileTest(t)
	data := pngImage(t, 40, 20)
	rec, _ := postFile(t, s, sendQuery(dmPriya, "photo.jpg", "as", "document"), bytes.NewReader(data), int64(len(data)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	doc := f.sent[0].msg.GetDocumentMessage()
	if doc == nil || doc.GetFileName() != "photo.jpg" || doc.GetMimetype() != "image/jpeg" || !f.uploads[0].streamed {
		t.Errorf("as=document sent %v", f.sent[0].msg)
	}
	if row := loadRow(t, store, "SENT1", dmPriya); row.mediaType != "document" {
		t.Errorf("stored as %q, want document", row.mediaType)
	}
}

// readSpy is a body that records whether it was read.
type readSpy struct{ read bool }

func (r *readSpy) Read(p []byte) (int, error) {
	r.read = true
	return 0, io.EOF
}

func TestSendFileRefusals(t *testing.T) {
	cases := []struct {
		name   string
		query  url.Values
		length int64
		setup  func(s *fileSender, f *fakeSender)
		status int
		reason string
	}{
		{"status update", sendQuery("status@broadcast", "a.jpg"), 10, nil, http.StatusForbidden, statusReadOnly},
		{"broadcast list", sendQuery("1234@broadcast", "a.jpg"), 10, nil, http.StatusForbidden, broadcastNoLists},
		{"channel", sendQuery("120363000000000099@newsletter", "a.jpg"), 10, nil, http.StatusForbidden, channelReadOnly},
		{"no recipient", sendQuery("", "a.jpg"), 10, nil, http.StatusBadRequest, "recipient is required"},
		{"no filename", sendQuery(dmPriya, ""), 10, nil, http.StatusBadRequest, "filename is required"},
		{"filename is a folder", sendQuery(dmPriya, "photos/.."), 10, nil, http.StatusBadRequest, "filename is required"},
		{"unknown as", sendQuery(dmPriya, "a.jpg", "as", "sticker"), 10, nil, http.StatusBadRequest, `as must be "auto" or "document"`},
		{"bad JID", sendQuery("@@@", "a.jpg"), 10, nil, http.StatusBadRequest, "Error parsing JID"},
		{"no Content-Length", sendQuery(dmPriya, "a.jpg"), -1, nil, http.StatusLengthRequired, "Content-Length is required"},
		{"empty file", sendQuery(dmPriya, "a.jpg"), 0, nil, http.StatusBadRequest, "the file is empty"},
		{"too large", sendQuery(dmPriya, "a.jpg"), maxSendFileBytes + 1, nil, http.StatusRequestEntityTooLarge, "larger than WhatsApp's 2 GB limit"},
		{"not connected", sendQuery(dmPriya, "a.jpg"), 10, func(_ *fileSender, f *fakeSender) { f.offline = true }, http.StatusServiceUnavailable, "Not connected"},
		{"no client", sendQuery(dmPriya, "a.jpg"), 10, func(s *fileSender, _ *fakeSender) { s.client = nil }, http.StatusServiceUnavailable, "Not connected"},
		{"unknown reply", sendQuery(dmPriya, "a.jpg", "reply_to_id", "nope"), 10, nil, http.StatusBadRequest, "Error building reply"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, f, store := newSendFileTest(t)
			if c.setup != nil {
				c.setup(s, f)
			}
			body := &readSpy{}
			rec, resp := postFile(t, s, c.query, body, c.length)
			if rec.Code != c.status || resp.Success || !strings.Contains(resp.Message, c.reason) {
				t.Fatalf("status %d, response %+v; want %d %q", rec.Code, resp, c.status, c.reason)
			}
			if body.read || len(f.uploads) != 0 || len(f.sent) != 0 {
				t.Errorf("refused request read %v, uploaded %d, sent %d; want nothing", body.read, len(f.uploads), len(f.sent))
			}
			var n int
			store.db.QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&n)
			if n != 0 {
				t.Errorf("%d messages stored for a refused request", n)
			}
		})
	}

	t.Run("GET", func(t *testing.T) {
		s, _, _ := newSendFileTest(t)
		rec := httptest.NewRecorder()
		s.handleSendFile(rec, httptest.NewRequest(http.MethodGet, sendFilePath, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET status %d", rec.Code)
		}
	})
}

func TestSendFileCutShort(t *testing.T) {
	for _, name := range []string{"a.png", "a.pdf", "a.ogg"} {
		t.Run(name, func(t *testing.T) {
			s, f, _ := newSendFileTest(t)
			data := []byte("only twenty bytes...")
			rec, resp := postFile(t, s, sendQuery(dmPriya, name), bytes.NewReader(data), int64(len(data))+5)
			if rec.Code != http.StatusBadRequest || !strings.Contains(resp.Message, "cut short") {
				t.Fatalf("status %d, response %+v; want 400 cut short", rec.Code, resp)
			}
			if len(f.sent) != 0 {
				t.Errorf("a file cut short was sent")
			}
			if left := dirEntries(t, s.tmpDir); len(left) != 0 {
				t.Errorf("temporary files left behind: %v", left)
			}
		})
	}
}

func TestSendFileTooLargeWhileReading(t *testing.T) {
	s, f, _ := newSendFileTest(t)
	defer func(old int64) { maxSendFileBytes = old }(maxSendFileBytes)
	maxSendFileBytes = 8
	data := []byte("more than eight bytes")
	// A Content-Length within the limit, but a body that goes on
	rec, resp := postFile(t, s, sendQuery(dmPriya, "a.pdf"), bytes.NewReader(data), 8)
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(resp.Message, "larger than") || len(f.sent) != 0 {
		t.Errorf("status %d, response %+v, %d sent; want 413 and nothing sent", rec.Code, resp, len(f.sent))
	}
}

func TestSendFileAsAReply(t *testing.T) {
	s, f, store := newSendFileTest(t)
	store.StoreChat(dmPriya, "Priya", time.Now())
	storeText(t, store, "Q1", dmPriya, "Send me the slides?", time.Now(), false)
	data := []byte("slides")
	rec, _ := postFile(t, s, sendQuery(dmPriya, "slides.pdf", "reply_to_id", "Q1"), bytes.NewReader(data), int64(len(data)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	ci := f.sent[0].msg.GetDocumentMessage().GetContextInfo()
	if ci.GetStanzaID() != "Q1" || ci.GetQuotedMessage().GetConversation() != "Send me the slides?" {
		t.Errorf("reply context %v", ci)
	}
	var quoted string
	store.db.QueryRow(`SELECT COALESCE(quoted_text,'') FROM messages WHERE id = 'SENT1'`).Scan(&quoted)
	if quoted != "Send me the slides?" {
		t.Errorf("stored quote %q", quoted)
	}
}

func TestSendFileUploadAndSendErrors(t *testing.T) {
	for _, which := range []string{"upload", "send"} {
		t.Run(which, func(t *testing.T) {
			s, f, store := newSendFileTest(t)
			if which == "upload" {
				f.uploadErr = errors.New("media server said no")
			} else {
				f.sendErr = errors.New("server said no")
			}
			data := []byte("a document")
			rec, resp := postFile(t, s, sendQuery(dmPriya, "a.pdf"), bytes.NewReader(data), int64(len(data)))
			if rec.Code != http.StatusInternalServerError || resp.Success || !strings.Contains(resp.Message, "said no") {
				t.Fatalf("status %d, response %+v", rec.Code, resp)
			}
			var n int
			store.db.QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&n)
			if n != 0 {
				t.Errorf("%d messages stored after a failed %s", n, which)
			}
			if left := dirEntries(t, s.tmpDir); len(left) != 0 {
				t.Errorf("temporary files left behind: %v", left)
			}
		})
	}
}

func TestCleanFilename(t *testing.T) {
	cases := map[string]string{
		"beach.jpg":             "beach.jpg",
		"  beach.jpg ":          "beach.jpg",
		"/home/me/beach.jpg":    "beach.jpg",
		`C:\Users\me\beach.jpg`: "beach.jpg",
		"..":                    "",
		"photos/..":             "",
		"/":                     "",
		"":                      "",
	}
	for in, want := range cases {
		if got := cleanFilename(in); got != want {
			t.Errorf("cleanFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHumanSize(t *testing.T) {
	cases := map[int64]string{512: "512 B", 2048: "2 KB", 2200000: "2.1 MB", 2 << 30: "2 GB"}
	for n, want := range cases {
		if got := humanSize(n); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestRequestGuardSendFile(t *testing.T) {
	cases := []struct {
		name, path, contentType, origin string
		want                            int
	}{
		{"a file to send-file", sendFilePath, "application/octet-stream", "", 200},
		{"JSON to send-file", sendFilePath, "application/json", "", 403},
		{"a form to send-file", sendFilePath, "multipart/form-data; boundary=x", "", 403},
		{"text to send-file", sendFilePath, "text/plain", "", 403},
		{"no type to send-file", sendFilePath, "", "", 403},
		{"a file from a web page", sendFilePath, "application/octet-stream", "https://evil.example", 403},
		{"a file to another path", "/api/send", "application/octet-stream", "", 403},
		{"JSON elsewhere still passes", "/api/send", "application/json", "", 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reached := false
			guard := newRequestGuard(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }), "127.0.0.1:8080", nil)
			r := httptest.NewRequest(http.MethodPost, c.path+"?recipient=1&filename=a.jpg", strings.NewReader("bytes"))
			r.Host = "127.0.0.1:8080"
			if c.contentType != "" {
				r.Header.Set("Content-Type", c.contentType)
			}
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			rec := httptest.NewRecorder()
			guard.ServeHTTP(rec, r)
			if rec.Code != c.want || reached != (c.want == 200) {
				t.Errorf("status %d, reached %v; want %d", rec.Code, reached, c.want)
			}
		})
	}
	// A preflight a page would make before sending a file is refused too
	guard := newRequestGuard(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), "127.0.0.1:8080", nil)
	r := httptest.NewRequest(http.MethodOptions, sendFilePath, nil)
	r.Host = "127.0.0.1:8080"
	r.Header.Set("Origin", "https://evil.example")
	r.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	guard.ServeHTTP(rec, r)
	if rec.Code != http.StatusForbidden || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("preflight status %d, allow-origin %q; want 403 without CORS headers", rec.Code, rec.Header().Get("Access-Control-Allow-Origin"))
	}
}
