package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sanjeevik89/watui/internal/config"
	"github.com/sanjeevik89/watui/pkg/types"
)

// BridgeClient wraps the WhatsApp bridge REST API
type BridgeClient struct {
	baseURL              string
	httpClient           *http.Client
	isConnected          bool
	MessageEvents        chan *types.Message
	QRCodeEvents         chan QRCodeMessage
	AuthCompleteEvents   chan AuthenticationComplete
	ConnectionStatusChan chan bool
	ConnectionEvents     chan interface{}
	DisconnectEvents     chan interface{}
}

// SendMessageRequest represents a request to send a message via the bridge
type SendMessageRequest struct {
	Recipient string `json:"recipient"`
	Message   string `json:"message"`
	MediaPath string `json:"media_path,omitempty"`
	ReplyToID string `json:"reply_to_id,omitempty"`
	// Mentions are the people the message @mentions (optional); see MentionRef.
	Mentions []MentionRef `json:"mentions,omitempty"`
	// MentionAll marks an @all mention in the message.
	MentionAll bool `json:"mention_all,omitempty"`
}

// SendMessageResponse represents the response from sending a message
type SendMessageResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// DownloadMediaRequest represents a request to download media
type DownloadMediaRequest struct {
	MessageID string `json:"message_id"`
	ChatJID   string `json:"chat_jid"`
}

// DownloadMediaResponse represents the response from downloading media
type DownloadMediaResponse struct {
	Success  bool   `json:"success"`
	Message  string `json:"message"`
	Filename string `json:"filename"`
	Path     string `json:"path"`
}

// NewBridgeClient creates a new bridge client that connects to the WhatsApp bridge API
func NewBridgeClient(baseURL string) *BridgeClient {
	if baseURL == "" {
		baseURL = config.DefaultBridgeURL
	}

	return &BridgeClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		isConnected:          false,
		MessageEvents:        make(chan *types.Message, 100),
		QRCodeEvents:         make(chan QRCodeMessage, 10),
		AuthCompleteEvents:   make(chan AuthenticationComplete, 10),
		ConnectionStatusChan: make(chan bool, 10),
		ConnectionEvents:     make(chan interface{}, 10),
		DisconnectEvents:     make(chan interface{}, 10),
	}
}

// IsConnected checks if the bridge is available and responding
func (bc *BridgeClient) IsConnected() bool {
	// Try a simple health check by attempting to get the client ID
	// Since the bridge doesn't expose explicit health checks, we assume it's connected
	// if we can make basic API calls
	return bc.isConnected
}

// IsHealthy performs an actual health check by making a request to the bridge
func (bc *BridgeClient) IsHealthy() bool {
	// Try to make a simple request to the bridge with a short timeout
	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	// Try the /api/send endpoint with a test request to see if bridge is alive
	// We don't need it to succeed, just need the bridge to respond
	resp, err := client.Get(fmt.Sprintf("%s/", bc.baseURL))
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	// If we get any response from the server, it's healthy
	return resp.StatusCode > 0
}

// SetConnected updates the connection status
func (bc *BridgeClient) SetConnected(connected bool) {
	bc.isConnected = connected
}

// Connect verifies the bridge is reachable and initializes connection
func (bc *BridgeClient) Connect(ctx context.Context) error {
	// Verify bridge is healthy
	if !bc.IsHealthy() {
		return fmt.Errorf("bridge is not responding - ensure WhatsApp Bridge is running on %s", bc.baseURL)
	}

	bc.isConnected = true

	// Send auth complete event to notify caller
	select {
	case bc.AuthCompleteEvents <- AuthenticationComplete{JID: "bridge-mode"}:
	default:
	}

	return nil
}

// SendMessage sends a text message through the bridge API
func (bc *BridgeClient) SendMessage(recipient, message string) (bool, string, error) {
	req := SendMessageRequest{
		Recipient: recipient,
		Message:   message,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return false, "", fmt.Errorf("failed to marshal request: %w", err)
	}

	resp, err := bc.httpClient.Post(
		fmt.Sprintf("%s/api/send", bc.baseURL),
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		return false, "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	var result SendMessageResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, "", fmt.Errorf("failed to decode response: %w", err)
	}

	return result.Success, result.Message, nil
}

