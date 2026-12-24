# WaTUI - WhatsApp Terminal UI

A high-fidelity, cross-platform Terminal User Interface (TUI) for WhatsApp, optimized for performance and keyboard-centric navigation with Vim bindings. 

**v0.6.0 - Professional UI**

**Architecture**: Bridge Mode - Communicates with WhatsApp Bridge via REST API (localhost:8080)

## ✨ Features

- **Professional UI Design** (v0.6.0): Modern, clean interface with sophisticated color scheme
- **Bridge Integration**: Communicates with WhatsApp Bridge REST API
- **Real WhatsApp Data**: Loads 537+ real contacts from authenticated account
- **QR Code Authentication**: Secure login via WhatsApp Bridge
- **Pagination**: Browse 10 chats per page, navigate with `n`/`p` keys
- **Terminal-First Design**: Full-featured WhatsApp client in your terminal
- **Vim Keybindings**: Navigate with `j`/`k`, pagination with `n`/`p`
- **Message History**: Load and display real conversation history
- **Contact Management**: Browse paginated contact list
- **Group Chats**: Support for group conversations
- **Cross-Platform**: Linux, macOS, Windows (requires Go 1.21+)
- **No CGO**: Pure Go implementation for easy compilation

## 🎨 UI Improvements (v0.6.0)

The latest version features a complete professional UI overhaul:

- **Modern Color Scheme**: Sophisticated palette with WhatsApp green accents and professional neutrals
- **Professional Status Bar**: Clean badge-based design with connection/auth status
- **Enhanced Sidebar**: Modern separators, presence indicators, better contact display
- **Message Bubbles**: Distinct styling for sent (light green) vs received (light gray) messages
- **Professional Input**: Rounded border styling with consistent padding
- **Modern Separators**: Box-drawing characters for polished appearance
- **Visual Hierarchy**: Clear distinction between headers, content, and metadata
- **Better Typography**: Strategic use of bold, italic, and color for emphasis

See [UI_OVERHAUL.md](docs/UI_OVERHAUL.md) for detailed design changes.
See [UI_USAGE_GUIDE.md](docs/UI_USAGE_GUIDE.md) for feature guide and shortcuts.

## 🏗️ Architecture: Bridge Mode

WaTUI now uses a **separation of concerns** architecture:

```
┌─────────────────────────────┐
│   WaTUI (This Process)      │
│   • TUI rendering           │
│   • User input handling     │
│   • HTTP API calls          │
└─────────────┬───────────────┘
              │ HTTP REST API (localhost:8080)
              ↓
┌─────────────────────────────┐
│   WhatsApp Bridge           │
│   • WhatsApp protocol       │
│   • SQLite persistence      │
│   • QR authentication       │
│   • REST API server         │
└─────────────────────────────┘
```

### REST API Endpoints

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/api/chats` | GET | List all contacts/chats |
| `/api/messages` | GET | Get message history for a chat |
| `/api/auth` | GET | Check authentication status |
| `/api/send` | POST | Send message |
| `/api/download` | POST | Download media |

## 🚀 Quick Start

### Prerequisites

- Go 1.21 or later
- WhatsApp Bridge running on localhost:8080 (or configured URL)
- Terminal with 256-color support (recommended)

### Setup (Two Terminals)

**Terminal 1 - Start the Bridge**
```bash
cd whatsapp-bridge
./bridge
# Scan QR code with your phone to authenticate
```

**Terminal 2 - Build & Run WaTUI**
```bash
# Clone and build (if not already built)
git clone https://github.com/sanjeevik89/watui.git
cd watui
CGO_ENABLED=0 go build -o watui ./cmd/watui

# Run the application
./watui
```

WaTUI will automatically load real contacts from the bridge!

### Environment Variables

```bash
# Configure bridge URL (defaults to http://localhost:8080)
export WATUI_BRIDGE_URL=http://localhost:8080

# Run WaTUI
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
| `n` | Next page (10 contacts per page) |
| `p` | Previous page |
| `Enter` | Select contact or send message |
| `Tab` | Focus input area |
| `Esc` | Exit input mode |
| `Ctrl+C` / `q` | Quit application |

## 📁 Project Structure

```
watui/
├── cmd/watui/              # Application entry point
├── internal/
│   ├── ui/                # TUI components and rendering
│   ├── whatsapp/          # WhatsApp Bridge client (HTTP)
│   ├── config/            # Configuration management
│   └── db/                # SQLite persistence layer
├── pkg/types/             # Shared data types
├── whatsapp-bridge/       # WhatsApp Bridge (separate process)
│   ├── main.go           # Bridge server & WhatsApp client
│   └── store/            # SQLite databases
└── .copilot/             # Architecture documentation
```

