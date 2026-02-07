# Changelog

All notable changes to this project will be documented in this file.

## [0.6.0] - 2026-01-25

### Changed - Professional UI Overhaul

**Visual Design**: Complete modernization of the terminal interface for professional appearance
- Redesigned color scheme with sophisticated palette (WhatsApp green, cyan accents, professional neutrals)
- Enhanced status bar with badge-based layout and better visual separation
- Professional sidebar with improved header styling and contact display
- Modern chat pane with message bubble styling (light green for own, light gray for others)
- Professional input area with rounded border styling
- Cleaner help bar with keyboard-focused design
- Improved login view with professional ASCII art header

**Component Improvements**:
- Status bar: Cleaner badges, better contact display, version indicator
- Sidebar: Modern separators, presence indicators, improved pagination
- Chat messages: Distinct bubble styling, timestamp display, delivery indicators
- Input area: Professional border, consistent padding
- Help bar: Keywords-focused, context-aware for search vs normal mode
- Login screen: Professional header, multi-line status, clear instructions

**Visual Enhancements**:
- Upgraded borders from NormalBorder to ThickBorder
- Box-drawing characters (━) for modern separators
- Improved color contrast and visual hierarchy
- Consistent spacing and padding throughout
- Better typography with strategic bold/italic styling
- Professional status indicators (✓, ✗, ●)

**Technical**:
- Centralized style definitions in `internal/ui/styles.go`
- All rendering functions updated for cohesive design
- Professional color palette strategy with meaning-based colors
- Maintained all existing functionality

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
