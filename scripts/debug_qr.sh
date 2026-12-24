#!/bin/bash

# Debug version of WaTUI that shows what's happening

echo "Starting WaTUI Debug Mode..."
echo "=============================="
echo ""
echo "Database location: ~/.watui/watui.db"
echo ""

# Clean old database
rm -rf ~/.watui/watui.db* 2>/dev/null

# Create a log file
LOG_FILE="/tmp/watui_debug.log"
echo "Logs will be written to: $LOG_FILE"
echo ""

# Run with debug output
{
    echo "[$(date)] Starting application..."
    cd /workspaces/watui
    ./watui
} > "$LOG_FILE" 2>&1 &

APP_PID=$!
echo "App PID: $APP_PID"
echo ""

# Monitor for 10 seconds
echo "Waiting for QR code to appear..."
sleep 2

# Check database
if [ -f ~/.watui/watui.db ]; then
    SIZE=$(ls -lh ~/.watui/watui.db | awk '{print $5}')
    echo "✅ Database created: $SIZE"
else
    echo "⏳ Database not created yet"
fi

echo ""
echo "Wait for QR code in the terminal above (or press Ctrl+C to exit)"
echo ""

# Keep monitoring
sleep 8
wait $APP_PID 2>/dev/null || true

echo ""
echo "Debug log:"
tail -20 "$LOG_FILE"
