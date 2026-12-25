package mockbridge

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/stretchr/testify/require"
)

func TestChatMetadataIsPresentInChatsResponse(t *testing.T) {
	server := New(Options{Empty: true})
	server.AddChat(Chat{
		JID: "community@g.us", Name: "Community", IsGroup: true,
		IsCommunity: true, IsArchived: true, IsMention: true,
	})
	httpServer := httptest.NewServer(server.Handler())
	defer httpServer.Close()

	resp, err := httpServer.Client().Get(httpServer.URL + "/api/chats")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, 200, resp.StatusCode)

	var result whatsapp.ChatsResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	require.Len(t, result.Chats, 1)
	require.True(t, result.Chats[0].IsCommunity)
	require.True(t, result.Chats[0].IsArchived)
	require.True(t, result.Chats[0].IsMention)
}
