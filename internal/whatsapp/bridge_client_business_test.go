package whatsapp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBusinessAccountsFromTheBridge(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/chats", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"success":true,"chats":[
			{"jid":"15550100160@s.whatsapp.net","name":"Swift Parcel","muted":false,"is_business":true},
			{"jid":"15550100101@s.whatsapp.net","name":"Ann","muted":false,"is_business":false},
			{"jid":"15550100102@s.whatsapp.net","name":"Bo"}]}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	contacts, err := NewBridgeClient(srv.URL).GetContactsFromDatabase()
	require.NoError(t, err)
	require.Len(t, contacts, 3)
	assert.True(t, contacts[0].IsBusiness)
	assert.False(t, contacts[1].IsBusiness)
	assert.False(t, contacts[2].IsBusiness, "an older bridge sends no is_business: listed as before")
}