// SendFile sends a file through the bridge API
func (bc *BridgeClient) SendFile(recipient, mediaPath string) (bool, string, error) {
	req := SendMessageRequest{
		Recipient: recipient,
		MediaPath: mediaPath,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return false, "", fmt.Errorf("failed to marshal request: %w", err)
	}

	resp, err := bc.httpClient.Post(
		fmt.Sprintf("%s/api/send", bc.baseURL),
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		return false, "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	var result SendMessageResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, "", fmt.Errorf("failed to decode response: %w", err)
	}

	return result.Success, result.Message, nil
}

// MediaDownloadTimeout is how long DownloadMedia waits for the bridge. The bridge
// gives up on a download after 5 minutes, including asking your phone to upload
// expired media again.
var MediaDownloadTimeout = 6 * time.Minute

// DownloadMedia downloads media from a message through the bridge API. When the
// bridge can't, the error says why.
func (bc *BridgeClient) DownloadMedia(messageID, chatJID string) (bool, string, string, error) {
	req := DownloadMediaRequest{
		MessageID: messageID,
		ChatJID:   chatJID,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return false, "", "", fmt.Errorf("failed to marshal request: %w", err)
	}

	client := &http.Client{Timeout: MediaDownloadTimeout}
	resp, err := client.Post(
		fmt.Sprintf("%s/api/download", bc.baseURL),
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			// The bridge carries on, so asking again returns the file once it's saved
			return false, "", "", errors.New("the bridge is still downloading: try again in a moment")
		}
		return false, "", "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	var result DownloadMediaResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, "", "", fmt.Errorf("failed to decode response (%s): %w", resp.Status, err)
	}
	if !result.Success {
		reason := strings.TrimSpace(strings.TrimPrefix(result.Message, "Failed to download media:"))
		if reason == "" {
			reason = "the bridge answered " + resp.Status
		}
		return false, "", "", errors.New(reason)
	}

	return true, result.Filename, result.Path, nil
}

// ChatsResponse represents the response from the chats endpoint
type ChatsResponse struct {
	Success bool       `json:"success"`
	Chats   []ChatInfo `json:"chats"`
	Message string     `json:"message"`
}

// ChatInfo represents a single chat
type ChatInfo struct {
	JID         string `json:"jid"`
	Name        string `json:"name"`
	IsGroup     bool   `json:"is_group"`
	IsCommunity bool   `json:"is_community,omitempty"`
	IsArchived  bool   `json:"is_archived,omitempty"`
	LastMsg     string `json:"last_message"`
	Unread      int    `json:"unread_count"`
	Presence    bool   `json:"presence"`
	// LastMessageTime is a Unix timestamp (seconds)
	LastMessageTime int64 `json:"last_message_time"`
	// Phone is the +E.164 number of a direct chat, when the bridge knows it (optional)
	Phone string `json:"phone,omitempty"`
	// Muted is true while the chat is muted on your phone; MutedUntil is when that
	// ends (Unix seconds), or -1 for "always". Older bridges send no muted field
	// at all, which leaves Muted nil.
	Muted      *bool `json:"muted,omitempty"`
	MutedUntil int64 `json:"muted_until,omitempty"`
	// IsBusiness marks a direct chat with a WhatsApp Business account (optional:
	// older bridges don't send it, and their chats are listed as before)
	IsBusiness bool `json:"is_business,omitempty"`
}

// MessagesResponse represents the response from messages endpoint
type MessagesResponse struct {
	Success  bool          `json:"success"`
	Messages []MessageInfo `json:"messages"`
	Message  string        `json:"message"`
}

// MessageInfo represents a single message
type MessageInfo struct {
	ID        string `json:"id"`
	From      string `json:"from"`
	Text      string `json:"text"`
	Timestamp int64  `json:"timestamp"`
	IsFromMe  bool   `json:"is_from_me"`
	// Media and reply metadata (empty for plain text messages)
	MediaType  string `json:"media_type,omitempty"`
	Filename   string `json:"filename,omitempty"`
	QuotedText string `json:"quoted_text,omitempty"`
	// Author's full JID and name, resolved by the bridge (optional; older bridges omit them)
	SenderJID  string `json:"sender_jid,omitempty"`
	SenderName string `json:"sender_name,omitempty"`
	// Who wrote the quoted message: QuotedFromMe for you, otherwise its author's
	// JID and name (optional; older bridges omit them)
	QuotedSenderJID  string `json:"quoted_sender_jid,omitempty"`
	QuotedSenderName string `json:"quoted_sender_name,omitempty"`
	QuotedFromMe     bool   `json:"quoted_from_me,omitempty"`
	MentionedMe      bool   `json:"mentioned_me,omitempty"`
	ViewOnce         bool   `json:"view_once,omitempty"`
	ForwardingScore  int    `json:"forwarding_score,omitempty"`
	ForwardedFrom    string `json:"forwarded_from,omitempty"`
}

