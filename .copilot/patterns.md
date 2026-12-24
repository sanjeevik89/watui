# WaTUI Implementation Patterns & Examples

## Message Flow Examples

### Example 1: Sending a Message

```go
// In Update() when user presses Enter
case tea.KeyMsg:
    if msg.String() == "enter" {
        text := m.input.Value()
        
        // Step 1: Optimistically update UI
        newMsg := Message{
            ID:        uuid.New().String(),
            From:      m.client.Store.ID.String(),
            Text:      text,
            Timestamp: time.Now(),
            Delivered: false,
            Read:      true,
        }
        
        m.messages[m.activeChat] = append(m.messages[m.activeChat], newMsg)
        m.input.SetValue("")
        
        // Step 2: Return async send command
        return m, m.sendMessage(m.activeChat, text)
    }

// The send command
func (m Model) sendMessage(jid, text string) tea.Cmd {
    return func() tea.Msg {
        // Parse JID (can be user or group)
        recipient := types.JID{
            User:   jid[:strings.Index(jid, "@")],
            Server: jid[strings.Index(jid, "@")+1:],
        }
        
        // Send via WhatsMeow
        resp, err := m.client.SendMessage(
            context.Background(),
            recipient,
            &waProto.Message{
                Conversation: proto.String(text),
            },
        )
        
        if err != nil {
            return errorMsg{error: err, context: "send_message"}
        }
        
        return messageSentMsg{
            msgID: resp.ID,
            jid:   jid,
        }
    }
}

// Handle the response
case messageSentMsg:
    // Mark message as delivered in model
    if msgs, exists := m.messages[msg.jid]; exists {
        for i := range msgs {
            if msgs[i].ID == msg.msgID {
                msgs[i].Delivered = true
            }
        }
    }
    
    // Persist to DB
    go func() {
        m.store.MarkDelivered(msg.msgID)
    }()
    
    return m, nil
```

### Example 2: Receiving a Message

```go
// In WhatsMeow event handler (runs in background goroutine)
func (h *eventHandler) HandleNewMessage(evt *events.Message) {
    if evt.Message.Conversation == nil {
        return
    }
    
    msg := Message{
        ID:        evt.Info.ID,
        From:      evt.Info.Sender.String(),
        Text:      *evt.Message.Conversation,
        Timestamp: time.Unix(0, evt.Info.Timestamp.Nanoseconds()),
        Delivered: true,
        Read:      false,
    }
    
    // IMPORTANT: Send via channel, don't mutate model directly
    select {
    case h.eventChan <- waEventMsg{message: msg}:
    default:
        // Channel full, skip (or log warning)
        fmt.Println("Event channel buffer full")
    }
}

// In Bubble Tea Update()
case waEventMsg:
    m.messages[msg.message.From] = append(m.messages[msg.message.From], msg.message)
    
    // If message is from current chat, scroll to bottom
    if msg.message.From == m.activeChat {
        m.chatPane.GotoBottom()
    }
    
    // Persist to DB
    go func() {
        m.store.SaveMessage(msg.message)
    }()
    
    return m, nil
```

### Example 3: Handling Disconnection

```go
// WhatsMeow disconnection handler
func (h *eventHandler) HandleDisconnect(evt *events.Disconnected) {
    select {
    case h.eventChan <- connectionStatusMsg{
        connected: false,
        reason:    evt.Reason,
    }:
    default:
    }
}

// WhatsMeow reconnection handler
func (h *eventHandler) HandleConnected(evt *events.Connected) {
    select {
    case h.eventChan <- connectionStatusMsg{
        connected: true,
        reason:    "reconnected",
    }:
    default:
    }
}

// In Bubble Tea Update()
case connectionStatusMsg:
    m.connected = msg.connected
    
    if msg.connected {
        m.statusBar = lipgloss.NewStyle().
            Foreground(lipgloss.Color("2")).
            Render("🟢 Connected")
    } else {
        m.statusBar = lipgloss.NewStyle().
            Foreground(lipgloss.Color("1")).
            Render("🔴 Disconnected: " + msg.reason)
        
        // Auto-reconnect after 5 seconds
        return m, tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
            return reconnectMsg{}
        })
    }
    
    return m, nil

case reconnectMsg:
    if !m.connected {
        return m, m.reconnectCmd()
    }
    return m, nil

func (m Model) reconnectCmd() tea.Cmd {
    return func() tea.Msg {
        err := m.client.Connect()
        if err != nil {
            return errorMsg{error: err, context: "reconnect"}
        }
        return nil
    }
}
```

---

## UI Component Examples

### Example 1: Rendering the Chat Pane with Viewport

