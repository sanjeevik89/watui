package ui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestViewOnceMediaIsTaggedAndNotDownloaded(t *testing.T) {
	h := newHarness(t, 120, 34)
	h.open("Mei Tanaka")
	assert.Contains(t, h.view(), "[view once]")
	h.keys("d")
	assert.Equal(t, "View-once media opens only on your phone", h.m.flash)
	assert.Empty(t, h.m.mediaPaths)
}
