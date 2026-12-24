package ui

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestModel_QRCodeMessage tests QR code message handling
func TestModel_QRCodeMessage(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err, "Failed to create model")

	// Create QR code message
	qrMsg := qrCodeMsg{code: "2@test_qr_code_123"}

	// Handle the message
	updatedTea, cmd := m.Update(qrMsg)
	updated := updatedTea.(Model)

	// Verify QR code was stored
	assert.Equal(t, "2@test_qr_code_123", updated.qrCode)
	assert.Equal(t, "login", updated.mode)
	assert.NotNil(t, cmd)
	assert.Contains(t, updated.statusBar, "Waiting for QR scan")
}

// TestModel_AuthCompleteMessage tests authentication completion
func TestModel_AuthCompleteMessage(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err)

	// Create auth complete message
	authMsg := authCompleteMsg{jid: "1234567890@s.whatsapp.net"}

	// Handle the message
	updatedTea, cmd := m.Update(authMsg)
	updated := updatedTea.(Model)

	// Verify state changed
	assert.True(t, updated.authenticated)
	assert.Equal(t, "1234567890@s.whatsapp.net", updated.clientID)
	assert.Equal(t, "normal", updated.mode)
	assert.Contains(t, updated.statusBar, "Authenticated")
	assert.NotNil(t, cmd)
}

// TestModel_AuthErrorMessage tests error handling
func TestModel_AuthErrorMessage(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err)

	// Create error message
	errMsg := authErrorMsg{error: "Connection timeout"}

	// Handle the message
	updatedTea, cmd := m.Update(errMsg)
	updated := updatedTea.(Model)

	// Verify error state
	assert.False(t, updated.authenticated)
	assert.Equal(t, "Connection timeout", updated.authErr)
	assert.Equal(t, "login", updated.mode)
	assert.Contains(t, updated.statusBar, "Auth Failed")
	assert.NotNil(t, cmd)
}

// TestModel_AuthWaitMessage tests polling continuation
func TestModel_AuthWaitMessage(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err)

	// Create auth wait message (polling)
	waitMsg := authWaitMsg{}

	// Handle the message
	updatedTea, cmd := m.Update(waitMsg)
	updated := updatedTea.(Model)

	// Verify model unchanged but command scheduled
	assert.False(t, updated.authenticated)
	assert.NotNil(t, cmd)
	
	// Command should return quickly (non-blocking)
	done := make(chan bool, 1)
	go func() {
		_ = cmd()
		done <- true
	}()

	select {
	case <-done:
		// Command returned quickly - good!
	case <-time.After(1 * time.Second):
		t.Fatal("Command blocked for too long")
	}
}

// TestModel_QRCodeDisplay tests QR code rendering
func TestModel_QRCodeDisplay(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err)

	// Set QR code
	m.qrCode = "2@valid_qr_code"
	m.width = 80
	m.height = 24

	// Render view
	view := m.View()

	// Verify QR code is in view
	assert.NotEmpty(t, view, "View should not be empty")
	// Note: Exact QR rendering depends on qrterminal output
	assert.Contains(t, view, "Scan the QR code above with WhatsApp on your phone")
}

// TestModel_LoadingState tests loading message when waiting for QR
func TestModel_LoadingState(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err)

	// Don't set QR code (loading state)
	m.qrCode = ""
	m.mode = "login"
	m.width = 80
	m.height = 24

	// Render view
	view := m.View()

	// Should show loading message
	assert.Contains(t, view, "Waiting for the WhatsApp bridge")
}

// TestModel_Init tests command initialization
func TestModel_Init(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err)

	// Get init commands
	cmd := m.Init()

	// Should return a batch command
	assert.NotNil(t, cmd)
	
	// Command should return a message quickly
	done := make(chan bool, 1)
	go func() {
		_ = cmd()
		done <- true
	}()

	select {
	case <-done:
		// Good, command returned quickly
	case <-time.After(2 * time.Second):
		t.Fatal("Init command blocked")
	}
}

