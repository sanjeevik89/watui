//go:build ignore
// +build ignore

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/sanjeevik89/watui/internal/whatsapp"
)

func main() {
	fmt.Println("Testing WhatsApp QR code generation...")

	dbPath := "/tmp/test-watui.db"

	client, err := whatsapp.NewClient(dbPath)
	if err != nil {
		fmt.Printf("ERROR creating client: %v\n", err)
		return
	}
	defer client.Close()

	fmt.Printf("Client created. Has existing session: %v\n", client.HasExistingSession())

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Start connection in goroutine
	fmt.Println("Starting connection...")
	go func() {
		err := client.Connect(ctx)
		fmt.Printf("Connect returned: %v\n", err)
	}()

	// Listen for QR code events
	fmt.Println("Listening for QR code events...")
	for i := 0; i < 100; i++ {
		select {
		case qrEvent := <-client.QRCodeEvents:
			fmt.Printf("QR Event #%d: Code=%s, Error=%v\n", i, qrEvent.Code[:20], qrEvent.Err)
			if qrEvent.Code != "" {
				fmt.Println("✓ Got QR code!")
				return
			}
		case authEvent := <-client.AuthCompleteEvents:
			fmt.Printf("Auth Event: JID=%s\n", authEvent.JID)
			return
		case <-time.After(100 * time.Millisecond):
			fmt.Print(".")
		}
	}

	fmt.Println("\nTimeout - no QR code received")
}
