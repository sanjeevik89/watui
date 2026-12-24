#!/bin/bash

# Test Script for Session Persistence
# This script demonstrates that WaTUI remembers your WhatsApp session across restarts

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║        WaTUI - Session Persistence Test                       ║"
echo "║  This test shows that you don't need to scan QR every time    ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""

# Check if binary exists
if [ ! -f ./watui ]; then
    echo "❌ Binary not found. Please run 'make build' first."
    exit 1
fi

echo "Session Persistence Feature:"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "✓ First run: Application will show QR code for new authentication"
echo "✓ Device keys are saved to: ~/.watui/watui.db"
echo "✓ Second run: Application reconnects with saved device keys"
echo "✓ No QR code needed on subsequent runs"
echo ""

echo "How it works:"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "1. WhatsApp Client Detection:"
echo "   • On startup, checks if device.ID exists in SQLite database"
echo "   • If device.ID is found → existing session detected"
echo "   • If no device.ID → new session (show QR code)"
echo ""
echo "2. Session Reconnection:"
echo "   • Existing sessions skip QR code authentication"
echo "   • Device simply reconnects to WhatsApp servers"
echo "   • Timeout: 40 seconds (vs 75 seconds for new QR scans)"
echo ""
echo "3. Device Key Storage:"
echo "   • Stored in SQLite at: ~/.watui/watui.db"
echo "   • Persists across application restarts"
echo "   • Cleared when user logs out"
echo ""

echo "Testing Session Persistence:"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

DB_PATH="$HOME/.watui/watui.db"

# Show database status
if [ -f "$DB_PATH" ]; then
    DB_SIZE=$(ls -lh "$DB_PATH" | awk '{print $5}')
    echo "✓ Database exists at: $DB_PATH ($DB_SIZE)"
    
    # Check if device is already authenticated
    DEVICE_EXISTS=$(sqlite3 "$DB_PATH" "SELECT COUNT(*) FROM 'whatsmeow_device' WHERE id = 1;" 2>/dev/null || echo "0")
    
    if [ "$DEVICE_EXISTS" -gt 0 ]; then
        echo "✓ Authenticated device found in database"
        echo "  → Next run will reconnect WITHOUT QR code"
        echo ""
        echo "Status: You can safely restart the app - session will persist!"
    else
        echo "⚠ No authenticated device in database yet"
        echo "  → QR code will be required for first authentication"
        echo ""
        echo "Next steps:"
        echo "  1. Start the app: ./watui"
        echo "  2. Scan the QR code with WhatsApp on your phone"
        echo "  3. Device keys will be saved to the database"
        echo "  4. Run this script again to verify persistence"
    fi
else
    echo "⚠ Database not found at: $DB_PATH"
    echo "  → Database will be created on first run"
    echo ""
    echo "Next steps:"
    echo "  1. Start the app: ./watui"
    echo "  2. Scan the QR code with WhatsApp on your phone"
    echo "  3. Database will be created automatically"
fi

echo ""
echo "╔════════════════════════════════════════════════════════════════╗"
echo "║  To reset session persistence and require QR code again:      ║"
echo "║  rm -rf ~/.watui/watui.db                                     ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""
