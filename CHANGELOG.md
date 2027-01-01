# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]

### Added - mention group members with `@` (#40)

- In a group, `@` at the start of the message or after a space lists the group's members other
  than you, A–Z, filtered as you type by any word of the name or by the number. `↑`/`↓` (or
  `Ctrl+P`/`Ctrl+N`) move without picking a reply, `Tab` or `Enter` insert `@Name `, and `Esc`
  closes the list. Two members with the same name are told apart by the end of their numbers.
- A name picked from the list is sent as a real WhatsApp mention, so the person is notified and
  sees their name; your copy reads `@Name`. A picked name you cut short, or `@Name` typed by hand,
  stays plain text.
- With an older bridge, WaTUI says once to update watbridge and sends text as before.
- Bridge: `GET /api/group-members?chat_jid=<group>` lists a group's members, and `POST /api/send`
  takes `mentions` (`[{"jid", "name"}]`): each `@name` in the text becomes WhatsApp's
  `@<number>`, alongside a reply's quote or a `media_path` caption, and the sent message is stored
  with its mentions.

### Changed - the chat list no longer tags muted chats

- Muted chats no longer show `[muted]` in the chat list, which leaves more room for their
  names. They are still marked `muted` in search, and the side pane's "notifications" row still
  says until when they are muted. Notifications are unchanged.

### Added - forward a message (`f`) (#28, part 2)

- `f` forwards the picked message (`K`/`J`, or `→` then `↑`/`↓`), or the open chat's newest one,
  from any chat, status updates and channels included. The Forward box shows the message and
  lists your chats like the finder: type to filter, `Tab` marks up to 5 (`✓`, with
  `To: Priya, Family (2/5)`), `Enter` sends to the marked chats or to the highlighted one, `Esc`
  closes. Status updates, channels and broadcast lists aren't listed.
- WhatsApp's limits are applied as you mark, with the reason: a message that was already
  forwarded goes to one group at most, and one forwarded many times to a single chat. View-once
  media can't be forwarded.
- The flash line says who got it, and names any chat that didn't, with why. A copy sent to the
  open chat shows at once. With an older bridge it says to update watbridge.
- Bridge: `POST /api/forward` checks the same limits, sends your own message that was never
  forwarded as a plain copy and anything else marked forwarded with its score + 1, downloads and
  uploads media once for every chat, and stores each copy with its score. Mentions go as names,
  without notifying anyone, and replies aren't quoted.
- Bridge: captions of received photos, videos and documents are now stored and shown, so they
  are forwarded with their media.
- The mock bridge forwards too.

### Added - forwarded messages are labelled (#28, part 1)

- Forwarded messages show `[forwarded]`, `[forwarded many times]` or
  `[forwarded from <channel>]`. Messages stored before this change aren't labelled.

### Changed - view-once media stays on your phone (#29)

- View-once photos, videos and voice messages are tagged `[view once]`, and `d` won't
  download them.
- Bridge: messages carry `view_once`, and `/api/download` answers 403 for them. Messages
  stored before this change aren't marked.

### Fixed - `/api/send` refuses status updates and channels (#30)

- Bridge: `POST /api/send` answers 403 for status updates, channels and broadcast lists, with
  or without `media_path`, as `/api/send-file` does. The mock bridge does the same.

### Added - send photos, videos and files (`a`) (#31)

- `a` opens an Attach box for the open chat (or the chat selected in the list). Type, paste or
  drop a file's path: the folder is listed below it, folders first, `Tab` completes and `Enter`
  opens a folder or chooses the file. Quotes, backslash escapes and `file://` from a drop are
  removed. The box starts in the folder you last sent from, saved as `attach_dir` in
  `~/.watui/settings.json`.
- After choosing, add a caption and press `Enter`. Files go as WhatsApp would send them from
  their name: photos, `.mp4` videos, Ogg Opus voice notes (with length and waveform), audio files
  and documents. `Tab` sends a photo, video or audio file as a document instead; videos over
  64 MB start that way. Empty files and files over 2 GB are refused before anything is sent.
