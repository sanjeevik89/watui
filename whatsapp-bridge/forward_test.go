package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

const (
	fwdSource = "15550100101@s.whatsapp.net" // Priya, where the message is
	fwdMarcus = "15550100102@s.whatsapp.net"
	fwdJonas  = "15550100103@s.whatsapp.net"
	fwdGroup1 = "120363000000000001@g.us"
	fwdGroup2 = "120363000000000002@g.us"
)

func jids(t *testing.T, raw ...string) []types.JID {
	t.Helper()
	var out []types.JID
	for _, s := range raw {
		jid, err := types.ParseJID(s)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, jid)
	}
	return out
}

func TestForwardLimits(t *testing.T) {
	six := []string{fwdMarcus, fwdJonas, fwdGroup1, fwdGroup2, "15550100104@s.whatsapp.net", "15550100105@s.whatsapp.net"}
	for _, c := range []struct {
		name  string
		score int
		to    []string
		want  string // "" or part of the reason
	}{
		{"nobody", 0, nil, "at least one chat"},
		{"five chats", 0, six[:5], ""},
		{"six chats", 0, six, "up to 5 chats"},
		{"two groups, never forwarded", 0, []string{fwdGroup1, fwdGroup2}, ""},
		{"two groups, forwarded before", 1, []string{fwdGroup1, fwdGroup2}, "one group at a time"},
		{"one group and four chats, forwarded before", 4, []string{fwdGroup1, fwdMarcus, fwdJonas, six[4], six[5]}, ""},
		{"many times, two chats", 5, []string{fwdMarcus, fwdJonas}, "one chat at a time"},
		{"many times, one group", 9, []string{fwdGroup1}, ""},
	} {
		got := forwardLimit(c.score, jids(t, c.to...))
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: forwardLimit = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestForwardContext(t *testing.T) {
	if ci, score := forwardContext(&forwardable{IsFromMe: true}); ci != nil || score != 0 {
		t.Errorf("your own message: %v, %d; want a plain copy", ci, score)
	}
	for _, c := range []struct {
		f    forwardable
		want int
	}{{forwardable{}, 1}, {forwardable{Score: 4}, 5}, {forwardable{IsFromMe: true, Score: 2}, 3}} {
		ci, score := forwardContext(&c.f)
		if !ci.GetIsForwarded() || int(ci.GetForwardingScore()) != c.want || score != c.want {
			t.Errorf("%+v: %v, %d; want forwarded with score %d", c.f, ci, score, c.want)
		}
	}
}

func TestCaptionsAreText(t *testing.T) {
	for name, msg := range map[string]*waProto.Message{
		"image":    {ImageMessage: &waProto.ImageMessage{Caption: proto.String("the view")}},
		"video":    {VideoMessage: &waProto.VideoMessage{Caption: proto.String("the view")}},
		"document": {DocumentMessage: &waProto.DocumentMessage{Caption: proto.String("the view")}},
		"text":     {ExtendedTextMessage: &waProto.ExtendedTextMessage{Text: proto.String("the view")}},
	} {
		if got := extractTextContent(msg); got != "the view" {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := extractTextContent(&waProto.Message{AudioMessage: &waProto.AudioMessage{}}); got != "" {
		t.Errorf("audio: %q", got)
	}
}

// pickySender fails to send to one chat.
type pickySender struct {
	*fakeSender
	fail string
}

func (p *pickySender) SendMessage(ctx context.Context, to types.JID, msg *waProto.Message, extra ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
	if to.String() == p.fail {
		return whatsmeow.SendResponse{}, errors.New("not in this group")
	}
	return p.fakeSender.SendMessage(ctx, to, msg, extra...)
}

type forwardTest struct {
	fw     *forwarder
	sender *fakeSender
	media  *fakeMedia
	store  *MessageStore
	names  *fakeContacts
}

func newForwardTest(t *testing.T) *forwardTest {
	t.Helper()
	media := &fakeMedia{data: map[string][]byte{}}
	d, s := newDownloader(t, media)
	names := newFakeContacts()
	s.names = newNameResolver(names)
	sender := &fakeSender{}
	fw := &forwarder{client: sender, media: d, own: func() types.JID { return ownJID }, store: s, tmpDir: t.TempDir(), log: waLog.Noop}
	return &forwardTest{fw: fw, sender: sender, media: media, store: s, names: names}
}

func (ft *forwardTest) post(t *testing.T, body string) (*httptest.ResponseRecorder, ForwardResponse) {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, forwardPath, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	ft.fw.handleForward(w, r)
	var resp ForwardResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("answer isn't JSON: %q", w.Body.String())
	}
	return w, resp
}

func forwardBody(id string, to ...string) string {
	b, _ := json.Marshal(ForwardRequest{ChatJID: fwdSource, MessageID: id, To: to})
	return string(b)
}

// storeIncoming stores a text message someone sent you, with its quote and
// mention, and its forwarding score.
func (ft *forwardTest) storeIncoming(t *testing.T, id, text string, score int) {
	t.Helper()
	s := ft.store
	if err := s.StoreChat(fwdSource, "Priya", time.Now()); err != nil {
		t.Fatal(err)
	}
	storeText(t, s, id, fwdSource, text, time.Now(), false)
	s.SetMessageExtras(id, fwdSource, quoteInfo{ID: "Q1", Text: "earlier", SenderJID: pnPriya.String()}, pnPriya.String(), "Priya")
	if err := s.SetMessageMentions(id, fwdSource, mentionInfo{JIDs: []string{"15550100102@s.whatsapp.net"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetForward(id, fwdSource, forwardInfo{Score: score}); err != nil {
		t.Fatal(err)
	}
}

func storedScore(t *testing.T, s *MessageStore, id, chat string) (score int, text, mediaType string) {
	t.Helper()
	var mt *string
	if err := s.db.QueryRow("SELECT forwarding_score, content, media_type FROM messages WHERE id = ? AND chat_jid = ?", id, chat).
		Scan(&score, &text, &mt); err != nil {
		t.Fatalf("stored copy in %s: %v", chat, err)
	}
	if mt != nil {
		mediaType = *mt
	}
	return score, text, mediaType
}

func TestForwardText(t *testing.T) {
	ft := newForwardTest(t)
	ft.names.contacts[types.NewJID("15550100102", types.DefaultUserServer)] = types.ContactInfo{FullName: "Marcus Chen"}
	ft.storeIncoming(t, "M1", "@15550100102 lunch at 1?", 0)

	w, resp := ft.post(t, forwardBody("M1", fwdMarcus, fwdGroup1, fwdMarcus))
	if w.Code != http.StatusOK || !resp.Success || len(resp.Results) != 2 {
		t.Fatalf("answer %d %+v; want 2 results", w.Code, resp)
	}
	if len(ft.sender.sent) != 2 {
		t.Fatalf("sent %d messages, want 2 (Marcus once)", len(ft.sender.sent))
	}
	for i, want := range []string{fwdMarcus, fwdGroup1} {
		sent := ft.sender.sent[i]
		ext := sent.msg.GetExtendedTextMessage()
		ci := ext.GetContextInfo()
		switch {
		case sent.to.String() != want:
			t.Errorf("message %d went to %s, want %s", i, sent.to, want)
		case ext.GetText() != "@Marcus Chen lunch at 1?":
			t.Errorf("text = %q: mentions go as the names WaTUI shows", ext.GetText())
		case !ci.GetIsForwarded() || ci.GetForwardingScore() != 1:
			t.Errorf("context = %v; want forwarded, score 1", ci)
		case ci.GetStanzaID() != "" || ci.GetQuotedMessage() != nil || len(ci.GetMentionedJID()) != 0:
			t.Errorf("context = %v; a forward isn't a reply and mentions nobody", ci)
		}
		if resp.Results[i].ID != "SENT1" || resp.Results[i].To != want || resp.Results[i].Error != "" {
			t.Errorf("result %d = %+v", i, resp.Results[i])
		}
		if score, text, _ := storedScore(t, ft.store, "SENT1", want); score != 1 || text != "@Marcus Chen lunch at 1?" {
			t.Errorf("stored copy in %s: score %d, %q", want, score, text)
		}
	}
}

func TestForwardYourOwnMessageIsAPlainCopy(t *testing.T) {
	ft := newForwardTest(t)
	ft.store.StoreChat(fwdSource, "Priya", time.Now())
	storeText(t, ft.store, "MINE", fwdSource, "see you at 7", time.Now(), true)

	_, resp := ft.post(t, forwardBody("MINE", fwdJonas))
	if !resp.Success || len(ft.sender.sent) != 1 {
		t.Fatalf("%+v", resp)
	}
	msg := ft.sender.sent[0].msg
	if msg.GetConversation() != "see you at 7" || msg.GetExtendedTextMessage() != nil {
		t.Errorf("sent %v; want a plain text", msg)
	}
	if score, _, _ := storedScore(t, ft.store, "SENT1", fwdJonas); score != 0 {
		t.Errorf("stored score %d, want 0", score)
	}

	// Forwarded on, it counts from there
	ft.store.SetForward("MINE", fwdSource, forwardInfo{Score: 3})
	ft.sender.sent = nil
	ft.post(t, forwardBody("MINE", fwdJonas))
	if ci := ft.sender.sent[0].msg.GetExtendedTextMessage().GetContextInfo(); ci.GetForwardingScore() != 4 {
		t.Errorf("context %v; want score 4", ci)
	}
}

func TestForwardMediaUploadsOnceForEveryChat(t *testing.T) {
	ft := newForwardTest(t)
	photo := pngImage(t, 40, 30)
	ft.media.data["/v/photo"] = photo
	storeMedia(t, ft.store, "P1", fwdSource, "image", "image_20261228.jpg", "", "/v/photo")
	ft.store.db.Exec("UPDATE messages SET content = 'the view' WHERE id = 'P1'")

	_, resp := ft.post(t, forwardBody("P1", fwdMarcus, fwdJonas, fwdGroup1))
	if !resp.Success || len(resp.Results) != 3 {
		t.Fatalf("%+v", resp)
	}
	if n := ft.media.downloadCount(); n != 1 {
		t.Errorf("downloaded %d times, want once", n)
	}
	if len(ft.sender.uploads) != 1 || string(ft.sender.uploads[0].data) != string(photo) {
		t.Errorf("uploaded %d times, want the photo once", len(ft.sender.uploads))
	}
	for _, sent := range ft.sender.sent {
		img := sent.msg.GetImageMessage()
		if img == nil || img.GetCaption() != "the view" || img.GetWidth() != 40 || !img.GetContextInfo().GetIsForwarded() {
			t.Errorf("to %s: %v; want the photo with its caption, size and forward label", sent.to, sent.msg)
		}
	}
	if sent := ft.sender.sent; sent[0].msg.GetImageMessage() == sent[1].msg.GetImageMessage() {
		t.Error("each chat gets its own message")
	}
	if score, text, mt := storedScore(t, ft.store, "SENT1", fwdGroup1); score != 1 || text != "the view" || mt != "image" {
		t.Errorf("stored copy: %d %q %q", score, text, mt)
	}
	// The stored copy can be downloaded, like any photo you sent
	if m, err := ft.store.loadMedia("SENT1", fwdGroup1); err != nil || len(m.MediaKey) == 0 || m.DirectPath == "" {
		t.Errorf("stored copy's media: %+v, %v", m, err)
	}
}

func TestForwardADocumentStaysADocument(t *testing.T) {
	ft := newForwardTest(t)
	ft.media.data["/v/doc"] = []byte("%PDF-1.7 notes")
	storeMedia(t, ft.store, "D1", fwdSource, "document", "holiday.jpg", "", "/v/doc")
	_, resp := ft.post(t, forwardBody("D1", fwdMarcus))
	if !resp.Success {
		t.Fatalf("%+v", resp)
	}
	if doc := ft.sender.sent[0].msg.GetDocumentMessage(); doc == nil || doc.GetFileName() != "holiday.jpg" {
		t.Errorf("sent %v; a document named like a photo is still a document", ft.sender.sent[0].msg)
	}
}

func TestForwardOneChatFailing(t *testing.T) {
	ft := newForwardTest(t)
	ft.fw.client = &pickySender{fakeSender: ft.sender, fail: fwdGroup1}
	ft.storeIncoming(t, "M1", "hello", 0)
	w, resp := ft.post(t, forwardBody("M1", fwdMarcus, fwdGroup1, fwdJonas))
	if w.Code != http.StatusOK || resp.Success || len(resp.Results) != 3 {
		t.Fatalf("answer %d %+v; want 3 results, not all sent", w.Code, resp)
	}
	if resp.Results[1].Error != "not in this group" || resp.Results[0].Error != "" || resp.Results[2].ID == "" {
		t.Errorf("results %+v", resp.Results)
	}
	if !strings.Contains(resp.Message, "2 of 3") {
		t.Errorf("message %q", resp.Message)
	}
}

func TestForwardRefusals(t *testing.T) {
	ft := newForwardTest(t)
	ft.storeIncoming(t, "M1", "hello", 0)
	ft.storeIncoming(t, "MANY", "chain letter", 5)
	ft.storeIncoming(t, "ONCE", "pass it on", 1)
	storeMedia(t, ft.store, "VO", fwdSource, "image", "a.jpg", "", "/v/vo")
	ft.store.SetViewOnce("VO", fwdSource)

	for _, c := range []struct {
		name, body string
		code       int
		want       string
	}{
		{"not JSON", "{", 400, "Invalid request"},
		{"no message", `{"chat_jid":"` + fwdSource + `","to":["` + fwdMarcus + `"]}`, 400, "required"},
		{"status", forwardBody("M1", "status@broadcast"), 403, "Status updates are read-only"},
		{"channel", forwardBody("M1", "120363000000000099@newsletter"), 403, "Channels are read-only"},
		{"broadcast list", forwardBody("M1", "1234@broadcast"), 403, "Broadcast lists"},
		{"bad JID", forwardBody("M1", "@@@"), 400, "names no chat"},
		{"unknown message", forwardBody("NOPE", fwdMarcus), 400, "isn't stored"},
		{"view once", forwardBody("VO", fwdMarcus), 400, "View-once"},
		{"no chats", forwardBody("M1"), 400, "at least one chat"},
		{"six chats", forwardBody("M1", fwdMarcus, fwdJonas, fwdGroup1, fwdGroup2, "1@s.whatsapp.net", "2@s.whatsapp.net"), 400, "up to 5"},
		{"forwarded, two groups", forwardBody("ONCE", fwdGroup1, fwdGroup2), 400, "one group"},
		{"many times, two chats", forwardBody("MANY", fwdMarcus, fwdJonas), 400, "one chat at a time"},
	} {
		w, resp := ft.post(t, c.body)
		if w.Code != c.code || resp.Success || !strings.Contains(resp.Message, c.want) {
			t.Errorf("%s: %d %q; want %d %q", c.name, w.Code, resp.Message, c.code, c.want)
		}
	}

	w := httptest.NewRecorder()
	ft.fw.handleForward(w, httptest.NewRequest(http.MethodGet, forwardPath, nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", w.Code)
	}

	ft.sender.offline = true
	if w, _ := ft.post(t, forwardBody("M1", fwdMarcus)); w.Code != http.StatusServiceUnavailable {
		t.Errorf("offline: %d", w.Code)
	}
	ft.fw.client = nil
	if w, _ := ft.post(t, forwardBody("M1", fwdMarcus)); w.Code != http.StatusServiceUnavailable {
		t.Errorf("no client: %d", w.Code)
	}
	if len(ft.sender.sent) != 0 || len(ft.sender.uploads) != 0 {
		t.Errorf("refused forwards sent %d and uploaded %d", len(ft.sender.sent), len(ft.sender.uploads))
	}
}

func TestForwardMediaThatCantBeFetched(t *testing.T) {
	oldWait := mediaRetryWait
	mediaRetryWait = 50 * time.Millisecond // the phone never answers
	t.Cleanup(func() { mediaRetryWait = oldWait })
	ft := newForwardTest(t)
	storeMedia(t, ft.store, "GONE", fwdSource, "video", "video.mp4", "", "/v/gone") // no data: 404 from WhatsApp
	w, resp := ft.post(t, forwardBody("GONE", fwdMarcus))
	if w.Code != http.StatusBadGateway || !strings.Contains(resp.Message, "could not get the video") {
		t.Errorf("%d %q", w.Code, resp.Message)
	}
	if len(ft.sender.sent) != 0 {
		t.Error("nothing is sent")
	}
}
