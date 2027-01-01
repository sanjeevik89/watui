//go:build ignore
// +build ignore

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sanjeevik89/watui/internal/whatsapp"
)

func main() {
	fmt.Println("🔧 Testing QR Code Flow...")
	fmt.Println()

	// Get home directory for DB storage
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Printf("❌ Failed to get home directory: %v\n", err)
		return
	}
	dbPath := filepath.Join(home, ".watui", "watui.db")

	// Create a new WhatsApp client
	client, err := whatsapp.NewClient(dbPath)
	if err != nil {
		fmt.Printf("❌ Failed to create client: %v\n", err)
		return
	}
	fmt.Println("✓ Client created")

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// Track when we see events
	qrReceived := make(chan string, 1)
	authCompleted := make(chan bool, 1)

	// Listen for QR code in background
	go func() {
		fmt.Println("▶ Listening for QR code events...")
		for {
			select {
			case qrEvent := <-client.QRCodeEvents:
				fmt.Printf("📱 QR Code Event Received:\n")
				fmt.Printf("   Code: %s\n", qrEvent.Code)
				fmt.Printf("   Error: %v\n", qrEvent.Err)
				if qrEvent.Code != "" {
					qrReceived <- qrEvent.Code
					fmt.Println("✓ QR code received and sent to channel")
				}

			case authEvent := <-client.AuthCompleteEvents:
				fmt.Printf("🔐 Auth Complete Event Received:\n")
				fmt.Printf("   JID: %s\n", authEvent.JID)
				authCompleted <- true
				fmt.Println("✓ Auth complete event received")

			case <-ctx.Done():
				fmt.Println("⏱ Context deadline exceeded")
				return
			}
		}
	}()

	// Start connection
	fmt.Println("▶ Calling client.Connect()...")
	connectStart := time.Now()

	go func() {
		err := client.Connect(ctx)
		if err != nil {
			fmt.Printf("❌ Connect() failed: %v\n", err)
		} else {
			fmt.Printf("✓ Connect() completed after %v\n", time.Since(connectStart))
		}
	}()

	// Wait for QR or timeout
	fmt.Println("▶ Waiting for QR code (20 second timeout)...")
	select {
	case qr := <-qrReceived:
		elapsed := time.Since(connectStart)
		fmt.Printf("\n✅ QR CODE RECEIVED in %v seconds:\n%s\n", elapsed.Seconds(), qr)
		
		fmt.Println("\n▶ Now waiting for auth completion (scanning QR on mobile)...")
		select {
		case <-authCompleted:
			fmt.Println("✅ Authentication completed!")
		case <-time.After(10 * time.Second):
			fmt.Println("⏱ No auth within 10 seconds (this is expected without scanning)")
		case <-ctx.Done():
			fmt.Println("⏱ Context deadline exceeded")
		}

	case <-time.After(20 * time.Second):
		fmt.Println("\n❌ Timeout: No QR code received within 20 seconds")

	case <-ctx.Done():
		fmt.Println("⏱ Context deadline exceeded")
	}
}