type MentionInfo struct {
	MessageInfo
	ChatJID  string `json:"chat_jid"`
	ChatName string `json:"chat_name"`
}

type MentionsResponse struct {
	Success  bool          `json:"success"`
	Mentions []MentionInfo `json:"mentions"`
	Message  string        `json:"message"`
}

// GetContactsFromDatabase retrieves contacts from the bridge by querying chats
func (bc *BridgeClient) GetContactsFromDatabase() ([]types.Contact, error) {
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	url := fmt.Sprintf("%s/api/chats", bc.baseURL)

	resp, err := client.Get(url)
	if err != nil {
		return []types.Contact{}, fmt.Errorf("failed to fetch chats from API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return []types.Contact{}, fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	var result ChatsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return []types.Contact{}, fmt.Errorf("failed to decode response: %w", err)
	}

	var contacts []types.Contact
	for _, chat := range result.Chats {
		icon := "⚫"
		if chat.Presence {
			icon = "🟢"
		}

		var lastAt time.Time
		if chat.LastMessageTime > 0 {
			lastAt = time.Unix(chat.LastMessageTime, 0)
		}

		contacts = append(contacts, types.Contact{
			JID:             chat.JID,
			Name:            chat.Name,
			IsGroup:         chat.IsGroup,
			IsCommunity:     chat.IsCommunity,
			IsArchived:      chat.IsArchived,
			Presence:        chat.Presence,
			Icon:            icon,
			LastMsg:         chat.LastMsg,
			LastMessageTime: lastAt,
			Unread:          chat.Unread,
			Phone:           chat.Phone,
			Muted:           chat.Muted != nil && *chat.Muted,
			MutedUntil:      muteEnd(chat.MutedUntil),
			MuteKnown:       chat.Muted != nil,
			IsBusiness:      chat.IsBusiness,
		})
	}

	return contacts, nil
}

// GetChatsFromDatabase retrieves chats from the bridge's message database
func (bc *BridgeClient) GetChatsFromDatabase() (map[string]types.Contact, error) {
	contacts, err := bc.GetContactsFromDatabase()
	if err != nil {
		return make(map[string]types.Contact), err
	}

	chatMap := make(map[string]types.Contact)
	for _, contact := range contacts {
		chatMap[contact.JID] = contact
	}

	return chatMap, nil
}

// GetMessagesFromDatabase retrieves messages from the bridge API
func (bc *BridgeClient) GetMessagesFromDatabase(chatJID string, limit int) ([]types.Message, error) {
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	endpoint := fmt.Sprintf("%s/api/messages?chat_jid=%s&limit=%d", bc.baseURL, url.QueryEscape(chatJID), limit)

	resp, err := client.Get(endpoint)
	if err != nil {
		return []types.Message{}, fmt.Errorf("failed to fetch messages from API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return []types.Message{}, fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	var result MessagesResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return []types.Message{}, fmt.Errorf("failed to decode response: %w", err)
	}

	return convertMessages(chatJID, result.Messages), nil
}

func (bc *BridgeClient) GetMessagesAround(chatJID, messageID string, limit int) ([]types.Message, error) {
	endpoint := fmt.Sprintf("%s/api/messages?chat_jid=%s&message_id=%s&limit=%d",
		bc.baseURL, url.QueryEscape(chatJID), url.QueryEscape(messageID), limit)
	resp, err := bc.httpClient.Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch message context: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bridge returned status %d for message context", resp.StatusCode)
	}
	var result MessagesResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode message context: %w", err)
	}
	if !result.Success {
		return nil, fmt.Errorf("bridge error: %s", result.Message)
	}
	return convertMessages(chatJID, result.Messages), nil
}

