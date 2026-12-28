package mockbridge

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSendFileStoresAnOwnMediaMessage(t *testing.T) {
	s, c := newClient(t, Options{})
	path := filepath.Join(t.TempDir(), "beach.jpg")
	require.NoError(t, os.WriteFile(path, []byte("not really a jpeg"), 0o644))

	before, err := c.GetMessagesFromDatabase(dm(priya), 100)
	require.NoError(t, err)
	newest := before[len(before)-1]

	resp, err := c.SendLocalFile(dm(priya), path, whatsapp.SendFileOptions{Caption: "Look!", ReplyToID: newest.ID})
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.NotEmpty(t, resp.ID)
	assert.NotZero(t, resp.Timestamp)

	require.Equal(t, []SendFileRecord{{Recipient: dm(priya), Filename: "beach.jpg", Caption: "Look!", ReplyToID: newest.ID, Size: 17}}, s.SentFiles())

	msgs, err := c.GetMessagesFromDatabase(dm(priya), 100)
	require.NoError(t, err)
	sent := msgs[len(msgs)-1]
	assert.Equal(t, resp.ID, sent.ID)
	assert.True(t, sent.IsOwn)
	assert.Equal(t, "image", sent.MediaType)
	assert.Equal(t, "beach.jpg", sent.Filename)
	assert.Equal(t, "Look!", sent.Text)
	assert.Equal(t, newest.Text, sent.QuotedText, "it quotes the replied-to message")
}

func TestSendFileKinds(t *testing.T) {
	for name, want := range map[string]string{
		"a.JPG": "image", "a.png": "image", "a.webp": "image", "clip.mp4": "video",
		"note.opus": "audio", "song.mp3": "audio", "report.pdf": "document", "Makefile": "document",
	} {
		assert.Equal(t, want, fileKind(name, false), name)
		assert.Equal(t, "document", fileKind(name, true), name+" as a document")
	}

	s, c := newClient(t, Options{})
	path := filepath.Join(t.TempDir(), "clip.mp4")
	require.NoError(t, os.WriteFile(path, []byte("video"), 0o644))
	_, err := c.SendLocalFile(dm(marcus), path, whatsapp.SendFileOptions{AsDocument: true})
	require.NoError(t, err)
	assert.True(t, s.SentFiles()[0].AsDocument)
	msgs, err := c.GetMessagesFromDatabase(dm(marcus), 100)
	require.NoError(t, err)
	assert.Equal(t, "document", msgs[len(msgs)-1].MediaType)
}

func TestSendFileRefusesWhatTheBridgeRefuses(t *testing.T) {
	s, c := newClient(t, Options{})
	path := filepath.Join(t.TempDir(), "a.jpg")
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
	for jid, want := range map[string]string{
		statusBroadcast:        "Status updates are read-only",
		channelTips:            "Channels are read-only",
		"1234567890@broadcast": "Broadcast lists aren't supported",
	} {
		_, err := c.SendLocalFile(jid, path, whatsapp.SendFileOptions{})
		require.Error(t, err, jid)
		assert.Contains(t, err.Error(), want, jid)
	}

	_, err := c.SendLocalFile(dm(priya), filepath.Dir(path), whatsapp.SendFileOptions{})
	assert.ErrorContains(t, err, "is a folder")
	_, err = c.SendLocalFile(dm(priya), filepath.Join(filepath.Dir(path), "missing.jpg"), whatsapp.SendFileOptions{})
	assert.Error(t, err)
	empty := filepath.Join(filepath.Dir(path), "empty.txt")
	require.NoError(t, os.WriteFile(empty, nil, 0o644))
	_, err = c.SendLocalFile(dm(priya), empty, whatsapp.SendFileOptions{})
	assert.ErrorContains(t, err, "the file is empty")
	assert.Empty(t, s.SentFiles(), "nothing refused is recorded")

	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	for name, req := range map[string]func() *http.Request{
		"JSON body": func() *http.Request {
			r, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/send-file?recipient=1&filename=a.jpg", strings.NewReader("{}"))
			r.Header.Set("Content-Type", "application/json")
			return r
		},
		"no filename": func() *http.Request {
			r, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/send-file?recipient=1", strings.NewReader("x"))
			r.Header.Set("Content-Type", "application/octet-stream")
			return r
		},
		"GET": func() *http.Request {
			r, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/send-file?recipient=1&filename=a.jpg", nil)
			return r
		},
	} {
		resp, err := http.DefaultClient.Do(req())
		require.NoError(t, err, name)
		resp.Body.Close()
		assert.GreaterOrEqual(t, resp.StatusCode, 400, name)
	}
	assert.Empty(t, s.SentFiles())
}