## 🏗️ How It Works

### Data Flow

1. **Startup**: WaTUI calls `GET /api/chats` from bridge
2. **Display**: Shows 537 real contacts in paginated list (10 per page)
3. **Selection**: User selects contact via `j`/`k` navigation
4. **Message Load**: WaTUI calls `GET /api/messages?chat_jid={jid}`
5. **Composition**: User types in input area
6. **Send**: WaTUI calls `POST /api/send` to bridge
7. **Confirmation**: Bridge handles WhatsApp transmission

### Pagination

With 537 chats available:
- **Page 1** shows contacts 1-10 with indicator "Page 1/54"
- **Press 'n'** → Next page (contacts 11-20)
- **Press 'p'** → Previous page
- **Press 'j'/'k'** → Navigate within current page

### Graceful Fallback

If bridge is unavailable:
- WaTUI falls back to sample data
- Prevents UI crash
- Shows status "🟡 Loading..." or "🔴 Disconnected"

## 🔧 Tech Stack

| Component | Technology | Purpose |
|-----------|-----------|---------|
| TUI Framework | Bubble Tea | Elm Architecture event handling |
| Styling | Lipgloss | Terminal UI styling |
| HTTP Client | net/http | REST API communication |
| Bridge Backend | WhatsMeow | WhatsApp protocol handling |
| Database | SQLite | Message history persistence |
| QR Code | go-qrcode | Authentication display |

## 📝 Usage Examples

### Example 1: Browsing Contacts

1. Launch WaTUI: `./watui`
2. View first 10 contacts automatically
3. Press `n` to see next 10 contacts
4. Press `j` to move down within current page
5. Press `Enter` to select a contact

### Example 2: Sending a Message

1. Select a contact (press `Enter`)
2. Press `Tab` to focus input area
3. Type your message
4. Press `Enter` to send
5. Message appears in conversation

### Example 3: Authentication

1. Start bridge: `./bridge`
2. Bridge displays QR code
3. Scan QR with WhatsApp phone
4. Bridge shows "✓ Connected"
5. Start WaTUI: `./watui`
6. Real contacts load automatically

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

- **Bridge Client**: `internal/whatsapp/bridge_client.go` - HTTP API wrapper
- **Model**: `internal/ui/model.go` - Application state (Elm Architecture)
- **UI Rendering**: `internal/ui/model.go` - Terminal rendering with Lipgloss
- **Pagination**: Sidebar model tracks currentPage and pageSize
- **Vim Bindings**: Implemented in `handleKeyPress()` method

## 📚 Documentation

- [Architecture](.copilot/architecture.md) - Bridge mode design & patterns
- [Bridge API Endpoints](BRIDGE_API_ENDPOINTS_IMPLEMENTED.md) - REST API reference
- [Quick Test Guide](QUICK_TEST_REAL_DATA.md) - Testing real data loading
- [Bridge Integration](docs/WHATSAPP_BRIDGE_INTEGRATION.md) - Setup guide
- [QR Login](docs/QR_LOGIN.md) - Authentication details
- [Getting Started](docs/GETTING_STARTED.md) - User guide
- [Development](docs/DEVELOPMENT.md) - Developer guide

## 🐛 Known Limitations

- Media messages show as `[IMAGE]` placeholders (TODO)
- Message search functionality pending
- Status updates in beta
- Voice/video calls not supported

## ✨ Recent Updates

### Bridge Mode Integration (Jan 2026)
- ✅ Implemented GET /api/chats endpoint (537 real contacts)
- ✅ Implemented GET /api/messages endpoint (message history)
- ✅ Implemented GET /api/auth endpoint (authentication status)
- ✅ Added pagination (10 contacts per page)
- ✅ Added 'n'/'p' key bindings for page navigation
- ✅ Real data loads on startup (fallback to samples if unavailable)

## 🤝 Contributing

Contributions are welcome! Please:

1. Follow the Elm Architecture principles
2. Maintain `CGO_ENABLED=0` compatibility
3. Test bridge API integration
4. Add tests for new features
5. Update documentation
6. Support pagination for large datasets

## 📄 License

See [LICENSE](LICENSE) file for details

## 🔗 Related Projects

- [WhatsApp Bridge](https://github.com/lharries/whatsapp-mcp) - Bridge server
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) - TUI framework
- [WhatsMeow](https://github.com/tulir/whatsmeow) - WhatsApp client
- [Lipgloss](https://github.com/charmbracelet/lipgloss) - Terminal styling

---

**Status**: Active Development | **Architecture**: Bridge Mode (REST API) | **Last Updated**: 2026-01-25