// GetMentions returns the group messages meant for you, newest first: each one
// @mentions you or everyone (MentionedMe), or replies to your message (QuotedOwn).
func (bc *BridgeClient) GetMentions(limit int) ([]types.Message, error) {
	endpoint := fmt.Sprintf("%s/api/mentions?limit=%d", bc.baseURL, limit)
	resp, err := bc.httpClient.Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch mentions: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bridge returned status %d for mentions", resp.StatusCode)
	}
	var result MentionsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode mentions: %w", err)
	}
	if !result.Success {
		return nil, fmt.Errorf("bridge error: %s", result.Message)
	}
	mentions := make([]types.Message, 0, len(result.Mentions))
	for _, item := range result.Mentions {
		msg := convertMessages(item.ChatJID, []MessageInfo{item.MessageInfo})[0]
		msg.ChatName = item.ChatName
		mentions = append(mentions, msg)
	}
	return mentions, nil
}

func convertMessages(chatJID string, messages []MessageInfo) []types.Message {
	out := make([]types.Message, 0, len(messages))
	for _, msg := range messages {
		out = append(out, types.Message{
			ID:          msg.ID,
			From:        msg.From,
			Text:        msg.Text,
			Timestamp:   time.Unix(msg.Timestamp, 0),
			Delivered:   true,
			Read:        false,
			IsOwn:       msg.IsFromMe,
			ChatJID:     chatJID,
			MediaType:   msg.MediaType,
			Filename:    msg.Filename,
			QuotedText:  msg.QuotedText,
			QuotedFrom:  msg.QuotedSenderName,
			QuotedOwn:   msg.QuotedFromMe,
			SenderName:  msg.SenderName,
			MentionedMe: msg.MentionedMe,
			ViewOnce:    msg.ViewOnce,

			ForwardingScore: msg.ForwardingScore,
			ForwardedFrom:   msg.ForwardedFrom,
		})
	}
	return out
}

// fetchChatsFromBridge makes a request to the bridge to get chats
func (bc *BridgeClient) fetchChatsFromBridge() ([]ChatInfo, error) {
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	url := fmt.Sprintf("%s/api/chats", bc.baseURL)

	resp, err := client.Get(url)
	if err != nil {
		return []ChatInfo{}, fmt.Errorf("failed to fetch chats: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return []ChatInfo{}, fmt.Errorf("bridge returned status %d", resp.StatusCode)
	}

	var result ChatsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return []ChatInfo{}, fmt.Errorf("failed to decode chats response: %w", err)
	}

	if !result.Success {
		return []ChatInfo{}, fmt.Errorf("bridge error: %s", result.Message)
	}

	return result.Chats, nil
}

// fetchMessagesFromBridge makes a request to the bridge to get messages
func (bc *BridgeClient) fetchMessagesFromBridge(chatJID string, limit int) ([]MessageInfo, error) {
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	url := fmt.Sprintf("%s/api/messages?chat_jid=%s", bc.baseURL, chatJID)
	if limit > 0 {
		url += fmt.Sprintf("&limit=%d", limit)
	}

	resp, err := client.Get(url)
	if err != nil {
		return []MessageInfo{}, fmt.Errorf("failed to fetch messages: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return []MessageInfo{}, fmt.Errorf("bridge returned status %d", resp.StatusCode)
	}

	var result MessagesResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return []MessageInfo{}, fmt.Errorf("failed to decode messages response: %w", err)
	}

	if !result.Success {
		return []MessageInfo{}, fmt.Errorf("bridge error: %s", result.Message)
	}

	return result.Messages, nil
}

// HasExistingSession returns false for bridge mode (always starts fresh)
func (bc *BridgeClient) HasExistingSession() bool {
	return false
}

// IsNewSession returns true for bridge mode (always starts fresh)
func (bc *BridgeClient) IsNewSession() bool {
	return true
}

// GetClientID returns a placeholder ID for bridge mode
func (bc *BridgeClient) GetClientID() string {
	return "bridge-client"
}