- The message shows as `[uploading…]` until the bridge answers, then as sent with its ticks, or
  as `[not sent]` with the reason. A picked message (`K`/`J`, or `→` then `↑`/`↓`) makes it a reply.
- Status updates and channels refuse `a` with the same note as for text; the hints and `?` list
  `a` wherever you can send.
- Bridge: `POST /api/send-file` takes the file's bytes as the body (`application/octet-stream`,
  with a `Content-Length`), so it works wherever the bridge runs. Photos get their size and a
  thumbnail, videos stream through a temporary file in `store/uploads/`, and the sent message is
  stored with its media keys, so it can be downloaded again. `/api/send`'s `media_path` now
  shares this code, and no longer prints the upload's keys to the log.
- A watbridge from before this release can't receive files; WaTUI says to update it.
- The mock bridge accepts files too.

## [0.7.1] - 2026-12-28

### Added - Archived (`6`) and Communities (`7`) filters (#24)

- `6` lists the chats and groups you archived on your phone. As in WhatsApp, an archived chat is
  listed there only, not under `1`-`5`, until you unarchive it on your phone; searching for one
  switches to `6`.
- `7` lists communities and the groups in them (announcements and linked groups); they leave
  `3`, which keeps the other groups. Their side pane says "community group". `1`-`5` keep their
  keys.
- Bridge: `/api/chats` adds `is_archived` (from the archive setting your phone syncs) and
  `is_community`. Which groups are in a community is asked once for all your groups, in the
  background, when there are groups not yet classified, and at most once a minute; a group you
  left is an ordinary group.
- The mock bridge has a community group, Riverside Residents, and an archived one, Old Project.

### Added - a Mentions filter on `5` (#22)

- `5` lists the groups and communities with messages for you, like the @ WhatsApp shows on a
  group: messages that @mention you or everyone (`@all`), and replies to your messages, which
  are marked `↪`. Each group's preview is the latest of them; Enter opens the group as usual.
- Mentions read as names (`@Priya Raman`, `@You`) instead of the numbers WhatsApp writes into
  the text, in messages, previews and notifications.
- Bridge: `GET /api/mentions` lists those messages (newest first, inside the retention window),
  and messages carry `mentioned_me`. The bridge records whom each message mentions; mentions it
  stored before it did are found by your number in their text. Messages in disappearing chats
  are no longer dropped from history sync.

### Changed - business accounts are listed under Updates (#19)

- Chats with WhatsApp Business accounts (shops, banks, delivery services) moved from `1` (all)
  and `2` (direct) to the Updates filter on `4`, with status updates and channels. Their rows are
  tagged `[biz]` and the side pane's type says "business account".
- Unlike status updates and channels, they are still conversations: they notify (unless muted
  on your phone), count towards the "Unread" total, and you can reply, quote and download media.
  Searching for one switches to Updates, as for channels.
- Bridge: `/api/chats` adds `is_business`, always sent. A chat is a business when whatsmeow has
  its verified business name (sent with its messages); direct chats without one are asked about
  once, in the background, in batches of 50 phone numbers, and again a minute after an error.
  An older bridge sends no `is_business`, and chats are listed as before.
- The mock bridge has two businesses, Swift Parcel and Northwind Bank.

### Added - → moves into the open chat's messages (#13)

- `→` moves the focus from the chat list to the open chat's messages; the preview pane's border
  lights up instead of the chat list's. There `↑` / `↓` (or `k` / `j`) pick a message, starting at
  the newest, and `d` downloads that message's media, so media that isn't the newest in the chat
  can be saved without typing a reply first. `←` goes back to the chat list keeping the pick, `Esc`
  goes back and clears it, and `Tab` replies to it. The footer, the pick bar and `?` show the keys.
- With the messages focused, `d` on a message without media says so, instead of downloading the
  newest media in the chat. `K` / `J`, `Tab` and the other browsing keys are unchanged, and `←` /
  `→` still move the cursor while writing.

