package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/proto/waMmsRetry"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

const (
	signedPath = "/v/t62.7161-24/12345_67890_n.enc?ccb=11-4&oh=01_Q5Aa1gEsig&oe=6789ABCD&_nc_sid=5e03e0"
	signedURL  = "https://mmg.whatsapp.net" + signedPath + "&mms3=true"
	freshPath  = "/v/t62.7161-24/99999_11111_n.enc?ccb=11-4&oh=01_Q5Aa1gNEW&oe=6799ABCD&_nc_sid=5e03e0"
)

// fakeMedia stands in for the WhatsApp client: it serves the direct paths in data
// and answers anything else the way the CDN does once media has expired.
type fakeMedia struct {
	mu        sync.Mutex
	data      map[string][]byte
	downloads []*mediaRef
	receipts  []*types.MessageInfo
	onReceipt func(info *types.MessageInfo)
}

func (f *fakeMedia) Download(ctx context.Context, msg whatsmeow.DownloadableMessage) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ref := msg.(*mediaRef)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.downloads = append(f.downloads, ref)
	if d, ok := f.data[ref.GetDirectPath()]; ok {
		return d, nil
	}
	return nil, whatsmeow.ErrMediaDownloadFailedWith404
}

func (f *fakeMedia) SendMediaRetryReceipt(_ context.Context, info *types.MessageInfo, _ []byte) error {
	f.mu.Lock()
	f.receipts = append(f.receipts, info)
	f.mu.Unlock()
	if f.onReceipt != nil {
		go f.onReceipt(info)
	}
	return nil
}

func (f *fakeMedia) downloadCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.downloads)
}

func newDownloader(t *testing.T, f *fakeMedia) (*mediaDownloader, *MessageStore) {
	t.Helper()
	s := newTestStore(t)
	s.names = newNameResolver(newFakeContacts())
	return &mediaDownloader{client: f, store: s, retries: &mediaRetries{}, dir: "store", log: waLog.Noop}, s
}

// storeMedia stores a received media message the way handleMessage does.
func storeMedia(t *testing.T, s *MessageStore, id, chat, mediaType, filename, mediaURL, directPath string) {
	t.Helper()
	s.StoreChat(chat, "", time.Now())
	if err := s.StoreMessage(id, chat, lidPriya.User, "", time.Now(), false, mediaType, filename, mediaURL,
		[]byte("media-key"), []byte("plain-sha"), []byte("enc-sha"), 5); err != nil {
		t.Fatalf("StoreMessage: %v", err)
	}
	s.SetMessageExtras(id, chat, quoteInfo{}, lidPriya.String(), "Priya")
	s.SetDirectPath(id, chat, directPath)
}

// whatsmeowURL is the URL whatsmeow's DownloadMediaWithPath requests for a direct
// path (see download.go in go.mau.fi/whatsmeow).
func whatsmeowURL(directPath string) string {
	return fmt.Sprintf("https://%s%s&hash=%s&mms-type=%s&__wa-mms=", "mmg.whatsapp.net", directPath, "ZW5j", "video")
}

func TestTheDownloadURLKeepsWhatsAppsSignature(t *testing.T) {
	if got := directPathFromURL(signedURL); got != signedPath+"&mms3=true" {
		t.Fatalf("directPathFromURL = %q", got)
	}
	for _, path := range []string{signedPath, directPathFromURL(signedURL)} {
		u, err := url.Parse(whatsmeowURL(path))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		q := u.Query()
		if !strings.HasSuffix(u.Path, ".enc") || q.Get("oh") == "" || q.Get("oe") == "" || q.Get("hash") == "" {
			t.Errorf("whatsmeow would request path %q with query %v: the CDN needs oh, oe and hash", u.Path, q)
		}
	}

	// What the bridge used to pass: the path without its query string. whatsmeow
	// then appends "&hash=…" to the path itself, so the signature is gone.
	u, _ := url.Parse(whatsmeowURL("/v/t62.7161-24/12345_67890_n.enc"))
	if u.Query().Get("oh") != "" || strings.HasSuffix(u.Path, ".enc") {
		t.Errorf("expected the old direct path to lose the signature: path %q", u.Path)
	}
	if got := directPathFromURL("not a url\x7f"); got != "" {
		t.Errorf("invalid URL = %q", got)
	}
}

