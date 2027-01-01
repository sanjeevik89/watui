# WaTUI - WhatsApp Terminal UI

A high-fidelity, cross-platform Terminal User Interface (TUI) for WhatsApp, optimized for performance and keyboard-centric navigation with Vim bindings. 

**v0.7.1 - Mentions, archived chats and communities, on top of v0.7.0's finder, live updates, replies, media & themes**

**Architecture**: Bridge Mode - Communicates with WhatsApp Bridge via REST API (127.0.0.1:8080, this machine only)

## ✨ Features

### New in v0.7 (many ported from [gtchakama/wa-tui](https://github.com/gtchakama/wa-tui))

- **Fuzzy finder** (`Ctrl+K` or `/`): search every chat plus the messages of the open chat; all words must match, in any order
- **Chat list views**: `1`/`2`/`3`/`4`/`5`/`6`/`7` all / direct / groups / updates / mentions / archived / communities, `u` unread only, `o` sort (recent → unread first → A–Z)
- **Archived** (`6`) and **Communities** (`7`): chats you archived on your phone are listed under `6` only, as in WhatsApp; communities and the groups in them have `7` to themselves, out of `3`
- **Mentions filter** (`5`): show groups and communities with messages for you, like the @ on WhatsApp: ones that @mention you or everyone (`@all`), and replies to your messages (shown with `↪`). Each chat's preview is the latest of them; mentions read as names (`@Priya Raman`, `@You`) instead of numbers
- **Live updates**: new messages appear without restarting; unread badges and a total in the status bar
- **Notifications**: a sound and a desktop notification for new messages in chats you are not viewing (macOS, Linux, Windows); chats muted on your phone stay quiet, and the side pane says until when
- **Quoted replies**: `↑`/`↓` while typing (or `K`/`J` while browsing) pick a message, then send to reply to it
- **Mention group members** (`@`): in a group, `@` at the start of the message or after a space lists the group's members, A–Z and filtered as you type (any word of the name, or the number); `↑`/`↓` move, `Tab` or `Enter` insert `@Name`, `Esc` closes the list. A name picked from the list is sent as a real WhatsApp mention, so the person is notified; `@Name` typed by hand stays plain text
- **Per-chat drafts**: unsent text is kept when you switch chats
- **Media**: photos, videos, voice notes and documents appear as cards in the chat; `d` downloads to `~/Downloads/watui/`, `Ctrl+O` opens the file
- **Send photos, videos and files** (`a`): type, paste or drop a file's path (the folder is listed as you type, `Tab` completes), add a caption, and it goes as a photo, video, voice note, audio file or document; `Tab` sends a photo, video or audio file as a document instead, uncompressed. It shows as `[uploading…]` until WhatsApp has it
- **Forwards**: forwarded messages are labelled `[forwarded]`, `[forwarded many times]` or `[forwarded from <channel>]`, and `f` forwards the picked (or newest) message to up to 5 chats, with WhatsApp's limits: a message that was already forwarded goes to one group at most, and one forwarded many times to a single chat
- **Colour palettes** (`t`): wa-tui's Ocean (default), Matrix, Amber, Nord and Paper (light), plus Midnight and WhatsApp dark, saved to `~/.watui/settings.json`
- **Read receipts**: opening a chat to type marks it read (direct chats; can be turned off on the bridge)

### Core

- **Bridge Integration**: Communicates with WhatsApp Bridge REST API
- **Real WhatsApp Data**: Loads 537+ real contacts from authenticated account
- **QR Code Authentication**: Secure login via WhatsApp Bridge
- **Pagination**: as many chats per page as the window fits, navigate with `n`/`p`
- **Terminal-First Design**: Full-featured WhatsApp client in your terminal
- **Works on any keyboard**: every shortcut uses keys that Chromebook, Mac, Windows and compact (75%, 65%)
  keyboards all have; arrows or `j`/`k` to move, `n`/`p` for pages
- **Message History**: Load and display real conversation history
- **Contact Management**: Browse paginated contact list
- **Group Chats**: Support for group conversations
- **Cross-Platform**: Linux, macOS, Windows (requires Go 1.26+)
- **No CGO**: Pure Go implementation for easy compilation