### Fixed - mute labels keep up with the phone (#14)

- Muting or unmuting a chat on the phone sends no message, so the `[muted]` tag and the side pane's
  "notifications" row only changed when a message arrived. WaTUI now reloads the chat list every
  30 seconds while no messages arrive, and a timed mute's labels end on time. Notifications already
  followed mutes at once; tests now cover unmuting, muting again and a timed mute ending.
- With a watbridge that doesn't report mutes (before this release), the "notifications" row says
  `on (watbridge too old to report mutes)` instead of a plain `on`.
- The bridge logs each mute and unmute made on the phone (`Chat … muted on your phone until …`), and
  `/api/chats` always sends `muted`, `false` included, so clients can tell it reports mutes.

### Security - the bridge listens on this machine only (#17)

- The bridge's API has no password, and it listened on every network interface (`:8080`), so
  anyone on the same network could read your chats, send messages as you, and have the bridge send
  any file it can read. It now listens on `127.0.0.1:8080` by default.
- `WATBRIDGE_ADDR` (host:port) chooses another address, which also makes the port configurable.
  For an address other machines can reach, such as `0.0.0.0:8080`, the bridge warns at start-up
  that anyone who can reach it can read your chats and send messages as you.
- The bridge refuses (403) requests that a web page in your browser could make: a `Host` that isn't
  127.0.0.1, localhost or ::1 (DNS rebinding; skipped when you chose a network address), any
  `Origin` header, and a POST that isn't `application/json`. Refusals are logged. WaTUI's requests
  are unaffected.
- WaTUI's default bridge URL is now `http://127.0.0.1:8080` instead of `http://localhost:8080`,
  which may resolve to `::1` first. A `localhost` URL still works. New WaTUI works with older
  bridges, and older WaTUI with the new bridge.

### Fixed - the bridge stops when its port is taken (#16)

- When port 8080 was taken, often by another bridge that was still running, the bridge printed
  `REST API server error: … address already in use` and carried on connected to WhatsApp, but
  without its API. It now opens the port before connecting to WhatsApp, and if the port is taken
  it stops with exit status 1 and says so: `port 8080 is already in use, perhaps by another
  watbridge`. It no longer connects a second session that would knock the first off WhatsApp.
  An older bridge still listening on every interface counts too: macOS would otherwise let the new
  one open `127.0.0.1:8080` beside it.
- If the API stops later on, the bridge disconnects and exits with an error instead of running on
  without it.

### Added - notifications follow your phone's mutes

- Chats muted on your phone (8 hours, a week or always) no longer play a sound or show a desktop
  notification in WaTUI. The mute comes from the chat settings WhatsApp syncs to linked devices,
  so muting or unmuting on the phone applies here too, and a timed mute ends when it ends there.
  Direct chats are checked under both their phone number and their LID.
- Muted chats are marked `[muted]` in the chat list and in search, and the side pane's new
  "notifications" row says whether a chat notifies, or until when it is muted ("off" for status
  updates and channels, which never notify). Unread counts still go up.
- API: `/api/chats` adds optional `muted` and `muted_until` (Unix seconds, -1 for always);
  `/api/updates` messages add optional `chat_muted`. The mock bridge mutes two of its groups.

### Added - live date and time in the footer

- The footer's key bar ends with the local date and time at the bottom right, `Fri 25 Dec 14:05`. It
  moves on at the start of each minute, also on the sign-in screen, and is right again as soon as
  anything happens after the computer wakes from sleep.
- On a narrow terminal the date makes room for the key hints first; the time stays as long as one hint
  fits beside it, so `[?]: Help` still shows on an 80-column chat list. The last column stays empty and
  the footer never needs cutting.

### Added - quotes name who wrote the quoted message

- A reply shows whose message it quotes: `(re: Marcus Chen: Can we move…)`, or `(re: You: …)` for your
  own. Before, only the text was shown, so in a group you couldn't tell whose message was quoted.
