package whatsapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeBridge serves canned bridge responses and records what the client sent.
func fakeBridge(t *testing.T) (*BridgeClient, map[string]interface{}) {
	t.Helper()
	got := map[string]interface{}{}
	mux := http.NewServeMux()

	mux.HandleFunc("/api/chats", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"chats": []map[string]interface{}{
				{"jid": "1@s.whatsapp.net", "name": "Ann", "last_message": "hi", "unread_count": 2, "last_message_time": 1700000000, "phone": "+1"},
				{"jid": "g@g.us", "name": "Team", "is_group": true,
					"is_community": true, "is_archived": true, "is_mention": true},
			},
		})
	})
	mux.HandleFunc("/api/messages", func(w http.ResponseWriter, r *http.Request) {
		got["chat_jid"] = r.URL.Query().Get("chat_jid")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"messages": []map[string]interface{}{
				{"id": "m1", "from": "1", "text": "", "timestamp": 1700000000, "media_type": "image", "filename": "a.jpg",
					"sender_jid": "208@lid", "sender_name": "Ann Lee"},
				{"id": "m2", "from": "me", "text": "yes", "timestamp": 1700000060, "is_from_me": true, "quoted_text": "hi",
					"quoted_sender_jid": "208@lid", "quoted_sender_name": "Ann Lee"},
			},
		})
	})
	mux.HandleFunc("/api/updates", func(w http.ResponseWriter, r *http.Request) {
		got["after"] = r.URL.Query().Get("after")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"cursor":  42,
			"messages": []map[string]interface{}{
				{"id": "u1", "chat_jid": "1@s.whatsapp.net", "chat_name": "Ann", "from": "1", "text": "new!", "timestamp": 1700000100,
					"sender_name": "Ann Lee", "quoted_text": "yes", "quoted_from_me": true},
			},
		})
	})
	mux.HandleFunc("/api/read", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		got["read"] = body["chat_jid"]
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
	})
	mux.HandleFunc("/api/send", func(w http.ResponseWriter, r *http.Request) {
		var body SendMessageRequest
		json.NewDecoder(r.Body).Decode(&body)
		got["send"] = body
		json.NewEncoder(w).Encode(SendMessageResponse{Success: true, Message: "sent"})
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return NewBridgeClient(srv.URL), got
}

func TestGetContactsDecodesUnreadPreviewAndTime(t *testing.T) {
	bc, _ := fakeBridge(t)
	contacts, err := bc.GetContactsFromDatabase()
	require.NoError(t, err)
	require.Len(t, contacts, 2)
	assert.Equal(t, 2, contacts[0].Unread)
	assert.Equal(t, "hi", contacts[0].LastMsg)
	assert.Equal(t, time.Unix(1700000000, 0), contacts[0].LastMessageTime)
	assert.True(t, contacts[1].IsGroup)
	assert.True(t, contacts[1].IsCommunity)
	assert.True(t, contacts[1].IsArchived)
	assert.True(t, contacts[1].IsMention)
	assert.True(t, contacts[1].LastMessageTime.IsZero())
	assert.Equal(t, "+1", contacts[0].Phone)
	assert.Equal(t, "", contacts[1].Phone, "phone is optional")
}

func TestGetMessagesMapsMediaAndQuotes(t *testing.T) {
	bc, got := fakeBridge(t)
	msgs, err := bc.GetMessagesFromDatabase("12+34@s.whatsapp.net", 50)
	require.NoError(t, err)
	assert.Equal(t, "12+34@s.whatsapp.net", got["chat_jid"], "chat JID is query-escaped")
	require.Len(t, msgs, 2)
	assert.Equal(t, "image", msgs[0].MediaType)
	assert.Equal(t, "a.jpg", msgs[0].Filename)
	assert.Equal(t, "12+34@s.whatsapp.net", msgs[0].ChatJID)
	assert.True(t, msgs[1].IsOwn)
	assert.Equal(t, "hi", msgs[1].QuotedText)
	assert.Equal(t, "Ann Lee", msgs[0].SenderName)
	assert.Equal(t, "", msgs[1].SenderName, "sender_name is optional")
	assert.Equal(t, "Ann Lee", msgs[1].QuotedFrom, "the quoted message's author")
	assert.False(t, msgs[1].QuotedOwn)
	assert.Equal(t, "", msgs[0].QuotedFrom, "quote fields are optional")
}

func TestGetUpdates(t *testing.T) {
	bc, got := fakeBridge(t)
	cursor, msgs, err := bc.GetUpdates(-1)
	require.NoError(t, err)
	assert.Equal(t, "-1", got["after"])
	assert.Equal(t, int64(42), cursor)
	require.Len(t, msgs, 1)
	assert.Equal(t, "Ann", msgs[0].ChatName)
	assert.Equal(t, "1@s.whatsapp.net", msgs[0].ChatJID)
	assert.Equal(t, "Ann Lee", msgs[0].SenderName)
	assert.Equal(t, "yes", msgs[0].QuotedText)
	assert.True(t, msgs[0].QuotedOwn, "a reply to your own message")
}

func TestGetUpdatesReportsMissingEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler()) // an older bridge
	defer srv.Close()
	cursor, _, err := NewBridgeClient(srv.URL).GetUpdates(7)
	assert.Error(t, err)
	assert.Equal(t, int64(7), cursor, "cursor is kept so polling can resume")
}

func TestMarkReadAndSendReply(t *testing.T) {
	bc, got := fakeBridge(t)
	require.NoError(t, bc.MarkRead("1@s.whatsapp.net"))
	assert.Equal(t, "1@s.whatsapp.net", got["read"])

	ok, _, err := bc.SendReply("1@s.whatsapp.net", "sure", "m1")
	require.NoError(t, err)
	assert.True(t, ok)
	sent := got["send"].(SendMessageRequest)
	assert.Equal(t, "m1", sent.ReplyToID)
	assert.Equal(t, "sure", sent.Message)
}
