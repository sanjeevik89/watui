# Development Guide

## Project Structure

```
watui/
├── cmd/watui/              # Main application entry point
│   ├── main.go            # Application bootstrap
│   └── version.go         # Version information
├── internal/              
│   ├── config/            # Configuration management
│   ├── db/                # SQLite database layer
│   │   └── store.go       # Data persistence
│   ├── ui/                # Terminal UI components
│   │   ├── model.go       # Main TUI model (Elm architecture)
│   │   └── styles.go      # Lipgloss styling
│   └── whatsapp/          # WhatsApp client integration
│       └── client.go      # WhatsMeow wrapper
├── pkg/types/             # Shared data types
│   └── types.go           # Core data structures
├── .copilot/              # Architecture documentation
├── docs/                  # User documentation
├── Makefile              # Build targets
└── go.mod                # Dependencies
```

## Architecture Overview

### The Elm Architecture

WaTUI follows Bubble Tea's Elm Architecture:

1. **Model**: State container (contacts, messages, UI state)
2. **Update()**: Pure function that transforms state based on messages
3. **View()**: Pure function that renders state to terminal
4. **Cmd**: Asynchronous operations (network requests, timers)
5. **Msg**: Event messages (user input, network events)

```go
type Model struct {
    // State...
}

func (m Model) Init() tea.Cmd {
    // Initialize with commands
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    // Transform state based on message
}

func (m Model) View() string {
    // Render current state
}
```

### Key Patterns

#### Pattern 1: Async Bridge

Separate UI and network operations:

```go
// Network operation
case tea.KeyMsg:
    return m, m.sendMessage(text)

func (m Model) sendMessage(text string) tea.Cmd {
    return func() tea.Msg {
        // Long operation
        err := m.client.Send(text)
        if err != nil {
            return errorMsg{err}
        }
        return messageSentMsg{}
    }
}

// Update handles result
case messageSentMsg:
    // Update state
```

#### Pattern 2: Event Channels

For background operations (WhatsApp):

```go
// In background goroutine
select {
case eventChan <- waEventMsg{message: msg}:
default:
    // Channel full
}

// In Bubble Tea
case waEventMsg:
    m.messages[msg.message.From] = append(...)
    return m, nil
```

#### Pattern 3: Optimistic Updates

Update UI before network confirmation:

```go
// Immediately show message
m.messages[activeChat] = append(m.messages[activeChat], msg)

// Then send to server (fire and forget)
return m, m.sendMessage(text)
```

## Building and Running

### Development Build

```bash
make build          # Build for current platform
make run            # Build and run
make clean          # Remove binaries
```

### Cross-Compilation

```bash
make build-linux    # Linux (AMD64, ARM64)
make build-darwin   # macOS (Intel, Apple Silicon)
make build-windows  # Windows (AMD64)
make build-all      # All platforms
```

### Important: CGO_ENABLED=0

Always build with `CGO_ENABLED=0` to ensure:
- Pure Go compilation
- Easy cross-compilation
- No C dependencies

## Testing

```bash
# Run all tests
go test ./...

# Run with coverage
go test -cover ./...

# Run specific package
go test ./internal/db
```

## Code Style

- Follow Go conventions (`gofmt`, `go vet`)
- Use meaningful variable names
- Comment exported functions
- Keep functions small and focused
- Use interfaces for dependency injection

## Adding Features

### 1. Define New Message Type

```go
// In internal/ui/model.go
type featureMsg struct {
    data string
}
```

### 2. Create Update Handler

```go
case featureMsg:
    // Update model
    m.field = msg.data
    return m, nil
```

### 3. Add to View (if UI needed)

```go
func (m Model) renderFeature() string {
    return lipgloss.NewStyle().Render(m.field)
}
```

### 4. Add Keyboard Binding (if needed)

```go
case tea.KeyMsg:
    switch msg.String() {
    case "ctrl+f":
        return m, m.featureCmd()
    }
```

## Common Tasks

### Adding a Database Table

1. Update schema in `internal/db/store.go`
2. Add query methods
3. Use in appropriate model handlers

```go
func (s *Store) initSchema() error {
    schema := `CREATE TABLE IF NOT EXISTS new_table (...)`
    _, err := s.db.Exec(schema)
    return err
}
```

### Adding Vim Keybindings

```go
func (m Model) handleKeyPress(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
    switch msg.String() {
    case "j":
        // Down
    case "k":
        // Up
    case "g":
        // Go to start
    case "G":
        // Go to end
    }
}
```

### Adding Message Types

1. Define struct
2. Add case in Update()
3. Return from Cmd or receive from channel

## Dependencies

- **charmbracelet/bubbletea**: TUI framework
- **charmbracelet/bubbles**: UI components
- **charmbracelet/lipgloss**: Terminal styling
- **go.mau.fi/whatsmeow**: WhatsApp client
- **modernc.org/sqlite**: Pure Go SQLite

Never use `mattn/go-sqlite3` - it requires CGO.

## Debugging

### Enable Logging

```go
import "go.mau.fi/whatsmeow/util/log"

// In NewClient
dbLog := log.ExampleLogger
storeLog := log.ExampleLogger
clientLog := log.ExampleLogger
```

### Print Debug Info

```go
// Only in development
// fmt.Fprintf(os.Stderr, "Debug: %v\n", value)
```

### Use Terminal Inspection

```bash
# Check terminal capabilities
echo $TERM
echo $TERM_PROGRAM

# Test colors
for i in {0..255}; do printf "\033[48;5;${i}m \033[0m"; done
```

## Performance Considerations

1. **Viewport**: Don't render entire chat history, use viewport
2. **Database**: Index frequently queried columns
3. **Goroutines**: Use channels for communication, avoid locks
4. **Memory**: Limit buffered channels to prevent memory bloat

## Git Workflow

```bash
# Create feature branch
git checkout -b feature/xyz

# Make changes, test, commit
git commit -m "Add feature XYZ"

# Push and create PR
git push origin feature/xyz
```

## Release Process

```bash
# Tag version
git tag v1.0.0

# Build release binaries
make build-all

# Distribute bin/ directory
```

## Resources

- [Bubble Tea Docs](https://github.com/charmbracelet/bubbletea)
- [Lipgloss Guide](https://github.com/charmbracelet/lipgloss)
- [WhatsMeow Docs](https://github.com/tulir/whatsmeow)
- [Go Best Practices](https://golang.org/doc/effective_go)
