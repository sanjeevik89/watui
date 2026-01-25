# WaTUI Architecture Documentation

## Project Overview

**WaTUI** is a high-fidelity, cross-platform Terminal User Interface (TUI) for WhatsApp, optimized for performance and keyboard-centric navigation with Vim bindings.

**Status:** Active Development  
**Language:** Go 1.21+  
**Last Updated:** 2026-01-24

---

## Tech Stack

| Component | Technology | Rationale |
|-----------|-----------|-----------|
| TUI Framework | Bubble Tea (The Elm Architecture) | Declarative, efficient, pure Go |
| Styling | Lipgloss | Composable styling for TUI |
| WhatsApp Protocol | WhatsMeow | Pure Go WhatsApp client library |
| Database | modernc.org/sqlite | Pure Go, CGO-free, cross-compilable |
| QR Generation | go-qrcode | Simple QR code generation |

---

## Architecture Principles

### 1. The Async Bridge Pattern

The application operates two concurrent loops that must never directly interfere:

#### UI Loop (Main Thread)
- **Owner:** Bubble Tea
- **Role:** Handles user input, renders UI, manages view state
- **Update Frequency:** 16ms (60 FPS target)

#### Network Loop (Background Goroutine)
- **Owner:** WhatsMeow
- **Role:** Manages WhatsApp connection, processes incoming messages
- **Update Frequency:** Event-driven (as messages arrive)

#### Communication Channel

```go
// In main/init
eventChan := make(chan waEventMsg, 100)

// In WhatsMeow handler
func handleNewMessage(evt *events.Message) {
    msg := newMsgMsg{
        from: evt.Info.Sender,
        text: evt.Message.Conversation,
        time: evt.Info.Timestamp,
    }
    select {
    case eventChan <- msg:
    default:
        // Buffer full, drop event (graceful degradation)
    }
}

// In Bubble Tea Update()
case waEventMsg:
    // Only HERE do we update the model
    m.messages[msg.from] = append(m.messages[msg.from], msg)
    return m, nil
```

**Critical Rule:** NEVER update the UI model directly from a WhatsMeow callback. Always use the event channel.

---

### 2. CGO Constraints

**Requirement:** `CGO_ENABLED=0` MUST be maintained for all builds.

#### Why?
- Enables easy cross-compilation (Linux ARM64, macOS, Windows)
- Simplifies distribution (no C compiler or system libs required)
- Improves security (no C dependency vulnerabilities)

#### Implications
- ✅ **Use:** `modernc.org/sqlite` (Pure Go)
- ❌ **Never:** `mattn/go-sqlite3` (requires CGO)
- ✅ **Use:** `github.com/go-echarts/go-echarts` (Pure Go)
- ❌ **Never:** C-binding libraries

#### Build Command
```bash
CGO_ENABLED=0 go build -o watui ./cmd/watui
```

---

### 3. UI Layout Architecture

```
┌─────────────────────────────────────────────────┐
│ Status Bar (Connection, Unread Count)           │
├──────────────┬──────────────────────────────────┤
│              │                                  │
│   Sidebar    │        Chat Pane                 │
│   30% Fixed  │        (Viewport)                │
│   or Left    │        70% Dynamic               │
│              │        (Scrollable)              │
│  • Contact   │  [Conversation History]          │
│    List      │  • Messages with timestamps      │
│  • Presence  │  • Status indicators             │
│    Indicator │                                  │
├──────────────┴──────────────────────────────────┤
│ Input Area (TextInput + Send Button)            │
└─────────────────────────────────────────────────┘
```

#### Components

**Sidebar**
- Fixed width (30 chars or configurable)
- Scrollable contact list
- Current selection highlighted
- Presence dots (🟢 online, ⚫ offline)
- Unread count badges

**Chat Pane**
- Uses `viewport.Model` for scrolling
- Displays message history
- Shows timestamps and delivery status
- Supports rich formatting (italics, bold via Lipgloss)

**Input Area**
- `textinput.Model` for message composition
- Send button or keyboard shortcut (Ctrl+Enter)
- Character counter (optional)
- Typing indicator feedback

---

## State Management

### Model Structure

```go
type Model struct {
    // Connection
    client   *whatsmeow.Client
    store    *store.SQLiteStore
    connected bool
    
    // Data
    contacts    map[string]Contact      // JID -> Contact
    messages    map[string][]Message    // JID -> Messages
    activeChat  string                  // Current JID
    
    // UI Components
    sidebar   sidebar.Model
    chatPane  viewport.Model
    input     textinput.Model
    
    // State
    width, height int
    err           error
}

type Message struct {
    ID          string
    From        string    // JID
    Text        string
    Timestamp   time.Time
    Delivered   bool
    Read        bool
    MediaURL    string    // For future media support
}

type Contact struct {
    JID      string    // e.g., "1234567890@s.whatsapp.net" or "123456-789@g.us"
    Name     string
    IsGroup  bool
    Presence bool
    Icon     string    // "🟢" or "⚫"
}
```

