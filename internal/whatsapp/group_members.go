package whatsapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// GroupMember is one member of a group other than you: the JID a mention of
// them uses, their name, and their phone number when the bridge knows it.
type GroupMember struct {
	JID   string `json:"jid"`
	Name  string `json:"name"`
	Phone string `json:"phone,omitempty"`
}

// GroupMembersResponse is the bridge's answer to GET /api/group-members.
type GroupMembersResponse struct {
	Success bool          `json:"success"`
	Message string        `json:"message,omitempty"`
	Members []GroupMember `json:"members"`
}

// MentionRef is one mention in a message sent with SendText: the person's JID,
// and the name the message's text uses for them after an "@". The bridge
// writes WhatsApp's form of the mention ("@<number>") in its place.
type MentionRef struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
}

// ErrGroupMembersUnsupported means the bridge has no /api/group-members: a
// watbridge from before mention suggestions.
var ErrGroupMembersUnsupported = errors.New("this bridge can't suggest group members; update watbridge")

// GroupMembersTimeout bounds one members lookup. The bridge asks WhatsApp and
// gives up after 20 seconds.
var GroupMembersTimeout = 30 * time.Second

// GroupMembers lists a group's members other than you, sorted by name. Any 404
// means the bridge is too old to list them (ErrGroupMembersUnsupported).
func (bc *BridgeClient) GroupMembers(chatJID string) ([]GroupMember, error) {
	u := bc.baseURL + "/api/group-members?chat_jid=" + url.QueryEscape(chatJID)
	resp, err := (&http.Client{Timeout: GroupMembersTimeout}).Get(u)
	if err != nil {
		return nil, fmt.Errorf("could not reach the bridge: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrGroupMembersUnsupported
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))

	var out GroupMembersResponse
	if err := json.Unmarshal(data, &out); err != nil {
		text := strings.TrimSpace(string(data))
		if text == "" {
			text = resp.Status
		}
		return nil, fmt.Errorf("the bridge answered %s", text)
	}
	if !out.Success {
		if out.Message == "" {
			out.Message = resp.Status
		}
		return nil, errors.New(out.Message)
	}
	return out.Members, nil
}

// SendText sends a text message, quoting replyToID when it isn't empty, with
// the given mentions (none when nil).
func (bc *BridgeClient) SendText(recipient, message, replyToID string, mentions []MentionRef, mentionAll bool) (bool, string, error) {
	return bc.postSend(SendMessageRequest{
		Recipient: recipient, Message: message, ReplyToID: replyToID,
		Mentions: mentions, MentionAll: mentionAll,
	})
}