func TestDownloadSavesTheFileUnderTheMessageID(t *testing.T) {
	f := &fakeMedia{data: map[string][]byte{signedPath: []byte("video")}}
	d, s := newDownloader(t, f)
	chat := pnPriya.String()
	storeMedia(t, s, "MSG1", chat, "video", "video_20261224_193331.mp4", signedURL, signedPath)

	file, err := d.Download(context.Background(), "MSG1", chat)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if file.Type != "video" || file.Filename != "video_20261224_193331.mp4" {
		t.Errorf("file = %+v", file)
	}
	wantPath, _ := filepath.Abs(filepath.Join("store", "15550100101@s.whatsapp.net", "MSG1-video_20261224_193331.mp4"))
	if file.Path != wantPath {
		t.Errorf("path = %q, want %q", file.Path, wantPath)
	}
	if data, err := os.ReadFile(file.Path); err != nil || string(data) != "video" {
		t.Errorf("saved %q, %v", data, err)
	}

	ref := f.downloads[0]
	if ref.GetDirectPath() != signedPath || ref.GetMediaType() != whatsmeow.MediaVideo ||
		string(ref.GetMediaKey()) != "media-key" || string(ref.GetFileSHA256()) != "plain-sha" ||
		string(ref.GetFileEncSHA256()) != "enc-sha" || ref.GetFileLength() != 5 {
		t.Errorf("downloaded %+v", ref)
	}

	// Asking again returns the saved file without downloading it again
	again, err := d.Download(context.Background(), "MSG1", chat)
	if err != nil || again.Path != file.Path || f.downloadCount() != 1 {
		t.Errorf("second download: %+v, %v, %d downloads", again, err, f.downloadCount())
	}
	entries, _ := os.ReadDir(filepath.Dir(file.Path))
	if len(entries) != 1 {
		t.Errorf("left %d files in the chat folder, want 1 (no temporary files)", len(entries))
	}
}

func TestTwoFilesWithTheSameNameDontCollide(t *testing.T) {
	f := &fakeMedia{data: map[string][]byte{signedPath: []byte("first"), freshPath: []byte("second")}}
	d, s := newDownloader(t, f)
	chat := pnPriya.String()
	// Generated names have one-second resolution: two photos in the same second
	storeMedia(t, s, "A", chat, "image", "image_20261224_193331.jpg", "", signedPath)
	storeMedia(t, s, "B", chat, "image", "image_20261224_193331.jpg", "", freshPath)

	a, err := d.Download(context.Background(), "A", chat)
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Download(context.Background(), "B", chat)
	if err != nil {
		t.Fatal(err)
	}
	da, _ := os.ReadFile(a.Path)
	db, _ := os.ReadFile(b.Path)
	if a.Path == b.Path || string(da) != "first" || string(db) != "second" {
		t.Errorf("A %s = %q, B %s = %q", a.Path, da, b.Path, db)
	}
}

func TestDownloadUsesTheURLOfRowsFromOlderBridges(t *testing.T) {
	want := signedPath + "&mms3=true"
	f := &fakeMedia{data: map[string][]byte{want: []byte("jpeg")}}
	d, s := newDownloader(t, f)
	storeMedia(t, s, "OLD", pnPriya.String(), "image", "image.jpg", signedURL, "")

	if _, err := d.Download(context.Background(), "OLD", pnPriya.String()); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if got := f.downloads[0].GetDirectPath(); got != want {
		t.Errorf("direct path = %q, want %q", got, want)
	}
}

