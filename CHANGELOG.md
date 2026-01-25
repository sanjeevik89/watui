# Changelog

All notable changes to this project will be documented in this file.

## [0.2.0] - 2026-01-24

### Added

- **QR Code Authentication** - Full WhatsApp login flow with QR code display
- AuthManager for handling authentication lifecycle
- Session persistence and auto-reconnection
- Login view with QR code rendering
- Authentication state tracking
- Session token storage in SQLite
- Automatic session validation on startup
- Comprehensive QR code authentication documentation

### Changed

- UI model now tracks authentication state
- Login screen displayed before main chat interface
- Status bar shows authentication status
- Keyboard input disabled until authenticated

## [0.1.0] - 2026-01-24

### Added

- Initial TUI application scaffold with Bubble Tea
- Contact sidebar with Vim navigation (j/k)
- Chat pane with message history viewport
- Text input area for message composition
- Sample contacts and messages for demonstration
- Status bar showing connection state
- Keyboard shortcuts for navigation
- SQLite database layer (not yet integrated)
- WhatsApp client integration skeleton (WhatsMeow)
- Pure Go implementation (CGO_ENABLED=0)
- Cross-platform build targets (Linux, macOS, Windows)
- Comprehensive documentation

### Features

- ✅ Basic TUI layout (sidebar + chat + input)
- ✅ Contact navigation with Vim bindings
- ✅ Message UI rendering
- ✅ Keyboard input handling
- ✅ Window resize support
- ✅ Make-based build system

### In Progress

- 🔄 WhatsApp connection and authentication
- 🔄 Real message sending/receiving
- 🔄 Database persistence
- 🔄 Contact syncing from WhatsApp

### Planned

- 📋 Group chat support
- 📋 Media handling (images, videos)
- 📋 Message search
- 📋 Typing indicators
- 📋 Read receipts
- 📋 Last seen status
- 📋 Connection handling (reconnect logic)
- 📋 Configuration file support
- 📋 Theme customization
- 📋 Performance optimizations

### Technical

- Pure Go with zero CGO dependencies
- Bubble Tea Elm Architecture
- Lipgloss styling
- modernc.org/sqlite (CGO-free)
- go.mau.fi/whatsmeow for WhatsApp protocol

---

## Development Notes

### Architecture Decisions

1. **No CGO**: Enables easy cross-compilation and distribution
2. **Elm Architecture**: Predictable state management
3. **Event Channels**: Safe communication between UI and network loops
4. **Optimistic Updates**: Better UX while waiting for server
5. **SQLite Local**: Privacy-first, all data on device

### Future Improvements

- Add comprehensive error handling
- Implement proper logging framework
- Add unit and integration tests
- Performance profiling and optimization
- Plugin system for extensions

---

## [Unreleased]

- Future features and improvements
