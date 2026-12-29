package whatsapp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func forwardServer(t *testing.T, code int, body string, got *ForwardRequest) *BridgeClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/forward", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		if got != nil {
			data, _ := io.ReadAll(r.Body)
			require.NoError(t, json.Unmarshal(data, got))
		}
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return NewBridgeClient(srv.URL)
}

func TestForwardMessage(t *testing.T) {
	var got ForwardRequest
	c := forwardServer(t, 200, `{"success":true,"message":"Forwarded to 2 chats","results":[{"to":"a@s.whatsapp.net","id":"X1"},{"to":"b@g.us","id":"X2"}]}`, &got)
	resp, err := c.ForwardMessage("p@s.whatsapp.net", "M1", []string{"a@s.whatsapp.net", "b@g.us"})
	require.NoError(t, err)
	assert.Equal(t, ForwardRequest{ChatJID: "p@s.whatsapp.net", MessageID: "M1", To: []string{"a@s.whatsapp.net", "b@g.us"}}, got)
	assert.True(t, resp.Success)
	assert.Equal(t, "X2", resp.Results[1].ID)

	// Some chats got it: the results say which, and it isn't an error
	c = forwardServer(t, 200, `{"success":false,"message":"Forwarded to 1 of 2 chats","results":[{"to":"a","id":"X1"},{"to":"b","error":"not in this group"}]}`, nil)
	resp, err = c.ForwardMessage("p", "M1", []string{"a", "b"})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, "not in this group", resp.Results[1].Error)
}

func TestForwardMessageErrors(t *testing.T) {
	_, err := forwardServer(t, 404, "404 page not found\n", nil).ForwardMessage("p", "M1", []string{"a"})
	assert.ErrorIs(t, err, ErrForwardUnsupported, "a bridge from before /api/forward")

	_, err = forwardServer(t, 400, `{"success":false,"message":"View-once media can't be forwarded"}`, nil).ForwardMessage("p", "M1", []string{"a"})
	assert.EqualError(t, err, "View-once media can't be forwarded")

	_, err = forwardServer(t, 502, "Bad Gateway", nil).ForwardMessage("p", "M1", []string{"a"})
	assert.EqualError(t, err, "the bridge answered Bad Gateway")

	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	_, err = NewBridgeClient(url).ForwardMessage("p", "M1", []string{"a"})
	assert.ErrorContains(t, err, "could not reach the bridge")
}
