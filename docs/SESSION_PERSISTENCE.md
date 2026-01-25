# Session Persistence - WaTUI v0.4.0

## Overview

Session persistence allows WaTUI to remember your WhatsApp authentication across application restarts. Once you scan the QR code once, you won't need to scan it again - the application will automatically reconnect using your saved device keys.

## How It Works

### Session Detection

On startup, WaTUI checks for an existing authenticated device:

```
Application Start
    ↓
Load SQLite Store
    ↓
Check device.ID in database
    ↓
  ┌─────────────────┬──────────────────┐
  │                 │                  │
Device Found     No Device Found
  │                 │
  ↓                 ↓
Reconnect         Show QR Code
(40s timeout)     (75s timeout)
```

### Device Authentication States

**New Session (First Run)**
- Application generates new device keys
- WhatsApp server generates QR code
- User scans QR with WhatsApp phone app
- Device keys are stored in SQLite database
- Application connects and authenticates

**Existing Session (Subsequent Runs)**
- Application finds device.ID in database
- Device keys are loaded from SQLite
- Device reconnects directly to WhatsApp servers
- No QR code required
- Connection is faster (40s timeout vs 75s)

## Technical Implementation

### Database Storage

Device keys are stored in SQLite using WhatsMeow's default schema:

```sql
-- Auto-created by WhatsMeow SQLite store
CREATE TABLE whatsmeow_device (
    id INTEGER PRIMARY KEY,
    jid TEXT,
    -- ... device key fields ...
);

CREATE TABLE whatsmeow_prekeys (
    device_id INTEGER,
    id INTEGER,
    key BLOB,
    PRIMARY KEY (device_id, id),
    FOREIGN KEY (device_id) REFERENCES whatsmeow_device(id)
);
```

**Location**: `~/.watui/watui.db`

### Client-Side Code

**Client Struct** (`internal/whatsapp/client.go`)
```go
type Client struct {
    isAuthenticated bool  // True if device.ID exists
    isNewSession    bool  // True if first-time auth
    // ... other fields ...
}

// DetectsSession on initialization
device, _ := container.GetFirstDevice(ctx)
c.isAuthenticated = device.ID != nil
```

**Connection Flow**
```go
func (c *Client) Connect(ctx context.Context) error {
    if c.isAuthenticated {
        return c.connectWithExistingSession(ctx)  // Skip QR
    }
    return c.connectWithQR(ctx)  // Show QR code
}
```

**Session Reconnection**
```go
func (c *Client) connectWithExistingSession(ctx context.Context) error {
    // Device is paired, just connect to servers
    err := c.client.Connect()
    // Timeout: 30 seconds (fast reconnect)
    // Send AuthCompleteMsg when connected
}
```

### UI-Side Code

**Model Initialization** (`internal/ui/model.go`)
```go
// Update status based on session type
if waClient.HasExistingSession() {
    m.statusBar = "🟡 Reconnecting with existing session..."
} else {
    m.statusBar = "🔴 Waiting for QR scan..."
}
```

**Login View**
- **Existing Session**: Shows "Reconnecting to WhatsApp servers..."
- **New Session**: Shows QR code with instructions
- **Reconnect Timeout**: 40 seconds (vs 75 for new auth)

## User Experience

### First Run
```
$ ./watui
╔════════════════════════════════════════════════╗
║     WaTUI - WhatsApp Terminal UI               ║
║  Scanning for QR code...                       ║
║                                                 ║
║  ████████████████████  (QR CODE)               ║
║  ████████████████████                          ║
║                                                 ║
║  Scan the QR code with WhatsApp on your phone  ║
╚════════════════════════════════════════════════╝

[User scans QR with phone]
[Device keys saved to ~/.watui/watui.db]
[Connected to WhatsApp]
[Shows chats]
```

### Second Run (Same Session)
```
$ ./watui
╔════════════════════════════════════════════════╗
║     WaTUI - WhatsApp Terminal UI               ║
║  Reconnecting with existing session...         ║
║                                                 ║
║  Reconnecting to WhatsApp servers...           ║
║  Please wait...                                 ║
║                                                 ║
║  (2-3 seconds)                                 ║
║                                                 ║
╚════════════════════════════════════════════════╝

[No QR code needed!]
[Instant reconnection]
[Shows chats]
```

## Session Management

### Checking Session Status

```bash
# Check if session exists
sqlite3 ~/.watui/watui.db \
  "SELECT COUNT(*) FROM whatsmeow_device WHERE id = 1;"

# If result > 0: Session exists
# If result = 0: No session (QR code needed)
```

### Resetting Session

To force QR code authentication on next run:

