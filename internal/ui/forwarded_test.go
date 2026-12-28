package ui

import (
	"testing"

	"github.com/sanjeevik89/watui/pkg/types"
	"github.com/stretchr/testify/assert"
)

func TestForwardTag(t *testing.T) {
	assert.Equal(t, "", forwardTag(types.Message{}))
	assert.Equal(t, "[forwarded]", forwardTag(types.Message{ForwardingScore: 1}))
	assert.Equal(t, "[forwarded many times]", forwardTag(types.Message{ForwardingScore: 5}))
	assert.Equal(t, "[forwarded from Tips]", forwardTag(types.Message{ForwardingScore: 1, ForwardedFrom: "Tips"}))
}
