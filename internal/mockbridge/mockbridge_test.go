package mockbridge

import (
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/sanjeevik89/watui/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The mock is checked through the real BridgeClient, so it is held to exactly
// what WaTUI decodes.
func newClient(t *testing.T, opts Options) (*Server, *whatsapp.BridgeClient) {
	t.Helper()
	if opts.MediaDir == "" {
		opts.MediaDir = t.TempDir()
	}
	s := New(opts)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return s, whatsapp.NewBridgeClient(ts.URL)
}

func TestChatsAreNewestFirstWithPreviewsAndUnread(t *testing.T) {
	_, c := newClient(t, Options{})
	chats, err := c.GetContactsFromDatabase()
	require.NoError(t, err)
	require.Len(t, chats, 21) // 9 direct, 1 unnamed direct, 7 groups (one in a community, one archived), status, a channel, 2 businesses
	for i := 1; i < len(chats); i++ {
		assert.False(t, chats[i].LastMessageTime.After(chats[i-1].LastMessageTime), "chat %d is newer than chat %d", i, i-1)
	}
	byJID := map[string]int{}
	for i, ch := range chats {
		byJID[ch.JID] = i
	}
	platform := chats[byJID[groupPlatform]]
	assert.True(t, platform.IsGroup)
	assert.Equal(t, 5, platform.Unread)
	assert.Equal(t, "Rollback done, graphs are back to normal ✅", platform.LastMsg)
	assert.Equal(t, "", chats[byJID[dm(cold)]].Name, "the unknown number has no saved name")
	assert.True(t, chats[byJID[dm(parcel)]].IsBusiness)
	assert.True(t, chats[byJID[dm(bank)]].IsBusiness)
	assert.False(t, chats[byJID[dm(priya)]].IsBusiness)
}

func TestMessagesCarryMediaQuotesAndOwnership(t *testing.T) {
	_, c := newClient(t, Options{})
	msgs, err := c.GetMessagesFromDatabase(dm(priya), 100)
	require.NoError(t, err)
	require.Len(t, msgs, 10)
	assert.Equal(t, "image", msgs[5].MediaType)
	assert.Equal(t, "ramen-menu.jpg", msgs[5].Filename)
	assert.True(t, msgs[7].IsOwn)
	assert.NotEmpty(t, msgs[7].QuotedText)
	assert.Equal(t, "Priya Raman", msgs[7].QuotedFrom, "the quoted message's author")

	group, err := c.GetMessagesFromDatabase(groupPlatform, 100)
	require.NoError(t, err)
	authors := map[string]string{}
	for _, m := range group {
		if m.QuotedText != "" {
			authors[m.Text] = quoteWho(m)
		}
	}
	assert.Equal(t, map[string]string{
		"Already on it, PR coming up.":                         "You",
		"Welcome! Docs are pinned in the channel description.": "+" + stray, // not in your contacts
	}, authors)
	for i := 1; i < len(msgs); i++ {
		assert.False(t, msgs[i].Timestamp.Before(msgs[i-1].Timestamp), "messages are oldest first")
	}
}

func TestUpdatesFeedReadAndSend(t *testing.T) {
	s, c := newClient(t, Options{AutoReply: true, ReplyDelay: 10 * time.Millisecond})

	cursor, msgs, err := c.GetUpdates(-1)
	require.NoError(t, err)
	assert.Empty(t, msgs, "the first call only returns the cursor")

	s.Inject(dm(aisha), aisha, "Never mind, it's back up")
	assert.Equal(t, 2, s.Unread(dm(aisha)))
	cursor2, msgs, err := c.GetUpdates(cursor)
	require.NoError(t, err)
	require.Len(t, msgs, 1)
	assert.Equal(t, dm(aisha), msgs[0].ChatJID)
	assert.Equal(t, "Aisha Bello", msgs[0].ChatName)
	assert.Greater(t, cursor2, cursor)

	require.NoError(t, c.MarkRead(dm(aisha)))
	assert.Equal(t, 0, s.Unread(dm(aisha)))
	assert.Equal(t, []string{dm(aisha)}, s.Reads())

	history, err := c.GetMessagesFromDatabase(dm(aisha), 100)
	require.NoError(t, err)
	ok, _, err := c.SendReply(aisha, "Great, thanks!", history[0].ID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, []SendRecord{{Recipient: aisha, Message: "Great, thanks!", ReplyToID: history[0].ID, Wire: "Great, thanks!"}}, s.Sends())

	// The sent message and, shortly after, the auto-reply arrive on the feed
	require.Eventually(t, func() bool {
		_, msgs, err := c.GetUpdates(cursor2)
		return err == nil && len(msgs) == 2 && msgs[0].IsOwn && !msgs[1].IsOwn
	}, 2*time.Second, 20*time.Millisecond)

	history, err = c.GetMessagesFromDatabase(dm(aisha), 100)
	require.NoError(t, err)
	assert.Equal(t, "Quick one: is the staging cluster down for you too?", history[2].QuotedText)
	assert.Equal(t, "Aisha Bello", history[2].QuotedFrom, "a reply keeps the quoted message's author")
}

// quoteWho is "You" or the quoted author's name.
func quoteWho(m types.Message) string {
	if m.QuotedOwn {
		return "You"
	}
	return m.QuotedFrom
}

func TestDownloadWritesAFile(t *testing.T) {
	_, c := newClient(t, Options{})
	msgs, err := c.GetMessagesFromDatabase(dm(marcus), 100)
	require.NoError(t, err)
	var docID string
	for _, m := range msgs {
		if m.MediaType == "document" {
			docID = m.ID
		}
	}
	require.NotEmpty(t, docID)
	ok, name, path, err := c.DownloadMedia(docID, dm(marcus))
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "Q1-roadmap-v3.pdf", name)
	_, err = os.Stat(path)
	assert.NoError(t, err)

	ok, _, _, _ = c.DownloadMedia(msgs[0].ID, dm(marcus))
	assert.False(t, ok, "a text message has nothing to download")
}

func TestChatterInjectsMessages(t *testing.T) {
	s, c := newClient(t, Options{})
	cursor, _, err := c.GetUpdates(-1)
	require.NoError(t, err)
	stop := make(chan struct{})
	go s.Chatter(5*time.Millisecond, stop)
	defer close(stop)
	require.Eventually(t, func() bool {
		_, msgs, err := c.GetUpdates(cursor)
		return err == nil && len(msgs) >= 2
	}, 2*time.Second, 10*time.Millisecond)
}