// TestModel_StateTransition tests authentication state transitions
func TestModel_StateTransition(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err)

	// Initial state
	assert.Equal(t, "login", m.mode)
	assert.False(t, m.authenticated)

	// Receive QR code
	m1Tea, _ := m.Update(qrCodeMsg{code: "test_qr"})
	m1 := m1Tea.(Model)
	assert.Equal(t, "login", m1.mode)
	assert.Equal(t, "test_qr", m1.qrCode)

	// Receive auth complete
	m2Tea, _ := m1.Update(authCompleteMsg{jid: "user@whatsapp.net"})
	m2 := m2Tea.(Model)
	assert.Equal(t, "normal", m2.mode)
	assert.True(t, m2.authenticated)
	assert.Equal(t, "user@whatsapp.net", m2.clientID)
}

// TestModel_TimeoutTracking tests auth timeout tracking
func TestModel_TimeoutTracking(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err)

	// Record start time
	assert.True(t, m.authStartTime.IsZero() || m.authStartTime.After(time.Now().Add(-1*time.Second)))
}

// TestModel_AuthWaitKeepsStartTime is a regression test: the auth start time
// used to be set on a copy of the model, so every poll after the first saw a
// zero start, reported "connection timeout" at once and bounced a working
// bridge session back to the login screen.
func TestModel_AuthWaitKeepsStartTime(t *testing.T) {
	m, err := NewModel(t.TempDir() + "/test.db")
	require.NoError(t, err)

	start := time.Now()
	updatedTea, cmd := m.Update(authWaitMsg{start: start})
	require.NotNil(t, cmd)
	assert.True(t, updatedTea.(Model).authStartTime.Equal(start))

	switch got := cmd().(type) {
	case authErrorMsg:
		t.Fatalf("second auth poll timed out immediately: %s", got.error)
	case authWaitMsg:
		assert.True(t, got.start.Equal(start), "poll must carry the original start time")
	}

	// An attempt that really is older than the timeout still fails.
	old := time.Now().Add(-2 * time.Minute)
	_, cmd = m.Update(authWaitMsg{start: old})
	_, isErr := cmd().(authErrorMsg)
	assert.True(t, isErr, "an expired auth attempt must report a timeout")
}

// TestModel_ContextCancellation tests proper context handling
func TestModel_ContextCancellation(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err)
	defer m.cancel()

	// Context should be valid
	assert.NotNil(t, m.ctx)
	assert.NoError(t, m.ctx.Err())

	// Cancel context
	m.cancel()

	// Context should be cancelled
	assert.Error(t, m.ctx.Err())
	assert.Equal(t, context.Canceled, m.ctx.Err())
}

// TestModel_MultipleQRCodes tests handling multiple QR codes (rotation)
func TestModel_MultipleQRCodes(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err)

	qrCodes := []string{"qr_code_1", "qr_code_2", "qr_code_3"}

	for _, qr := range qrCodes {
		mTea, _ := m.Update(qrCodeMsg{code: qr})
		m = mTea.(Model)
		assert.Equal(t, qr, m.qrCode)
	}
}

// TestModel_ErrorRecovery tests recovery from auth errors
func TestModel_ErrorRecovery(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(t, err)

	// First error
	m1Tea, _ := m.Update(authErrorMsg{error: "Timeout"})
	m1 := m1Tea.(Model)
	assert.Equal(t, "login", m1.mode)
	assert.Equal(t, "Timeout", m1.authErr)

	// Should be able to retry
	m2Tea, _ := m1.Update(qrCodeMsg{code: "new_qr"})
	m2 := m2Tea.(Model)
	assert.Equal(t, "new_qr", m2.qrCode)
	assert.Equal(t, "login", m2.mode)
}
// BenchmarkModelUpdate benchmarks the Update function
func BenchmarkModelUpdate(b *testing.B) {
	dbPath := b.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(b, err)

	msg := qrCodeMsg{code: "benchmark_qr"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		mTea, _ := m.Update(msg)
		m = mTea.(Model)
	}
}

// BenchmarkModelView benchmarks the View function
func BenchmarkModelView(b *testing.B) {
	dbPath := b.TempDir() + "/test.db"
	
	m, err := NewModel(dbPath)
	require.NoError(b, err)

	m.qrCode = "benchmark_qr_code"
	m.width = 120
	m.height = 40

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.View()
	}
}
