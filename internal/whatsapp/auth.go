package whatsapp

import (
	"context"
	"fmt"
	"sync"
)

// AuthManager handles WhatsApp authentication flow
type AuthManager struct {
	client *Client
	mu     sync.RWMutex
	ctx    context.Context
	cancel context.CancelFunc
}

// NewAuthManager creates a new authentication manager
func NewAuthManager(client *Client) *AuthManager {
	ctx, cancel := context.WithCancel(context.Background())
	return &AuthManager{
		client: client,
		ctx:    ctx,
		cancel: cancel,
	}
}

// CheckAuthentication checks if user is already authenticated
func (am *AuthManager) CheckAuthentication() (bool, string) {
	am.mu.RLock()
	defer am.mu.RUnlock()

	clientID := am.client.GetClientID()
	return clientID != "", clientID
}

// StartAuthentication begins the QR code authentication flow
func (am *AuthManager) StartAuthentication() error {
	am.mu.Lock()
	defer am.mu.Unlock()

	// Check if already authenticated
	if am.client.GetClientID() != "" {
		return fmt.Errorf("already authenticated")
	}

	// Start connection with QR code
	go func() {
		err := am.client.Connect(am.ctx)
		if err != nil {
			select {
			case am.client.QRCodeEvents <- QRCodeMessage{Err: err}:
			default:
			}
		}
	}()

	return nil
}

// GetQRCode returns the current QR code (for testing/display)
func (am *AuthManager) GetQRCode() string {
	am.mu.RLock()
	defer am.mu.RUnlock()
	// This would be populated by the connect flow
	return ""
}

// Cancel stops the authentication attempt
func (am *AuthManager) Cancel() {
	am.mu.Lock()
	defer am.mu.Unlock()
	am.cancel()
}

// IsAuthenticated checks authentication status
func (am *AuthManager) IsAuthenticated() bool {
	am.mu.RLock()
	defer am.mu.RUnlock()

	return am.client.IsConnected() && am.client.GetClientID() != ""
}

// HasExistingSession checks if a stored session exists
func (am *AuthManager) HasExistingSession() bool {
	am.mu.RLock()
	defer am.mu.RUnlock()

	return am.client.HasExistingSession()
}

// IsNewSession returns true if this is a first-time authentication
func (am *AuthManager) IsNewSession() bool {
	am.mu.RLock()
	defer am.mu.RUnlock()

	return am.client.IsNewSession()
}

// Reconnect attempts to reconnect using stored session
func (am *AuthManager) Reconnect() error {
	am.mu.Lock()
	defer am.mu.Unlock()

	if am.client.GetClientID() == "" {
		return fmt.Errorf("no stored session available")
	}

	ctx, cancel := context.WithCancel(context.Background())
	am.ctx = ctx
	am.cancel = cancel

	return am.client.Connect(am.ctx)
}

// Logout disconnects and clears session
func (am *AuthManager) Logout() {
	am.mu.Lock()
	defer am.mu.Unlock()

	am.cancel()
	am.client.Disconnect()
}