// WaitForResponse is a placeholder for handling async responses
// The bridge handles incoming messages asynchronously, so the UI needs to poll
// or we need to add a webhook endpoint for incoming messages
func (bc *BridgeClient) WaitForResponse(timeout time.Duration) error {
	// In a full implementation, this would handle:
	// 1. Polling for incoming messages from the bridge
	// 2. Or setting up a webhook for the bridge to call back
	// For now, this is a placeholder
	return nil
}

// SendReply sends a text message that quotes an earlier message (by its ID) in the same chat.
func (bc *BridgeClient) SendReply(recipient, message, replyToID string) (bool, string, error) {
	return bc.postSend(SendMessageRequest{Recipient: recipient, Message: message, ReplyToID: replyToID})
}

func (bc *BridgeClient) postSend(req SendMessageRequest) (bool, string, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return false, "", fmt.Errorf("failed to marshal request: %w", err)
	}

	resp, err := bc.httpClient.Post(fmt.Sprintf("%s/api/send", bc.baseURL), "application/json", bytes.NewReader(body))
	if err != nil {
		return false, "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	var result SendMessageResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, "", fmt.Errorf("failed to decode response (status %d): %w", resp.StatusCode, err)
	}
	return result.Success, result.Message, nil
}

// UpdateInfo is one message from the bridge's live update feed. ChatMuted is
// true while the chat is muted on your phone (optional).
type UpdateInfo struct {
	MessageInfo
	ChatJID   string `json:"chat_jid"`
	ChatName  string `json:"chat_name"`
	ChatMuted bool   `json:"chat_muted,omitempty"`
}

// muteEnd turns the bridge's muted_until into a time: zero for "always" (-1)
// or when it isn't given.
func muteEnd(unix int64) time.Time {
	if unix <= 0 {
		return time.Time{}
	}
	return time.Unix(unix, 0)
}

// UpdatesResponse is the payload of GET /api/updates.
type UpdatesResponse struct {
	Success  bool         `json:"success"`
	Message  string       `json:"message"`
	Cursor   int64        `json:"cursor"`
	Messages []UpdateInfo `json:"messages"`
}

// GetUpdates returns messages the bridge stored after the given cursor, plus the next
// cursor. Pass a negative cursor to start following from "now" without any history.
func (bc *BridgeClient) GetUpdates(after int64) (int64, []types.Message, error) {
	client := &http.Client{Timeout: 10 * time.Second}

	resp, err := client.Get(fmt.Sprintf("%s/api/updates?after=%d", bc.baseURL, after))
	if err != nil {
		return after, nil, fmt.Errorf("failed to fetch updates: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return after, nil, fmt.Errorf("bridge returned status %d for /api/updates", resp.StatusCode)
	}

	var result UpdatesResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return after, nil, fmt.Errorf("failed to decode updates: %w", err)
	}
	if !result.Success {
		return after, nil, fmt.Errorf("bridge error: %s", result.Message)
	}

	messages := make([]types.Message, 0, len(result.Messages))
	for _, u := range result.Messages {
		messages = append(messages, types.Message{
			ID:          u.ID,
			From:        u.From,
			Text:        u.Text,
			Timestamp:   time.Unix(u.Timestamp, 0),
			Delivered:   true,
			IsOwn:       u.IsFromMe,
			ChatJID:     u.ChatJID,
			ChatName:    u.ChatName,
			MediaType:   u.MediaType,
			Filename:    u.Filename,
			QuotedText:  u.QuotedText,
			QuotedFrom:  u.QuotedSenderName,
			QuotedOwn:   u.QuotedFromMe,
			SenderName:  u.SenderName,
			ChatMuted:   u.ChatMuted,
			MentionedMe: u.MentionedMe,
			ViewOnce:    u.ViewOnce,

			ForwardingScore: u.ForwardingScore,
			ForwardedFrom:   u.ForwardedFrom,
		})
	}
	return result.Cursor, messages, nil
}

// MarkRead clears the chat's unread counter on the bridge and lets it send read receipts.
func (bc *BridgeClient) MarkRead(chatJID string) error {
	body, err := json.Marshal(map[string]string{"chat_jid": chatJID})
	if err != nil {
		return err
	}
	resp, err := bc.httpClient.Post(fmt.Sprintf("%s/api/read", bc.baseURL), "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to mark chat read: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bridge returned status %d for /api/read", resp.StatusCode)
	}
	return nil
}
