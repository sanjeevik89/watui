# WaTUI Copilot Prompts

A collection of targeted prompts to guide development of specific WaTUI features.

---

## Core Architecture Prompts

### Async Bridge Pattern

**Prompt 1: Setting up the Event Channel**
```
"I'm setting up the async bridge for WhatsMeow. 
Create a buffered channel type waEventMsg that can contain:
- New message events
- Connection status changes  
- Presence updates

Ensure the eventChan has a buffer of 100.
Show how to safely send to this channel from WhatsMeow callbacks without blocking."
```

**Prompt 2: Connecting WhatsMeow Handlers**
```
"Reference .copilot/architecture.md. I have a WhatsMeow event handler.
Show me how to:
1. Extract a new message event from WhatsMeow
2. Convert it to waEventMsg
3. Send it via the eventChan safely with a default clause if buffer is full
4. Ensure NO direct model mutations occur in the handler."
```

**Prompt 3: Processing Events in Bubble Tea**
```
"How do I modify the Update() function to:
1. Listen for waEventMsg on the event channel via tea.Cmd
2. Update m.messages with the received message
3. Persist to SQLite in the background
4. Auto-scroll the chat viewport to the new message
Reference .copilot/patterns.md Example 2."
```

---

## UI Development Prompts

### Chat Pane & Viewport

**Prompt 4: Rendering Messages with Styling**
```
"Reference .copilot/patterns.md Example 1.
I need to render a chat history in the chat pane using viewport.Model:
- Left-aligned messages from contacts in white
- Right-aligned messages from the user in cyan
- Each message should show timestamp [HH:MM] and delivery status (✓ or ✓✓)
- Implement with lipgloss for colors and alignment."
```

**Prompt 5: Scrolling the Viewport**
```
"The chat viewport currently doesn't scroll. Implement:
1. PgUp key binding to scroll up
2. PgDn key binding to scroll down
3. Home key to go to top
4. End key to jump to bottom
5. Auto-scroll to bottom when new message arrives"
```

**Prompt 6: Message Wrapping in Viewport**
```
"When the terminal is narrow (e.g., 80 columns), long messages overflow the chat pane.
Implement word wrapping so messages wrap at the viewport width.
Use lipgloss width constraints to achieve this."
```

### Sidebar & Contact List

**Prompt 7: Interactive Sidebar Navigation**
```
"Reference .copilot/patterns.md Example 2.
Create a sidebar component that:
1. Lists all contacts sorted by last message time
2. Highlights the current active contact with background color
3. Shows presence indicator (🟢 for online, ⚫ for offline)
4. Displays unread message count as a badge
5. Arrow Up/Down keys to navigate, Enter to select"
```

**Prompt 8: Filtering and Searching Contacts**
```
"The user wants to find a contact quickly.
Implement:
1. Ctrl+F to enter search mode
2. Type to filter contacts by name
3. Arrow keys to navigate filtered results
4. Escape to cancel search
5. Highlight matching text in yellow"
```

### Input Component

**Prompt 9: Message Input with Validation**
```
"Reference .copilot/patterns.md Example 3.
Create an input area that:
1. Shows a character counter (current/4096)
2. Prevents typing beyond 4096 characters
3. Shows yellow warning when > 3900 characters
4. Submit with Ctrl+Enter or custom button
5. Clear input after sending"
```

**Prompt 10: Multiline Input Support**
```
"Currently, the input only supports single-line messages.
Implement multiline support:
1. Shift+Enter to add a newline
2. Display line count in the counter
3. Scroll input area if it exceeds 5 lines
4. Still submit with Ctrl+Enter"
```

---

## Message Handling Prompts

### Sending Messages

**Prompt 11: Optimistic Update on Send**
```
"Reference .copilot/patterns.md Example 3 (messageSendFailedMsg).
When the user sends a message:
1. Immediately append to m.messages with Delivered=false
2. Clear the input field
3. Trigger async send command
4. On success, mark Delivered=true and save to DB
5. On failure, remove from UI and show error toast
6. Use temporary ID until confirmed by server"
```

**Prompt 12: Handling Send Failures**
```
"A message send fails due to network error. Implement:
1. Show error toast at top of screen in red
2. Keep message in input or as 'unsent' in chat
3. Add 'Retry' button or auto-retry after 5 seconds
4. Update status to 'Failed' in UI
5. Persist to local DB for offline queue"
```

### Receiving Messages

