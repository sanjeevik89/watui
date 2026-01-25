# WaTUI - WhatsApp Terminal UI

A high-fidelity, cross-platform Terminal User Interface (TUI) for WhatsApp, optimized for performance and keyboard-centric navigation with Vim bindings.

## ✨ Features

- **QR Code Authentication**: Secure login with WhatsApp QR code scanning
- **Session Persistence**: Automatically login on subsequent starts
- **Terminal-First Design**: Full-featured WhatsApp client in your terminal
- **Vim Keybindings**: Navigate with `j`/`k`, familiar keyboard shortcuts
- **Real-time Messaging**: Send and receive messages instantly
- **Contact Management**: Browse and search contacts
- **Group Chats**: Support for group conversations
- **Message History**: Persistent SQLite database
- **Cross-Platform**: Linux, macOS, Windows (requires Go 1.21+)
- **No CGO**: Pure Go implementation for easy compilation

## 🚀 Quick Start

### Prerequisites

- Go 1.21 or later
- Terminal with 256-color support (recommended)

### Building

```bash
# Clone the repository
git clone https://github.com/sanjeevik89/watui.git
cd watui

# Build without CGO (essential for cross-compilation)
CGO_ENABLED=0 go build -o watui ./cmd/watui

# Run the application
./watui
```

### Cross-Compilation

```bash
# Linux ARM64
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o watui-arm64 ./cmd/watui

# macOS
GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -o watui-darwin ./cmd/watui

# Windows
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o watui.exe ./cmd/watui
```

## ⌨️ Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `j` | Navigate down in contact list |
| `k` | Navigate up in contact list |
| `Enter` | Select contact or send message |
| `Tab` | Focus input area |
| `Esc` | Exit input mode |
| `Ctrl+C` / `q` | Quit application |

## 📁 Project Structure

```
watui/
├── cmd/watui/           # Application entry point
├── internal/
│   ├── ui/             # TUI components and rendering
│   ├── whatsapp/       # WhatsApp client integration
│   └── db/             # SQLite persistence layer
├── pkg/types/          # Shared data types
└── .copilot/           # Architecture documentation
```

## 🏗️ Architecture

### Async Bridge Pattern

The application separates UI and network operations:

- **UI Loop**: Handled by Bubble Tea framework
- **Network Loop**: Managed by WhatsMeow library
- **Communication**: Event channels prevent direct mutations

### Key Components

**Model**: Stores application state (contacts, messages, UI state)

**Update()**: Processes user input and network events

**View()**: Renders the current state to terminal

### State Management

- **Optimistic Updates**: Messages appear immediately on send
- **Persistence**: All data stored in SQLite
- **Concurrency Safe**: Mutex-protected WhatsApp client access

## 🗄️ Database Schema

```sql
contacts (jid, name, is_group, presence, last_msg, unread_count)
messages (id, jid, from_jid, text, timestamp, delivered, read, is_own)
```

## 🔧 Tech Stack

| Component | Technology |
|-----------|-----------|
| Framework | Bubble Tea (Elm Architecture) |
| Styling | Lipgloss |
| WhatsApp API | WhatsMeow |
| Database | modernc.org/sqlite (CGO-free) |
| QR Code | go-qrcode |

## 📝 Example Usage

1. **Launch Application**
   ```bash
   ./watui
   ```

2. **Authenticate with QR Code**
   - A QR code appears in your terminal
   - Open WhatsApp on your phone
   - Go to Settings → Linked Devices → Link a device
   - Scan the QR code
   - Wait for authentication to complete

3. **Automatic Login (Subsequent Times)**
   - If you've already authenticated, the app connects automatically
   - No QR code needed for existing sessions

4. **Send a Message**
   - Press `Tab` or `Enter` to focus the input area
   - Type your message
   - Press `Enter` to send

5. **Navigate Contacts**
   - Use `j` and `k` to scroll through contacts
   - Press `Enter` to select and view chat

## 🛠️ Development

### Running Tests

```bash
go test ./...
```

### Building with Debugging

```bash
CGO_ENABLED=0 go build -gcflags="all=-N -l" -o watui ./cmd/watui
```

### Code Organization

- **Elm Architecture**: All state in `Model`, mutations in `Update()`
- **Concurrency**: Use `tea.Cmd` for async operations
- **Styling**: Global `lipgloss` style variables
- **Vim Bindings**: Implemented in `handleKeyPress()`

## 📚 Documentation

- [Architecture](.copilot/architecture.md) - Detailed design documentation
- [Patterns](.copilot/patterns.md) - Common implementation patterns
- [Prompts](.github/prompts.md) - Development guidance
- [QR Login](docs/QR_LOGIN.md) - Complete QR code authentication guide
- [Getting Started](docs/GETTING_STARTED.md) - User guide
- [Development](docs/DEVELOPMENT.md) - Developer guide

## 🐛 Known Limitations

- Media messages show as `[IMAGE]` placeholders (TODO)
- Group admin features not yet implemented
- Message search functionality pending
- Status updates in beta

## 🤝 Contributing

Contributions are welcome! Please:

1. Follow the Elm Architecture principles
2. Maintain `CGO_ENABLED=0` compatibility
3. Use Vim keybindings for navigation
4. Add tests for new features
5. Update documentation

## 📄 License

See [LICENSE](LICENSE) file for details

## 🔗 Related Projects

- [Bubble Tea](https://github.com/charmbracelet/bubbletea) - TUI framework
- [WhatsMeow](https://github.com/tulir/whatsmeow) - WhatsApp client
- [Lipgloss](https://github.com/charmbracelet/lipgloss) - Terminal styling

---

**Status**: Active Development | **Last Updated**: 2026-01-24
