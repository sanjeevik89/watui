package main

// Muted chats.
//
// Muting a chat on your phone is synced to linked devices as app state, and
// whatsmeow keeps it for each chat as MutedUntil: when the mute ends, or a date
// far in the future for "always". The bridge reports it with chats and live
// updates so WaTUI stays quiet for the chats your phone keeps quiet.

import (
	"context"
	"time"

	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// chatSettingsSource is the part of whatsmeow's device store that mutes are read
// from.
type chatSettingsSource interface {
	GetChatSettings(ctx context.Context, chat types.JID) (types.LocalChatSettings, error)
	// GetAltJID maps a LID to its phone-number JID and back; EmptyJID if unknown.
	GetAltJID(ctx context.Context, jid types.JID) (types.JID, error)
}

func (d deviceContacts) GetChatSettings(ctx context.Context, jid types.JID) (types.LocalChatSettings, error) {
	dev := d.device()
	if dev == nil || dev.ChatSettings == nil {
		return types.LocalChatSettings{}, nil
	}
	return dev.ChatSettings.GetChatSettings(ctx, jid)
}

// mutedUntil is when the chat's mute ends, or the zero time if it isn't muted at
// now. WhatsApp may record the mute of a direct chat under its phone number or
// under its LID, so both are checked.
func (s *MessageStore) mutedUntil(ctx context.Context, chatJID string, now time.Time) time.Time {
	if s.settings == nil {
		return time.Time{}
	}
	jid, err := types.ParseJID(chatJID)
	if err != nil || jid.IsEmpty() {
		return time.Time{}
	}
	jid = jid.ToNonAD()
	jids := []types.JID{jid}
	if jid.Server == types.DefaultUserServer || jid.Server == types.HiddenUserServer {
		if alt, err := s.settings.GetAltJID(ctx, jid); err == nil && !alt.IsEmpty() {
			jids = append(jids, alt.ToNonAD())
		}
	}
	var until time.Time
	for _, j := range jids {
		cs, err := s.settings.GetChatSettings(ctx, j)
		if err == nil && cs.Found && cs.MutedUntil.After(now) && cs.MutedUntil.After(until) {
			until = cs.MutedUntil
		}
	}
	return until
}

// isArchived follows the phone's synchronized local chat setting, checking
// both the stored JID and its phone/LID alternative.
func (s *MessageStore) isArchived(ctx context.Context, chatJID string) bool {
	if s.settings == nil {
		return false
	}
	jid, err := types.ParseJID(chatJID)
	if err != nil || jid.IsEmpty() {
		return false
	}
	jid = jid.ToNonAD()
	jids := []types.JID{jid}
	if jid.Server == types.DefaultUserServer || jid.Server == types.HiddenUserServer {
		if alt, err := s.settings.GetAltJID(ctx, jid); err == nil && !alt.IsEmpty() {
			jids = append(jids, alt.ToNonAD())
		}
	}
	for _, candidate := range jids {
		settings, err := s.settings.GetChatSettings(ctx, candidate)
		if err == nil && settings.Found && settings.Archived {
			return true
		}
	}
	return false
}

// describeMute is the bridge log line for a mute or unmute made on your phone,
// so the log shows that it reached the bridge. whatsmeow has already stored it
// by then, and the API reads it on every request.
func describeMute(v *events.Mute) string {
	chat := "Chat " + v.JID.String()
	switch {
	case !v.Action.GetMuted():
		return chat + " unmuted on your phone"
	case v.Action.GetMuteEndTimestamp() < 0:
		return chat + " muted on your phone (always)"
	}
	return chat + " muted on your phone until " + time.UnixMilli(v.Action.GetMuteEndTimestamp()).Format("2006-01-02 15:04")
}

// muteEnd is how the API reports a mute's end: Unix seconds, or -1 for "always".
func muteEnd(until time.Time) int64 {
	if until.Equal(store.MutedForever) {
		return -1
	}
	return until.Unix()
}

// muteCache looks up each chat's mute once per API call.
type muteCache struct {
	store *MessageStore
	now   time.Time
	seen  map[string]time.Time
}

func newMuteCache(s *MessageStore) *muteCache {
	return &muteCache{store: s, now: time.Now(), seen: map[string]time.Time{}}
}

func (c *muteCache) until(ctx context.Context, chatJID string) time.Time {
	if until, ok := c.seen[chatJID]; ok {
		return until
	}
	until := c.store.mutedUntil(ctx, chatJID, c.now)
	c.seen[chatJID] = until
	return until
}
