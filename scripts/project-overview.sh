#!/usr/bin/env bash

# WaTUI Project Overview Script
# Run this to see project statistics and information

set -e

echo "╔═══════════════════════════════════════════════════════════════════╗"
echo "║                    WaTUI Project Overview                          ║"
echo "║              WhatsApp Terminal User Interface in Go               ║"
echo "╚═══════════════════════════════════════════════════════════════════╝"
echo ""

# Project Statistics
echo "📊 PROJECT STATISTICS"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

GO_FILES=$(find . -name "*.go" -type f 2>/dev/null | grep -v vendor | wc -l)
GO_LINES=$(find . -name "*.go" -type f 2>/dev/null | grep -v vendor | xargs wc -l 2>/dev/null | tail -1 | awk '{print $1}')
DOC_FILES=$(find . -name "*.md" -type f 2>/dev/null | wc -l)
TOTAL_FILES=$(find . -type f 2>/dev/null | grep -v "\.git" | grep -v vendor | wc -l)

echo "  Go Source Files:     $GO_FILES"
echo "  Go Lines of Code:    ~$GO_LINES"
echo "  Documentation Files: $DOC_FILES"
echo "  Total Files:         $TOTAL_FILES"
echo ""

# Project Structure
echo "📁 PROJECT STRUCTURE"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "  cmd/watui/              - Application entry point"
echo "  internal/config/        - Configuration management"
echo "  internal/db/            - SQLite database layer"
echo "  internal/ui/            - Terminal UI components"
echo "  internal/whatsapp/      - WhatsApp client integration"
echo "  pkg/types/              - Shared data types"
echo "  docs/                   - User and developer documentation"
echo "  .copilot/               - Architecture documentation"
echo ""

# Build Information
echo "🔨 BUILD INFORMATION"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

if [ -f watui ]; then
    BINARY_SIZE=$(ls -lh watui | awk '{print $5}')
    echo "  ✅ Binary built: watui ($BINARY_SIZE)"
    echo "  Run: ./watui"
else
    echo "  ⚠️  Binary not yet built"
    echo "  Build with: make build"
fi
echo ""

# Supported Platforms
echo "🌍 SUPPORTED PLATFORMS"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  ✅ Linux (AMD64, ARM64)"
echo "  ✅ macOS (Intel, Apple Silicon)"
echo "  ✅ Windows (AMD64)"
echo ""

# Dependencies
echo "📦 KEY DEPENDENCIES"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  • charmbracelet/bubbletea  - TUI Framework"
echo "  • charmbracelet/lipgloss   - Terminal Styling"
echo "  • go.mau.fi/whatsmeow      - WhatsApp Client"
echo "  • modernc.org/sqlite       - Database (Pure Go)"
echo ""
echo "  🚫 Zero CGO Dependencies (Pure Go)"
echo ""

# Features
echo "✨ IMPLEMENTED FEATURES"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  ✅ Bubble Tea TUI Framework"
echo "  ✅ Contact Sidebar with Navigation"
echo "  ✅ Chat Pane with Viewport"
echo "  ✅ Message Input Area"
echo "  ✅ Vim Keybindings (j/k, etc.)"
echo "  ✅ SQLite Database Layer"
echo "  ✅ WhatsApp Client Integration"
echo "  ✅ Event-Driven Architecture"
echo "  ✅ Cross-Platform Builds"
echo "  ✅ Configuration Management"
echo ""

# Documentation
echo "📚 DOCUMENTATION"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  📄 README.md              - Project overview and features"
echo "  📄 QUICKSTART.md          - Quick start guide"
echo "  📄 docs/GETTING_STARTED.md - User guide and shortcuts"
echo "  📄 docs/DEVELOPMENT.md    - Developer guide"
echo "  📄 CONTRIBUTING.md        - Contribution guidelines"
echo "  📄 CHANGELOG.md           - Version history"
echo "  📄 STATUS.md              - Project status and roadmap"
echo ""

# Quick Commands
echo "⚡ QUICK COMMANDS"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "  make build              Build for current platform"
echo "  make build-all          Build for Linux, macOS, Windows"
echo "  make run                Build and run"
echo "  make clean              Remove binaries"
echo "  make test               Run tests"
echo "  make help               Show all targets"
echo ""

# Getting Started
echo "🚀 GETTING STARTED"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "  1. Build the application:"
echo "     $ make build"
echo ""
echo "  2. Run the application:"
echo "     $ ./watui"
echo ""
echo "  3. Check version:"
echo "     $ ./watui --version"
echo ""
echo "  4. Read documentation:"
echo "     $ cat README.md"
echo ""

echo "╔═══════════════════════════════════════════════════════════════════╗"
echo "║  WaTUI is ready for development!                                  ║"
echo "║  Start by reading: cat README.md                                  ║"
echo "╚═══════════════════════════════════════════════════════════════════╝"
echo ""
