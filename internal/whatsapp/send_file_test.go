package whatsapp

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The file goes as the request body, with its name and the options in the query.
func TestSendFileFromSendsTheBytesAndOptions(t *testing.T) {
	var got struct {
		method, path, contentType string
		length                    int64
		query                     map[string]string
		body                      string
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		got.method, got.path, got.contentType = r.Method, r.URL.Path, r.Header.Get("Content-Type")
		got.length, got.body = r.ContentLength, string(data)
		got.query = map[string]string{}
		for k := range r.URL.Query() {
			got.query[k] = r.URL.Query().Get(k)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"success":true,"message":"sent","id":"3EB0ABC","timestamp":1767000000}`)
	}))
	defer srv.Close()

	resp, err := NewBridgeClient(srv.URL).SendFileFrom("15550100101@s.whatsapp.net", "my notes.pdf",
		strings.NewReader("hello"), 5, SendFileOptions{Caption: "for you & me", ReplyToID: "ABC", AsDocument: true})
	require.NoError(t, err)
	assert.Equal(t, SendFileResponse{Success: true, Message: "sent", ID: "3EB0ABC", Timestamp: 1767000000}, resp)
	assert.Equal(t, http.MethodPost, got.method)
	assert.Equal(t, "/api/send-file", got.path)
	assert.Equal(t, "application/octet-stream", got.contentType)
	assert.Equal(t, int64(5), got.length)
	assert.Equal(t, "hello", got.body)
	assert.Equal(t, map[string]string{
		"recipient": "15550100101@s.whatsapp.net", "filename": "my notes.pdf",
		"caption": "for you & me", "reply_to_id": "ABC", "as": "document",
	}, got.query)

	// No options, no empty parameters
	_, err = NewBridgeClient(srv.URL).SendFileFrom("1", "a.jpg", strings.NewReader("x"), 1, SendFileOptions{})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"recipient": "1", "filename": "a.jpg"}, got.query)
}

// A bridge from before /api/send-file says so in a way people can act on.
func TestSendFileSpotsAnOlderBridge(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"no such path": func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		},
		"its guard wants JSON": func(w http.ResponseWriter, r *http.Request) {
			// What watbridge 0.7.1 answers to any POST whose body isn't JSON
			http.Error(w, "Forbidden: the body must be JSON (Content-Type: application/json)", http.StatusForbidden)
		},
	} {
		srv := httptest.NewServer(h)
		_, err := NewBridgeClient(srv.URL).SendFileFrom("1", "a.jpg", strings.NewReader("x"), 1, SendFileOptions{})
		srv.Close()
		assert.ErrorIs(t, err, ErrSendFileUnsupported, name)
	}
}

func TestSendFileErrors(t *testing.T) {
	answer := func(code int, body string) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
			_, _ = io.WriteString(w, body)
		}))
		defer srv.Close()
		_, err := NewBridgeClient(srv.URL).SendFileFrom("1", "a.jpg", strings.NewReader("x"), 1, SendFileOptions{})
		require.Error(t, err)
		return err.Error()
	}
	assert.Equal(t, "Not connected to WhatsApp", answer(503, `{"success":false,"message":"Not connected to WhatsApp"}`))
	assert.Equal(t, "the bridge answered Bad Gateway", answer(502, "Bad Gateway\n"))
	assert.Equal(t, "the bridge answered 500 Internal Server Error", answer(500, ""))
	assert.Equal(t, "Forbidden: Origin not allowed", answer(403, "Forbidden: Origin not allowed")[len("the bridge answered "):])
	assert.Equal(t, "413 Request Entity Too Large", answer(413, `{"success":false}`))

	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	_, err := NewBridgeClient(url).SendFileFrom("1", "a.jpg", strings.NewReader("x"), 1, SendFileOptions{})
	assert.ErrorContains(t, err, "could not reach the bridge")
}

func TestSendLocalFile(t *testing.T) {
	var gotName, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		gotName, gotBody = r.URL.Query().Get("filename"), string(data)
		_, _ = io.WriteString(w, `{"success":true,"id":"X"}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "photo one.png")
	require.NoError(t, os.WriteFile(path, []byte("png bytes"), 0o644))

	c := NewBridgeClient(srv.URL)
	resp, err := c.SendLocalFile("1", path, SendFileOptions{})
	require.NoError(t, err)
	assert.Equal(t, "X", resp.ID)
	assert.Equal(t, "photo one.png", gotName, "only the name goes, not the folder")
	assert.Equal(t, "png bytes", gotBody)

	_, err = c.SendLocalFile("1", dir, SendFileOptions{})
	assert.ErrorContains(t, err, "is a folder")
	_, err = c.SendLocalFile("1", filepath.Join(dir, "gone.png"), SendFileOptions{})
	assert.ErrorIs(t, err, os.ErrNotExist)
}