```bash
# Delete the database to reset session
rm -rf ~/.watui/watui.db

# Or just reset the device table
sqlite3 ~/.watui/watui.db "DELETE FROM whatsmeow_device;"
```

### Manual Reconnection

Use the `test_session_persistence.sh` script:

```bash
./test_session_persistence.sh

# Shows:
# ✓ Database status
# ✓ Device authentication status
# ✓ Next session behavior
```

## Timeout Behavior

### New Session (QR Code)
- **Timeout**: 75 seconds
- **Why**: User needs time to locate phone, open WhatsApp, scan QR
- **After timeout**: Error message, option to try again
- **Signal**: "Initializing WhatsApp connection..."

### Existing Session (Reconnect)
- **Timeout**: 40 seconds
- **Why**: Should be instant if device is authenticated
- **After timeout**: Network error, likely internet issue
- **Signal**: "Reconnecting with existing session..."

## Security Considerations

### Device Keys Storage
- ✅ Stored locally in SQLite only
- ✅ No keys sent to WaTUI servers (open source)
- ✅ All communication with WhatsApp servers
- ✅ Device keys are automatically refreshed

### Session Invalidation
Device sessions expire after:
- 14 days of no connection
- User logs out from other WhatsApp device
- User unlinks the device from WhatsApp settings
- Session keys are compromised

### Session Recovery
If session expires:
- QR code authentication triggered automatically
- Old device keys overwritten
- New keys stored in database
- No data loss (messages/contacts resynced)

## Troubleshooting

### Session Not Persisting

**Symptoms**: QR code required every time

**Causes**:
1. Database not writable: `ls -la ~/.watui/`
2. Insufficient disk space
3. Database corruption

**Solutions**:
```bash
# Check permissions
ls -la ~/.watui/watui.db

# Fix permissions if needed
chmod 644 ~/.watui/watui.db

# Or reset completely
rm -rf ~/.watui/
mkdir -p ~/.watui/
chmod 755 ~/.watui/
```

### Reconnection Timeout

**Symptoms**: "Reconnection timeout" error after 40 seconds

**Causes**:
1. No internet connection
2. WhatsApp servers unreachable
3. Device session expired (14+ days)
4. Network firewall blocking

**Solutions**:
```bash
# Check internet
ping -c 1 8.8.8.8

# Reset session and re-authenticate
rm -rf ~/.watui/watui.db

# Run application again
./watui
```

### Database Corruption

**Symptoms**: Error reading database, unexpected behavior

**Solutions**:
```bash
# Verify database integrity
sqlite3 ~/.watui/watui.db "PRAGMA integrity_check;"

# Backup and reset
cp ~/.watui/watui.db ~/.watui/watui.db.bak
rm ~/.watui/watui.db
./watui  # Creates fresh database
```

## API Reference

### Client Methods

**HasExistingSession() → bool**
```go
// Returns true if device.ID exists in database
if client.HasExistingSession() {
    // Device is authenticated
}
```

**IsNewSession() → bool**
```go
// Returns true if this is first-time authentication
if client.IsNewSession() {
    // Show QR code
}
```

**Connect(ctx context.Context) → error**
```go
// Automatically detects and uses appropriate auth method
err := client.Connect(ctx)
// Routes to connectWithExistingSession or connectWithQR
```

### AuthManager Methods

**HasExistingSession() → bool**
```go
manager := whatsapp.NewAuthManager(client)
hasSession := manager.HasExistingSession()
```

**IsNewSession() → bool**
```go
isNew := manager.IsNewSession()
```

## Version History

### v0.4.0 (Current)
- ✅ Session persistence implementation
- ✅ Automatic device detection
- ✅ Reconnect without QR code
- ✅ Different timeouts for new vs existing sessions
- ✅ Session status testing tools

### Future Enhancements
- [ ] Multi-device session support
- [ ] Session expiration warnings
- [ ] Manual device logout
- [ ] Session switching
- [ ] Device management UI

## Related Documentation

- [QR_LOGIN.md](../docs/QR_LOGIN.md) - Authentication details
- [DEVELOPMENT.md](../docs/DEVELOPMENT.md) - Developer guide
- [internal/whatsapp/client.go](../internal/whatsapp/client.go) - Implementation

## Summary

Session persistence is now fully implemented in WaTUI v0.4.0:

✅ **First Run**: Scan QR code once, device keys saved
✅ **Subsequent Runs**: Automatic reconnection, no QR needed
✅ **Timeout**: 40 seconds for reconnect, 75 for new auth
✅ **Storage**: SQLite database at ~/.watui/watui.db
✅ **Security**: Local storage only, automatic key refresh
✅ **Testing**: Use `test_session_persistence.sh` to verify

Users no longer need to scan the QR code on every application restart!