func TestDownloadAsksThePhoneForExpiredMedia(t *testing.T) {
	old := decryptMediaRetry
	t.Cleanup(func() { decryptMediaRetry = old })
	decryptMediaRetry = func(evt *events.MediaRetry, key []byte) (*waMmsRetry.MediaRetryNotification, error) {
		if string(key) != "media-key" || string(evt.Ciphertext) != "sealed" {
			return nil, errors.New("wrong key or answer")
		}
		return &waMmsRetry.MediaRetryNotification{
			StanzaID:   proto.String(string(evt.MessageID)),
			DirectPath: proto.String(freshPath),
			Result:     waMmsRetry.MediaRetryNotification_SUCCESS.Enum(),
		}, nil
	}

	f := &fakeMedia{data: map[string][]byte{freshPath: []byte("re-uploaded")}}
	d, s := newDownloader(t, f)
	f.onReceipt = func(info *types.MessageInfo) {
		d.retries.deliver(&events.MediaRetry{MessageID: info.ID, ChatID: info.Chat, Ciphertext: []byte("sealed")})
	}
	storeMedia(t, s, "EXPIRED", grp.String(), "document", "Q1 roadmap.pdf", signedURL, signedPath)

	file, err := d.Download(context.Background(), "EXPIRED", grp.String())
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if data, _ := os.ReadFile(file.Path); string(data) != "re-uploaded" {
		t.Errorf("saved %q", data)
	}
	if len(f.receipts) != 1 {
		t.Fatalf("sent %d retry receipts", len(f.receipts))
	}
	info := f.receipts[0]
	if info.ID != "EXPIRED" || info.Chat != grp || !info.IsGroup || info.Sender != lidPriya || info.IsFromMe {
		t.Errorf("retry receipt for %+v", info)
	}
	if m, _ := s.loadMedia("EXPIRED", grp.String()); m.DirectPath != freshPath {
		t.Errorf("stored direct path = %q, want the new one", m.DirectPath)
	}
	if len(d.retries.waiting) != 0 {
		t.Errorf("left %d retry waiters", len(d.retries.waiting))
	}
}

func TestExpiredMediaThePhoneCantProvide(t *testing.T) {
	old, oldWait := decryptMediaRetry, mediaRetryWait
	t.Cleanup(func() { decryptMediaRetry, mediaRetryWait = old, oldWait })

	cases := []struct {
		name    string
		answer  bool
		decrypt func(*events.MediaRetry, []byte) (*waMmsRetry.MediaRetryNotification, error)
		want    string
	}{
		{"phone deleted it", true, func(*events.MediaRetry, []byte) (*waMmsRetry.MediaRetryNotification, error) {
			return nil, whatsmeow.ErrMediaNotAvailableOnPhone
		}, "your phone no longer has it"},
		{"not found", true, func(*events.MediaRetry, []byte) (*waMmsRetry.MediaRetryNotification, error) {
			return &waMmsRetry.MediaRetryNotification{Result: waMmsRetry.MediaRetryNotification_NOT_FOUND.Enum()}, nil
		}, "your phone no longer has it"},
		{"general error", true, func(*events.MediaRetry, []byte) (*waMmsRetry.MediaRetryNotification, error) {
			return &waMmsRetry.MediaRetryNotification{Result: waMmsRetry.MediaRetryNotification_GENERAL_ERROR.Enum()}, nil
		}, "could not upload it again (general_error)"},
		{"no answer", false, nil, "your phone did not answer"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			decryptMediaRetry, mediaRetryWait = c.decrypt, 100*time.Millisecond
			f := &fakeMedia{data: map[string][]byte{}}
			d, s := newDownloader(t, f)
			if c.answer {
				f.onReceipt = func(info *types.MessageInfo) { d.retries.deliver(&events.MediaRetry{MessageID: info.ID}) }
			}
			storeMedia(t, s, "GONE", pnPriya.String(), "image", "image.jpg", "", signedPath)

			_, err := d.Download(context.Background(), "GONE", pnPriya.String())
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error = %v, want %q", err, c.want)
			}
			if info := f.receipts[0]; info.IsGroup || !info.Sender.IsEmpty() {
				t.Errorf("a direct chat's retry receipt names a participant: %+v", info)
			}
		})
	}
}

