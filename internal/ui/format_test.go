package ui

import (
	"testing"
	"time"

	"github.com/sanjeevik89/watui/pkg/types"
	"github.com/stretchr/testify/assert"
)

func TestFormatPeerLabel(t *testing.T) {
	assert.Equal(t, "+263771234567", FormatPeerLabel("263771234567@s.whatsapp.net"))
	assert.Equal(t, "+263771234567", FormatPeerLabel("263771234567"))
	assert.Equal(t, "123-456@g.us", FormatPeerLabel("123-456@g.us"))
	assert.Equal(t, "", FormatPeerLabel("abc@lid"), "a LID is an opaque ID, not a name or number")
	assert.Equal(t, "Alice", FormatPeerLabel("Alice"))
	assert.Equal(t, "", FormatPeerLabel(""))
}

func TestSameChat(t *testing.T) {
	assert.True(t, SameChat("123@c.us", "123@s.whatsapp.net"))
	assert.True(t, SameChat("ABC@g.us", "abc@g.us"))
	assert.False(t, SameChat("123@g.us", "123@s.whatsapp.net"))
	assert.False(t, SameChat("", ""))
}

func TestMessageBodyAndMediaLabels(t *testing.T) {
	assert.Equal(t, "hello", MessageBody(types.Message{Text: " hello "}))
	assert.Equal(t, "[image]", MessageBody(types.Message{MediaType: "image"}))
	assert.Equal(t, "[doc]", MessageBody(types.Message{MediaType: "document"}))
	assert.Equal(t, "[video] look at this", MessageBody(types.Message{MediaType: "video", Text: "look at this"}))
	assert.Equal(t, "—", MessageBody(types.Message{}))
	assert.Equal(t, "[media]", MediaLabel("ptv"))
}

func TestSanitizeLine(t *testing.T) {
	assert.Equal(t, "a b c", SanitizeLine("a\nb\tc"))
	assert.Equal(t, "zero width", SanitizeLine("zero\u200b width\ufeff"))
	assert.Equal(t, "emoji 👍 kept", SanitizeLine("emoji 👍 kept"))
}

func TestFormatTime(t *testing.T) {
	now := time.Now()
	assert.Equal(t, now.Format("15:04"), formatTime(now))
	old := now.AddDate(0, 0, -3)
	assert.Equal(t, old.Format("Jan 2 15:04"), formatTime(old))
}
