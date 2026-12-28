package whatsapp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMentionsAndRepliesToYouFromTheBridge(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/mentions", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "500", r.URL.Query().Get("limit"))
		w.Write([]byte(`{"success":true,"mentions":[
			{"id":"m1","chat_jid":"120363000000000001@g.us","chat_name":"Platform Team","text":"@You look",
			 "timestamp":1766900000,"sender_name":"Priya","mentioned_me":true},
			{"id":"r1","chat_jid":"120363000000000002@g.us","chat_name":"Family","text":"I do",
			 "timestamp":1766899000,"quoted_text":"Who has the keys?","quoted_from_me":true}]}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	mentions, err := NewBridgeClient(srv.URL).GetMentions(500)
	require.NoError(t, err)
	require.Len(t, mentions, 2)
	assert.Equal(t, "120363000000000001@g.us", mentions[0].ChatJID)
	assert.Equal(t, "Platform Team", mentions[0].ChatName)
	assert.Equal(t, "Priya", mentions[0].SenderName)
	assert.True(t, mentions[0].MentionedMe)
	assert.False(t, mentions[0].QuotedOwn)
	assert.False(t, mentions[1].MentionedMe, "a reply to you is not a mention")
	assert.True(t, mentions[1].QuotedOwn)
	assert.Equal(t, "Who has the keys?", mentions[1].QuotedText)
}