func TestDownloadErrors(t *testing.T) {
	f := &fakeMedia{data: map[string][]byte{}}
	d, s := newDownloader(t, f)
	chat := pnPriya.String()
	s.StoreChat(chat, "", time.Now())
	storeText(t, s, "TEXT", chat, "hello", time.Now(), false)
	s.StoreMessage("NOKEY", chat, "1", "", time.Now(), false, "image", "a.jpg", "", nil, nil, nil, 0)
	s.SetDirectPath("NOKEY", chat, signedPath)
	s.StoreMessage("STICKER", chat, "1", "", time.Now(), false, "sticker", "s.webp", signedURL, []byte("k"), []byte("s"), []byte("e"), 1)

	for id, want := range map[string]error{"MISSING": errMessageNotFound, "TEXT": errNotMedia, "NOKEY": errMediaIncomplete} {
		if _, err := d.Download(context.Background(), id, chat); !errors.Is(err, want) {
			t.Errorf("%s: error = %v, want %v", id, err, want)
		}
	}
	if _, err := d.Download(context.Background(), "STICKER", chat); err == nil || !strings.Contains(err.Error(), "sticker") {
		t.Errorf("sticker: error = %v", err)
	}

	for in, want := range map[error]string{
		whatsmeow.ErrInvalidMediaHMAC:                 "integrity check",
		whatsmeow.ErrMediaDownloadFailedWith410:       "expired",
		fmt.Errorf("x: %w", context.DeadlineExceeded): "took longer than",
	} {
		if got := describeDownloadError(in).Error(); !strings.Contains(got, want) {
			t.Errorf("describeDownloadError(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestHandleDownloadReportsTheReason(t *testing.T) {
	f := &fakeMedia{data: map[string][]byte{signedPath: []byte("pdf")}}
	d, s := newDownloader(t, f)
	chat := pnPriya.String()
	storeMedia(t, s, "DOC", chat, "document", "../../.bashrc", "", signedPath)
	storeText(t, s, "TEXT", chat, "hello", time.Now(), false)

	post := func(body string) (int, DownloadMediaResponse) {
		rec := httptest.NewRecorder()
		d.handleDownload(rec, httptest.NewRequest(http.MethodPost, "/api/download", strings.NewReader(body)))
		var resp DownloadMediaResponse
		json.NewDecoder(rec.Body).Decode(&resp)
		return rec.Code, resp
	}

	code, resp := post(`{"message_id":"DOC","chat_jid":"` + chat + `"}`)
	if code != http.StatusOK || !resp.Success || resp.Filename != "_.._.bashrc" {
		t.Errorf("download: %d %+v", code, resp)
	}
	if abs, _ := filepath.Abs("store"); !strings.HasPrefix(resp.Path, abs+string(filepath.Separator)) {
		t.Errorf("saved outside the store folder: %s", resp.Path)
	}

	code, resp = post(`{"message_id":"TEXT","chat_jid":"` + chat + `"}`)
	if code != http.StatusNotFound || resp.Success || !strings.Contains(resp.Message, "has no media") {
		t.Errorf("text message: %d %+v", code, resp)
	}
	if code, _ := post(`{"message_id":""}`); code != http.StatusBadRequest {
		t.Errorf("missing IDs: %d", code)
	}
}

func TestADownloadFinishesAfterTheClientGivesUp(t *testing.T) {
	f := &fakeMedia{data: map[string][]byte{signedPath: []byte("video")}}
	d, s := newDownloader(t, f)
	storeMedia(t, s, "BIG", pnPriya.String(), "video", "big.mp4", "", signedPath)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the TUI's request timed out
	req := httptest.NewRequest(http.MethodPost, "/api/download",
		bytes.NewReader([]byte(`{"message_id":"BIG","chat_jid":"`+pnPriya.String()+`"}`))).WithContext(ctx)
	rec := httptest.NewRecorder()
	d.handleDownload(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
}

func TestMediaRetriesNeverBlockTheEventHandler(t *testing.T) {
	var r mediaRetries
	r.deliver(&events.MediaRetry{MessageID: "NOBODY"}) // nobody waiting

	answer, stop := r.wait("M")
	r.deliver(&events.MediaRetry{MessageID: "M"})
	done := make(chan struct{})
	go func() {
		r.deliver(&events.MediaRetry{MessageID: "M"}) // channel already full
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("deliver blocked")
	}
	if evt := <-answer; evt.MessageID != "M" {
		t.Errorf("answer = %+v", evt)
	}
	stop()
	if len(r.waiting) != 0 {
		t.Errorf("waiters left: %v", r.waiting)
	}
}

func TestSafeFilename(t *testing.T) {
	cases := map[string]string{
		"Q1 roadmap.pdf":        "Q1 roadmap.pdf",
		"../../.bashrc":         "_.._.bashrc",
		`a/b\c:d.txt`:           "a_b_c_d.txt",
		"invoice\u202Efdp.exe":  "invoicefdp.exe",
		"line\nbreak\t.txt":     "line_break_.txt",
		" .hidden":              "hidden",
		"...":                   "document",
		"":                      "document",
		"résumé – final.docx":   "résumé – final.docx",
		"\u200bzero\ufeff.png":  "zero.png",
		"bell\x07\x7f\u0085.gz": "bell___.gz",
	}
	for in, want := range cases {
		if got := safeFilename(in, "document"); got != want {
			t.Errorf("safeFilename(%q) = %q, want %q", in, got, want)
		}
	}

	long := strings.Repeat("a", 300) + ".pdf"
	if got := safeFilename(long, "document"); len(got) != maxFilenameBytes || !strings.HasSuffix(got, ".pdf") {
		t.Errorf("long name: %d bytes, %q", len(got), got[len(got)-8:])
	}
	wide := strings.Repeat("é", 200) + ".jpg"
	if got := safeFilename(wide, "image"); len(got) > maxFilenameBytes || !utf8.ValidString(got) || !strings.HasSuffix(got, ".jpg") {
		t.Errorf("multibyte name: %d bytes, valid %v", len(got), utf8.ValidString(got))
	}

	for in, want := range map[string]string{
		"120363025519018011@g.us": "120363025519018011@g.us",
		"1555:12@s.whatsapp.net":  "1555_12@s.whatsapp.net",
		"../x":                    "_.._x",
		"":                        "_",
	} {
		if got := safePathPart(in); got != want {
			t.Errorf("safePathPart(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHandleMessageStoresTheDirectPath(t *testing.T) {
	s := newTestStore(t)
	s.names = newNameResolver(newFakeContacts())
	evt := &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: pnPriya, Sender: pnPriya},
			ID:            "IMG1",
			Timestamp:     time.Now(),
		},
		Message: &waProto.Message{ImageMessage: &waProto.ImageMessage{
			URL:           proto.String(signedURL),
			DirectPath:    proto.String(signedPath),
			MediaKey:      []byte("k"),
			FileSHA256:    []byte("s"),
			FileEncSHA256: []byte("e"),
			FileLength:    proto.Uint64(3),
		}},
	}
	handleMessage(nil, s, evt, waLog.Noop)

	m, err := s.loadMedia("IMG1", pnPriya.String())
	if err != nil {
		t.Fatalf("loadMedia: %v", err)
	}
	if m.Type != "image" || m.DirectPath != signedPath || m.URL != signedURL || m.FileLength != 3 {
		t.Errorf("stored %+v", m)
	}
}
