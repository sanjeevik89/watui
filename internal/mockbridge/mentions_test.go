package mockbridge

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGroupMembersAreSortedByName(t *testing.T) {
	_, c := newClient(t, Options{})
	members, err := c.GroupMembers(groupPlatform)
	require.NoError(t, err)
	assert.Equal(t, []whatsapp.GroupMember{
		{JID: dm(stray), Name: "+" + stray, Phone: "+" + stray},
		{JID: dm(aisha), Name: "Aisha Bello", Phone: "+" + aisha},
		{JID: dm(jonas), Name: "Jonas Weber", Phone: "+" + jonas},
		{JID: dm(marcus), Name: "Marcus Chen", Phone: "+" + marcus},
	}, members)
}

func TestGroupMembersRefusals(t *testing.T) {
	_, c := newClient(t, Options{})
	_, err := c.GroupMembers(dm(priya))
	assert.EqualError(t, err, "chat_jid must be a group")
	_, err = c.GroupMembers("")
	assert.EqualError(t, err, "chat_jid is required")
	_, err = c.GroupMembers("120363000000000077@g.us")
	assert.EqualError(t, err, "Couldn't get the group's members: item-not-found")

	_, old := newClient(t, Options{NoGroupMembers: true})
	_, err = old.GroupMembers(groupPlatform)
	assert.ErrorIs(t, err, whatsapp.ErrGroupMembersUnsupported)

	s := New(Options{MediaDir: t.TempDir()})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/group-members?chat_jid="+groupPlatform, nil))
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}

func TestSendAppliesMentionsLikeWatbridge(t *testing.T) {
	s, c := newClient(t, Options{})
	ok, _, err := c.SendText(groupPlatform, "Hi @Marcus Chen and @Marcus, ping @+15550100150 and @Ghost", "", []whatsapp.MentionRef{
		{JID: dm(marcus), Name: "Marcus Chen"},
		{JID: dm(stray), Name: "+" + stray},
		{JID: groupFamily, Name: "Ghost"},     // not a person
		{JID: dm(jonas), Name: "Jonas Weber"}, // not in the text
	}, false)
	require.NoError(t, err)
	require.True(t, ok)

	sends := s.Sends()
	require.Len(t, sends, 1)
	assert.Equal(t, "Hi @15550100102 and @Marcus, ping @15550100150 and @Ghost", sends[0].Wire)
	assert.Equal(t, []string{dm(marcus), dm(stray)}, sends[0].Mentioned)
	assert.Len(t, sends[0].Mentions, 4, "the mentions are recorded as sent")

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/mock/sends", nil))
	assert.JSONEq(t, `{"sends":[{"recipient":"`+groupPlatform+`",
		"message":"Hi @Marcus Chen and @Marcus, ping @+15550100150 and @Ghost",
		"mentions":[{"jid":"`+dm(marcus)+`","name":"Marcus Chen"},{"jid":"`+dm(stray)+`","name":"+`+stray+`"},
			{"jid":"`+groupFamily+`","name":"Ghost"},{"jid":"`+dm(jonas)+`","name":"Jonas Weber"}],
		"mentioned":["`+dm(marcus)+`","`+dm(stray)+`"],
		"wire":"Hi @15550100102 and @Marcus, ping @15550100150 and @Ghost"}]}`, rec.Body.String())

	msgs, err := c.GetMessagesFromDatabase(groupPlatform, 100)
	require.NoError(t, err)
	last := msgs[len(msgs)-1]
	assert.True(t, last.IsOwn)
	assert.Equal(t, "Hi @Marcus Chen and @Marcus, ping @+15550100150 and @Ghost", last.Text, "the bridge reads mentions back by name")
}
