# WaTUI Architecture Documentation

## Project Overview

**WaTUI** is a high-fidelity, cross-platform Terminal User Interface (TUI) for WhatsApp, optimized for performance and keyboard-centric navigation with Vim bindings.

**Architecture:** Bridge Mode (communicates with WhatsApp Bridge via REST API)  
**Status:** Active Development  
**Language:** Go 1.21+  
**Last Updated:** 2026-01-25

---

## Tech Stack

| Component | Technology | Rationale |
|-----------|-----------|-----------|
| TUI Framework | Bubble Tea (The Elm Architecture) | Declarative, efficient, pure Go |
| Styling | Lipgloss | Composable styling for TUI |
| Backend Bridge | WhatsApp Bridge (separate process) | Handles WhatsApp protocol, manages persistence |
| HTTP Client | net/http | Built-in, efficient REST API communication |
| Database | SQLite (read-only) | Access to bridge's message history |
| QR Generation | Display from bridge | Bridge handles authentication |

---

## Architecture Principles

### 1. The Bridge Pattern

WaTUI now uses a **separation of concerns** architecture:

```
┌─────────────────────────────────────────────────┐
│ Terminal (User)                                 │
└────────┬────────────────────────────────────────┘
         │
         ↓
┌─────────────────────────────────────────────────┐
│ WaTUI (This Process) - TUI Only                 │
│ • Bubble Tea event loop                         │
│ • User input handling                           │
│ • UI rendering                                  │
│ • HTTP API calls to bridge                      │
└────────┬────────────────────────────────────────┘
         │
         │ HTTP REST API (localhost:8080)
         │ • GET /api/chats
         │ • GET /api/messages
         │ • POST /api/send
         ↓
┌─────────────────────────────────────────────────┐
│ WhatsApp Bridge (Separate Process)              │
│ • whatsmeow client                              │
│ • SQLite message database                       │
│ • Event handling                                │
│ • Message synchronization                       │
│ • QR code authentication                        │
└────────┬────────────────────────────────────────┘
         │
         ↓ whatsmeow protocol
    WhatsApp Servers
```

**Key Benefits:**
- WaTUI is lightweight (just UI, ~10-20 MB)
- Bridge handles all WhatsApp complexity
- Can run bridge separately or on another machine
- WaTUI doesn't need CGO or direct whatsmeow integration
- Graceful degradation (show cached data if bridge unavailable)

---

### 2. Request-Response Pattern

Unlike direct mode, WaTUI now uses HTTP requests:

```go
// Get contacts from bridge
GET /api/chats
→ Returns JSON array of contacts with presence info

// Get messages from a chat
GET /api/messages?chat_jid=<jid>&limit=50
→ Returns JSON array of messages

// Send a message (async)
POST /api/send
→ Bridge handles delivery and async confirmation

// Check auth status
GET /api/auth
→ Returns whether bridge is authenticated
```