## 🎨 Interface

![A direct chat in WaTUI](assets/screenshots/chat.png)

The look follows [gtchakama/wa-tui](https://github.com/gtchakama/wa-tui): bordered panes with the
pane name in the top edge, foreground-only colours on the terminal's own background, and one line of
`[Key]: Action` hints at the bottom, with the date and time at its right end.

- **Top bar**: `WaTUI | CHATS (all · recent) - P1 | Unread: 8 | ● connected`; the middle part names the
  screen (`CHAT: Priya Raman`, `SEARCH · Fuzzy finder`, `SETTINGS · Colour palette`, `HELP`).
- **Footer**: the keys for what you are doing, and the local date and time at the bottom right
  (`Fri 25 Dec 14:05`), which moves on every minute. On a narrow terminal the date makes room for
  the keys first; the time stays as long as a key hint fits beside it.
- **Browsing**: `chats` | `preview` | `meta`. The chat list starts with `filter:` / `sort:` / `page:`
  lines; each chat is two lines, `Name [unread] [dm|grp] time` over the last message, with unread
  chats in bold and the cursor underlined. The preview shows `[time] Name` over the message;
  `meta` shows the chat type, unread count, last activity and the keys that apply.
- **Writing** (`Tab`): `chats` | `thread` | `chat info`. Messages are one line each,
  `[time] Name: text (re: Author: quote) ✓✓`, with a `↪ Author: quote` bar and a `> ` input under
  them; a quote names who wrote the quoted message (`You` for yours). `chat info` shows the reply
  target and the keys for writing.
- **Search** (`/` or `Ctrl+K`): a centred box with `── Chats ──` and `── Messages ──` sections and a
  count line. **Palettes** (`t`): a `palettes` list and a sample `preview` pane, applied live.
- **Login**: wa-tui's boot screen (block logo, progress bar, steps), then the QR code next to a
  `link_steps` pane.
- **Any size**: from 60×18 up; below 100 columns the side pane folds away. Tests check every screen
  at 80×24 through 160×48.

| Group chat | Search |
|---|---|
| ![Group chat](assets/screenshots/group.png) | ![Search overlay](assets/screenshots/search.png) |
| **Theme picker** | **Paper (light) theme** |
| ![Theme picker](assets/screenshots/themes.png) | ![Paper theme](assets/screenshots/paper.png) |

The screenshots come from the mock bridge (`make demo`); names and numbers are made up.

## 🏗️ Architecture: Bridge Mode

WaTUI now uses a **separation of concerns** architecture:

```
┌─────────────────────────────┐
│   WaTUI (This Process)      │
│   • TUI rendering           │
│   • User input handling     │
│   • HTTP API calls          │
└─────────────┬───────────────┘
              │ HTTP REST API (127.0.0.1:8080)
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
| `/api/mentions` | GET | List incoming group messages that mention or reply to you |
| `/api/send` | POST | Send message (optional `reply_to_id` quotes a message, `mentions` @mentions people, `mention_all` sends an `@all`) |
| `/api/send-file` | POST | Send a photo, video, audio file or document: the body is the file's bytes |
| `/api/forward` | POST | Forward a stored message to up to 5 chats |
| `/api/group-members` | GET | List a group's members other than you (`?chat_jid=<group>`), for @mentions |
| `/api/download` | POST | Download media |
| `/api/updates` | GET | Messages stored after `?after=<cursor>` (live updates) |
| `/api/read` | POST | Clear a chat's unread count and send read receipts |

`/api/chats` returns chats newest first with `last_message`, `last_message_time` and
`unread_count`; `/api/messages` returns message `id`, `media_type`, `filename`, `quoted_text` and
`mentioned_me`, oldest first. It accepts `message_id` to load context around an older message.
`/api/mentions` returns, newest first and inside the retention window, incoming group messages
that @mention you or everyone (`mentioned_me`) or reply to one of your messages (`quoted_from_me`).
Mentions in message text are written as names (`@Priya Raman`, `@You`), not the numbers WhatsApp
sends. A reply also says who wrote the message it quotes: `quoted_from_me`,
or `quoted_sender_jid` and `quoted_sender_name` (named like senders, below). Rebuild the bridge
after upgrading WaTUI — the TUI needs these fields and endpoints. The bridge migrates its
existing `store/messages.db` automatically.

In a group chat, type `@all` and choose **Everyone (@all)** from the mention suggestions before
sending. WaTUI sends WhatsApp's `nonJIDMentions` marker; whether WhatsApp notifies each member is
subject to WhatsApp's group rules and account permissions.

**Names.** Chat names and group senders' names are resolved when they are read, the way
WhatsApp shows them: your address-book name, then a business's verified name, then the name
the person set for themselves, then their phone number. Chats and senders addressed by LID
(`…@lid`) are matched to their phone number first. Group names are the group subjects. A
contact WhatsApp has sent no name or number for shows as "Unknown contact", never as LID
digits. `/api/chats` adds `phone` (+E.164, when known) and messages add `sender_jid` and
`sender_name`; all three are optional. Names stored as bare numbers by older bridges are
fixed on the next start, and if the address book was never synced the bridge fetches it once.

**Business accounts.** Chats with WhatsApp Business accounts (shops, banks, delivery services)
are listed under Updates (`4`) with a `[biz]` tag, next to status updates and channels, so
`1` and `2` are for people. They are still conversations: they notify (mute them on your phone
to silence them), count towards the unread total, and you can reply and download their media.
A contact who uses the WhatsApp Business app for their own shop counts as a business too, as
on your phone. The bridge knows a business from the verified name WhatsApp sends with its
messages; for a direct chat it has no such name for yet, it asks WhatsApp once, in the
background. `/api/chats` adds `is_business` (always sent); with an older bridge, chats are
listed as before.

**Archived chats and communities.** Archiving a chat on your phone is synced to linked devices,
and `/api/chats` sends `is_archived` for it; WaTUI lists those chats under `6` only, until you
unarchive them on your phone. `is_community` marks a community and the groups in it (its
announcements and linked groups), listed under `7`. The bridge learns which groups those are
with one request for all the groups you are in, made in the background when the chat list has
groups it hasn't classified, and at most once a minute. Both fields are optional: with an older
bridge, nothing is archived and every group is under `3`.

**Sending files.** `POST /api/send-file?recipient=<jid or number>&filename=<name>` takes the file's
bytes as the body, with `Content-Type: application/octet-stream` and a `Content-Length` (up to
WhatsApp's 2 GB); `caption`, `reply_to_id` and `as=document` are optional. The bridge sends the
file the way WhatsApp would from its name: `.jpg`, `.jpeg`, `.png`, `.gif` and `.webp` as photos
(with their size and a thumbnail), `.mp4` as a video, `.ogg` / `.opus` (Ogg Opus) as a voice note
with its length and waveform, `.mp3`, `.m4a` and `.aac` as audio files, and anything else as a
document; `as=document` sends any of them as a document. Large files stream through a temporary
file in `store/uploads/`, which is removed after the upload. It answers with the new message's
`id` and `timestamp`, and stores the message like one sent from your phone, so it can be
downloaded again. Status updates, channels and broadcast lists are refused (403), as for text.
Because the file travels in the request, this works wherever the bridge runs. An older bridge
answers 404 or "the body must be JSON", and WaTUI says to update watbridge.

**Forwards.** Messages carry `forwarding_score` (how often they were forwarded; 0 or absent when
not) and `forwarded_from` (the channel a post was forwarded from), read from the message's
`ContextInfo` as it arrives, live or in history sync. Messages stored before upgrading the bridge
have no score, so they aren't labelled. WaTUI shows `[forwarded many times]` from a score of 5.
`POST /api/forward` with `{"chat_jid": ..., "message_id": ..., "to": [up to 5 JIDs]}` forwards a
stored message as WhatsApp does: a copy of your own message that was never forwarded goes plain;
anything else is marked forwarded with the score + 1. A message already forwarded goes to at most
one group, one forwarded many times to one chat, and view-once media, status updates, channels
and broadcast lists are refused. Media is downloaded and uploaded once for all the chats, and
keeps its caption (captions of received photos, videos and documents are now stored and shown);
mentions go as names, without notifying anyone. It answers with one `{"to", "id", "error"}` per
chat; `success` is true only when every chat got it. An older bridge answers 404, and WaTUI says
to update watbridge.

**Mentions.** `GET /api/group-members?chat_jid=<group>` answers `{"success": true, "members":
[{"jid", "name", "phone"}]}`: the group's members other than you, from WhatsApp's group info,
sorted by name and named the way mentions of them read (`phone` only when known). In a group
WhatsApp addresses by LID, a member's `jid` is their LID. It answers 400 for a missing or
non-group `chat_jid`, 503 when the bridge isn't connected and 502 when WhatsApp doesn't say
(within 20 seconds). `POST /api/send` takes an optional `"mentions": [{"jid": ..., "name": ...}]`:
for each one whose `@name` is in the message as a whole name (not followed by a letter or digit),
the bridge writes WhatsApp's `@<number>` in its place, longest names first, and lists the person
in the message's mentions, so WhatsApp notifies them and shows their name. Only people (phone
number or LID JIDs) can be mentioned, each once; a mention whose name isn't in the text is
dropped. It works with `reply_to_id` and with a `media_path` caption. The sent message is stored
with its mentions, so it reads back as `@Name`. An older bridge answers 404 to
`/api/group-members` (WaTUI then says to update watbridge, once) and ignores `mentions`.

## 🚀 Quick Start

### Prerequisites

- Go 1.26 or later
- WhatsApp Bridge running on 127.0.0.1:8080 (or configured URL)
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

### Try it without WhatsApp

A mock bridge serves made-up chats, answers your messages and sends new ones now and then:

```bash
make demo                 # builds both, runs WaTUI against a mock on :8089, stops it on exit
# or, in two terminals:
make mock                 # mock bridge on :8080 (flags: go run ./cmd/mock-bridge -h)
go run ./cmd/watui
```

### Environment Variables

| Variable | Description |
|----------|-------------|
| `WATUI_BRIDGE_URL` | Bridge URL (default `http://127.0.0.1:8080`) |
| `WATUI_DOWNLOAD_DIR` | Where downloaded media is saved (default `~/Downloads/watui`) |
| `WATUI_NO_SOUND` | Set to `1` to disable the new-message sound |
| `WATUI_NO_DESKTOP_NOTIFY` | Set to `1` to disable desktop notifications |
| `WATUI_SOUND` | Path to an audio file to play instead of the default tone (macOS `afplay`, Linux `paplay`/`aplay`) |
| `WATUI_BRIDGE_NO_READ_RECEIPTS` | Bridge only: set to `1` to clear unread counts without sending read receipts |
| `WATUI_BRIDGE_MESSAGE_RETENTION` | Bridge only: maximum message age included in history sync and displayed (Go duration, default `48h`; e.g. `72h` or `30m`) |
| `WATBRIDGE_ADDR` | Bridge only: address the bridge listens on, as host:port (default `127.0.0.1:8080`, this machine only). See [Who can reach the bridge](#who-can-reach-the-bridge) before changing it |

Notifications fire only for incoming messages in chats you are not viewing, and only for
messages from the last two minutes (so a history sync stays quiet). Like your phone, WaTUI
doesn't notify for chats you muted there (for 8 hours, a week or always: the mute is synced
from your phone and ends when it does) or for status updates. Muted chats still count unread
messages, are marked `muted` in search (`Ctrl+K`), and the side pane says until when they are
muted; the chat list doesn't tag them. Muting or unmuting on the phone needs no restart:
notifications follow it at once and the labels within 30 seconds, and the bridge log says
`Chat … muted on your phone …` when it arrives. Use a `watui` and `watbridge` from the same
release: with an older bridge the side pane says `on (watbridge too old to report mutes)`.
Desktop notifications use `osascript` on macOS, `notify-send` on Linux and a PowerShell balloon
on Windows.

### Linux ARM builds and releases

Prebuilt Linux ARM binaries of the TUI and the bridge are attached to each
[GitHub release](https://github.com/sanjeevik89/watui/releases):
`watui-linux-arm64` / `watbridge-linux-arm64` (64-bit, e.g. Raspberry Pi 4/5) and
`watui-linux-armv7` / `watbridge-linux-armv7` (32-bit ARMv7), plus `SHA256SUMS-linux-arm.txt`.
`mock-bridge-linux-*` is the demo bridge, for trying WaTUI on a device without a WhatsApp account.

```bash
make build-linux-arm   # same builds locally, into bin/
```

CI builds them on every pull request (downloadable as a workflow artifact). Pushing a tag
publishes a release: `git tag v0.7.0 && git push origin v0.7.0` (tags with a suffix such as
`v0.7.0-rc.1` become pre-releases).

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

Every shortcut uses keys that Chromebook, Mac, Windows and compact (75%, 65%) keyboards all have:
letters, `Space`, `Enter`, `Esc`, `Tab`, the arrows and `Ctrl`+letter. Nothing needs F-keys, `PgUp`/`PgDn`,
`Home`/`End`, `Alt` or `Ctrl`+arrows. Press `?` in the app for the list.

**Browsing** (the message box is closed)

| Key | Action |
|-----|--------|
| `↑` / `↓` or `k` / `j` | Previous / next chat (opens it) |
| `n` / `p` | Next / previous page of chats |
| `1` / `2` / `3` / `4` | All chats (without updates) / direct messages / groups / updates: status updates, channels and business accounts |
| `u` | Toggle unread-only |
| `o` | Cycle sort: recent → unread first → A–Z |
| `r` | Reload chats and the open conversation |
| `Enter` / `Tab` | Write in the open chat |
| `Space` / `b` | Scroll the open chat a page down / up |
| `Ctrl+D` / `Ctrl+U` | Scroll half a page down / up |
| `g` / `G` | Jump to the oldest / newest message |
| `→` | Move into the open chat's messages (see below) |
| `K` / `J` | Pick an older / newer message to reply to |
| `d` | Download media from the picked message, or the latest media message |
| `Ctrl+O` | Open the downloaded file |
| `a` | Attach a photo, video or file to the open chat (replying to the picked message, if any) |
| `f` | Forward the picked message, or the newest one, to other chats |
| `Esc` | Clear the picked message |
| `/` or `Ctrl+K` | Fuzzy finder (chats and messages) |
| `t` | Colour theme picker (`↑↓` preview, `Enter` save, `Esc` cancel) |
| `?` | All keyboard shortcuts |
| `q` / `Ctrl+C` | Quit |

**In the messages** (after `→`: the preview pane's border lights up instead of the chat list's)

| Key | Action |
|-----|--------|
| `↑` / `↓` or `k` / `j` | Pick an older / newer message (starts at the newest) |
| `d` | Download the picked message's media, even when it isn't the newest in the chat |
| `Tab` / `Enter` | Reply to the picked message |
| `a` | Reply to the picked message with a photo, video or file |
| `f` | Forward the picked message (status updates and channel posts too) |
| `←` | Back to the chat list, keeping the pick |
| `Esc` | Back to the chat list, clearing the pick |

Everything else works as when browsing (`Space` / `b`, `Ctrl+O`, `/`, `q`, ...).

**Writing** (in the message box)

| Key | Action |
|-----|--------|
| `Enter` | Send (quoting the picked message, if any) |
| `↑` / `↓` | Pick an older / newer message to reply to |
| `@` | In a group: list its members to mention. While the list is open, `↑` / `↓` (or `Ctrl+P` / `Ctrl+N`) move, `Tab` or `Enter` insert the name, `Esc` closes it |
| `Esc` | Clear the picked message, then leave the message box (the draft is kept) |
| `Ctrl+K` | Fuzzy finder |
| `Ctrl+O` | Open the downloaded file |
| `Ctrl+C` | Quit |

**Attaching** (after `a`)

| Key | Action |
|-----|--------|
| typing, pasting or dropping a path | List the folder, keeping the names that match (`~` is your home folder) |
| `↑` / `↓` | Move through the list |
| `Tab` | Complete the highlighted name |
| `Enter` | Open the highlighted folder, or choose the file, then send it with its caption |
| `Tab` (at the caption) | Send a photo, video or audio file as a document instead, or back |
| `Esc` | Back to choosing the file, then close |

The box starts in the folder you last sent from. Videos over 64 MB, the lowest video limit
WhatsApp's help gives for chats, start as documents; `Tab` sends one as a video after all.

**Forwarding** (after `f`)

| Key | Action |
|-----|--------|
| typing | Find chats by name, number or kind |
| `↑` / `↓` | Move through the chats |
| `Tab` | Mark or unmark the highlighted chat (`✓`, up to 5) |
| `Enter` | Forward to the marked chats, or to the highlighted one when none is marked |
| `Esc` | Close without forwarding |

The box shows the message it forwards and, as you mark, who it goes to (`To: Priya, Family (2/5)`).
A mark that breaks one of WhatsApp's limits is refused with the reason. Status updates, channels
and broadcast lists aren't listed: you can forward *from* them, not *to* them. View-once media
can't be forwarded.

**Optional keys.** If your keyboard has them, these also work: `F2` (theme picker), `PgUp` / `PgDn` (page),
`Home` / `End` (oldest / newest), and `Ctrl+↑/↓` or `Alt+↑/↓` (pick a message, also while writing). They are only
extras because Chromebooks have no F-keys, `PgUp`/`PgDn` or `Home`/`End`; compact keyboards and Mac laptops hide
them behind `Fn`; macOS uses `Ctrl+↑/↓` for Mission Control; and ChromeOS can turn `Alt+↑/↓` into `PgUp`/`PgDn`.

## 📁 Project Structure

```
watui/
├── cmd/watui/              # Application entry point
├── cmd/mock-bridge/        # Fake bridge with demo chats (make mock / make demo)
├── internal/
│   ├── ui/                # TUI: state and keys (model.go), rendering (view.go), themes
│   ├── mockbridge/        # In-memory bridge API used by cmd/mock-bridge and the UI tests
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
5. **Composition**: User types in input area; in a group, the first `@` calls `GET /api/group-members?chat_jid={jid}` for the mention list
6. **Send**: WaTUI calls `POST /api/send` to bridge (with the picked `mentions`), or `POST /api/send-file` with the file's bytes
7. **Confirmation**: Bridge handles WhatsApp transmission

### Pagination

With 537 chats available:
- **Page 1** shows contacts 1-10 with indicator "Page 1/54"
- **Press 'n'** → Next page (contacts 11-20)
- **Press 'p'** → Previous page
- **Press 'j'/'k'** → Navigate within current page

### When the bridge is not running

WaTUI stays on the login screen, shows the bridge error, and retries every few seconds. As
soon as the bridge answers, the chat list loads and live updates start.

### "port 8080 is already in use"

The bridge opens its port before it connects to WhatsApp. If something already holds the port,
usually another bridge that is still running, it stops straight away, with exit status 1:

```
watbridge: port 8080 is already in use, perhaps by another watbridge: stop it and try again, or choose another address with WATBRIDGE_ADDR
```

Stop the other one: two bridges linked as the same device knock each other off WhatsApp. To see
what holds the port, use `ss -ltnp 'sport = :8080'` on Linux or `lsof -nP -iTCP:8080 -sTCP:LISTEN`
on macOS. To run on another port instead, start the bridge with `WATBRIDGE_ADDR=127.0.0.1:9090`
and WaTUI with `WATUI_BRIDGE_URL=http://127.0.0.1:9090`.

### Who can reach the bridge

The bridge's API has no password: whoever can call it can read your chats and send messages as
you. So the bridge listens on `127.0.0.1:8080`, which only programs on the same machine can reach.
It also refuses (403) requests that a web page open in your browser could make:

- a `Host` other than 127.0.0.1, localhost or ::1 (what a page on a domain that points at
  127.0.0.1 would send);
- any `Origin` header, which browsers add to cross-site requests;
- a POST whose `Content-Type` isn't `application/json`, or for `/api/send-file`
  `application/octet-stream` (a browser asks first before sending either across sites).

WaTUI's requests pass. With `curl`, add `-H 'Content-Type: application/json'` to POSTs, or send a
file with `curl --data-binary @beach.jpg -H 'Content-Type: application/octet-stream'
'http://127.0.0.1:8080/api/send-file?recipient=15550100101&filename=beach.jpg'`.

To use WaTUI on another machine, prefer an SSH tunnel and leave the bridge on 127.0.0.1:
`ssh -L 8080:127.0.0.1:8080 bridge-host` on the WaTUI machine. To listen on the network instead,
choose the address yourself, for example `WATBRIDGE_ADDR=0.0.0.0:8080`. The bridge then warns at
start-up that anyone who can reach it can read your chats and send messages as you, so only do
this on a network you trust.

### "Client outdated (405)"

WhatsApp rejects web clients older than its current minimum version. When the bridge gets
this 405, at startup or on a reconnect, it reads the current version from web.whatsapp.com,
switches to it and connects again; you will see `Switched WhatsApp client version ... -> ...`
in its log. If web.whatsapp.com offers nothing newer, the bridge stops with a message saying so:
update whatsmeow (`cd whatsapp-bridge && go get go.mau.fi/whatsmeow@latest`) and rebuild.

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

### Example: Sending a Photo or File

1. Open the chat and press `a`
2. Type the file's path (`~/Pictures/beach.jpg`), or paste it, or drop the file on the terminal;
   `Tab` completes names and `Enter` opens folders
3. Press `Enter` on the file, type a caption (or don't), and press `Enter` to send

On a Chromebook, Linux apps see the Files app's "My files" at `/mnt/chromeos/MyFiles/` once you
share the folder with Linux (right-click it in Files → "Share with Linux"), e.g.
`/mnt/chromeos/MyFiles/Downloads/scan.pdf`.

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
go test -race ./...
cd whatsapp-bridge && go test -race ./...
```

The UI tests drive the real model against `internal/mockbridge` over HTTP: opening chats,
replying, live updates, downloads, and a check that every screen fits the terminal at several
sizes. To look at the screens, write them as ANSI frames and `cat` one in a true-colour terminal:

```bash
WATUI_SNAPSHOT_DIR=/tmp/watui-shots go test ./internal/ui -run TestRenderSnapshots
cat /tmp/watui-shots/02-direct-chat.ans
```

`scripts/pty_drive.py` drives the built binary in a pseudo-terminal against the mock bridge and
checks both the screen and what the bridge received (it needs Python 3 and pyte). The
[testing guide](docs/TESTING.md) covers it, trying WaTUI by hand against the mock, checking a
change against real WhatsApp, and checking a release.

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
- [Testing](docs/TESTING.md) - Go tests, the mock bridge, scripted terminal runs, real WhatsApp and release checks
- [Bridge Integration](docs/WHATSAPP_BRIDGE_INTEGRATION.md) - Setup guide
- [QR Login](docs/QR_LOGIN.md) - Authentication details
- [Getting Started](docs/GETTING_STARTED.md) - User guide
- [Development](docs/DEVELOPMENT.md) - Developer guide

## 🐛 Known Limitations

- The bridge keeps and serves only the last 48 hours of messages by default (`WATUI_BRIDGE_MESSAGE_RETENTION`), so search, replies and forwards cover that window
- Messages stored before you upgrade the bridge aren't labelled as forwarded or view once, and their captions stay empty: the bridge doesn't keep the original messages to read them again
- Typing indicators and presence are not shown yet
- Read receipts are sent for direct chats only (group receipts need each sender's full JID)
- Files can't be sent to broadcast lists, and a file that fails to send is shown as `[not sent]` only until the chat reloads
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

MIT, see [LICENSE](LICENSE). The bridge in `whatsapp-bridge/` started from
[lharries/whatsapp-mcp](https://github.com/lharries/whatsapp-mcp) (MIT) and the interface follows
[gtchakama/wa-tui](https://github.com/gtchakama/wa-tui) (ISC); their notices are in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## 🔗 Related Projects

- [WhatsApp Bridge](https://github.com/lharries/whatsapp-mcp) - Bridge server
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) - TUI framework
- [WhatsMeow](https://github.com/tulir/whatsmeow) - WhatsApp client
- [Lipgloss](https://github.com/charmbracelet/lipgloss) - Terminal styling

---

**Status**: Active Development | **Architecture**: Bridge Mode (REST API) | **Last Updated**: 2026-12-24