- The bridge stores the quoted message's ID and author for live, history-sync and sent messages, and
  names the author like a sender: address book, then push name, under both the LID and the phone
  number. Someone with no name shows as their number, never as LID digits. When a reply doesn't say
  who wrote the quote, the quoted message is looked up in the same chat.
- Search matches the quoted author too, and a reply you send keeps the author of the message you picked.
- API: `/api/messages` and `/api/updates` messages add optional `quoted_sender_jid`, `quoted_sender_name`
  and `quoted_from_me`. The bridge adds `quoted_id` and `quoted_sender_jid` columns to
  `store/messages.db` when it starts; quotes stored before keep showing without an author. The mock
  bridge's quotes have authors.

### Changed - status updates and channels get their own view

- Status updates (`status@broadcast`) and channels (WhatsApp's newsletters, `…@newsletter` chats)
  were listed as direct chats. Like WhatsApp's Updates tab, they now have their own filter on `4`
  ("updates"); `1` (all) and `2` (direct) leave them out. Their rows are tagged `[status]` and
  `[channel]`, and the Status row's preview says whose update is newest ("Priya Raman: [image]").
- Each status update shows who posted it, instead of "Status" on every one.
- Channels are shown by name, from WhatsApp, instead of their ID as if it were a phone number
  ("+120363…"); a channel whose name hasn't arrived yet is "Unnamed channel". The bridge fetches the
  names of the channels you follow when it connects, and a new channel's name in the background.
- Status updates and channel posts are never notified and don't count towards the "Unread" total
  in the top bar (their rows keep their own counts).
- The Status chat and channels are read-only: Enter and Tab open them to read, and nothing can be
  sent from them. A message to `status@broadcast` would post a status to all your contacts, and
  only a channel's admins can post in it.
- The bridge no longer sends read receipts for status updates or channel posts when you open them,
  so people aren't told you viewed their status.

## [0.7.0] - 2026-12-24

### Changed - wa-tui look

- The interface now follows [gtchakama/wa-tui](https://github.com/gtchakama/wa-tui): single-line bordered panes
  with the pane name in the top edge (accent when active), a one-line `WaTUI | MODE | Unread: N` top bar and a
  one-line `[Key]: Action` footer; the keys are unchanged
- Browsing shows `chats` | `preview` | `meta`; writing shows `chats` | `thread` | `chat info`; below 100 columns
  the side pane is left out
- Chat list: `filter` / `sort` / `page` lines, two-line rows (`Name [unread] [dm|grp] time` over the last
  message), bold unread chats and an underlined cursor; the coloured initials are gone
- Messages: `[time] Name` over the text while browsing, `[time] Name: text (re: …) ✓✓` while writing, with a
  `↪ Author: quote  Esc clear` bar; bubbles are gone
- Search is wa-tui's centred box with Chats / Messages sections; the theme picker is a full-screen settings view
  with a `palettes` list and a sample preview; login is wa-tui's boot screen and a `link_steps` pane beside the QR
- Palettes are foreground-only, like wa-tui's: Ocean (new default), Matrix, Amber, Nord, Paper, plus Midnight and
  WhatsApp dark; saved theme IDs still work

### Fixed - garbled screen with emoji and non-Latin text

- Moving through chats could garble the screen: terminals that size every code point on its own (ChromeOS
  Terminal, xterm.js) drew `👍🏽`, flags, keycaps and Indic vowel signs wider than the layout counted, so the line
  wrapped and every row below it moved down. Three layers now keep the screen intact on any terminal:
  - Line wrap (DECAWM) is off while WaTUI runs, and the last column stays empty, so a row can't spill onto the next
  - Text terminals disagree on is anchored: its cells are cleared first (ECH) and the cursor is moved to where the
    layout says it ends (CHA), so borders and the next word land in the right column whatever width the terminal used
  - The layout measures every code point (flag letters as two cells), the widest any terminal uses, and cuts with
    the same measure; `x/ansi`'s `TruncateWc` counts clusters and disagreed with it
- Chat text is cleaned before it is drawn: escape sequences, control characters (BEL, NUL, DEL, C1), bidi overrides
  and isolates are removed instead of reaching the terminal, as are variation selectors, skin-tone modifiers, keycap
  marks and tag characters (the emoji themselves stay). Group sender names, quotes and notification titles were not
  cleaned before

### Fixed - contact names

- Chats and group senders showed phone numbers (or LID digits) instead of names. The bridge now
  resolves names when chats and messages are read: address-book full name, first name, business
  name, then push name, looking up both the LID and the phone number. The first name it ever saw
  (often the bare number, because contacts and push names arrive after the history sync) no
  longer sticks.
- Group names come from the group subjects (`GetJoinedGroups` after connecting, and group-change
  events) instead of "Group <id>".
- Stored names are refreshed after contact, push-name and history syncs. If the address book
  was never synced, the bridge fetches it once after connecting.
- API: `/api/chats` adds optional `phone`; messages add optional `sender_jid` and `sender_name`.
  The TUI shows `sender_name` for group senders and never turns a LID into a "+number".
- A status update no longer stalls the bridge for 75 seconds. whatsmeow marks status updates as
  group messages, so the bridge asked WhatsApp for the group info of `status@broadcast`, which
  never answers, and no other message was handled while it waited. Group info is now only
  requested for real groups, and in the background, so a slow answer never holds up incoming
  messages. The Status chat is named "Status" instead of after whoever posted last.

### Fixed - media downloads

- Downloads failed because the bridge cut the query string (`oh=`, `oe=`: WhatsApp's signature
  and expiry) off the media's CDN path. The whatsmeow version in use builds the download URL
  from that path alone, so the request went out unsigned. The bridge now keeps the direct path
  exactly as WhatsApp sends it (new `messages.direct_path` column, added by migration) and, for
  rows stored before, rebuilds it from the URL with the query string kept.
- Media that has expired on WhatsApp's servers (403, 404 or 410) is fetched again: the bridge asks
  your phone to upload it once more, waits up to 45 seconds for the answer, and downloads the new
  copy. If the phone no longer has it, or doesn't answer, the TUI says so.
- The TUI shows why a download failed instead of "the bridge could not download this media", and
  waits up to 6 minutes instead of 30 seconds. The bridge gives up after 5 minutes, and finishes a
  download even if the TUI stopped waiting, so pressing `d` again picks up the file.
- File names sent with documents are cleaned before saving (no folders, control characters,
  right-to-left overrides or leading dots), so a name like `../../.bashrc` can't write outside the
  bridge's store folder. Saved files are prefixed with the message ID, so two photos received in
  the same second no longer share one file, and copies in `~/Downloads/watui` get a numbered name
  instead of overwriting a different file. Files are written under a temporary name and renamed,
  so a download cut short is never mistaken for a finished one.
- Every download logs its outcome in the bridge, including why it failed.

### Changed - keyboard shortcuts that work on every keyboard

- Every action now has a key that Chromebook, Mac, Windows and compact (75%, 65%) keyboards all have; F-keys,
  `PgUp`/`PgDn`, `Home`/`End` and `Ctrl`/`Alt`+arrows are optional extras
- Theme picker: `t` (`F2` still works)
- `↑`/`↓` move between chats while browsing, like `j`/`k`; while writing they pick the message to reply to
- Scrolling: `Space`/`b` page down/up, `Ctrl+D`/`Ctrl+U` half a page (they moved three lines before), `g`/`G`
  jump to the oldest/newest message
- Hints, the welcome screen and `?` show these keys; the help overlay fits an 80×24 terminal in two columns

### Fixed

- `PgUp`/`PgDn` did nothing: the key names did not match Bubble Tea's (`pgup`/`pgdown`)

### Changed - redesigned interface

- New layout: a top bar, the chat list, the open chat and context-aware key hints, without nested boxes
- Chat list rows show coloured initials, name, time, last message and an unread count; filter tabs in the header;
  the page size follows the window height
- Messages are bubbles (yours on the right) with time and ticks, day separators, sender names in groups, quoted
  replies and media cards
- Search, theme picker and the new shortcuts overlay (`?`) open over the chat; the theme preview is visible behind it
- Palettes gained surface and bubble colours; "Classic" is now "Midnight", "WhatsApp green" is "WhatsApp dark"
  (saved theme IDs still work); light themes use darker sender colours
- Login screen is a single card with the bridge URL, how to start the bridge, the demo, and the error

### Added

- `cmd/mock-bridge` and `internal/mockbridge`: a fake bridge with demo chats, auto-replies and random incoming
  messages; `make mock` and `make demo`
- UI tests against the mock bridge (conversation flow, live updates, downloads, every screen at five sizes) and
  `TestRenderSnapshots` for visual review
- Linux ARM builds and releases include `mock-bridge-linux-arm64` / `-armv7`

### Added - use cases ported from gtchakama/wa-tui

- **Fuzzy finder** (`Ctrl+K` or `/`) over every chat and the open chat's messages; all terms must match
- **Chat list views**: `1`/`2`/`3` all/direct/groups, `u` unread only, `o` sort (recent / unread first / A–Z), `r` reload
- **Live updates** by polling the bridge's new `/api/updates` feed; unread badges and total
- **Notifications**: sound and desktop notification for new messages in other chats
  (`WATUI_NO_SOUND`, `WATUI_NO_DESKTOP_NOTIFY`, `WATUI_SOUND`)
- **Quoted replies**: `Ctrl+↑/↓` (`Alt+↑/↓`, `K`/`J`) pick a message; sends with `reply_to_id`
- **Per-chat drafts**
- **Media**: placeholders, `d` downloads to `~/Downloads/watui` (`WATUI_DOWNLOAD_DIR`), `Ctrl+O` opens
- **Colour themes** (`F2`) with live preview, saved to `~/.watui/settings.json`
- **Mark as read** when you open a chat to type
- Bridge: `/api/updates`, `/api/read`, `reply_to_id` on `/api/send`; `/api/chats` now ordered newest first
  with previews and unread counts; `/api/messages` returns IDs and media metadata; additive schema migration
- GitHub Actions workflow running vet, tests and builds for the TUI and the bridge
- Linux ARM builds (arm64, armv7) of the TUI and the bridge: `make build-linux-arm`, a CI job that uploads
  them as artifacts, and a Release workflow that attaches them (with SHA256 checksums) to the GitHub release
  for any `v*` tag

### Changed

- Dependencies updated to latest: whatsmeow (2026-12-22), modernc sqlite v1.64.0, bubbles v1.0.1,
  bubbletea v1.3.11, lipgloss v1.1.1, golang.org/x/*, protobuf v1.36.12
- Go 1.26 or later is now required for the TUI and the bridge (the updated whatsmeow needs it)
- Bridge: on a WhatsApp "Client outdated (405)" failure, at startup or on a reconnect, it fetches the current
  WhatsApp Web version, switches to it and connects again, instead of failing until it is rebuilt
- Bridge: a failed QR pairing ends with its reason at once instead of a 3-minute wait, and a saved session waits for
  WhatsApp to accept the login rather than a fixed 2 seconds

### Fixed

- `cmd/watui/main.go` was missing from the repository: the `.gitignore` pattern `watui` matched the directory
- Typing `q` in the message box quit the app
- The chat pane could not scroll (it was reset to the bottom on every frame)
- Selecting a chat on page 2 or later opened the wrong chat
- The layout was taller than the terminal; the sidebar page size now adapts to the window height
- `/api/chats` returned chats in random order, capped at 20, with JSON field names the client did not read
- Messages sent from WaTUI disappeared from history (the bridge now stores them)
- Offline sample data no longer pretends to be an authenticated session
- A working bridge session could drop back to the login screen with "WhatsApp connection timeout":
  the auth start time was lost after the first poll, so every later poll looked timed out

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
