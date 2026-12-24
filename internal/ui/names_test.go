package ui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sanjeevik89/watui/pkg/types"
)

func TestFormatPeerLabelNeverTurnsALIDIntoANumber(t *testing.T) {
	assert.Equal(t, "+15550100101", FormatPeerLabel("15550100101@s.whatsapp.net"))
	assert.Equal(t, "+15550100101", FormatPeerLabel("15550100101"))
	assert.Equal(t, "120363@g.us", FormatPeerLabel("120363@g.us"))
	assert.Equal(t, "", FormatPeerLabel("208123456789012@lid"), "a LID is not a phone number")

	assert.Equal(t, "Priya", displayName(types.Contact{JID: "208@lid", Name: "Priya"}))
	assert.Equal(t, unknownContact, displayName(types.Contact{JID: "208@lid"}))
	assert.Equal(t, "+15550100101", displayName(types.Contact{JID: "15550100101@s.whatsapp.net"}))
}

// Group senders use the names the bridge sends with each message.
func TestGroupSendersUseBridgeNames(t *testing.T) {
	m := readyModel(t, 100, 30)
	group := "120363000000000001@g.us"
	now := time.Now()
	m.setContacts(append(m.sidebar.contacts, types.Contact{JID: group, Name: "Platform Team", IsGroup: true,
		LastMessageTime: now.Add(time.Hour)}))
	m.reselect(group)
	m.openChat(group)

	msgs := []types.Message{
		{ID: "1", From: "208123456789012", Text: "on it", Timestamp: now, SenderName: "Priya Raman"},
		{ID: "2", From: "208123456789012@lid", Text: "who am i", Timestamp: now.Add(time.Second)},
		{ID: "3", From: "15550100150", Text: "hi all", Timestamp: now.Add(2 * time.Second)},
		{ID: "4", From: "me", Text: "mine", Timestamp: now.Add(3 * time.Second), IsOwn: true, SenderName: "ignored"},
	}
	next, _ := m.Update(messagesLoadedMsg{jid: group, messages: msgs})
	m = next.(Model)
	require.Equal(t, group, m.activeChat)

	assert.Equal(t, "Priya Raman", m.senderLabel(m.messages[group][0]))
	assert.Equal(t, "Priya Raman", m.peerName("208123456789012"), "later bubbles from the same sender reuse the name")
	assert.Equal(t, unknownContact, m.peerName("208123456789012@lid"), "no raw LID digits")
	assert.Equal(t, "+15550100150", m.senderLabel(m.messages[group][2]), "a number is shown when no name exists")
	assert.Equal(t, "You", m.senderLabel(m.messages[group][3]))

	view := m.View()
	assert.Contains(t, view, "Priya Raman")
	assert.NotContains(t, view, "+208123456789012")
}
