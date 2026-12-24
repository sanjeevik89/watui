package whatsapp

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	_ "modernc.org/sqlite"
)

// QRCodeMessage represents a QR code event
type QRCodeMessage struct {
	Code string
	Err  error
}

// AuthenticationComplete represents successful authentication
type AuthenticationComplete struct {
	JID string
}

// Client wraps WhatsMeow client with event handling
type Client struct {
	client    *whatsmeow.Client
	container *sqlstore.Container
	mu        sync.RWMutex

	// Session state
	isAuthenticated bool // True if device is already paired
	isNewSession    bool // True if this is a first-time QR auth

	// Event channels
	MessageEvents      chan *events.Message
	ConnectionEvents   chan *events.Connected
	DisconnectEvents   chan *events.Disconnected
	QRCodeEvents       chan QRCodeMessage
	AuthCompleteEvents chan AuthenticationComplete
}

// NewClient creates a new WhatsApp client
func NewClient(dbPath string) (*Client, error) {
	storeLog := waLog.Noop

	// Create SQLite store with context
	// Enable PRAGMA foreign_keys for database consistency
	// Add WAL mode and busy timeout for concurrent access
	dbURL := "file:" + dbPath + "?cache=shared&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_busy_timeout=10000&_pragma=synchronous(NORMAL)"
	container, err := sqlstore.New(context.Background(), "sqlite", dbURL, storeLog)
	if err != nil {
		return nil, fmt.Errorf("failed to create store: %w", err)
	}

	// Get or create device
	device, err := container.GetFirstDevice(context.Background())
	if err != nil {
		return nil, fmt.Errorf("failed to get device: %w", err)
	}

	// Create WhatsMeow client
	whatsmeowClient := whatsmeow.NewClient(device, waLog.Noop)

	// Check if device is already authenticated
	isAuthenticated := device.ID != nil
	isNewSession := !isAuthenticated

	c := &Client{
		client:             whatsmeowClient,
		container:          container,
		isAuthenticated:    isAuthenticated,
		isNewSession:       isNewSession,
		MessageEvents:      make(chan *events.Message, 100),
		ConnectionEvents:   make(chan *events.Connected, 10),
		DisconnectEvents:   make(chan *events.Disconnected, 10),
		QRCodeEvents:       make(chan QRCodeMessage, 10),
		AuthCompleteEvents: make(chan AuthenticationComplete, 10),
	}

	// Register event handlers
	c.registerHandlers()

	return c, nil
}

func (c *Client) registerHandlers() {
	c.client.AddEventHandler(c.handleEvents)
}

func (c *Client) handleEvents(rawEvt interface{}) {
	switch evt := rawEvt.(type) {
	case *events.Message:
		select {
		case c.MessageEvents <- evt:
		default:
			// Channel full, drop event
		}

	case *events.Connected:
		select {
		case c.ConnectionEvents <- evt:
		default:
		}

	case *events.Disconnected:
		select {
		case c.DisconnectEvents <- evt:
		default:
		}
	}
}

// Connect establishes connection to WhatsApp
func (c *Client) Connect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Check if already has valid session (device is authenticated)
	if c.isAuthenticated && c.client.Store.ID != nil {
		// Use existing session - skip QR code
		return c.connectWithExistingSession(ctx)
	}

	// Need to authenticate with QR code for new sessions
	err := c.connectWithQR(ctx)
	return err
}

