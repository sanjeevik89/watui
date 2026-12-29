package mockbridge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestForwardCopiesTheMessageWithItsScore(t *testing.T) {
	s, c := newClient(t, Options{})
	msgs, err := c.GetMessagesFromDatabase(dm(lucia), 100)
	require.NoError(t, err)
	chain, own := msgs[0], msgs[len(msgs)-1]
	require.Equal(t, 6, chain.ForwardingScore)
	require.True(t, own.IsOwn)

	resp, err := c.ForwardMessage(dm(lucia), chain.ID, []string{dm(marcus)})
	require.NoError(t, err)
	require.True(t, resp.Success)
	got, err := c.GetMessagesFromDatabase(dm(marcus), 100)
	require.NoError(t, err)
	copied := got[len(got)-1]
	assert.Equal(t, resp.Results[0].ID, copied.ID)
	assert.Equal(t, chain.Text, copied.Text)
	assert.Equal(t, 7, copied.ForwardingScore)
	assert.True(t, copied.IsOwn)

	// Your own message: a plain copy
	_, err = c.ForwardMessage(dm(lucia), own.ID, []string{dm(priya), groupPlatform})
	require.NoError(t, err)
	got, _ = c.GetMessagesFromDatabase(groupPlatform, 500)
	assert.Zero(t, got[len(got)-1].ForwardingScore)
	assert.Equal(t, []ForwardRecord{
		{ChatJID: dm(lucia), MessageID: chain.ID, To: []string{dm(marcus)}},
		{ChatJID: dm(lucia), MessageID: own.ID, To: []string{dm(priya), groupPlatform}},
	}, s.Forwards())
}

func TestForwardRefusesWhatTheBridgeRefuses(t *testing.T) {
	s, c := newClient(t, Options{})
	msgs, _ := c.GetMessagesFromDatabase(dm(lucia), 100)
	chain := msgs[0]
	meis, _ := c.GetMessagesFromDatabase(dm(mei), 100)
	for name, call := range map[string]func() error{
		"many times, two chats": func() error {
			_, err := c.ForwardMessage(dm(lucia), chain.ID, []string{dm(marcus), dm(priya)})
			return err
		},
		"status": func() error {
			_, err := c.ForwardMessage(dm(lucia), chain.ID, []string{statusBroadcast})
			return err
		},
		"channel": func() error {
			_, err := c.ForwardMessage(dm(lucia), chain.ID, []string{channelTips})
			return err
		},
		"view once": func() error {
			_, err := c.ForwardMessage(dm(mei), meis[0].ID, []string{dm(marcus)})
			return err
		},
		"unknown": func() error {
			_, err := c.ForwardMessage(dm(lucia), "NOPE", []string{dm(marcus)})
			return err
		},
	} {
		assert.Error(t, call(), name)
	}
	assert.Empty(t, s.Forwards())
}
