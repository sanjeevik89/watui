package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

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
		baseURL = "http://localhost:8080"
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

// DownloadMedia downloads media from a message through the bridge API
func (bc *BridgeClient) DownloadMedia(messageID, chatJID string) (bool, string, string, error) {
	req := DownloadMediaRequest{
		MessageID: messageID,
		ChatJID:   chatJID,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return false, "", "", fmt.Errorf("failed to marshal request: %w", err)
	}

	resp, err := bc.httpClient.Post(
		fmt.Sprintf("%s/api/download", bc.baseURL),
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		return false, "", "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	var result DownloadMediaResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, "", "", fmt.Errorf("failed to decode response: %w", err)
	}

	return result.Success, result.Filename, result.Path, nil
}

// ChatsResponse represents the response from the chats endpoint
type ChatsResponse struct {
	Success bool       `json:"success"`
	Chats   []ChatInfo `json:"chats"`
	Message string     `json:"message"`
}

// ChatInfo represents a single chat
type ChatInfo struct {
	JID      string `json:"jid"`
	Name     string `json:"name"`
	IsGroup  bool   `json:"is_group"`
	LastMsg  string `json:"last_message"`
	Unread   int    `json:"unread_count"`
	Presence bool   `json:"presence"`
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
}

// GetContactsFromDatabase retrieves contacts from the bridge by querying chats
func (bc *BridgeClient) GetContactsFromDatabase() ([]types.Contact, error) {
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	url := fmt.Sprintf("%s/api/chats", bc.baseURL)
	fmt.Printf("[DEBUG] GetContactsFromDatabase - calling: %s\n", url)

	resp, err := client.Get(url)
	if err != nil {
		fmt.Printf("[DEBUG] GetContactsFromDatabase - error: %v\n", err)
		return []types.Contact{}, fmt.Errorf("failed to fetch chats from API: %w", err)
	}
	defer resp.Body.Close()

	fmt.Printf("[DEBUG] GetContactsFromDatabase - got status: %d\n", resp.StatusCode)

	if resp.StatusCode != 200 {
		return []types.Contact{}, fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	var result ChatsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		fmt.Printf("[DEBUG] GetContactsFromDatabase - decode error: %v\n", err)
		return []types.Contact{}, fmt.Errorf("failed to decode response: %w", err)
	}

	var contacts []types.Contact
	for _, chat := range result.Chats {
		icon := "⚫"
		if chat.Presence {
			icon = "🟢"
		}

		contacts = append(contacts, types.Contact{
			JID:      chat.JID,
			Name:     chat.Name,
			IsGroup:  chat.IsGroup,
			Presence: chat.Presence,
			Icon:     icon,
			LastMsg:  chat.LastMsg,
			Unread:   chat.Unread,
		})
	}

	fmt.Printf("[DEBUG] GetContactsFromDatabase - loaded %d contacts\n", len(contacts))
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

	url := fmt.Sprintf("%s/api/messages?chat_jid=%s&limit=%d", bc.baseURL, chatJID, limit)
	fmt.Printf("[DEBUG] GetMessagesFromDatabase - calling: %s\n", url)

	resp, err := client.Get(url)
	if err != nil {
		fmt.Printf("[DEBUG] GetMessagesFromDatabase - error: %v\n", err)
		return []types.Message{}, fmt.Errorf("failed to fetch messages from API: %w", err)
	}
	defer resp.Body.Close()

	fmt.Printf("[DEBUG] GetMessagesFromDatabase - got status: %d\n", resp.StatusCode)

	if resp.StatusCode != 200 {
		return []types.Message{}, fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	var result MessagesResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		fmt.Printf("[DEBUG] GetMessagesFromDatabase - decode error: %v\n", err)
		return []types.Message{}, fmt.Errorf("failed to decode response: %w", err)
	}

	var messages []types.Message
	for _, msg := range result.Messages {
		messages = append(messages, types.Message{
			ID:        msg.ID,
			From:      msg.From,
			Text:      msg.Text,
			Timestamp: time.Unix(msg.Timestamp, 0),
			Delivered: true,
			Read:      false,
			IsOwn:     msg.IsFromMe,
		})
	}

	fmt.Printf("[DEBUG] GetMessagesFromDatabase - loaded %d messages\n", len(messages))
	return messages, nil
}

// fetchChatsFromBridge makes a request to the bridge to get chats
func (bc *BridgeClient) fetchChatsFromBridge() ([]ChatInfo, error) {
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	url := fmt.Sprintf("%s/api/chats", bc.baseURL)
	fmt.Printf("[DEBUG] fetchChatsFromBridge - requesting: %s\n", url)

	resp, err := client.Get(url)
	if err != nil {
		fmt.Printf("[DEBUG] fetchChatsFromBridge - GET error: %v\n", err)
		return []ChatInfo{}, fmt.Errorf("failed to fetch chats: %w", err)
	}
	defer resp.Body.Close()

	fmt.Printf("[DEBUG] fetchChatsFromBridge - got status: %d\n", resp.StatusCode)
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

	fmt.Printf("[DEBUG] fetchMessagesFromBridge - requesting: %s\n", url)

	resp, err := client.Get(url)
	if err != nil {
		fmt.Printf("[DEBUG] fetchMessagesFromBridge - GET error: %v\n", err)
		return []MessageInfo{}, fmt.Errorf("failed to fetch messages: %w", err)
	}
	defer resp.Body.Close()

	fmt.Printf("[DEBUG] fetchMessagesFromBridge - got status: %d\n", resp.StatusCode)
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
