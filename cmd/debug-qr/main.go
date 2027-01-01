//go:build ignore
// +build ignore

package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/sanjeevik89/watui/internal/whatsapp"
)

func main() {
	fmt.Print("=== WaTUI Debug - QR Code Generation Test ===\n\n")

	dbPath := os.ExpandEnv("$HOME/.watui/watui.db")
	fmt.Printf("Database: %s\n\n", dbPath)

	// Create WhatsApp client
	fmt.Println("1. Creating WhatsApp client...")
	client, err := whatsapp.NewClient(dbPath)
	if err != nil {
		fmt.Printf("❌ Error creating client: %v\n", err)
		return
	}
	defer client.Close()
	fmt.Println("✓ Client created")

	// Check session
	fmt.Printf("\n2. Checking session...\n")
	hasSession := client.HasExistingSession()
	isNew := client.IsNewSession()
	fmt.Printf("   Has existing session: %v\n", hasSession)
	fmt.Printf("   Is new session: %v\n", isNew)

	if hasSession {
		fmt.Println("   → Will attempt to reconnect with stored credentials")
	} else {
		fmt.Println("   → Will generate QR code for new authentication")
	}

	// Start connection
	fmt.Printf("\n3. Starting connection to WhatsApp servers...\n")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	qrReceived := false
	authReceived := false
	connectionStarted := time.Now()

	go func() {
		err := client.Connect(ctx)
		if err != nil {
			fmt.Printf("❌ Connection error: %v\n", err)
		}
	}()

	// Listen for events
	fmt.Print("   Waiting for events...\n\n")
	timeout := time.After(12 * time.Second)

	for {
		select {
		case qrEvent := <-client.QRCodeEvents:
			elapsed := time.Since(connectionStarted)
			if qrEvent.Err != nil {
				fmt.Printf("❌ QR Error (after %v): %v\n", elapsed, qrEvent.Err)
				continue
			}
			if qrEvent.Code != "" {
				qrReceived = true
				fmt.Printf("✓ QR Code received (after %v):\n", elapsed)
				fmt.Printf("   %s\n\n", qrEvent.Code[:30])
				fmt.Printf("   → Open your WhatsApp app on your phone\n")
				fmt.Printf("   → Go to Settings > Linked Devices > Link a Device\n")
				fmt.Printf("   → Scan the QR code displayed in the TUI\n\n")
			}

		case authEvent := <-client.AuthCompleteEvents:
			authReceived = true
			elapsed := time.Since(connectionStarted)
			fmt.Printf("✓ Authentication complete (after %v)!\n", elapsed)
			fmt.Printf("   JID: %s\n", authEvent.JID)
			goto done

		case <-timeout:
			elapsed := time.Since(connectionStarted)
			fmt.Printf("⏱ Timeout after %v\n", elapsed)
			goto done

		case <-ctx.Done():
			fmt.Printf("❌ Context cancelled\n")
			goto done
		}

		// Prevent busy loop
		time.Sleep(100 * time.Millisecond)
	}

done:
	fmt.Printf("\n=== Results ===\n")
	fmt.Printf("QR Code received: %v\n", qrReceived)
	fmt.Printf("Auth completed: %v\n", authReceived)

	if !qrReceived && !authReceived && !hasSession {
		fmt.Println("\n❌ Problem: QR code not received")
		fmt.Println("\nPossible causes:")
		fmt.Println("1. Network connection issue - check internet connectivity")
		fmt.Println("2. WhatsApp servers unreachable")
		fmt.Println("3. WhatsMeow library issue")
		fmt.Println("\nTry running again or check logs for more details")
	} else if qrReceived && !authReceived {
		fmt.Println("\n✓ QR code generated successfully!")
		fmt.Println("→ Now scan it with your WhatsApp mobile app")
	}
}