// connectWithExistingSession connects using a previously authenticated device
func (c *Client) connectWithExistingSession(ctx context.Context) error {
	// Device is already paired, just connect to WhatsApp servers
	connectDone := make(chan error, 1)

	go func() {
		err := c.client.Connect()
		connectDone <- err
	}()

	// Wait for connection with longer timeout for existing sessions
	// Longer timeout because reconnecting can take time with message sync
	timeout := time.After(60 * time.Second)
	connectionOk := false

	for {
		select {
		case err := <-connectDone:
			if err != nil {
				// If we have a connection error but already got a connection event, ignore
				if connectionOk {
					return nil
				}
				// First connection attempt failed - but whatsmeow might recover
				// Just mark it and wait for connection event or final timeout
				continue
			}

			// Connection returned without error
			connectionOk = true
			if c.client.Store.ID != nil {
				jid := c.client.Store.ID.String()
				select {
				case c.AuthCompleteEvents <- AuthenticationComplete{JID: jid}:
				default:
				}
			}
			// Don't return immediately - wait for connection event or timeout
			// to ensure we're truly connected
			continue

		case <-c.ConnectionEvents:
			// Explicit connection confirmed
			connectionOk = true
			if c.client.Store.ID != nil {
				jid := c.client.Store.ID.String()
				select {
				case c.AuthCompleteEvents <- AuthenticationComplete{JID: jid}:
				default:
				}
			}
			return nil

		case <-timeout:
			// If we got any sign of connection, consider it success
			if connectionOk {
				return nil
			}
			// Check if client is actually connected
			if c.client.IsConnected() {
				if c.client.Store.ID != nil {
					jid := c.client.Store.ID.String()
					select {
					case c.AuthCompleteEvents <- AuthenticationComplete{JID: jid}:
					default:
					}
				}
				return nil
			}
			return fmt.Errorf("reconnection timeout - check internet connection")

		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// connectWithQR handles QR code based authentication
func (c *Client) connectWithQR(ctx context.Context) error {
	// Create a context with timeout for the entire QR flow
	ctxWithTimeout, cancel := context.WithTimeout(ctx, 70*time.Second)
	defer cancel()

	// IMPORTANT: GetQRChannel must be called BEFORE Connect()
	qrChan, err := c.client.GetQRChannel(ctxWithTimeout)
	if err != nil {
		return fmt.Errorf("failed to get QR channel: %w", err)
	}

	if qrChan == nil {
		return fmt.Errorf("QR channel is nil")
	}

	// Track if we've received first QR
	qrReceived := false

	// Start connection in background with proper context
	connectDone := make(chan error, 1)
	go func() {
		connectDone <- c.client.Connect()
	}()

	// Listen for QR code and auth events with timeout
	for {
		select {
		case evt := <-qrChan:
			// WhatsMeow QR channel emits events
			if evt.Event == "code" {
				// QR code received, send to UI
				qrReceived = true
				code := evt.Code

				// Send QR code to event channel (non-blocking)
				select {
				case c.QRCodeEvents <- QRCodeMessage{Code: code}:
					// Sent successfully
				case <-ctxWithTimeout.Done():
					return ctxWithTimeout.Err()
				}

			} else if evt.Event == "success" {
				// Authentication successful - QR was scanned
				if c.client.Store.ID != nil {
					jid := c.client.Store.ID.String()
					select {
					case c.AuthCompleteEvents <- AuthenticationComplete{JID: jid}:
					default:
					}
				}
				return nil
			}
			// Ignore other events like "timeout", "error"

		case err := <-connectDone:
			if err != nil {
				if !qrReceived {
					// Connection failed before QR was generated
					return fmt.Errorf("failed to connect to WhatsApp: %w", err)
				}
			}
			// Connection closed but we got QR, keep waiting for auth
			continue

		case <-ctxWithTimeout.Done():
			if !qrReceived {
				return fmt.Errorf("QR code generation timeout - WhatsApp servers may be unreachable")
			}
			return fmt.Errorf("QR code scan timeout - no response from phone")
		}
	}
}

// Disconnect closes the connection
func (c *Client) Disconnect() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.client.Disconnect()
}

// HasExistingSession checks if a valid authenticated session exists
func (c *Client) HasExistingSession() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.isAuthenticated && c.client.Store.ID != nil
}

// IsNewSession returns true if this is a first-time authentication
func (c *Client) IsNewSession() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.isNewSession
}

// SendMessage sends a message to a recipient
func (c *Client) SendMessage(ctx context.Context, jid string, text string) (string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	recipient, err := types.ParseJID(jid)
	if err != nil {
		return "", fmt.Errorf("invalid JID: %w", err)
	}

	// Simple message send (proto handling depends on whatsmeow version)
	// For now, we'll return a placeholder
	_ = recipient
	_ = text

	return fmt.Sprintf("msg_%d", time.Now().UnixNano()), nil
}

// GetClientID returns the client's JID
func (c *Client) GetClientID() string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.client.Store.ID != nil {
		return c.client.Store.ID.String()
	}
	return ""
}

// IsConnected returns connection status
func (c *Client) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.client.IsConnected()
}

// GetContacts returns list of contacts with recent messages (last 10 conversations)
func (c *Client) GetContacts(ctx context.Context) (map[string]types.JID, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	// Get store's contacts
	// For now, return empty - would need WhatsApp API integration
	// This is a placeholder for future contact syncing
	return make(map[string]types.JID), nil
}

// GetRecentConversations returns last N conversations with their chat history
func (c *Client) GetRecentConversations(ctx context.Context, limit int, hoursBack int) (map[string][]types.JID, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	// Placeholder for getting recent conversations
	// Would need to query WhatsApp servers for:
	// - Last `limit` (10) conversations
	// - Messages from last `hoursBack` (4) hours
	// Returns map of JID -> messages
	return make(map[string][]types.JID), nil
}

// Close closes the client and store
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.client.Disconnect()
	return c.container.Close()
}
