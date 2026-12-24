# QR Code Login Feature

## Overview

WaTUI now includes WhatsApp QR code authentication. When you start the application, it will display a QR code that you scan with WhatsApp on your phone to authenticate the session.

## How It Works

### Login Flow

1. **Start Application**
   ```bash
   ./watui
   ```

2. **QR Code Display**
   - The application displays a QR code in the terminal
   - The QR code refreshes periodically if not scanned
   - Status shows "🔴 Not Authenticated" during login

3. **Scan QR Code**
   - Open WhatsApp on your phone
   - Navigate to: Settings → Linked Devices → Link a device
   - Scan the QR code from your terminal
   - Select your connected WhatsApp account

4. **Authentication Success**
   - Once scanned, the app authenticates with WhatsApp
   - Status changes to "🟢 Authenticated"
   - Application switches to normal chat view
   - Your contacts load automatically

### Session Persistence

- Authentication session is stored in SQLite
- On next startup, if session is valid, app connects automatically
- If session expires, QR code login is triggered again

## Technical Details

### Architecture

The QR code authentication uses:

- **WhatsMeow**: WhatsApp client library that handles protocol
- **QR Terminal**: Library to display QR codes in terminal
- **Event Channels**: Safe communication between auth and UI layers

### Components

**AuthManager** (`internal/whatsapp/auth.go`)
- Manages authentication lifecycle
- Handles session persistence
- Provides reconnection logic

**Client** (`internal/whatsapp/client.go`)
- Wraps WhatsMeow client
- Handles QR code events
- Manages connection state

**UI Model** (`internal/ui/model.go`)
- Displays login view with QR code
- Handles authentication state transitions
- Shows error messages

### Message Flow

```
┌─────────────────────────────────────────────┐
│         Start Application                    │
└──────────────────┬──────────────────────────┘
                   │
                   ▼
        ┌──────────────────────┐
        │ Check for Session    │
        └──────────┬───────────┘
                   │
        ┌──────────┴────────────┐
        │                       │
   YES  │                       │ NO
        │                       │
        ▼                       ▼
   ┌─────────┐         ┌───────────────┐
   │ Connect │         │ Generate QR   │
   │ Session │         │ Code          │
   └────┬────┘         └───────┬───────┘
        │                      │
        │                      ▼
        │            ┌─────────────────┐
        │            │ Display QR Code │
        │            │ in Terminal     │
        │            └────────┬────────┘
        │                     │
        │                     ▼
        │            ┌────────────────────┐
        │            │ User Scans QR      │
        │            │ with WhatsApp      │
        │            └────────┬───────────┘
        │                     │
        └─────────┬───────────┘
                  │
                  ▼
        ┌──────────────────┐
        │ Authentication   │
        │ Complete         │
        └────────┬─────────┘
                 │
                 ▼
        ┌──────────────────┐
        │ Load Contacts    │
        │ & Messages       │
        └────────┬─────────┘
                 │
                 ▼
        ┌──────────────────┐
        │ Normal Chat View │
        └──────────────────┘
```

## Configuration

### Session Storage

Sessions are stored in:
```
~/.watui/watui.db
```

The database contains WhatsApp authentication tokens and device information.

### QR Code Timeout

- **Default Timeout**: 60 seconds
- **Auto-Retry**: Application will request a new QR code if timeout occurs
- **Configurable**: Can be adjusted in `internal/whatsapp/client.go`

## Keyboard Shortcuts During Login

| Key | Action |
|-----|--------|
| `Ctrl+C` | Cancel login and quit |
| `q` | Quit application |

## Troubleshooting

### QR Code Not Displaying

1. **Terminal Size**
   - Ensure terminal width is at least 80 characters
   - Ensure terminal height is at least 24 lines

2. **Terminal Colors**
   - Use terminal with 256-color support
   - Check that `TERM` environment variable is set correctly
   ```bash
   echo $TERM  # Should be xterm-256color or similar
   ```

3. **Font Issues**
   - Use monospace font
   - Ensure font supports Unicode characters

### Authentication Timeout

1. **QR Code Expired**
   - Wait for new QR code to appear
   - Application auto-refreshes every 10 seconds

2. **Phone Not Connected**
   - Ensure WhatsApp is open on your phone
   - Ensure phone has internet connection
   - Try scanning again

3. **Wrong Account**
   - Ensure you're scanning with the correct WhatsApp account
   - Your phone number must match the account

### Session Not Persisting

1. **Database Permission**
   - Check write permissions on `~/.watui/`
   ```bash
   ls -la ~/.watui/
   chmod 755 ~/.watui/
   ```

2. **Clear Session**
   - Delete database to reset authentication
   ```bash
   rm -rf ~/.watui/watui.db
   ```

3. **Check Logs**
   - Application logs are written to stderr
   - Look for authentication error messages

## Security Notes

### Session Token Storage

- Session tokens are stored locally in SQLite
- No tokens are sent to WaTUI servers (open source)
- All communication goes directly to WhatsApp servers
- Tokens expire periodically for security

### Best Practices

1. **Device Security**
   - Protect your `~/.watui/` directory
   - Don't share your device or laptop
   - Log out when not using the app

2. **Network Security**
   - Use WaTUI over VPN if on public WiFi
   - WhatsApp uses end-to-end encryption
   - WaTUI respects all WhatsApp security measures

3. **Session Management**
   - Use `Ctrl+C` to properly quit the application
   - Tokens refresh automatically
   - Old tokens are invalidated after logout

## Advanced

### Force Re-authentication

```bash
# Delete stored session
rm -rf ~/.watui/watui.db

# Restart application
./watui
```

### Debugging Authentication

Add these flags to see detailed logs:
```bash
# Enable verbose logging (future feature)
./watui -v
```

## Future Enhancements

- [ ] Multi-device support
- [ ] Session sharing between devices
- [ ] Biometric authentication
- [ ] Hardware token support
- [ ] OAuth integration
- [ ] Remember me functionality

## References

- [WhatsMeow Documentation](https://github.com/tulir/whatsmeow)
- [WhatsApp Security](https://www.whatsapp.com/security/)
- [Bubble Tea Guide](https://github.com/charmbracelet/bubbletea)

---

**Last Updated**: January 24, 2026
