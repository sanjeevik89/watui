# Getting Started with WaTUI

## Installation

### From Source

```bash
git clone https://github.com/sanjeevik89/watui.git
cd watui
make build
./watui
```

### Using Go Install

```bash
CGO_ENABLED=0 go install github.com/sanjeevik89/watui/cmd/watui@latest
watui
```

## First Run

When you run WaTUI for the first time:

1. A `.watui` directory will be created in your home directory
2. You'll see the login interface
3. A QR code will be displayed in your terminal
4. Scan the QR code with WhatsApp on your phone
5. Once authenticated, you can start messaging

## Data Storage

All data is stored locally in `~/.watui/`:
- `watui.db` - SQLite database with contacts and messages
- `cache/` - Cache directory for media

## Keyboard Navigation

### General

| Key | Action |
|-----|--------|
| `q` | Quit application |
| `ctrl+c` | Force quit |
| `?` | Show help |

### Contact List (Vim Bindings)

| Key | Action |
|-----|--------|
| `j` | Select next contact |
| `k` | Select previous contact |
| `g` | Go to first contact |
| `G` | Go to last contact |
| `enter` | Open chat with selected contact |
| `/` | Search contacts |

### Chat View

| Key | Action |
|-----|--------|
| `tab` | Focus input area |
| `enter` | Send message (when in input) |
| `esc` | Exit input mode |
| `pgup` | Scroll up in chat |
| `pgdn` | Scroll down in chat |
| `j`/`k` | Scroll chat (normal mode) |

### Input Area

| Key | Action |
|-----|--------|
| `enter` | Send message |
| `esc` | Cancel (back to normal mode) |
| `ctrl+u` | Clear line |
| `ctrl+a` | Go to start |
| `ctrl+e` | Go to end |

## Troubleshooting

### QR Code Not Displaying

If the QR code isn't showing properly:
1. Use a terminal with 256-color support
2. Try increasing terminal window size
3. Use `xterm-256color` as terminal type

### Connection Issues

- Check your internet connection
- WhatsMeow requires an active WhatsApp session on your phone
- Keep your phone connected
- If disconnected, the app will auto-reconnect

### Database Errors

If you encounter database errors:
```bash
# Delete the local database and re-authenticate
rm -rf ~/.watui/
./watui
```

## Configuration

Currently, WaTUI uses default configuration. To customize in future versions, configuration files will be supported at `~/.watui/config.yml`.

## Performance Tips

- Use a modern terminal emulator (iTerm2, Windows Terminal, GNOME Terminal)
- Enable 256-color support in your terminal
- Keep your terminal window at least 80x24

## Privacy & Security

- All messages are stored locally on your machine
- WaTUI doesn't collect any data
- Your WhatsApp credentials are never stored (uses token-based auth)
- Open source - audit the code yourself

## Getting Help

- Check documentation: [README.md](../README.md)
- Review architecture: [.copilot/architecture.md](../.copilot/architecture.md)
- Open an issue on GitHub
- Read the source code - it's well-documented

## Contributing

We welcome contributions! Please:
1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Add tests
5. Submit a pull request
