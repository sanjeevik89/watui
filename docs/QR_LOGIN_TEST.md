# WaTUI QR Code Login Test Guide

## Status: ✅ Ready for Testing

The WhatsApp QR code authentication system is now ready for live testing with a real WhatsApp account.

## What to Expect

When you run the application:

1. **Initialization (1-2 seconds)**
   - Application connects to WhatsApp servers
   - Database initializes (~132 KB)
   - WhatsApp client prepares for authentication

2. **QR Code Display (5-60 seconds)**
   - A QR code appears in your terminal
   - The code will be ASCII art in a bordered box
   - Instructions: "Scan the QR code above with WhatsApp on your phone"

3. **Waiting for Scan (up to 60 seconds)**
   - Status shows: "🟡 Waiting for QR scan..."
   - Your phone connects to WhatsApp servers
   - Open WhatsApp → Settings → Linked Devices → Link a Device
   - Point your phone's camera at the terminal QR code

4. **After Scanning**
   - Phone shows "Linking device..."
   - Terminal shows authentication status
   - On success: Status changes to "🟢 Authenticated"
   - On failure: Error message displayed, can retry

## How to Run

```bash
# Option 1: Direct execution
./watui

# Option 2: Using test script
./test_qr_login.sh

# Option 3: With logging
./watui 2>&1 | tee qr_test.log
```

## Controls During Test

- **Exit**: Press `Ctrl+C` or `q`
- **Navigate**: `j` (down), `k` (up) - once authenticated
- **Chat**: `Enter` or `Tab` - to send messages once authenticated

## Troubleshooting

### QR Code Not Appearing
- Check terminal window width (needs at least 60 chars)
- Increase terminal window size
- Clear any previous runs: `rm ~/.watui/watui.db*`

### Authentication Timeout
- QR code expires after 60 seconds
- Restart application for new QR code
- Ensure phone has internet connection
- WhatsApp app must be up to date

### "Foreign keys are not enabled"
- Delete database: `rm ~/.watui/watui.db*`
- Try again - will create fresh database

### "Device temporarily unavailable"
- WhatsApp servers may be rate limiting
- Wait 5 minutes and try again
- Check your internet connection

## Expected Result

✅ **Success Indicators:**
- QR code displays as ASCII art
- Phone recognizes QR code
- Status changes to "🟢 Authenticated"
- Sidebar shows "Chats" section
- Database created at `~/.watui/watui.db`

❌ **Failure Indicators:**
- QR code doesn't appear after 5 seconds
- Scan doesn't register within 60 seconds  
- Error message displayed in app
- Application crashes

## Post-Authentication

Once authenticated:
- Database stores your session data
- You can navigate with `j/k` keys
- Send messages with `Enter`
- Exit with `Ctrl+C`

⚠️ **Current Limitation:** Session not persisted yet
- Every restart requires new QR scan
- Will be fixed in v0.4.0 with session persistence

## Test Results to Report

When testing, please note:
1. Did QR code display correctly?
2. Could you scan it with WhatsApp?
3. Did authentication complete successfully?
4. Any error messages?
5. How long from start to QR display?
6. How long from scan to authenticated?

## Database Storage

Your WhatsApp data is stored at: `~/.watui/watui.db`
- Device keys (encrypted)
- Contact list (when synced)
- Message history (when synced)
- Session information

To reset: `rm ~/.watui/watui.db*`
