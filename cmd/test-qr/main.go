//go:build ignore
// +build ignore

package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/mdp/qrterminal"
	"github.com/sanjeevik89/watui/internal/config"
	"github.com/sanjeevik89/watui/internal/whatsapp"
)

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func main() {
	fmt.Println("WaTUI QR Code Test")
	fmt.Println("==================")
	fmt.Println("")

	// Initialize config
	cfg := config.DefaultConfig()
	if err := cfg.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to init config: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Database: %s\n", cfg.DBPath)
	fmt.Println("")

	// Create WhatsApp client
	fmt.Println("Creating WhatsApp client...")
	client, err := whatsapp.NewClient(cfg.DBPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create client: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✅ Client created successfully")
	fmt.Println("")

	// Set up a context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	fmt.Println("Connecting to WhatsApp...")
	fmt.Println("(Waiting for QR code...)")
	fmt.Println("")

	// Run connection in goroutine
	done := make(chan error, 1)
	go func() {
		done <- client.Connect(ctx)
	}()

	// Listen for QR code
	qrReceived := false
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case qrEvent := <-client.QRCodeEvents:
			fmt.Println("")
			fmt.Println("QR CODE RECEIVED!")
			fmt.Println("=================")
			fmt.Println("")

			if qrEvent.Err != nil {
				fmt.Fprintf(os.Stderr, "QR Error: %v\n", qrEvent.Err)
				os.Exit(1)
			}

			qrReceived = true

			if qrEvent.Code != "" {
			// Display the QR code (extra compact)
			fmt.Println("Scan with WhatsApp:")
			fmt.Println("")

			// Use HalfBlock mode with High error correction for smallest size
			qrterminal.GenerateHalfBlock(qrEvent.Code, qrterminal.H, os.Stdout)
				fmt.Println("")
				fmt.Println("Instructions:")
				fmt.Println("1. Open WhatsApp on your phone")
				fmt.Println("2. Go to Settings → Linked Devices")
				fmt.Println("3. Tap 'Link a Device'")
				fmt.Println("4. Point your phone camera at the QR code above")
				fmt.Println("")
				fmt.Println("Waiting for authentication...")
				fmt.Println("")
			} else {
				fmt.Println("❌ QR code received but is empty!")
			}

		case authEvent := <-client.AuthCompleteEvents:
			fmt.Println("")
			fmt.Println("✅ AUTHENTICATION SUCCESSFUL!")
			fmt.Println("============================")
			fmt.Printf("Authenticated as: %s\n", authEvent.JID)
			fmt.Println("")
			return

		case <-time.After(70 * time.Second):
			if !qrReceived {
				fmt.Fprintf(os.Stderr, "\n❌ Timeout: No QR code received from WhatsApp\n")
				fmt.Fprintf(os.Stderr, "This could mean:\n")
				fmt.Fprintf(os.Stderr, "- No internet connection\n")
				fmt.Fprintf(os.Stderr, "- WhatsApp servers are unreachable\n")
				fmt.Fprintf(os.Stderr, "- The WhatsApp library needs an update\n")
			} else {
				fmt.Fprintf(os.Stderr, "\n❌ Timeout: QR code was not scanned\n")
			}
			os.Exit(1)

		case err := <-done:
			if err != nil {
				fmt.Fprintf(os.Stderr, "\n❌ Connection error: %v\n", err)
				os.Exit(1)
			}
			fmt.Println("Connection closed")
			os.Exit(0)

		case <-ctx.Done():
			fmt.Fprintf(os.Stderr, "\n❌ Context cancelled\n")
			os.Exit(1)

		case <-ticker.C:
			// Keep the loop alive
		}
	}
}