**Prompt 13: Real-time Message Reception**
```
"When a new message arrives via WhatsMeow:
1. It comes through eventChan as waEventMsg
2. Extract from contact JID
3. Add to m.messages[jid]
4. If jid == m.activeChat, auto-scroll to bottom
5. If jid != m.activeChat, increment unread count
6. Persist to SQLite in background goroutine
7. Maybe show a desktop notification"
```

**Prompt 14: Handling Message Updates (Read Receipts)**
```
"WhatsMeow sends a MessageAck event when recipient reads my message.
Implement:
1. Parse the MessageAck event
2. Find the message in m.messages by ID
3. Update Read=true
4. Update UI to show ✓✓ instead of ✓
5. Persist change to DB"
```

---

## Persistence Prompts

### Database Layer

**Prompt 15: Setting Up SQLite**
```
"Reference .copilot/patterns.md Example 3 (Database Migrations).
Create the SQLite schema with:
1. messages table (id, jid, text, timestamp, delivered, read)
2. contacts table (jid, name, is_group, last_seen)
3. Indices on jid for fast queries
4. Use modernc.org/sqlite, NOT mattn/go-sqlite3
5. Initialize in ~/.watui/session.db"
```

**Prompt 16: Bulk Loading Message History**
```
"When user opens a chat, load the last 50 messages:
1. Query DB: SELECT ... WHERE jid=? ORDER BY timestamp DESC LIMIT 50
2. Return in reverse order (oldest first) for display
3. Show 'Loading...' while query runs
4. If > 50, show '↑ Load more' at top
5. Implement pagination to load older messages on demand"
```

**Prompt 17: Efficient Contact Caching**
```
"Contacts are expensive to fetch from WhatsMeow.
Implement:
1. Load contacts from DB on startup
2. Sync presence every 30 seconds from WhatsMeow
3. Update DB when contact info changes
4. Keep in-memory cache in m.contacts
5. Use TTL to expire stale presence data"
```

---

## Connection Management Prompts

### Authentication & Login

**Prompt 18: QR Code Login Flow**
```
"Implement WhatsApp login:
1. Check if session exists in ~/.watui/session.db
2. If not, generate QR code using go-qrcode
3. Display QR in terminal with border
4. Wait for user to scan with phone camera
5. WhatsMeow auto-connects after scan
6. Save session to DB
7. Move to main chat view"
```

**Prompt 19: Session Persistence**
```
"After login, persist the WhatsMeow session:
1. Extract session keys from m.client.Store
2. Serialize to JSON
3. Encrypt using a derived key (passphrase optional)
4. Store in ~/.watui/session.db
5. On startup, restore and reconnect automatically"
```

### Connection Handling

**Prompt 20: Disconnection Recovery**
```
"Reference .copilot/architecture.md Example 3.
When WhatsMeow disconnects:
1. Send connectionStatusMsg{connected: false, reason: ...}
2. Show red 'Reconnecting...' banner
3. Disable send button
4. Auto-reconnect after 5 seconds
5. Update banner to 'Connected' when back online
6. Resync any pending messages"
```

**Prompt 21: Network Error Handling**
```
"Implement robust error handling:
1. Network timeout: Show 'No response from server' and retry
2. Rate limit (429): Wait 60s before retrying
3. Invalid credentials: Force re-login
4. Connection refused: Suggest check network
5. All errors should appear as toast, not crash app"
```

---

## Feature Development Prompts

### Media Support

**Prompt 22: Detecting and Displaying Images**
```
"Reference .copilot/architecture.md.
WhatsMeow message contains image metadata in msg.Message.ImageMessage.
Implement:
1. Check if msg.Message.ImageMessage != nil
2. Display '[IMAGE]' placeholder in chat in different color (yellow)
3. Store image URL for future download
4. Show '↓ Download' option on hover (future: click to download)"
```

**Prompt 23: Document and Audio Messages**
```
"Handle document and audio messages:
1. Detect msg.Message.DocumentMessage and msg.Message.AudioMessage
2. Display '[DOCUMENT: filename]' or '[VOICE MESSAGE]' 
3. Color differently (blue for docs, purple for audio)
4. Include file size if available
5. Support future download with key binding"
```

### Group Chats

**Prompt 24: Distinguishing Groups from Direct Messages**
```
"WhatsMeow group JIDs end in '@g.us', user JIDs end in '@s.whatsapp.net'.
Implement:
1. Parse Contact.JID to detect if group
2. Display group name in header with 👥 icon
3. In sidebar, show group differently (maybe cyan color)
4. When clicking group, fetch and display member list
5. Show member count (e.g., '👥 12 members')"
```

