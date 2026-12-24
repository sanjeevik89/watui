package whatsapp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func downloadBridge(t *testing.T, handler http.HandlerFunc) *BridgeClient {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return NewBridgeClient(srv.URL)
}

func TestDownloadMediaReturnsTheFile(t *testing.T) {
	c := downloadBridge(t, func(w http.ResponseWriter, r *http.Request) {
		var req DownloadMediaRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, DownloadMediaRequest{MessageID: "m1", ChatJID: "g@g.us"}, req)
		json.NewEncoder(w).Encode(DownloadMediaResponse{Success: true, Filename: "a.jpg", Path: "/store/a.jpg"})
	})
	ok, name, path, err := c.DownloadMedia("m1", "g@g.us")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "a.jpg", name)
	assert.Equal(t, "/store/a.jpg", path)
}

func TestDownloadMediaSaysWhyTheBridgeCouldNot(t *testing.T) {
	c := downloadBridge(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(DownloadMediaResponse{
			Message: "Failed to download media: this media has expired, and your phone no longer has it",
		})
	})
	ok, _, _, err := c.DownloadMedia("m1", "g@g.us")
	assert.False(t, ok)
	require.Error(t, err)
	assert.Equal(t, "this media has expired, and your phone no longer has it", err.Error())

	c = downloadBridge(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(DownloadMediaResponse{})
	})
	_, _, _, err = c.DownloadMedia("m1", "g@g.us")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "404")
}

func TestDownloadMediaWaitsLongerThanOtherCalls(t *testing.T) {
	assert.Greater(t, MediaDownloadTimeout, 5*time.Minute, "must outlast the bridge's own 5-minute limit")

	old := MediaDownloadTimeout
	MediaDownloadTimeout = 50 * time.Millisecond
	t.Cleanup(func() { MediaDownloadTimeout = old })
	release := make(chan struct{})
	c := downloadBridge(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body) // lets the server notice the client hanging up
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	t.Cleanup(func() { close(release) }) // runs before the server's Close
	_, _, _, err := c.DownloadMedia("m1", "g@g.us")
	require.Error(t, err)
	assert.Equal(t, "the bridge is still downloading: try again in a moment", err.Error())
}
