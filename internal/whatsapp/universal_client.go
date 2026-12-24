package whatsapp

import (
	"context"
	"fmt"
	"sync"

	"github.com/sanjeevik89/watui/pkg/types"
)

// ClientMode determines how the WhatsApp client connects
type ClientMode string

const (
	ModeDirect ClientMode = "direct" // Use whatsmeow directly
	ModeBridge ClientMode = "bridge" // Use REST API bridge
)

// UniversalClient provides a unified interface for both direct and bridge modes
type UniversalClient struct {
	mode   ClientMode
	direct *Client       // Direct whatsmeow client
	bridge *BridgeClient // REST API bridge client
	mu     sync.RWMutex

	// Session state
	isAuthenticated bool
	isNewSession    bool
	clientID        string

	// Event channels
	MessageEvents        chan *types.Message
	QRCodeEvents         chan QRCodeMessage
	AuthCompleteEvents   chan AuthenticationComplete
	ConnectionStatusChan chan bool

	// These are placeholders for compatibility with direct mode
	// They won't be used in bridge mode
	ConnectionEvents chan interface{}
	DisconnectEvents chan interface{}
}

// NewUniversalClient creates a new client with the specified mode
func NewUniversalClient(mode ClientMode, dbPath string, bridgeURL string) (*UniversalClient, error) {
	uc := &UniversalClient{
		mode:                 mode,
		MessageEvents:        make(chan *types.Message, 100),
		QRCodeEvents:         make(chan QRCodeMessage, 10),
		AuthCompleteEvents:   make(chan AuthenticationComplete, 10),
		ConnectionStatusChan: make(chan bool, 10),
		ConnectionEvents:     make(chan interface{}, 10), // Compatibility channel
		DisconnectEvents:     make(chan interface{}, 10), // Compatibility channel
	}

	if mode == ModeDirect {
		// Initialize direct whatsmeow client
		client, err := NewClient(dbPath)
		if err != nil {
			return nil, fmt.Errorf("failed to initialize direct client: %w", err)
		}
		uc.direct = client
		uc.isAuthenticated = client.HasExistingSession()
		uc.isNewSession = client.IsNewSession()
		uc.clientID = client.GetClientID()
	} else if mode == ModeBridge {
		// Initialize bridge API client
		uc.bridge = NewBridgeClient(bridgeURL)
		// For bridge mode, we need to fetch auth status from the bridge
		// This would require adding an auth status endpoint to the bridge
	} else {
		return nil, fmt.Errorf("unknown client mode: %s", mode)
	}

	return uc, nil
}

// Connect establishes connection to WhatsApp
func (uc *UniversalClient) Connect(ctx context.Context) error {
	uc.mu.Lock()
	defer uc.mu.Unlock()

	switch uc.mode {
	case ModeDirect:
		if uc.direct == nil {
			return fmt.Errorf("direct client not initialized")
		}
		return uc.direct.Connect(ctx)

	case ModeBridge:
		if uc.bridge == nil {
			return fmt.Errorf("bridge client not initialized")
		}
		// For bridge mode, verify the bridge is reachable
		// Check connectivity by attempting a simple status check
		if !uc.bridge.IsHealthy() {
			return fmt.Errorf("bridge is not responding - ensure WhatsApp Bridge is running on %s", uc.bridge.baseURL)
		}
		uc.bridge.SetConnected(true)
		uc.isAuthenticated = true

		// Send auth complete event for bridge mode
		select {
		case uc.AuthCompleteEvents <- AuthenticationComplete{JID: "bridge-mode"}:
		default:
		}

		return nil

	default:
		return fmt.Errorf("unknown client mode: %s", uc.mode)
	}
}

// SendMessage sends a text message
func (uc *UniversalClient) SendMessage(recipient, message string) (bool, string, error) {
	uc.mu.RLock()
	defer uc.mu.RUnlock()

	switch uc.mode {
	case ModeDirect:
		if uc.direct == nil {
			return false, "", fmt.Errorf("direct client not initialized")
		}
		// Would need to implement send message in direct client
		return false, "Not implemented in direct mode", nil

	case ModeBridge:
		if uc.bridge == nil {
			return false, "", fmt.Errorf("bridge client not initialized")
		}
		return uc.bridge.SendMessage(recipient, message)

	default:
		return false, "", fmt.Errorf("unknown client mode: %s", uc.mode)
	}
}

// SendFile sends a file/media
func (uc *UniversalClient) SendFile(recipient, mediaPath string) (bool, string, error) {
	uc.mu.RLock()
	defer uc.mu.RUnlock()

	switch uc.mode {
	case ModeDirect:
		if uc.direct == nil {
			return false, "", fmt.Errorf("direct client not initialized")
		}
		// Would need to implement send file in direct client
		return false, "Not implemented in direct mode", nil

	case ModeBridge:
		if uc.bridge == nil {
			return false, "", fmt.Errorf("bridge client not initialized")
		}
		return uc.bridge.SendFile(recipient, mediaPath)

	default:
		return false, "", fmt.Errorf("unknown client mode: %s", uc.mode)
	}
}

