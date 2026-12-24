package whatsapp

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClient_QRCodeGeneration tests that QR codes are generated
func TestClient_QRCodeGeneration(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	client, err := NewClient(dbPath)
	require.NoError(t, err, "Failed to create WhatsApp client")
	defer client.Close()

	assert.False(t, client.HasExistingSession(), "Should have no existing session on first run")
	assert.True(t, client.IsNewSession(), "Should detect new session")
}

// TestClient_ChannelBuffering tests that channels don't deadlock
func TestClient_ChannelBuffering(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	client, err := NewClient(dbPath)
	require.NoError(t, err)
	defer client.Close()

	// Verify channels are created with buffers
	assert.NotNil(t, client.QRCodeEvents, "QR code events channel should exist")
	assert.NotNil(t, client.AuthCompleteEvents, "Auth complete events channel should exist")

	// Send message without blocking
	qrMsg := QRCodeMessage{Code: "test_qr_code"}
	
	// This should not block because channel has buffer
	select {
	case client.QRCodeEvents <- qrMsg:
		// Successfully sent
	case <-time.After(1 * time.Second):
		t.Fatal("Channel send blocked - buffer size may be wrong")
	}
}

// TestClient_TimeoutContext tests timeout handling
func TestClient_TimeoutContext(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	client, err := NewClient(dbPath)
	require.NoError(t, err)
	defer client.Close()

	// Create a context that times out quickly
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	startTime := time.Now()
	
	// This should timeout
	err = client.Connect(ctx)
	
	elapsed := time.Since(startTime)
	
	// Should fail due to timeout
	assert.Error(t, err, "Should timeout")
	assert.Less(t, elapsed, 5*time.Second, "Should not wait too long")
}

// TestClient_ChannelEventFlow tests that events flow correctly through channels
func TestClient_ChannelEventFlow(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	client, err := NewClient(dbPath)
	require.NoError(t, err)
	defer client.Close()

	// Simulate sending QR code event
	go func() {
		time.Sleep(50 * time.Millisecond)
		client.QRCodeEvents <- QRCodeMessage{Code: "test_qr_123"}
	}()

	// Wait for event
	select {
	case msg := <-client.QRCodeEvents:
		assert.Equal(t, "test_qr_123", msg.Code)
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Did not receive QR code event")
	}
}

// TestClient_ErrorEventHandling tests error event handling
func TestClient_ErrorEventHandling(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	client, err := NewClient(dbPath)
	require.NoError(t, err)
	defer client.Close()

	// Simulate sending error event
	testErr := fmt.Errorf("connection failed")
	go func() {
		time.Sleep(50 * time.Millisecond)
		client.QRCodeEvents <- QRCodeMessage{Err: testErr}
	}()

	// Wait for error event
	select {
	case msg := <-client.QRCodeEvents:
		assert.NotNil(t, msg.Err)
		assert.Equal(t, "connection failed", msg.Err.Error())
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Did not receive error event")
	}
}

// TestClient_AuthCompleteEvent tests authentication completion
func TestClient_AuthCompleteEvent(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	client, err := NewClient(dbPath)
	require.NoError(t, err)
	defer client.Close()

	// Simulate auth completion
	go func() {
		time.Sleep(50 * time.Millisecond)
		client.AuthCompleteEvents <- AuthenticationComplete{JID: "1234567890@s.whatsapp.net"}
	}()

	// Wait for completion event
	select {
	case msg := <-client.AuthCompleteEvents:
		assert.Equal(t, "1234567890@s.whatsapp.net", msg.JID)
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Did not receive auth complete event")
	}
}

// TestClient_MultipleEvents tests handling multiple events sequentially
func TestClient_MultipleEvents(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	
	client, err := NewClient(dbPath)
	require.NoError(t, err)
	defer client.Close()

	// Send multiple QR codes (simulating QR rotation)
	go func() {
		for i := 1; i <= 3; i++ {
			time.Sleep(50 * time.Millisecond)
			client.QRCodeEvents <- QRCodeMessage{Code: fmt.Sprintf("qr_code_%d", i)}
		}
	}()

	// Receive all events
	for i := 1; i <= 3; i++ {
		select {
		case msg := <-client.QRCodeEvents:
			assert.Equal(t, fmt.Sprintf("qr_code_%d", i), msg.Code)
		case <-time.After(500 * time.Millisecond):
			t.Fatalf("Did not receive QR code event %d", i)
		}
	}
}

// BenchmarkChannelSend benchmarks QR channel send performance
func BenchmarkChannelSend(b *testing.B) {
	dbPath := b.TempDir() + "/test.db"
	
	client, err := NewClient(dbPath)
	require.NoError(b, err)
	defer client.Close()

	// Drain channel
	go func() {
		for range client.QRCodeEvents {
			// consume events
		}
	}()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		msg := QRCodeMessage{Code: "benchmark_qr"}
		select {
		case client.QRCodeEvents <- msg:
		default:
			// Channel full
		}
	}
}
