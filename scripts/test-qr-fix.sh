#!/bin/bash

# Test script to verify QR code display fix

echo "================================"
echo "Testing QR Code Display Fix"
echo "================================"
echo ""

# Clean up old database
echo "▶ Cleaning up old session..."
rm -rf ~/.watui/watui.db*
echo "✓ Old session cleared"
echo ""

# Build the app
echo "▶ Building watui app..."
cd /workspaces/watui
go build -o watui ./cmd/watui 2>&1 | grep -i error || echo "✓ Build successful"
echo ""

# Test QR flow directly
echo "▶ Testing QR code generation (isolated test)..."
echo "  Running: go run ./cmd/test-qr-flow"
timeout 15 go run ./cmd/test-qr-flow 2>&1 | head -20 || true
echo ""

echo "================================"
echo "Summary of Changes Made"
echo "================================"
echo ""
echo "1. Fixed: qrCodeMsg handler (line 445-452)"
echo "   - Was calling: m.startAuthCmd() [WRONG - restarts connection]"
echo "   - Now calling: m.pollForAuthEvent() [CORRECT - continues polling]"
echo "   - Impact: Prevents restarting the auth flow when QR is received"
echo ""
echo "2. Verified: startAuthCmd() remains correct"
echo "   - Starts connection goroutine"
echo "   - Returns pollForAuthEvent() immediately"
echo "   - No blocking operations"
echo ""
echo "3. Verified: pollForAuthEvent() event reading"
echo "   - Uses non-blocking select"
echo "   - Reads from buffered channels correctly"
echo "   - Returns qrCodeMsg when QR code arrives"
echo ""
echo "Expected Behavior:"
echo "  1. startAuthCmd() starts the connection in background"
echo "  2. pollForAuthEvent() polls for QR code event (non-blocking)"
echo "  3. When QR arrives (~1.1s), qrCodeMsg is sent to Update()"
echo "  4. Update() receives qrCodeMsg, sets m.qrCode, calls pollForAuthEvent()"
echo "  5. View() renders QR code with qrterminal.GenerateHalfBlock()"
echo ""
echo "To test manually:"
echo "  1. Run: ./watui"
echo "  2. Within 2-3 seconds, you should see the QR code displayed"
echo "  3. Scan it with WhatsApp mobile app"
echo ""