// DownloadMedia downloads media from a message
func (uc *UniversalClient) DownloadMedia(messageID, chatJID string) (bool, string, string, error) {
	uc.mu.RLock()
	defer uc.mu.RUnlock()

	switch uc.mode {
	case ModeDirect:
		if uc.direct == nil {
			return false, "", "", fmt.Errorf("direct client not initialized")
		}
		// Would need to implement media download in direct client
		return false, "", "", fmt.Errorf("not implemented in direct mode")

	case ModeBridge:
		if uc.bridge == nil {
			return false, "", "", fmt.Errorf("bridge client not initialized")
		}
		return uc.bridge.DownloadMedia(messageID, chatJID)

	default:
		return false, "", "", fmt.Errorf("unknown client mode: %s", uc.mode)
	}
}

// IsConnected returns connection status
func (uc *UniversalClient) IsConnected() bool {
	uc.mu.RLock()
	defer uc.mu.RUnlock()

	switch uc.mode {
	case ModeDirect:
		if uc.direct == nil {
			return false
		}
		return uc.direct.IsConnected()

	case ModeBridge:
		if uc.bridge == nil {
			return false
		}
		return uc.bridge.IsConnected()

	default:
		return false
	}
}

// IsAuthenticated returns authentication status
func (uc *UniversalClient) IsAuthenticated() bool {
	uc.mu.RLock()
	defer uc.mu.RUnlock()
	return uc.isAuthenticated
}

// GetClientID returns the client's JID/ID
func (uc *UniversalClient) GetClientID() string {
	uc.mu.RLock()
	defer uc.mu.RUnlock()
	return uc.clientID
}

// HasExistingSession checks if a valid session exists
func (uc *UniversalClient) HasExistingSession() bool {
	uc.mu.RLock()
	defer uc.mu.RUnlock()

	switch uc.mode {
	case ModeDirect:
		if uc.direct == nil {
			return false
		}
		return uc.direct.HasExistingSession()

	case ModeBridge:
		// In bridge mode, assume no existing session to force fresh auth flow
		// The bridge will handle authentication internally
		return false

	default:
		return false
	}
}

// IsNewSession returns true if this is a first-time auth
func (uc *UniversalClient) IsNewSession() bool {
	uc.mu.RLock()
	defer uc.mu.RUnlock()
	return uc.isNewSession
}

// GetContacts retrieves available contacts
func (uc *UniversalClient) GetContacts(ctx context.Context) ([]types.Contact, error) {
	uc.mu.RLock()
	defer uc.mu.RUnlock()

	switch uc.mode {
	case ModeDirect:
		// Would be implemented from whatsmeow store
		return []types.Contact{}, nil

	case ModeBridge:
		if uc.bridge == nil {
			return nil, fmt.Errorf("bridge client not initialized")
		}
		return uc.bridge.GetContactsFromDatabase()

	default:
		return nil, fmt.Errorf("unknown client mode: %s", uc.mode)
	}
}

// GetChats retrieves available chats/conversations
func (uc *UniversalClient) GetChats(ctx context.Context) (map[string]types.Contact, error) {
	uc.mu.RLock()
	defer uc.mu.RUnlock()

	switch uc.mode {
	case ModeDirect:
		// Would be implemented from whatsmeow store
		return make(map[string]types.Contact), nil

	case ModeBridge:
		if uc.bridge == nil {
			return nil, fmt.Errorf("bridge client not initialized")
		}
		return uc.bridge.GetChatsFromDatabase()

	default:
		return nil, fmt.Errorf("unknown client mode: %s", uc.mode)
	}
}

// GetMessages retrieves messages from a chat
func (uc *UniversalClient) GetMessages(ctx context.Context, chatJID string, limit int) ([]types.Message, error) {
	uc.mu.RLock()
	defer uc.mu.RUnlock()

	switch uc.mode {
	case ModeDirect:
		// Would be implemented from whatsmeow store
		return []types.Message{}, nil

	case ModeBridge:
		if uc.bridge == nil {
			return nil, fmt.Errorf("bridge client not initialized")
		}
		return uc.bridge.GetMessagesFromDatabase(chatJID, limit)

	default:
		return nil, fmt.Errorf("unknown client mode: %s", uc.mode)
	}
}

// Disconnect closes the connection
func (uc *UniversalClient) Disconnect() error {
	uc.mu.Lock()
	defer uc.mu.Unlock()

	switch uc.mode {
	case ModeDirect:
		if uc.direct == nil {
			return fmt.Errorf("direct client not initialized")
		}
		uc.direct.Disconnect()
		return nil

	case ModeBridge:
		if uc.bridge == nil {
			return fmt.Errorf("bridge client not initialized")
		}
		uc.bridge.SetConnected(false)
		return nil

	default:
		return fmt.Errorf("unknown client mode: %s", uc.mode)
	}
}

// Close closes the client and releases resources
func (uc *UniversalClient) Close() error {
	uc.mu.Lock()
	defer uc.mu.Unlock()

	switch uc.mode {
	case ModeDirect:
		if uc.direct != nil {
			return uc.direct.Close()
		}
		return nil

	case ModeBridge:
		// Bridge client doesn't need explicit closing
		return nil

	default:
		return fmt.Errorf("unknown client mode: %s", uc.mode)
	}
}

// GetMode returns the current client mode
func (uc *UniversalClient) GetMode() ClientMode {
	uc.mu.RLock()
	defer uc.mu.RUnlock()
	return uc.mode
}