```go
func (m Model) renderChat() string {
    if m.activeChat == "" {
        return "Select a contact to start chatting"
    }
    
    messages := m.messages[m.activeChat]
    
    var content string
    for _, msg := range messages {
        // Determine alignment and color
        var style lipgloss.Style
        var prefix string
        
        if msg.From == m.client.Store.ID.String() {
            // Our message - right aligned
            style = lipgloss.NewStyle().
                Foreground(lipgloss.Color("6")).  // Cyan
                Align(lipgloss.Right)
            prefix = "→"
        } else {
            // Contact's message - left aligned
            style = lipgloss.NewStyle().
                Foreground(lipgloss.Color("7")).  // White
                Align(lipgloss.Left)
            prefix = "←"
        }
        
        // Add status indicator
        status := ""
        if msg.From == m.client.Store.ID.String() {
            if msg.Read {
                status = "✓✓"
            } else if msg.Delivered {
                status = "✓"
            }
        }
        
        // Format: [time] message [status]
        timestamp := msg.Timestamp.Format("15:04")
        line := fmt.Sprintf(
            "%s [%s] %s %s",
            prefix,
            timestamp,
            msg.Text,
            status,
        )
        
        content += style.Render(line) + "\n"
    }
    
    // Set content in viewport
    m.chatPane.SetContent(content)
    
    return m.chatPane.View()
}
```

### Example 2: Rendering the Sidebar with Contacts

```go
func (m Model) renderSidebar() string {
    var sidebar string
    
    // Header
    sidebar += lipgloss.NewStyle().
        Bold(true).
        Foreground(lipgloss.Color("6")).
        Render("Contacts") + "\n\n"
    
    // Contact list
    for _, contact := range m.getContactsSorted() {
        var line string
        
        if contact.JID == m.activeChat {
            // Highlight active contact
            line = lipgloss.NewStyle().
                Background(lipgloss.Color("4")).
                Foreground(lipgloss.Color("15")).
                Render("❯ " + contact.Name)
        } else {
            line = contact.Icon + " " + contact.Name
        }
        
        // Add unread count if any
        unreadCount := m.getUnreadCount(contact.JID)
        if unreadCount > 0 {
            badge := lipgloss.NewStyle().
                Background(lipgloss.Color("1")).
                Foreground(lipgloss.Color("15")).
                Render(fmt.Sprintf(" %d ", unreadCount))
            line = fmt.Sprintf("%-20s %s", line, badge)
        }
        
        sidebar += line + "\n"
    }
    
    return sidebar
}
```

### Example 3: Input Component with Character Limit

```go
func (m Model) renderInput() string {
    maxChars := 4096
    currentChars := len(m.input.Value())
    
    inputField := m.input.View()
    
    // Add character counter
    counter := fmt.Sprintf("%d/%d", currentChars, maxChars)
    counterStyle := lipgloss.NewStyle().
        Foreground(lipgloss.Color("8"))
    
    if currentChars > maxChars-100 {
        counterStyle = lipgloss.NewStyle().
            Foreground(lipgloss.Color("3"))  // Yellow warning
    }
    
    // Combine input and counter
    inputContainer := lipgloss.JoinHorizontal(
        lipgloss.Top,
        inputField,
        counterStyle.Render(counter),
    )
    
    return inputContainer
}
```

---

## State Management Examples

### Example 1: Pagination for Message History

```go
type Model struct {
    messages        map[string][]Message
    messagesLoaded  map[string]bool  // Track what's loaded
    loadingHistory  bool
}

func (m Model) loadMoreHistory(jid string, before time.Time) tea.Cmd {
    return func() tea.Msg {
        // Query DB for messages before timestamp
        oldMessages, err := m.store.GetMessagesBefore(jid, before, 50)
        if err != nil {
            return errorMsg{error: err, context: "load_history"}
        }
        
        return historyLoadedMsg{
            jid:      jid,
            messages: oldMessages,
        }
    }
}

case historyLoadedMsg:
    // Prepend to existing messages
    m.messages[msg.jid] = append(msg.messages, m.messages[msg.jid]...)
    m.loadingHistory = false
    return m, nil
```

### Example 2: Caching Contacts with Presence

```go
type Model struct {
    contacts map[string]Contact  // JID -> Contact
    presence map[string]bool      // JID -> IsOnline
}

func (m Model) syncPresence() tea.Cmd {
    return tea.Tick(30*time.Second, func(t time.Time) tea.Msg {
        // Get presence from WhatsMeow
        for jid := range m.contacts {
            status, err := m.client.GetStatus(jid)
            if err != nil {
                continue
            }
            m.presence[jid] = status.IsOnline
        }
        
        return presenceSyncedMsg{}
    })
}

case presenceSyncedMsg:
    // Re-render sidebar with updated presence
    return m, nil
```

### Example 3: Optimistic Update with Rollback

