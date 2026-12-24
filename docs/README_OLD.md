
WaTUI Architecture & Context

Project Goal

A high-fidelity, cross-platform Terminal User Interface (TUI) for WhatsApp, optimized for performance and keyboard-centric navigation (Vim bindings).

Tech Stack

Language: Go (Golang) 1.21+

TUI Framework: Bubble Tea (The Elm Architecture)

Styling: Lipgloss

WhatsApp Protocol: WhatsMeow

Database: modernc.org/sqlite (Pure Go, CGO-free)

QR Generation: go-qrcode

Architectural Patterns

1. The Async Bridge

The application runs two concurrent loops:

The UI Loop (Main): Controlled by Bubble Tea.

The Network Loop (Background): Managed by WhatsMeow.

Rule: NEVER update the UI model directly from a WhatsMeow callback.
Pattern:

Create a buffered channel: eventChan := make(chan waEventMsg, 100)

In WhatsMeow handlers, send events to the channel: eventChan <- newMsgMsg(*v)

In Bubble Tea, use a tea.Cmd to listen: waitForWaEvents(sub <-chan waEventMsg)

The Update() function receives the message and updates the model.

2. CGO Constraints

Rule: CGO_ENABLED=0 MUST be maintained.

Do not use mattn/go-sqlite3.

Always use modernc.org/sqlite.

This ensures easy cross-compilation for Linux ARM64.

3. UI Layout

Sidebar: Left 30% or fixed width. Lists contacts.

Chat Pane: Right 70%. Uses viewport for scrolling.

Input: Bottom. Uses textinput.

Styling: Use lipgloss for borders, colors, and padding.

State Management

Optimistic Updates: When sending a message, append it to the local model immediately before the network request returns.

Persistence: Use SQLite for session data, but keep the active UI state in the model struct.