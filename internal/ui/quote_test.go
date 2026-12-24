package ui

import (
	"strings"
	"testing"

	"github.com/sanjeevik89/watui/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bodyText is a message's body as the transcript draws it, without colours.
func bodyText(m Model, msg types.Message) string {
	var b strings.Builder
	for _, s := range m.bodySegs(msg) {
		b.WriteString(s.s)
	}
	return b.String()
}

func TestQuotesNameTheirAuthor(t *testing.T) {
	m := readyModel(t, 120, 30)
	q := "Can we move the standup to 10?"
	reply := types.Message{Text: "Sounds good", QuotedText: q}

	withName := reply
	withName.QuotedFrom = "Marcus Chen"
	assert.Equal(t, "Sounds good (re: Marcus Chen: Can we move the standup to 10?)", bodyText(m, withName))

	mine := reply
	mine.QuotedOwn, mine.QuotedFrom = true, "ignored"
	assert.Equal(t, "Sounds good (re: You: Can we move the standup to 10?)", bodyText(m, mine))

	assert.Equal(t, "Sounds good (re: Can we move the standup to 10?)", bodyText(m, reply),
		"older bridges send no author: the quote shows as before")

	odd := reply
	odd.QuotedFrom = "Eve\x1b[31m " + strings.Repeat("Longname", 8)
	who := quoteAuthor(odd)
	assert.NotContains(t, who, "\x1b", "names are sanitised")
	assert.LessOrEqual(t, len([]rune(who)), 33, "and kept short (32 runes and …)")

	assert.Equal(t, "", quoteAuthor(types.Message{Text: "hi", QuotedFrom: "Marcus", QuotedOwn: true}),
		"a message that quotes nothing has no quote author")
}

func TestFinderMatchesTheQuotedAuthor(t *testing.T) {
	msgs := []types.Message{
		{ID: "a", Text: "Oh nice, I'm getting the tonkotsu", IsOwn: true, QuotedText: "This is the menu", QuotedFrom: "Priya Raman"},
		{ID: "b", Text: "tonkotsu for me too", IsOwn: true},
	}
	items := filterFinderItems(buildFinderItems(nil, "chat@s.whatsapp.net", msgs, nil), "priya tonkotsu")
	require.Len(t, items, 1)
	assert.Equal(t, "a", items[0].msgID)
}

func TestASentReplyKeepsTheQuotedAuthor(t *testing.T) {
	m := press(readyModel(t, 120, 30), "j")
	msgs := m.messages[m.activeChat]
	theirs, mine := -1, -1
	for i, msg := range msgs {
		if msg.IsOwn {
			mine = i
		} else {
			theirs = i
		}
	}
	require.True(t, theirs >= 0 && mine >= 0, "the sample chat has messages from both sides")

	m.replyToID = msgs[theirs].ID
	m.sendMessage("Sounds good")
	sent := m.messages[m.activeChat][len(m.messages[m.activeChat])-1]
	assert.Equal(t, m.senderLabel(msgs[theirs]), sent.QuotedFrom)
	assert.False(t, sent.QuotedOwn)

	m.replyToID = msgs[mine].ID
	m.sendMessage("Also this")
	sent = m.messages[m.activeChat][len(m.messages[m.activeChat])-1]
	assert.True(t, sent.QuotedOwn)
	assert.Contains(t, bodyText(m, sent), "(re: You: ")
}

func TestQuotedRepliesShowTheirAuthorWithTheMockBridge(t *testing.T) {
	h := newHarness(t, 300, 60) // wide enough that no quote wraps
	h.open("Platform Team")
	screen := h.screen()
	assert.Contains(t, screen, "(re: You: Nice catch. Can we switch")
	assert.Contains(t, screen, "(re: +15550100150: Hi all, I'm the new SRE", "a member who isn't a contact: the number")

	h.open("Priya Raman")
	assert.Contains(t, h.screen(), "(re: Priya Raman: This is the menu")

	// A reply you send names the author of the message you picked
	h.open("Aisha Bello")
	h.keys("tab", "up")
	h.typeText("Looking now")
	h.keys("enter")
	assert.Contains(t, h.screen(), "Looking now (re: Aisha Bello: Quick one: is the staging cluster")
}