```go
func (m Model) sendMessageWithRollback(jid, text string) tea.Cmd {
    // Create temporary message
    tempMsg := Message{
        ID:        "temp_" + uuid.New().String(),
        From:      m.client.Store.ID.String(),
        Text:      text,
        Timestamp: time.Now(),
        Delivered: false,
    }
    
    // Optimistically add
    m.messages[jid] = append(m.messages[jid], tempMsg)
    
    return func() tea.Msg {
        resp, err := m.client.SendMessage(...)
        
        if err != nil {
            return messageSendFailedMsg{
                tempID: tempMsg.ID,
                jid:    jid,
                error:  err,
            }
        }
        
        return messageSentMsg{
            tempID: tempMsg.ID,
            realID: resp.ID,
            jid:    jid,
        }
    }
}

case messageSendFailedMsg:
    // Remove temp message
    if msgs, exists := m.messages[msg.jid]; exists {
        for i := range msgs {
            if msgs[i].ID == msg.tempID {
                m.messages[msg.jid] = append(msgs[:i], msgs[i+1:]...)
            }
        }
    }
    return m, tea.Printf("Failed to send: %v", msg.error)

case messageSentMsg:
    // Replace temp ID with real ID
    if msgs, exists := m.messages[msg.jid]; exists {
        for i := range msgs {
            if msgs[i].ID == msg.tempID {
                msgs[i].ID = msg.realID
                msgs[i].Delivered = true
            }
        }
    }
    return m, nil
```

---

## Database Pattern Examples

### Example 1: SQLite with Prepared Statements

```go
func (s *Store) SaveMessage(msg Message) error {
    stmt, err := s.db.Prepare(`
        INSERT INTO messages (id, jid, text, timestamp, delivered, read)
        VALUES (?, ?, ?, ?, ?, ?)
    `)
    if err != nil {
        return err
    }
    defer stmt.Close()
    
    _, err = stmt.Exec(
        msg.ID,
        msg.From,
        msg.Text,
        msg.Timestamp.Unix(),
        msg.Delivered,
        msg.Read,
    )
    return err
}

func (s *Store) GetMessages(jid string, limit int) ([]Message, error) {
    rows, err := s.db.Query(`
        SELECT id, jid, text, timestamp, delivered, read
        FROM messages
        WHERE jid = ?
        ORDER BY timestamp DESC
        LIMIT ?
    `, jid, limit)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    
    var messages []Message
    for rows.Next() {
        var msg Message
        var ts int64
        
        err := rows.Scan(
            &msg.ID,
            &msg.From,
            &msg.Text,
            &ts,
            &msg.Delivered,
            &msg.Read,
        )
        if err != nil {
            return nil, err
        }
        
        msg.Timestamp = time.Unix(ts, 0)
        messages = append(messages, msg)
    }
    
    return messages, rows.Err()
}
```

### Example 2: Database Transactions

```go
func (s *Store) BulkSaveMessages(messages []Message) error {
    tx, err := s.db.Begin()
    if err != nil {
        return err
    }
    defer tx.Rollback()
    
    stmt, err := tx.Prepare(`
        INSERT INTO messages (id, jid, text, timestamp, delivered)
        VALUES (?, ?, ?, ?, ?)
    `)
    if err != nil {
        return err
    }
    defer stmt.Close()
    
    for _, msg := range messages {
        _, err := stmt.Exec(msg.ID, msg.From, msg.Text, msg.Timestamp.Unix(), msg.Delivered)
        if err != nil {
            return err
        }
    }
    
    return tx.Commit().Error
}
```

### Example 3: Database Migrations

```go
func (s *Store) Migrate() error {
    migrations := []string{
        `CREATE TABLE IF NOT EXISTS messages (
            id TEXT PRIMARY KEY,
            jid TEXT NOT NULL,
            text TEXT NOT NULL,
            timestamp INTEGER NOT NULL,
            delivered BOOLEAN DEFAULT 0,
            read BOOLEAN DEFAULT 0
        )`,
        `CREATE INDEX IF NOT EXISTS idx_messages_jid ON messages(jid)`,
        `CREATE TABLE IF NOT EXISTS contacts (
            jid TEXT PRIMARY KEY,
            name TEXT NOT NULL,
            is_group BOOLEAN DEFAULT 0,
            last_seen INTEGER
        )`,
    }
    
    for _, migration := range migrations {
        if _, err := s.db.Exec(migration); err != nil {
            return err
        }
    }
    
    return nil
}
```

---

## Common Patterns Summary

| Pattern | Purpose | Example |
|---------|---------|---------|
| Event Channel | Bridge async work to UI | `eventChan <- waEventMsg` |
| Optimistic Update | Fast UI feedback | Add message before send completes |
| Cmd Pattern | Async operations | `func() tea.Msg { ... }` |
| Message Type | Structured events | `type customMsg struct { ... }` |
| Viewport | Scrollable content | `m.chatPane.View()` |
| TextInput | User composition | `m.input.Value()` |
| Lipgloss | Styling | `lipgloss.NewStyle().Foreground(...)` |
| SQLite Prepared | Safe queries | `.Prepare() then .Query()` |
| Buffered Channel | Handle bursts | `make(chan T, 100)` |
| Graceful Degradation | Handle full buffer | `select { case chan <- v: default: }` |

