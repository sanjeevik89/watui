#!/bin/bash

# Test Script for WhatsApp QR Code Login
# This script helps test the authentication flow with a real WhatsApp account

echo "=========================================="
echo "WaTUI - WhatsApp TUI QR Code Login Test"
echo "=========================================="
echo ""
echo "Starting application..."
echo ""
echo "What you'll see:"
echo "1. Application initializes WhatsApp connection"
echo "2. A QR code is displayed in your terminal"
echo "3. Open WhatsApp on your phone"
echo "4. Go to Settings → Linked Devices → Link a Device"
echo "5. Scan the QR code with your phone"
echo "6. Wait for authentication to complete"
echo ""
echo "To exit: Press Ctrl+C or 'q'"
echo ""
echo "=========================================="
echo ""

# Run the application
exec ./watui
