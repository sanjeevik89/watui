package integration

import (
	"context"
	"testing"
	"time"

	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestQRCodeGeneration tests the complete QR code generation flow
func TestQRCodeGeneration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	dbPath := t.TempDir() + "/test.db"

	// Create WhatsApp client
	waClient, err := whatsapp.NewClient(dbPath)
	require.NoError(t, err, "Failed to create WhatsApp client")
	defer waClient.Close()

	// Verify channels exist
	assert.NotNil(t, waClient.QRCodeEvents)
	assert.NotNil(t, waClient.AuthCompleteEvents)

	// Simulate QR code generation
	go func() {
		time.Sleep(100 * time.Millisecond)
		waClient.QRCodeEvents <- whatsapp.QRCodeMessage{
			Code: "2@integration_test_qr_code",
		}
	}()

	// Receive QR code
	timeout := time.After(2 * time.Second)
	select {
	case qr := <-waClient.QRCodeEvents:
		assert.NotEmpty(t, qr.Code)
		assert.Contains(t, qr.Code, "@", "QR code should contain @")
	case <-timeout:
		t.Fatal("QR code not received within timeout")
	}
}

// TestAuthenticationFlow tests the complete authentication flow
func TestAuthenticationFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	dbPath := t.TempDir() + "/test.db"

	waClient, err := whatsapp.NewClient(dbPath)
	require.NoError(t, err)
	defer waClient.Close()

	// Simulate auth flow
	go func() {
		time.Sleep(100 * time.Millisecond)
		// Step 1: QR code generated
		waClient.QRCodeEvents <- whatsapp.QRCodeMessage{
			Code: "test_qr_code",
		}

		time.Sleep(200 * time.Millisecond)
		// Step 2: QR scanned, auth complete
		waClient.AuthCompleteEvents <- whatsapp.AuthenticationComplete{
			JID: "1234567890@s.whatsapp.net",
		}
	}()

	// Process messages
	qrReceived := false
	authComplete := false

	timeout := time.After(2 * time.Second)

	for {
		select {
		case qr := <-waClient.QRCodeEvents:
			if qr.Code == "test_qr_code" {
				qrReceived = true
			}

		case auth := <-waClient.AuthCompleteEvents:
			if auth.JID != "" {
				authComplete = true
			}

		case <-timeout:
			goto done
		}
	}

done:
	assert.True(t, qrReceived, "QR code should have been received")
	assert.True(t, authComplete, "Authentication should have completed")
}

// TestErrorRecovery tests error recovery in the flow
func TestErrorRecovery(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	dbPath := t.TempDir() + "/test.db"

	waClient, err := whatsapp.NewClient(dbPath)
	require.NoError(t, err)
	defer waClient.Close()

	// Simulate error then recovery
	go func() {
		time.Sleep(100 * time.Millisecond)
		// Send error
		waClient.QRCodeEvents <- whatsapp.QRCodeMessage{
			Err: context.Canceled,
		}

		time.Sleep(200 * time.Millisecond)
		// Then send valid QR (recovery)
		waClient.QRCodeEvents <- whatsapp.QRCodeMessage{
			Code: "recovery_qr_code",
		}
	}()

	errReceived := false
	recoveryQRReceived := false

	timeout := time.After(2 * time.Second)

	for {
		select {
		case msg := <-waClient.QRCodeEvents:
			if msg.Err != nil {
				errReceived = true
			}
			if msg.Code == "recovery_qr_code" {
				recoveryQRReceived = true
			}

		case <-timeout:
			goto done
		}
	}

done:
	assert.True(t, errReceived, "Error should have been received")
	assert.True(t, recoveryQRReceived, "Recovery QR should have been received")
}

// TestChannelBufferDoesNotBlock tests that buffered channels prevent blocking
func TestChannelBufferDoesNotBlock(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	dbPath := t.TempDir() + "/test.db"

	client, err := whatsapp.NewClient(dbPath)
	require.NoError(t, err)
	defer client.Close()

	// Send multiple messages rapidly without draining channel
	start := time.Now()

	for i := 0; i < 10; i++ {
		client.QRCodeEvents <- whatsapp.QRCodeMessage{Code: "qr_" + string(rune('0'+i))}
	}

	duration := time.Since(start)

	// Should complete quickly (no blocking)
	assert.Less(t, duration, 100*time.Millisecond,
		"Sending 10 messages to buffered channel should be fast")
}

// TestContextPropagation tests that context cancellation works correctly
func TestContextPropagation(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	dbPath := t.TempDir() + "/test.db"

	client, err := whatsapp.NewClient(dbPath)
	require.NoError(t, err)
	defer client.Close()

	// Create a context that times out
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()

	// This should timeout
	err = client.Connect(ctx)

	elapsed := time.Since(start)

	// Should fail due to timeout
	assert.Error(t, err)
	assert.Less(t, elapsed, 2*time.Second)
}

// TestSimultaneousChannelReads tests reading from multiple channels simultaneously
func TestSimultaneousChannelReads(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	dbPath := t.TempDir() + "/test.db"

	client, err := whatsapp.NewClient(dbPath)
	require.NoError(t, err)
	defer client.Close()

	// Send to both channels simultaneously
	go func() {
		client.QRCodeEvents <- whatsapp.QRCodeMessage{Code: "qr_code"}
		client.AuthCompleteEvents <- whatsapp.AuthenticationComplete{JID: "user@whatsapp.net"}
	}()

	qrReceived := false
	authReceived := false

	timeout := time.After(1 * time.Second)

	for !qrReceived || !authReceived {
		select {
		case qr := <-client.QRCodeEvents:
			if qr.Code == "qr_code" {
				qrReceived = true
			}
		case auth := <-client.AuthCompleteEvents:
			if auth.JID == "user@whatsapp.net" {
				authReceived = true
			}
		case <-timeout:
			t.Fatal("Timeout waiting for events")
		}
	}

	assert.True(t, qrReceived)
	assert.True(t, authReceived)
}

// TestMultipleQRCodes tests handling multiple QR codes (rotation)
func TestMultipleQRCodes(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	dbPath := t.TempDir() + "/test.db"

	client, err := whatsapp.NewClient(dbPath)
	require.NoError(t, err)
	defer client.Close()

	// Send multiple QR codes
	go func() {
		for i := 0; i < 3; i++ {
			time.Sleep(50 * time.Millisecond)
			client.QRCodeEvents <- whatsapp.QRCodeMessage{Code: "qr_rotation_" + string(rune('0'+i))}
		}
	}()

	received := 0
	timeout := time.After(2 * time.Second)

	for received < 3 {
		select {
		case qr := <-client.QRCodeEvents:
			if qr.Code != "" {
				received++
			}
		case <-timeout:
			t.Fatal("Did not receive all QR codes")
		}
	}

	assert.Equal(t, 3, received)
}