### Optimistic Updates

When sending a message:

```go
case "enter":  // User presses Enter
    text := m.input.Value()
    
    // 1. Optimistically add to local model
    msg := Message{
        ID:        generateID(),
        From:      m.client.Store.ID.String(),
        Text:      text,
        Timestamp: time.Now(),
        Delivered: false,  // Not delivered yet
        Read:      true,   // User's message
    }
    m.messages[m.activeChat] = append(m.messages[m.activeChat], msg)
    
    // 2. Clear input
    m.input.SetValue("")
    
    // 3. Return async command to send
    return m, sendMessageCmd(m.client, m.activeChat, text)

// sendMessageCmd sends the message asynchronously
func sendMessageCmd(client *whatsmeow.Client, to, text string) tea.Cmd {
    return func() tea.Msg {
        resp, err := client.SendMessage(context.Background(), types.JID{...}, &waProto.Message{
            Conversation: proto.String(text),
        })
        if err != nil {
            return errorMsg{err}
        }
        return messageSentMsg{
            msgID: resp,
            jid:   to,
        }
    }
}
```

### Persistence

**Active State:** Kept in `Model` struct for fast UI rendering.

**Persistent State:** SQLite for recovery and offline support.

```go
// On startup
func (m *Model) loadState() error {
    chats, err := m.store.GetChatHistory(m.activeChat, 50)
    m.messages[m.activeChat] = chats
    return err
}

// On message received
func (m *Model) saveMessage(msg Message) error {
    return m.store.SaveMessage(msg)
}
```

---

## The Elm Architecture

WaTUI follows **The Elm Architecture** via Bubble Tea:

```
┌──────────────┐
│   Model      │  (State)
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
    Input
```

### Flow

1. **User Input** → Keyboard event
2. **Update()** → Process event, return new Model + Cmd
3. **Cmd** → Execute side effects (network, DB, etc.)
4. **Msg** → Result of Cmd
5. **Update()** again → Process result
6. **View()** → Render current Model to string
7. **Display** → Terminal refreshes

### Message Types

```go
type waEventMsg struct {
    from      string
    text      string
    timestamp time.Time
}

type messageSentMsg struct {
    msgID string
    jid   string
}

type errorMsg struct {
    err error
}

type connectionStatusMsg struct {
    connected bool
    reason    string
}
```

---

## Key Components

### 1. Contact Manager
- Fetches contacts from WhatsMeow
- Caches in SQLite
- Updates presence status
- Filters by JID type (user `@s.whatsapp.net` vs group `@g.us`)

### 2. Message Handler
- Receives from WhatsMeow event handler
- Sends to event channel
- Processed in Bubble Tea Update()
- Persisted to SQLite

### 3. UI Renderer
- Uses Lipgloss for styling
- Viewport for scrolling
- TextInput for message composition
- Responsive to terminal resize

### 4. Database Layer
- SQLite with migrations
- Stores: Contacts, Messages, Session
- Supports full-text search (future)
- Periodic cleanup (old messages)

---

## Concurrency Model

```
┌─────────────────────────────────────────┐
│ main()                                  │
├─────────────────────────────────────────┤
│                                         │
│ ┌─────────────────────────────────────┐ │
│ │ Tea.Run(model) [MAIN LOOP]          │ │
│ │ ├─ Input Handler                    │ │
│ │ ├─ Update() [Synchronous]           │ │
│ │ └─ View() [Render]                  │ │
│ └─────────────────────────────────────┘ │
│                                         │
│ ┌─────────────────────────────────────┐ │
│ │ WhatsMeow.Connect() [BG GOROUTINE]  │ │
│ │ ├─ Event Loop                       │ │
│ │ ├─ Message Handler → eventChan      │ │
│ │ └─ Connection Manager               │ │
│ └─────────────────────────────────────┘ │
│                                         │
│ eventChan (buffered, 100 items)        │
│ ↑                                       │
│ └─ WhatsMeow callbacks                 │
│                                         │
└─────────────────────────────────────────┘
```

**Key Points:**
- Bubble Tea runs the main thread (blocking)
- WhatsMeow runs in a background goroutine
- Communication via buffered channel
- No direct model mutations from background goroutine

