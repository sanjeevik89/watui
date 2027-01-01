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

func membersServer(t *testing.T, code int, body string, query *string) *BridgeClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/api/group-members", r.URL.Path)
		if query != nil {
			*query = r.URL.Query().Get("chat_jid")
		}
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return NewBridgeClient(srv.URL)
}

func TestGroupMembers(t *testing.T) {
	var asked string
	c := membersServer(t, 200, `{"success":true,"members":[{"jid":"208123456789012@lid","name":"Priya Raman","phone":"+15550100101"},{"jid":"15550100102@s.whatsapp.net","name":"Marcus Chen"}]}`, &asked)
	got, err := c.GroupMembers("120363000000000001@g.us")
	require.NoError(t, err)
	assert.Equal(t, "120363000000000001@g.us", asked)
	assert.Equal(t, []GroupMember{
		{JID: "208123456789012@lid", Name: "Priya Raman", Phone: "+15550100101"},
		{JID: "15550100102@s.whatsapp.net", Name: "Marcus Chen"},
	}, got)
}

func TestGroupMembersErrors(t *testing.T) {
	for _, body := range []string{"404 page not found\n", `{"success":false,"message":"not found"}`} {
		_, err := membersServer(t, 404, body, nil).GroupMembers("g@g.us")
		assert.ErrorIs(t, err, ErrGroupMembersUnsupported, "any 404 is a bridge from before /api/group-members: %q", body)
	}

	_, err := membersServer(t, 502, `{"success":false,"message":"Couldn't get the group's members: item-not-found","members":[]}`, nil).GroupMembers("g@g.us")
	assert.EqualError(t, err, "Couldn't get the group's members: item-not-found")

	_, err = membersServer(t, 503, `{"success":false}`, nil).GroupMembers("g@g.us")
	assert.EqualError(t, err, "503 Service Unavailable")

	_, err = membersServer(t, 500, "boom", nil).GroupMembers("g@g.us")
	assert.EqualError(t, err, "the bridge answered boom")

	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	_, err = NewBridgeClient(url).GroupMembers("g@g.us")
	assert.ErrorContains(t, err, "could not reach the bridge")
}

func TestSendTextCarriesMentions(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		require.NoError(t, json.Unmarshal(data, &got))
		_, _ = io.WriteString(w, `{"success":true,"message":"Message sent"}`)
	}))
	t.Cleanup(srv.Close)
	c := NewBridgeClient(srv.URL)

	ok, _, err := c.SendText("g@g.us", "Hi @Priya Raman", "Q1", []MentionRef{{JID: "208123456789012@lid", Name: "Priya Raman"}}, false)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, map[string]any{
		"recipient": "g@g.us", "message": "Hi @Priya Raman", "reply_to_id": "Q1",
		"mentions": []any{map[string]any{"jid": "208123456789012@lid", "name": "Priya Raman"}},
	}, got)

	got = nil
	_, _, err = c.SendText("g@g.us", "plain", "", nil, false)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"recipient": "g@g.us", "message": "plain"}, got, "no mentions and no reply send neither field")
}
