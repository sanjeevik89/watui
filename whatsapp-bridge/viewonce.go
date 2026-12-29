package main

// View-once photos, videos and voice messages open only on your phone. The bridge
// records which messages are view once and never downloads their media.

import (
	"errors"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types/events"
)

var errViewOnce = errors.New("view-once media opens only on your phone")

// isViewOnce reports whether an unwrapped message is view once: it came in a
// view-once wrapper, or its media says so itself.
func isViewOnce(evt *events.Message) bool {
	if evt == nil {
		return false
	}
	msg := evt.Message
	return evt.IsViewOnce || evt.IsViewOnceV2 || evt.IsViewOnceV2Extension ||
		msg.GetImageMessage().GetViewOnce() ||
		msg.GetVideoMessage().GetViewOnce() ||
		msg.GetAudioMessage().GetViewOnce()
}

// unwrapSynced unwraps a history-sync message as whatsmeow does a live one,
// keeping the flags that say how it was wrapped.
func unwrapSynced(raw *waProto.Message) *events.Message {
	return (&events.Message{RawMessage: raw}).UnwrapRaw()
}

// SetViewOnce marks a stored message as view once. Nothing unmarks it.
func (store *MessageStore) SetViewOnce(id, chatJID string) error {
	_, err := store.db.Exec("UPDATE messages SET view_once = 1 WHERE id = ? AND chat_jid = ?", id, chatJID)
	return err
}
