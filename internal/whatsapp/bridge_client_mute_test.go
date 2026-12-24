package whatsapp

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMutesFromTheBridge(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/chats", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"success":true,"chats":[
			{"jid":"g@g.us","name":"Hikers","is_group":true,"muted":true,"muted_until":-1},
			{"jid":"b@g.us","name":"Books","is_group":true,"muted":true,"muted_until":1798160000},
			{"jid":"1@s.whatsapp.net","name":"Ann"},
			{"jid":"2@s.whatsapp.net","name":"Raj","muted":false}]}`))
	})
	mux.HandleFunc("/api/updates", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"success":true,"cursor":9,"messages":[
			{"id":"m1","chat_jid":"g@g.us","chat_name":"Hikers","chat_muted":true,"timestamp":1700000000},
			{"id":"m2","chat_jid":"1@s.whatsapp.net","chat_name":"Ann","timestamp":1700000000}]}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := NewBridgeClient(srv.URL)

	contacts, err := c.GetContactsFromDatabase()
	require.NoError(t, err)
	require.Len(t, contacts, 4)
	assert.True(t, contacts[0].Muted)
	assert.True(t, contacts[0].MutedUntil.IsZero(), "muted always")
	assert.True(t, contacts[0].MuteKnown)
	assert.True(t, contacts[1].Muted)
	assert.Equal(t, time.Unix(1798160000, 0), contacts[1].MutedUntil)
	assert.False(t, contacts[2].Muted, "an older bridge sends no mute: not muted")
	assert.False(t, contacts[2].MuteKnown, "and WaTUI can tell it doesn't know")
	assert.False(t, contacts[3].Muted)
	assert.True(t, contacts[3].MuteKnown, `"muted":false is a known "not muted"`)

	_, msgs, err := c.GetUpdates(0)
	require.NoError(t, err)
	require.Len(t, msgs, 2)
	assert.True(t, msgs[0].ChatMuted)
	assert.False(t, msgs[1].ChatMuted)
}