**Prompt 25: Group Member Display**
```
"When viewing a group chat, show participants:
1. In the header, display '👥 Group Name (12 members)'
2. Implement panel showing member list
3. Toggle with 'g' key to hide/show members
4. In messages, prefix sender name for clarity:
   'John: Hello' vs 'You: Hello'"
```

---

## UX & Polish Prompts

### Status Bar

**Prompt 26: Implementing Connection Status Bar**
```
"At the top of the screen, show:
1. Connection status: '🟢 Connected' (green) or '🔴 Disconnected' (red)
2. Unread message count: '📬 5 unread'
3. Current time (updates every second)
4. Right-aligned with separator line
5. Update when connection changes"
```

**Prompt 27: Adding a Help Panel**
```
"Pressing '?' shows a help overlay:
1. Display keyboard shortcuts (arrow keys, Ctrl+C, etc.)
2. Semi-transparent background
3. Centered modal
4. Press '?' or Escape to close
5. Show 5-10 most important shortcuts"
```

### Keyboard Shortcuts

**Prompt 28: Vim-style Keybindings**
```
"Implement Vim navigation:
1. j/k to navigate contacts up/down (instead of arrow keys)
2. h/l to switch between sidebar and chat pane
3. g to jump to top, G to jump to bottom of chat
4. / to search
5. :q to quit
6. Support both Vim and arrow key navigation"
```

**Prompt 29: Custom Keybinding System**
```
"Create a keybinding config system:
1. Load from ~/.watui/config.toml
2. Allow user to override defaults
3. Parse Ctrl+X, Alt+X, Shift+X combinations
4. Validate bindings don't conflict
5. Apply at startup"
```

### Notifications

**Prompt 30: Toast Notifications**
```
"Implement toast notifications for:
1. Message sent successfully
2. Message failed
3. Contact online/offline
4. New message from background (if not in chat)
5. Position: bottom-right or top-right
6. Auto-dismiss after 3 seconds
7. Color-code by importance (green/yellow/red)"
```

---

## Testing Prompts

### Unit Testing

**Prompt 31: Testing Update Logic**
```
"Write unit tests for Update():
1. Test sending a message (optimistic update)
2. Test receiving a message via eventChan
3. Test handling connection status changes
4. Test keyboard input handling
5. Verify model state is correct after each action
6. Use testify/assert for comparisons"
```

**Prompt 32: Testing Database Layer**
```
"Write tests for SQL queries:
1. SaveMessage inserts correctly
2. GetMessages returns in correct order
3. BulkSaveMessages uses transactions
4. Indices are created
5. Use in-memory SQLite for fast tests
6. Clean up after each test"
```

### Integration Testing

**Prompt 33: Mocking WhatsMeow**
```
"Create mock WhatsMeow client for testing:
1. Mock client.SendMessage to return fake message ID
2. Mock client.Connect to simulate connection
3. Mock event handlers to inject test messages
4. Verify app correctly processes mocked events
5. Use interfaces for dependency injection"
```

---

## Performance Prompts

### Optimization

**Prompt 34: Message History Pagination**
```
"Loading 10,000 messages causes slowdown.
Implement:
1. Only keep last 100 messages in m.messages
2. Load older messages from DB on demand
3. Show '↑ Load more' button at top
4. Paginate in chunks of 50
5. Measure and log load times"
```

**Prompt 35: Presence Update Batching**
```
"Querying presence for 500 contacts every 30s is slow.
Implement:
1. Batch requests: fetch 10 at a time
2. Use goroutines with WaitGroup
3. Cache results locally for 5 minutes
4. Only update changed statuses
5. Debounce UI updates to 1/sec"
```

---

## Summary Reference

| Area | Count | Topics |
|------|-------|--------|
| Architecture | 3 | Event channel, Handlers, Update logic |
| UI Development | 6 | Viewport, Sidebar, Input, Styling |
| Messaging | 4 | Send, Receive, Failures, Receipts |
| Persistence | 3 | SQLite, History, Contacts |
| Connection | 2 | Auth, Recovery |
| Features | 4 | Media, Groups |
| UX & Polish | 4 | Status, Help, Shortcuts, Toasts |
| Testing | 3 | Units, Database, Mocking |
| Performance | 2 | Pagination, Batching |

---

**How to Use:**
1. Copy any prompt
2. Paste to Copilot chat
3. Add context from `.copilot/architecture.md` or `.copilot/patterns.md` as needed
4. Adjust prompt to your current implementation

**Last Updated:** 2026-01-24