**Implications:**
- No direct event subscriptions (WatUI polls or receives via API)
- Network latency added (typically 10-50ms)
- Better fault isolation (bridge crash doesn't crash UI)
- Easier to debug (inspect HTTP traffic with curl/Postman)

---

### 3. CGO Freedom

**WaTUI is fully CGO-free:**

```bash
CGO_ENABLED=0 go build -o watui ./cmd/watui
```

**Why this matters:**
- ✅ Cross-compile to any platform (Linux ARM64, Windows, macOS)
- ✅ No C compiler required to build
- ✅ Single binary, no dependencies
- ✅ Smaller attack surface
- ✅ Easier distribution

**Bridge runs separately** (can have CGO if needed for performance).

---

## Architecture Overview

### 1. UI Loop (Bubble Tea)

```
Input Event
    ↓
Update() receives message
    ↓
Make HTTP call to bridge (if needed)
    ↓
Return Model + Cmd
    ↓
View() renders to string
    ↓
Terminal displays
```

**HTTP Calls:**
- `GET /api/chats` → Load contact list
- `GET /api/messages?chat_jid=X` → Load message history
- `POST /api/send` → Send message (returns immediately)

---

### 2. Message Flow

```
User Types Message
    ↓
Press Enter
    ↓
Update() → Optimistically add to Model.messages
    ↓
Return Cmd → sendMessageCmd()
    ↓
Cmd makes HTTP POST /api/send to bridge
    ↓
Bridge returns {success: true}
    ↓
Update() receives messageSentMsg
    ↓
Mark message as sent (delivered: true)
```

**Key Difference from Direct Mode:**
- No blocking on send (returns immediately)
- Bridge handles actual WhatsApp transmission
- WatUI updates UI optimistically

---

### 3. Data Loading

**On startup:**
1. Try to load contacts from `/api/chats`
2. If available → Show real contacts
3. If unavailable → Fall back to sample data
4. Show "Loading..." status

**On contact selection:**
1. Call `/api/messages?chat_jid=<jid>&limit=50`
2. Display message history
3. Paginate if user scrolls

---

## State Management

### Model Structure

```go
type Model struct {
    // API Configuration
    bridgeURL string  // e.g., "http://localhost:8080"
    
    // Data (cached from bridge)
    contacts    map[string]Contact      // JID -> Contact
    messages    map[string][]Message    // JID -> Messages
    activeChat  string                  // Current JID
    
    // UI Components
    sidebar   sidebar.Model
    chatPane  viewport.Model
    input     textinput.Model
    
    // State
    width, height      int
    authenticated      bool
    loading            bool
    lastSyncTime       time.Time
    err                error
}

type Contact struct {
    JID      string    // e.g., "1234567890@s.whatsapp.net" or "123456-789@g.us"
    Name     string
    IsGroup  bool
    Presence bool
    Icon     string    // "🟢" or "⚫"
}

type Message struct {
    ID        string
    From      string    // Sender JID or name
    Text      string
    Timestamp time.Time
    Delivered bool
    Read      bool
    IsOwn     bool      // true if user's message
}
```

### Data Lifecycle

**Contacts:**
1. Loaded once on startup via `/api/chats`
2. Cached in `Model.contacts`
3. Updated if user refreshes (Ctrl+R)
4. Presence updated periodically (if API provides)

**Messages:**
1. Loaded on-demand when contact selected
2. Cached in `Model.messages[chatJID]`
3. New messages received via polling or HTTP
4. Older messages loaded on pagination

---

## Concurrency Model

```
┌──────────────────────────────────────────────┐
│ WaTUI Process                                │
├──────────────────────────────────────────────┤
│                                              │
│ ┌──────────────────────────────────────────┐ │
│ │ Tea.Run(model) [MAIN LOOP]               │ │
│ │ ├─ Input Handler (blocking)              │ │
│ │ ├─ Update() [Synchronous]                │ │
│ │ ├─ Cmd execution [Async]                 │ │
│ │ └─ View() [Render]                       │ │
│ └──────────────────────────────────────────┘ │
│                                              │
│ ┌──────────────────────────────────────────┐ │
│ │ HTTP Client (via Cmd goroutine)          │ │
│ │ ├─ GET /api/chats                        │ │
│ │ ├─ GET /api/messages                     │ │
│ │ ├─ POST /api/send                        │ │
│ │ └─ GET /api/auth                         │ │
│ └──────────────────────────────────────────┘ │
│                                              │
└──────────────────────────────────────────────┘
         HTTP over localhost:8080
                    ↓
┌──────────────────────────────────────────────┐
│ WhatsApp Bridge Process (Separate)           │
│ • whatsmeow client                           │
│ • SQLite database                            │
│ • Event loop (WhatsMeow)                     │
│ • REST API handlers                          │
└──────────────────────────────────────────────┘
```

**Key Points:**
- Bubble Tea runs the main thread (UI event loop)
- HTTP requests run in Cmd goroutines (non-blocking)
- No direct interaction with WhatsMeow
- No buffered channels needed (HTTP handles queueing)

---

## The Elm Architecture (Updated for Bridge)

```
┌──────────────┐
│   Model      │  (State - cached data from bridge)
└──────┬───────┘
       │
       ↓
┌──────────────┐
│    View      │  (Render to string)
└──────────────┘
       
        ↑
        │
        ↓
┌──────────────┐
│    Update    │  (Message -> (Model, Cmd))
└──────────────┘
       ↑
       │
    Input + HTTP responses
```

### Flow with Bridge

1. **User Input** → Keyboard event
2. **Update()** → Process event
   - May return HTTP Cmd
3. **Cmd** → Execute HTTP call to bridge
4. **HTTP Response** → Converted to Message
5. **Update()** again → Process response
6. **View()** → Render current Model
7. **Display** → Terminal refreshes

### Message Types

```go
// User input messages
type sendMessageMsg struct {
    text string
}

// API response messages
type contactsLoadedMsg struct {
    contacts []Contact
}

type messagesLoadedMsg struct {
    chatJID  string
    messages []Message
}

type messageSentMsg struct {
    msgID string
    time  time.Time
}

// Status messages
type loadingMsg struct {
    isLoading bool
    status    string
}

type errorMsg struct {
    err error
}
```

---

## Key Components

### 1. BridgeClient
Located in `internal/whatsapp/bridge_client.go`

**Responsibilities:**
- Make HTTP requests to bridge
- Parse JSON responses
- Convert bridge format to WatUI types
- Handle network errors gracefully

**Key Methods:**
```go
func (bc *BridgeClient) GetContactsFromDatabase() ([]types.Contact, error)
func (bc *BridgeClient) GetMessagesFromDatabase(chatJID string, limit int) ([]types.Message, error)
func (bc *BridgeClient) SendMessage(recipient, text string) error
```

### 2. Model (UI State)
Located in `internal/ui/model.go`

**Responsibilities:**
- Maintain cached contact/message data
- Handle user interactions
- Coordinate with BridgeClient
- Render to terminal

**Key Methods:**
```go
func (m *Model) loadRealContacts() error
func (m *Model) selectContact(jid string) error
func (m *Model) sendMessage(text string) tea.Cmd
```

### 3. View Rendering
Located in `internal/ui/` (model.go, styles.go)

**Renders:**
- Sidebar with contact list
- Chat pane with message history
- Input area for composition
- Status bar with connection info

### 4. HTTP Communication
Uses standard `net/http` with:
- 10-second timeout per request
- JSON request/response encoding
- Error handling and retry logic
- No connection pooling (keep-alive handled by net/http)

---

## Bridge API Contract

### GET /api/chats

**Response:**
```json
{
  "success": true,
  "message": "Retrieved 5 chats",
  "chats": [
    {
      "jid": "120363420065236865@g.us",
      "name": "Team Group",
      "is_group": true,
      "last_msg": "2025-01-25 18:30",
      "unread": 0,
      "online": true
    }
  ]
}
```

### GET /api/messages?chat_jid={jid}&limit={n}

**Response:**
```json
{
  "success": true,
  "message": "Retrieved 25 messages",
  "messages": [
    {
      "id": "msg_xyz",
      "from": "919840046900",
      "text": "Hello there!",
      "is_from_me": false,
      "timestamp": 1737817800
    }
  ]
}
```

### POST /api/send

**Request:**
```json
{
  "recipient": "919840046900@s.whatsapp.net",
  "message": "Hi!"
}
```

**Response:**
```json
{
  "success": true,
  "message": "Message sent"
}
```

---

## Development Patterns

### Adding a New Feature

1. **Define API call** (if needed)
   - What bridge endpoint?
   - Request/response format?

2. **Define Message Type**
   ```go
   type myFeatureMsg struct {
       data string
   }
   ```

3. **Add Model Field**
   ```go
   type Model struct {
       featureData string
   }
   ```

4. **Implement Update Handler**
   ```go
   case myFeatureMsg:
       m.featureData = msg.data
       return m, nil
   ```

5. **Create Cmd for HTTP call**
   ```go
   func (m *Model) loadFeatureCmd() tea.Cmd {
       return func() tea.Msg {
           resp, err := http.Get(m.bridgeURL + "/api/feature")
           // Parse and return myFeatureMsg
       }
   }
   ```

6. **Update View**
   ```go
   view += renderFeature(m.featureData)
   ```

### Testing

```go
// Mock bridge response
func TestLoadContacts(t *testing.T) {
    // Create mock HTTP server
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        json.NewEncoder(w).Encode(ChatsResponse{
            Chats: []ChatInfo{...},
        })
    }))
    defer server.Close()
    
    // Test BridgeClient
    client := NewBridgeClient(server.URL)
    contacts, err := client.GetContactsFromDatabase()
    assert.NoError(t, err)
    assert.Len(t, contacts, expectedCount)
}
```

---

## Performance Considerations

### Memory
- Keep only recent messages in `Model.messages` (last 50-100)
- Archive older messages in bridge SQLite only
- Load on-demand via pagination

### CPU
- Debounce API calls (don't refresh too frequently)
- Use HTTP keep-alive (net/http handles automatically)
- Cache contact list until user refreshes

### Network
- 10-second timeout per API call
- Fall back to cached data if bridge unavailable
- Batch operations where possible

### Build Size
- Bridge runs separately (not linked into binary)
- WaTUI binary: ~25-30 MB
- Use `go build -ldflags="-s -w"` to reduce by ~50%

---

## Security

### Bridge Communication
- HTTP only on localhost (no encryption needed)
- No authentication required (local machine only)
- If exposing over network: add TLS + auth

### Data Storage
- Bridge stores messages in local SQLite
- WaTUI reads cached data only
- No credentials stored in WaTUI
- Session managed by bridge

### Build & Distribution
- No hardcoded API keys
- CGO-free for safer cross-compilation
- Code signing for macOS (future)

---

## Future Enhancements

### Short Term
- WebSocket support for real-time messages (instead of polling)
- Unread count tracking
- Presence status updates

### Medium Term
- Rich media support (images, documents)
- Message search
- Group management
- Emoji and reactions

### Long Term
- Multi-device sync
- Cloud backup integration
- Plugin system
- Custom themes

---

## Troubleshooting

### "Connection refused" error
```bash
# Ensure bridge is running
ps aux | grep whatsapp-bridge

# Check bridge is listening on 8080
curl http://localhost:8080/api/chats
```

### No contacts appearing
1. Is bridge authenticated? Scan QR code in bridge terminal
2. Check `/api/chats` returns data: `curl http://localhost:8080/api/chats`
3. Are you in "chat" mode or "login" mode?

### Network timeout
- Bridge may be slow
- Increase timeout in BridgeClient
- Check network connectivity

---

## File Structure

```
watui/
├── cmd/watui/
│   └── main.go
├── internal/
│   ├── whatsapp/
│   │   └── bridge_client.go  (HTTP bridge communication)
│   ├── ui/
│   │   ├── model.go          (state management)
│   │   ├── view.go           (rendering)
│   │   ├── styles.go         (styling)
│   │   └── components/       (sidebar, chat, input)
│   └── config/
│       └── config.go         (bridge URL config)
├── pkg/types/
│   └── types.go              (Contact, Message structs)
├── go.mod
└── .copilot/architecture.md  (this file)
```

---

## References

- [Bubble Tea Documentation](https://github.com/charmbracelet/bubbletea)
- [Lipgloss Styling Guide](https://github.com/charmbracelet/lipgloss)
- [WhatsApp Bridge](https://github.com/lharries/whatsapp-mcp/tree/main/whatsapp-bridge)
- [Go HTTP Client](https://golang.org/pkg/net/http/)

---

**Architecture:** Bridge Mode (REST API)  
**Last Updated:** 2026-01-25  
**Status:** Active Development
