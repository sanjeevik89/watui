package main

// Forwarded messages carry how many times they've been passed on, and for a
// channel's post the channel's name. WaTUI labels them like the phone does.

import waProto "go.mau.fi/whatsmeow/binary/proto"

// forwardInfo is what a message says about being forwarded.
type forwardInfo struct {
	Score int    // 0 when it isn't forwarded
	From  string // the channel it was forwarded from, if any
}

func extractForward(msg *waProto.Message) forwardInfo {
	ci := contextInfo(msg)
	if !ci.GetIsForwarded() {
		return forwardInfo{}
	}
	return forwardInfo{
		Score: max(1, int(ci.GetForwardingScore())),
		From:  cleanName(ci.GetForwardedNewsletterMessageInfo().GetNewsletterName()),
	}
}

// SetForward records that a stored message was forwarded.
func (store *MessageStore) SetForward(id, chatJID string, f forwardInfo) error {
	if f.Score == 0 {
		return nil
	}
	_, err := store.db.Exec("UPDATE messages SET forwarding_score = ?, forwarded_from = ? WHERE id = ? AND chat_jid = ?",
		f.Score, f.From, id, chatJID)
	return err
}
