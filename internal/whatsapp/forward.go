package whatsapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ForwardRequest asks the bridge to forward a stored message to other chats.
type ForwardRequest struct {
	ChatJID   string   `json:"chat_jid"`
	MessageID string   `json:"message_id"`
	To        []string `json:"to"`
}

// ForwardResult is how forwarding to one chat went: the new message's ID, or
// why it wasn't sent.
type ForwardResult struct {
	To        string `json:"to"`
	ID        string `json:"id,omitempty"`
	Timestamp int64  `json:"timestamp,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ForwardResponse is the bridge's answer to /api/forward. Success is true only
// when every chat got the message.
type ForwardResponse struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Results []ForwardResult `json:"results,omitempty"`
}

// ErrForwardUnsupported means the bridge has no /api/forward: a watbridge from
// before forwarding.
var ErrForwardUnsupported = errors.New("this bridge can't forward messages; update watbridge")

// ForwardTimeout bounds one forward, which for media means downloading and
// uploading it again.
var ForwardTimeout = 10 * time.Minute

// ForwardMessage forwards a stored message to the chats in to. A forward that
// reached some chats and not others returns their results with no error; an
// error means nothing was sent.
func (bc *BridgeClient) ForwardMessage(chatJID, messageID string, to []string) (ForwardResponse, error) {
	body, err := json.Marshal(ForwardRequest{ChatJID: chatJID, MessageID: messageID, To: to})
	if err != nil {
		return ForwardResponse{}, err
	}
	resp, err := (&http.Client{Timeout: ForwardTimeout}).Post(bc.baseURL+"/api/forward", "application/json", bytes.NewReader(body))
	if err != nil {
		return ForwardResponse{}, fmt.Errorf("could not reach the bridge: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))

	var out ForwardResponse
	if err := json.Unmarshal(data, &out); err != nil {
		if resp.StatusCode == http.StatusNotFound {
			return ForwardResponse{}, ErrForwardUnsupported
		}
		text := strings.TrimSpace(string(data))
		if text == "" {
			text = resp.Status
		}
		return ForwardResponse{}, fmt.Errorf("the bridge answered %s", text)
	}
	if !out.Success && len(out.Results) == 0 {
		if out.Message == "" {
			out.Message = resp.Status
		}
		return out, errors.New(out.Message)
	}
	return out, nil
}