---

## Development Patterns

### Adding a New Feature

1. **Define Message Type**
   ```go
   type myFeatureMsg struct {
       data string
   }
   ```

2. **Add Model Field**
   ```go
   type Model struct {
       featureState string
   }
   ```

3. **Implement Update Handler**
   ```go
   case myFeatureMsg:
       m.featureState = msg.data
       return m, nil
   ```

4. **Update View**
   ```go
   view += renderFeature(m.featureState)
   ```

5. **Create Cmd if Async**
   ```go
   func featureCmd() tea.Cmd {
       return func() tea.Msg {
           // Async work
           return myFeatureMsg{...}
       }
   }
   ```

### Testing Components

```go
// Unit test Update logic
func TestUpdate(t *testing.T) {
    m := Model{...}
    newM, _ := m.Update(myMsg{})
    assert.Equal(t, expectedState, newM.state)
}

// Test View rendering
func TestView(t *testing.T) {
    m := Model{width: 80, height: 24}
    view := m.View()
    assert.Contains(t, view, "expected text")
}
```

---

## Performance Considerations

### Memory
- Keep only recent messages in `Model.messages` (e.g., last 100)
- Archive older messages to SQLite only
- Paginate history loading on demand

### CPU
- Debounce presence updates (every 30 seconds)
- Batch message renders (don't re-render every keystroke)
- Use viewport for efficient scrolling

### Network
- Implement message queue for offline mode
- Batch message sends if possible
- Timeout after 10 seconds with retry

### Build Size
- Use `go build -ldflags="-s -w"` to strip symbols (~50% smaller)
- Consider `upx` compression for final binary (optional)

---

## Security

### WhatsMeow Integration
- QR code only valid for 60 seconds
- Session stored in SQLite (encrypted via file permissions)
- Device pairing required (prevents MITM)

### Message Data
- Stored in SQLite (not encrypted at rest in current MVP)
- Cleared on logout
- No credentials in memory longer than needed

### Build & Distribution
- No hardcoded API keys or secrets
- Code signing for macOS (future)
- Checksums published for verification

---

## Future Enhancements

### Phase 2
- [ ] Group chat support (parse `@g.us` JIDs)
- [ ] Rich media (images, documents, audio)
- [ ] Message search
- [ ] Emoji and reactions

### Phase 3
- [ ] Desktop notifications
- [ ] Custom themes and color schemes
- [ ] Plugin system for extensions
- [ ] Cloud sync (multi-device)

### Phase 4
- [ ] Voice/video call UI (status only, not implementation)
- [ ] Broadcast lists
- [ ] Message encryption at rest
- [ ] Performance profiling dashboard

---

## Troubleshooting Guide

### Common Issues

#### "CGO_ENABLED=0 not set"
```bash
# Fix
CGO_ENABLED=0 go build ./cmd/watui
```

#### "Connection drops after 5 minutes"
- WhatsMeow may need session refresh
- Implement `events.Disconnected` handler with reconnect logic
- Check network stability

#### "UI freezes when loading history"
- Paginate message loading instead of fetching all at once
- Load in background goroutine, send via eventChan
- Show "Loading..." indicator

#### "SQLite file locked"
- Ensure only one instance of WaTUI runs
- Check file permissions in `~/.watui/`
- Delete `.watui/session.db` and re-login if corrupted

---

## File Structure

```
watui/
├── cmd/
│   └── watui/
│       └── main.go
├── internal/
│   ├── tui/
│   │   ├── model.go
│   │   ├── update.go
│   │   └── view.go
│   ├── whatsapp/
│   │   ├── client.go
│   │   ├── events.go
│   │   └── message.go
│   ├── db/
│   │   ├── store.go
│   │   ├── contact.go
│   │   ├── message.go
│   │   └── migrations.go
│   └── ui/
│       ├── components/
│       │   ├── sidebar.go
│       │   ├── chat.go
│       │   └── input.go
│       └── styles.go
├── go.mod
├── go.sum
├── Makefile
└── .copilot/
    ├── architecture.md (this file)
    ├── patterns.md
    └── prompts.md
```

---

## References

- [Bubble Tea Documentation](https://github.com/charmbracelet/bubbletea)
- [Lipgloss Styling Guide](https://github.com/charmbracelet/lipgloss)
- [WhatsMeow Library](https://github.com/tulir/whatsmeow)
- [Go Concurrency Patterns](https://go.dev/blog/pipelines)

---

**Maintained by:** Development Team  
**Last Review:** 2026-01-24  
**Status:** Active
