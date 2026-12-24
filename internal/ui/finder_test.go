package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/sanjeevik89/watui/pkg/types"
	"github.com/stretchr/testify/assert"
)

func TestMatchesAllTerms(t *testing.T) {
	assert.True(t, MatchesAllTerms("Dev Team Group", ""))
	assert.True(t, MatchesAllTerms("Dev Team Group", "team dev"), "terms match in any order")
	assert.True(t, MatchesAllTerms("Dev Team Group", "TEA"), "case-insensitive substrings")
	assert.False(t, MatchesAllTerms("Dev Team Group", "team ops"), "every term must match")
}

func TestBuildFinderItems_ChatsThenActiveChatMessagesNewestFirst(t *testing.T) {
	contacts := []types.Contact{
		{JID: "a@s.whatsapp.net", Name: "Alice"},
		{JID: "g@g.us", Name: "Team", IsGroup: true},
	}
	msgs := []types.Message{
		{ID: "m1", From: "263", Text: "first", Timestamp: time.Now().Add(-time.Minute)},
		{ID: "m2", IsOwn: true, Text: "second", Timestamp: time.Now()},
	}

	items := buildFinderItems(contacts, "a@s.whatsapp.net", msgs, nil)
	assert.Len(t, items, 4)
	assert.Equal(t, finderChat, items[0].kind)
	assert.Equal(t, "group", items[1].detail)
	assert.Equal(t, "m2", items[2].msgID, "newest message first")
	assert.Equal(t, "You: second", items[2].label)
	assert.Equal(t, "+263: first", items[3].label)

	// Without an open chat only chats are searchable
	assert.Len(t, buildFinderItems(contacts, "", msgs, nil), 2)
}

func TestFilterFinderItems(t *testing.T) {
	contacts := []types.Contact{{JID: "a@s.whatsapp.net", Name: "Alice"}, {JID: "b@s.whatsapp.net", Name: "Bob"}}
	msgs := []types.Message{{ID: "m1", Text: "lunch with alice?"}}
	items := buildFinderItems(contacts, "b@s.whatsapp.net", msgs, nil)

	got := filterFinderItems(items, "alice")
	assert.Len(t, got, 2)
	assert.Equal(t, finderChat, got[0].kind, "chats rank before messages")
	assert.Equal(t, "m1", got[1].msgID)

	assert.Empty(t, filterFinderItems(items, "zzz"))
}

func TestFilterFinderItemsCapsResults(t *testing.T) {
	var contacts []types.Contact
	for i := 0; i < maxFinderResults+20; i++ {
		contacts = append(contacts, types.Contact{JID: fmt.Sprintf("%d@s.whatsapp.net", i), Name: fmt.Sprintf("Chat %d", i)})
	}
	assert.Len(t, filterFinderItems(buildFinderItems(contacts, "", nil, nil), "chat"), maxFinderResults)
}
