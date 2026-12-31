package ui

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"regexp"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/sanjeevik89/watui/internal/config"
	"github.com/sanjeevik89/watui/internal/notify"
	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/sanjeevik89/watui/pkg/types"
)

// appVersion is shown in the status bar.
const appVersion = "v0.7.0"

const (
	pollInterval      = 2 * time.Second  // live update polling while the bridge is healthy
	pollRetryInterval = 5 * time.Second  // back-off after a failed poll
	notifyWindow      = 2 * time.Minute  // only notify for messages newer than this (skips history sync)
	chatsRefresh      = 30 * time.Second // reload the chat list this often while no messages arrive (mutes set on the phone)
	maxDesktopToasts  = 3                // per poll batch
	messageLimit      = 50               // messages fetched per chat
)

// Side effects, swappable in tests so they never spawn processes.
var (
	notifySound   = notify.Sound
	notifyDesktop = notify.Desktop
	openFile      = notify.OpenFile
)

// Message types for event handling
type errorMsg struct {
	error   error
	context string
}

type mentionsLoadedMsg struct {
	items []types.Message
	err   error
}

type messageSentMsg struct {
	msgID string
	jid   string
}

func (m Model) loadMentionsCmd() tea.Cmd {
	client := m.waClient
	return func() tea.Msg {
		items, err := client.GetMentions(500)
		return mentionsLoadedMsg{items: items, err: err}
	}
}

type waEventMsg struct {
	message types.Message
}

type connectionStatusMsg struct {
	connected bool
	reason    string
}

type reconnectMsg struct{}

type tickMsg struct{}

// authWaitMsg means "keep polling for auth events". start is when the current
// auth attempt began, so the timeout survives from one poll to the next.
type authWaitMsg struct {
	start time.Time
}

type qrCodeMsg struct {
	code  string
	start time.Time // start of the auth attempt that produced this code
}

type authCompleteMsg struct {
	jid string
}

type authErrorMsg struct {
	error string
}

// chatsLoadedMsg carries a fresh chat list from the bridge.
type chatsLoadedMsg struct {
	contacts []types.Contact
	err      error
}

// messagesLoadedMsg carries a fresh message history for one chat.
type messagesLoadedMsg struct {
	jid      string
	messages []types.Message
	err      error
}

// updatesMsg is the result of one poll of the bridge's live update feed.
type updatesMsg struct {
	after    int64
	cursor   int64
	messages []types.Message
	err      error
}

// mediaDownloadedMsg reports the outcome of a media download.
type mediaDownloadedMsg struct {
	msgID string
	path  string
	err   error
}

// markedReadMsg reports that the bridge cleared a chat's unread counter.
type markedReadMsg struct {
	jid string
	err error
}

// finderState backs the fuzzy finder modal (Ctrl+K or /).
type finderState struct {
	open       bool
	input      textinput.Model
	items      []finderItem
	results    []finderItem
	selected   int
	returnMode string
}

// themePickerState backs the colour theme modal (t, or F2).
type themePickerState struct {
	open     bool
	selected int
}

type mentionsState struct {
	loading bool
	items   []types.Message
}

// Model is the main TUI model
type Model struct {
	// WhatsApp client
	waClient *whatsapp.BridgeClient
	ctx      context.Context
	cancel   context.CancelFunc

	// Authentication
	authenticated bool
	authErr       string
	authStartTime time.Time // Track auth start time for timeout

	// Connection state
	connected bool
	clientID  string

	// Data
	contacts   map[string]types.Contact
	messages   map[string][]types.Message
	activeChat string

	// UI Components
	sidebar   sidebarModel
	chatPane  viewport.Model
	input     textinput.Model
	statusBar string

	// Dimensions
	width  int
	height int

	// State
	mode     string // "login", "normal", "chat", "input"
	mentionSel     int
	mentionCandidates []types.Contact
	mentionBuffer string
	err      error
	helpText string
	qrCode   string // Current QR code to display
	flash    string // one-line feedback (download saved, errors); cleared on the next key

	// Footer clock: now is the time it shows, refreshed on every update and at
	// the start of each minute; nowFn replaces time.Now in tests
	now   time.Time
	nowFn func() time.Time

	// Chat list view: filters (1-7), unread-only (u), sort (o)
	listOpts ChatListOptions

	// Conversation state
	drafts       map[string]string // unsent input per chat, restored when you come back
	replyToID    string            // message quoted by the next send (↑/↓ while typing, K/J otherwise)
	previewFocus bool              // → moved focus from the chat list to the open chat's messages
	highlightID  string            // message highlighted by a finder jump
	scrollToID   string            // one-shot: scroll this message into view
	followBottom bool              // keep the transcript pinned to the newest message

	// Media
	mediaPaths   map[string]string // message ID -> downloaded file
	lastDownload string
	downloadDir  string

	// Modals
	finder   finderState
	picker   themePickerState
	mentions mentionsState
	attach   attachState  // the Attach box (a)
	forward  forwardState // the Forward box (f)

	// Files being sent: the message shown for each until the bridge answers
	uploads   map[string]types.Message
	attachDir string // the folder you last attached a file from

	// Theme and persisted settings
	themeID      string
	help         bool   // keyboard shortcuts overlay (?)
	bridgeURL    string // shown on the login screen
	settingsPath string

	// Live bridge data (as opposed to offline samples) enables polling and read receipts
	live         bool
	polling      bool
	updateCursor int64
	chatsAsked   time.Time // when the chat list was last requested from the bridge
}

type sidebarModel struct {
	contacts    []types.Contact // every chat, as returned by the bridge
	selectedIdx int             // index into the visible (filtered + sorted) list
	scrollPos   int
	currentPage int // 0-indexed page number, derived from selectedIdx
	pageSize    int // 10 contacts per page
}

// NewModel creates a new TUI model (for backward compatibility)
// Deprecated: Use NewModelWithConfig instead
func NewModel(dbPath string) (Model, error) {
	cfg := &config.Config{
		DBPath:    dbPath,
		BridgeURL: config.DefaultBridgeURL,
	}
	return NewModelWithConfig(cfg)
}

// NewModelWithConfig creates a new TUI model with configuration
func NewModelWithConfig(cfg *config.Config) (Model, error) {
	// Initialize text input for message composition
	ti := textinput.New()
	ti.Placeholder = "Type a message..."

	// Fuzzy finder input
	fi := textinput.New()
	fi.Placeholder = "Search chats and messages..."
	fi.Prompt = "› "

	// Initialize viewport for chat display
	vp := viewport.New(80, 20)

	// Create WhatsApp bridge client
	waClient := whatsapp.NewBridgeClient(cfg.BridgeURL)
	if waClient == nil {
		return Model{}, fmt.Errorf("failed to create WhatsApp bridge client")
	}

	// Theme: saved setting, then config, then the default palette
	themeID := cfg.Theme
	var saved config.Settings
	if cfg.SettingsPath != "" {
		saved = config.LoadSettings(cfg.SettingsPath)
		if saved.Theme != "" {
			themeID = saved.Theme
		}
	}
	palette := PaletteByID(themeID)
	ApplyPalette(palette)

	// Create cancellable context
	ctx, cancel := context.WithCancel(context.Background())

	m := Model{
		waClient:      waClient,
		ctx:           ctx,
		cancel:        cancel,
		authenticated: false,
		connected:     false,
		clientID:      "",
		contacts:      make(map[string]types.Contact),
		messages:      make(map[string][]types.Message),
		activeChat:    "",
		input:         ti,
		chatPane:      vp,
		statusBar:     "🔴 Not Authenticated",
		width:         100,
		height:        30,
		mode:          "login",
		helpText:      "Bridge mode",
		qrCode:        "",
		drafts:        make(map[string]string),
		mediaPaths:    make(map[string]string),
		downloadDir:   cfg.DownloadDir,
		finder:        finderState{input: fi},
		attach:        newAttachState(),
		forward:       newForwardState(),
		uploads:       make(map[string]types.Message),
		attachDir:     saved.AttachDir,
		themeID:       palette.ID,
		settingsPath:  cfg.SettingsPath,
		bridgeURL:     cfg.BridgeURL,
		followBottom:  true,
		updateCursor:  -1,
		now:           time.Now(),
		sidebar: sidebarModel{
			contacts:    []types.Contact{},
			selectedIdx: 0,
			scrollPos:   0,
			currentPage: 0,
			pageSize:    10,
		},
	}

	// Try to load real chats on startup so a running bridge gives immediate results
	if err := m.loadRealContacts(); err == nil {
		m.authenticated = true
		m.live = true
		m.polling = true // Init starts the live update loop
		m.statusBar = "🟢 Loaded from Bridge Database"
		m.helpText = "Connected to WhatsApp Bridge - showing real chats"
		m.mode = "chat"
	} else {
		// Stay on the login screen (it shows bridge errors) until the bridge answers
		if waClient.HasExistingSession() {
			m.statusBar = "🟡 Reconnecting with existing session..."
			m.helpText = "Reconnecting to WhatsApp... Please wait"
		} else {
			m.statusBar = "🔴 Waiting for QR scan..."
			m.helpText = "Scanning QR code... Scan with WhatsApp on your phone"
		}
	}

	return m, nil
}

// loadRealContacts loads the chat list from the WhatsApp bridge. If the bridge is
// unreachable or has no chats yet it fills in sample data and returns an error, so
// callers know the data is not live.
func (m *Model) loadRealContacts() error {
	contacts, err := m.waClient.GetContactsFromDatabase()
	if err != nil {
		m.setContacts(nil)
		m.addSampleContacts()
		return err
	}
	if len(contacts) == 0 {
		m.setContacts(nil)
		m.addSampleContacts()
		return fmt.Errorf("bridge returned no chats yet")
	}
	m.setContacts(contacts)
	return nil
}

// setContacts replaces the chat list, keeping the selection on the same chat.
func (m *Model) setContacts(contacts []types.Contact) {
	selected := m.selectedJID()
	m.contacts = make(map[string]types.Contact, len(contacts))
	m.sidebar.contacts = make([]types.Contact, 0, len(contacts))
	for _, c := range contacts {
		m.contacts[c.JID] = c
		m.sidebar.contacts = append(m.sidebar.contacts, c)
	}
	m.reselect(selected)
}

func (m *Model) addSampleContacts() {
	now := time.Now()
	sampleContacts := []types.Contact{
		{JID: "1234567890@s.whatsapp.net", Name: "Alice Johnson", Presence: true, Icon: "🟢", LastMsg: "That sounds great! See you then", Unread: 1},
		{JID: "9876543210@s.whatsapp.net", Name: "Bob Williams", Icon: "⚫", LastMsg: "Thanks for your help today"},
		{JID: "5555555555@s.whatsapp.net", Name: "Carol Davis", Presence: true, Icon: "🟢", LastMsg: "Let me know when you're free", Unread: 3},
		{JID: "6666666666@s.whatsapp.net", Name: "David Miller", Icon: "⚫", LastMsg: "OK, sounds good"},
		{JID: "7777777777@s.whatsapp.net", Name: "Eve Brown", Presence: true, Icon: "🟢", LastMsg: "Did you see the news?", Unread: 2},
		{JID: "8888888888@s.whatsapp.net", Name: "Frank Wilson", Icon: "⚫", LastMsg: "Talk later!"},
		{JID: "9999999999@s.whatsapp.net", Name: "Grace Lee", Presence: true, Icon: "🟢", LastMsg: "Can you help me with this?", Unread: 1},
		{JID: "111111111@s.whatsapp.net", Name: "Henry Taylor", Icon: "⚫", LastMsg: "Perfect timing!"},
		{JID: "2222222222@s.whatsapp.net", Name: "Iris Martinez", Presence: true, Icon: "🟢", LastMsg: "Let's catch up soon", Unread: 4},
		{JID: "123456789@g.us", Name: "Dev Team Group", IsGroup: true, Presence: true, Icon: "👥", LastMsg: "John: Just pushed the latest updates", Unread: 5},
	}

	for i, contact := range sampleContacts {
		contact.LastMessageTime = now.Add(-time.Duration(i) * 10 * time.Minute)
		m.contacts[contact.JID] = contact
		m.sidebar.contacts = append(m.sidebar.contacts, contact)
		// Add sample messages for each contact (last 4 hours)
		m.addSampleMessages(contact.JID, contact.Name)
	}
}

// addSampleMessages adds mock chat history limited to 4 hours
func (m *Model) addSampleMessages(jid, contactName string) {
	now := time.Now()
	messages := []types.Message{}

	messageTexts := []string{
		"Hey!",
		"How are you doing?",
		"I'm good, thanks for asking!",
		"Just finished that project",
		"Awesome! Let me know how it goes",
		"Will do!",
		"By the way, did you check the email?",
		"Not yet, will read it now",
		"Great, looking forward to your thoughts",
		"Thanks! Talk soon",
	}

	for i, text := range messageTexts {
		isOwn := i%2 == 0
		timestamp := now.Add(-time.Duration(len(messageTexts)-i) * 20 * time.Minute)

		messages = append(messages, types.Message{
			ID:        fmt.Sprintf("msg_%s_%d", jid, i),
			From:      jid,
			Text:      text,
			Timestamp: timestamp,
			Delivered: true,
			Read:      i < len(messageTexts)-2,
			IsOwn:     isOwn,
			ChatJID:   jid,
		})
	}

	m.messages[jid] = messages
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		// Start ticking for connection updates
		tea.Tick(time.Second*2, func(t time.Time) tea.Msg {
			return tickMsg{}
		}),
		// Start WhatsApp authentication
		m.startAuthCmd(),
		// Move the footer clock on at the start of each minute
		clockCmd(m.timeNow()),
	}
	if m.live {
		cmds = append(cmds, m.pollUpdatesCmd(-1, 100*time.Millisecond))
	}
	return tea.Batch(cmds...)
}

// startAuthCmd initiates WhatsApp authentication
func (m Model) startAuthCmd() tea.Cmd {
	// The start time travels with the poll messages: m is a copy here, so
	// assigning it to m.authStartTime would be lost before the next poll.
	start := time.Now()

	// Start the connection in background
	go func() {
		err := m.waClient.Connect(m.ctx)
		if err != nil {
			// Connection failed, send error
			select {
			case m.waClient.QRCodeEvents <- whatsapp.QRCodeMessage{Err: err}:
			default:
			}
		}
	}()

	// Return a non-blocking command that polls for events
	return m.pollForAuthEvent(start)
}

// pollForAuthEvent polls for authentication events without blocking. start is
// when this auth attempt began; the timeout is measured from it.
func (m Model) pollForAuthEvent(start time.Time) tea.Cmd {
	if start.IsZero() {
		start = time.Now()
	}
	return func() tea.Msg {
		// Check for timeout
		var timeoutDuration time.Duration
		if m.waClient.HasExistingSession() {
			timeoutDuration = 40 * time.Second
		} else {
			timeoutDuration = 75 * time.Second
		}

		if time.Since(start) > timeoutDuration {
			if m.waClient.HasExistingSession() {
				return authErrorMsg{error: "Reconnection timeout - check internet connection"}
			}
			return authErrorMsg{error: "WhatsApp connection timeout - check internet"}
		}

		// Use non-blocking select to check for events
		select {
		case qrEvent := <-m.waClient.QRCodeEvents:
			if qrEvent.Err != nil {
				return authErrorMsg{error: fmt.Sprintf("QR Error: %v", qrEvent.Err)}
			}
			if qrEvent.Code != "" {
				return qrCodeMsg{code: qrEvent.Code, start: start}
			}
			return authWaitMsg{start: start}

		case authEvent := <-m.waClient.AuthCompleteEvents:
			return authCompleteMsg{jid: authEvent.JID}

		case <-m.ctx.Done():
			return authErrorMsg{error: "Authentication cancelled"}

		default:
			return authWaitMsg{start: start}
		}
	}
}

// listenForMessages waits for incoming messages from WhatsApp
func (m Model) listenForMessages() tea.Cmd {
	return func() tea.Msg {
		select {
		case msgEvent := <-m.waClient.MessageEvents:
			if msgEvent != nil {
				return waEventMsg{message: *msgEvent}
			}

		case <-m.waClient.ConnectionEvents:
			return connectionStatusMsg{connected: true, reason: "connected"}

		case <-m.waClient.DisconnectEvents:
			return connectionStatusMsg{connected: false, reason: "disconnected"}

		case <-m.ctx.Done():
			return nil
		}

		// Continue listening
		return m.listenForMessages()()
	}
}

// ---- bridge commands ----

func (m Model) loadChatsCmd() tea.Cmd {
	client := m.waClient
	return func() tea.Msg {
		contacts, err := client.GetContactsFromDatabase()
		return chatsLoadedMsg{contacts: contacts, err: err}
	}
}

func (m Model) loadMessagesCmd(jid string) tea.Cmd {
	client := m.waClient
	return func() tea.Msg {
		msgs, err := client.GetMessagesFromDatabase(jid, messageLimit)
		return messagesLoadedMsg{jid: jid, messages: msgs, err: err}
	}
}

func (m Model) pollUpdatesCmd(after int64, delay time.Duration) tea.Cmd {
	client := m.waClient
	return tea.Tick(delay, func(time.Time) tea.Msg {
		cursor, msgs, err := client.GetUpdates(after)
		return updatesMsg{after: after, cursor: cursor, messages: msgs, err: err}
	})
}

func (m Model) markReadCmd(jid string) tea.Cmd {
	client := m.waClient
	return func() tea.Msg {
		return markedReadMsg{jid: jid, err: client.MarkRead(jid)}
	}
}

// notifyCmd plays one sound and shows up to maxDesktopToasts desktop notifications.
func notifyCmd(msgs []types.Message) tea.Cmd {
	return func() tea.Msg {
		notifySound()
		for i, msg := range msgs {
			if i == maxDesktopToasts {
				break
			}
			title := SanitizeLine(msg.ChatName)
			if title == "" || title == msg.ChatJID {
				title = FormatPeerLabel(msg.ChatJID)
			}
			subtitle := ""
			if strings.HasSuffix(msg.ChatJID, "@g.us") {
				subtitle = SanitizeLine(msg.SenderName)
				if subtitle == "" {
					subtitle = FormatPeerLabel(msg.From)
				}
			}
			notifyDesktop(title, subtitle, SanitizeLine(MessageBody(msg)))
		}
		return nil
	}
}

// ---- update ----

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Every update reads the clock, so it is right again as soon as anything
	// happens (a key, a message) after the computer wakes from sleep
	m.now = m.timeNow()
	next, cmd := m.update(msg)
	if next.mode != "login" {
		next.refreshChat()
	}
	return next, cmd
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.KeyMsg:
		return m.handleKeyPress(msg)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.updateLayout()
		return m, nil

	case errorMsg:
		m.err = msg.error
		m.flash = "✗ " + msg.error.Error()
		return m, nil

	case connectionStatusMsg:
		m.connected = msg.connected
		if m.connected {
			m.statusBar = "🟢 Connected"
		} else {
			m.statusBar = "🔴 Disconnected: " + msg.reason
		}
		return m, nil

	case qrCodeMsg:
		// Received QR code from WhatsApp client
		m.qrCode = msg.code
		m.authenticated = false
		m.mode = "login"
		m.statusBar = "🟡 Waiting for QR scan..."
		if !msg.start.IsZero() {
			m.authStartTime = msg.start
		}
		// Continue listening for auth completion (don't restart connection)
		return m, m.pollForAuthEvent(m.authStartTime)

	case authCompleteMsg:
		// Authentication successful
		m.authenticated = true
		m.clientID = msg.jid
		if m.mode == "login" {
			m.mode = "normal"
		}
		m.statusBar = "🟢 Authenticated"
		m.input.Focus()
		m.chatsAsked = time.Now()
		cmds := []tea.Cmd{m.loadChatsCmd(), m.listenForMessages()}
		if !m.polling {
			m.polling = true
			cmds = append(cmds, m.pollUpdatesCmd(-1, 100*time.Millisecond))
		}
		return m, tea.Batch(cmds...)

	case authErrorMsg:
		// Authentication failed
		m.authenticated = false
		m.authErr = msg.error
		m.mode = "login"
		m.statusBar = "🔴 Auth Failed: " + msg.error
		// Retry authentication after a delay
		return m, tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
			return m.startAuthCmd()()
		})

	case authWaitMsg:
		// Continue polling for auth events, keeping this attempt's start time
		start := msg.start
		if start.IsZero() {
			start = time.Now()
		}
		m.authStartTime = start
		return m, tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
			return m.pollForAuthEvent(start)()
		})

	case clockMsg:
		return m, clockCmd(m.now)

	case tickMsg:
		if !m.authenticated && time.Now().Unix()%10 < 3 {
			return m, nil
		}
		return m, tea.Tick(time.Second*2, func(t time.Time) tea.Msg {
			return tickMsg{}
		})

	case messageSentMsg:
		if msgs, exists := m.messages[msg.jid]; exists {
			for i := range msgs {
				if msgs[i].ID == msg.msgID {
					msgs[i].Delivered = true
				}
			}
		}
		return m, nil

	case waEventMsg:
		// Incoming message pushed by a direct (non-bridge) client
		message := msg.message
		m.messages[message.From] = append(m.messages[message.From], message)
		if message.From == m.activeChat {
			m.followBottom = true
		}
		return m, m.listenForMessages()

	case chatsLoadedMsg:
		if msg.err != nil {
			m.flash = "✗ Could not load chats: " + msg.err.Error()
			return m, nil
		}
		m.live = true
		m.setContacts(msg.contacts)
		if m.mode == "login" {
			m.mode = "normal"
		}
		return m, nil

	case messagesLoadedMsg:
		if msg.err != nil {
			if _, ok := m.messages[msg.jid]; !ok {
				m.messages[msg.jid] = []types.Message{}
			}
			m.flash = "✗ Could not load messages: " + msg.err.Error()
			return m, nil
		}
		if msg.messages == nil {
			msg.messages = []types.Message{}
		}
		m.messages[msg.jid] = m.withUploads(msg.jid, msg.messages)
		return m, nil

	case fileSentMsg:
		return m.fileSent(msg)

	case forwardedMsg:
		return m.forwarded(msg)

	case updatesMsg:
		return m.handleUpdates(msg)

	case markedReadMsg:
		if msg.err == nil {
			m.setUnread(msg.jid, 0)
		}
		return m, nil

	case mediaDownloadedMsg:
		if msg.err != nil {
			m.flash = "✗ Download failed: " + msg.err.Error()
			return m, nil
		}
		m.mediaPaths[msg.msgID] = msg.path
		m.lastDownload = msg.path
		m.flash = "✓ Saved " + msg.path + " — Ctrl+O to open"
		return m, nil

	case mentionsLoadedMsg:
		m.mentions.loading = false
		if msg.err != nil {
			m.flash = "✗ Could not load mentions: " + msg.err.Error()
			return m, nil
		}
		m.mentions.items = msg.items
		m.reselect(m.activeChat)
		return m, nil
	}

	return m, nil
}

// handleUpdates reacts to new messages from the bridge feed: refresh the chat list
// and the open chat, notify about messages in other chats, and schedule the next poll.
func (m Model) handleUpdates(msg updatesMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.connected = false
		return m, m.pollUpdatesCmd(msg.after, pollRetryInterval)
	}
	m.connected = true
	m.updateCursor = msg.cursor
	next := m.pollUpdatesCmd(msg.cursor, pollInterval)
	if msg.after < 0 || len(msg.messages) == 0 {
		// A mute or unmute on the phone sends no message: pick it up anyway
		if m.live && time.Since(m.chatsAsked) >= chatsRefresh {
			m.chatsAsked = time.Now()
			cmds := []tea.Cmd{next, m.loadChatsCmd()}
			if m.listOpts.Filter == FilterMentions {
				cmds = append(cmds, m.loadMentionsCmd())
			}
			return m, tea.Batch(cmds...)
		}
		return m, next
	}

	m.chatsAsked = time.Now()
	cmds := []tea.Cmd{next, m.loadChatsCmd()}
	activeTouched, activeIncoming, toNotify := splitUpdates(msg.messages, m.activeChat, time.Now())
	groupIncoming := false
	for _, um := range msg.messages {
		if !SameChat(um.ChatJID, m.activeChat) {
			// Cached history for other chats is stale; it reloads when opened
			delete(m.messages, um.ChatJID)
		}
		if !um.IsOwn && strings.HasSuffix(um.ChatJID, "@g.us") {
			groupIncoming = true
		}
		if mentionsYou(um) && !m.hasMention(um) {
			m.mentions.items = append([]types.Message{um}, m.mentions.items...)
		}
	}
	if groupIncoming && m.listOpts.Filter == FilterMentions {
		// The bridge flags a mention, and names a quote's author, just after it
		// stores the message: ask again rather than trust this first look
		cmds = append(cmds, m.loadMentionsCmd())
	}
	if activeTouched {
		cmds = append(cmds, m.loadMessagesCmd(m.activeChat))
		if m.chatPane.AtBottom() {
			m.followBottom = true
		}
		if activeIncoming && m.mode == "input" {
			cmds = append(cmds, m.markReadCmd(m.activeChat))
		}
	}
	if len(toNotify) > 0 {
		cmds = append(cmds, notifyCmd(toNotify))
	}
	return m, tea.Batch(cmds...)
}

// splitUpdates classifies new messages: whether the open chat changed (and got an
// incoming message), and which messages deserve a notification. Like your phone,
// that is an incoming message in another chat, unless the chat is muted on your
// phone or it is a status update or a channel post (those are never notified);
// and it must be recent enough not to be a history-sync replay.
func splitUpdates(msgs []types.Message, activeChat string, now time.Time) (activeTouched, activeIncoming bool, toNotify []types.Message) {
	for _, um := range msgs {
		if SameChat(um.ChatJID, activeChat) {
			activeTouched = true
			if !um.IsOwn {
				activeIncoming = true
			}
			continue
		}
		if !um.IsOwn && !um.ChatMuted && !isUpdatesChat(um.ChatJID) && now.Sub(um.Timestamp) < notifyWindow {
			toNotify = append(toNotify, um)
		}
	}
	return activeTouched, activeIncoming, toNotify
}

// ---- keys ----
//
// Every action has a key that Chromebook, Mac, Windows and compact (75%, 65%)
// keyboards all have: letters, space, Enter, Esc, Tab, the arrows and
// Ctrl+letter. F2, PgUp/PgDn, Home/End and Ctrl/Alt+arrows are only extras:
// Chromebooks have no F-keys, PgUp/PgDn or Home/End, compact keyboards and Mac
// laptops hide them behind Fn, macOS takes Ctrl+↑/↓ for Mission Control and
// ChromeOS can turn Alt+↑/↓ into PgUp/PgDn.
//
//	browsing  ↑/↓ j/k chats · space/b page · ctrl+d/u half page · g/G oldest/newest
//	          K/J pick a message · tab/enter write · / search · t theme · ? help · q quit
//	          → focus the messages: ↑/↓ j/k pick one · d download it · ← or esc back
//	          a attach a file: type or paste its path, tab complete, enter choose,
//	            then a caption, tab as a document, enter send
//	          f forward the picked (or newest) message: type to find chats, tab
//	            mark up to 5, enter send
//	writing   enter send · ↑/↓ pick the message to reply to · esc back

// isOlderKey picks an older message to reply to: ↑ while typing (the message
// box is one line, so ↑/↓ have nothing else to do there), K outside it.
func isOlderKey(key, mode string) bool {
	return pickKey(key, mode, "up", "K")
}

// isNewerKey picks a newer message to reply to: ↓ while typing, J outside it.
func isNewerKey(key, mode string) bool {
	return pickKey(key, mode, "down", "J")
}

func pickKey(key, mode, arrow, letter string) bool {
	switch key {
	case "ctrl+" + arrow, "alt+" + arrow:
		return true
	case arrow:
		return mode == "input"
	case letter:
		return mode != "input"
	}
	return false
}

func (m Model) handleKeyPress(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()

	// Ctrl+C always quits; q quits outside of text entry
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.mode == "login" {
		if key == "q" {
			return m, tea.Quit
		}
		return m, nil
	}

	m.flash = ""

	if m.help {
		switch key {
		case "?", "esc", "q", "enter":
			m.help = false
		}
		return m, nil
	}
	if m.picker.open {
		return m.handlePickerKey(key)
	}
	if m.finder.open {
		return m.handleFinderKey(msg)
	}
	if m.attach.open {
		return m.handleAttachKey(msg)
	}
	if m.forward.open {
		return m.handleForwardKey(msg)
	}
	switch {
	case key == "ctrl+k":
		return m.openFinder(), nil
	case key == "f2":
		return m.openPicker(), nil
	case key == "ctrl+o":
		m.openDownloaded()
		return m, nil
	case isOlderKey(key, m.mode):
		m.movePick(-1)
		return m, nil
	case isNewerKey(key, m.mode):
		m.movePick(1)
		return m, nil
	}

	if m.mode == "input" {
		return m.handleInputKey(msg)
	}
	return m.handleNormalKey(key)
}

func (m Model) handleInputKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	// Handle navigation when a mention candidate list is active
	switch msg.String() {
	case "enter":
		text := m.input.Value()
		if strings.TrimSpace(text) == "" {
			return m, nil
		}
		cmd := m.sendMessage(text)
		m.input.SetValue("")
		delete(m.drafts, m.activeChat)
		// Clear mention state after sending
		m.mentionCandidates = nil
		m.mentionSel = -1
		m.mentionBuffer = ""
		return m, cmd
	case "esc":
		if m.replyToID != "" {
			m.replyToID = ""
			return m, nil
		}
		m.saveDraft()
		m.mode = "normal"
		m.input.Blur()
		return m, nil
	case "up", "down":
		if len(m.mentionCandidates) > 0 {
			if msg.String() == "up" && m.mentionSel > 0 {
				m.mentionSel--
			} else if msg.String() == "down" && m.mentionSel < len(m.mentionCandidates)-1 {
				m.mentionSel++
			}
			return m, nil
		}
	case "tab":
		if len(m.mentionCandidates) > 0 {
			sel := m.mentionCandidates[m.mentionSel]
			text := m.input.Value()
			lastAt := strings.LastIndex(text, "@")
			if lastAt >= 0 {
				endIdx := lastAt + 1
				for endIdx < len(text) && text[endIdx] != ' ' && text[endIdx] != '\t' && text[endIdx] != '\r' && text[endIdx] != '\n' {
					endIdx++
				}
				newText := text[:lastAt] + "@" + sel.Name + " "
				if endIdx < len(text) {
					newText += text[endIdx:]
				}
				m.input.SetValue(newText)
			}
			// clear mention state
			m.mentionCandidates = nil
			m.mentionSel = -1
			m.mentionBuffer = ""
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	// After updating, maintain mention state based on current input
	text := m.input.Value()
	lastAt := strings.LastIndex(text, "@")
	if lastAt >= 0 {
		endIdx := lastAt + 1
		for endIdx < len(text) && text[endIdx] != ' ' && text[endIdx] != '\t' && text[endIdx] != '\r' && text[endIdx] != '\n' {
			endIdx++
		}
		prefix := text[lastAt+1 : endIdx]
		if prefix != "" {
			m.mentionBuffer = prefix
			m.mentionCandidates = m.findMentionCandidates(prefix)
			if len(m.mentionCandidates) > 0 && m.mentionSel == -1 {
				m.mentionSel = 0
			}
		} else {
			m.mentionBuffer = ""
			m.mentionCandidates = nil
			m.mentionSel = -1
		}
	} else {
		m.mentionBuffer = ""
		m.mentionCandidates = nil
		m.mentionSel = -1
	}
	return m, cmd
}

func (m Model) handleNormalKey(key string) (Model, tea.Cmd) {
	visible := m.visibleChats()

	if m.previewFocus && m.handlePreviewKey(key) {
		return m, nil
	}

	switch key {
	case "right":
		if m.activeChat != "" {
			m.focusPreview()
		}

	case "q":
		return m, tea.Quit

	case "/":
		return m.openFinder(), nil

	case "?":
		m.help = true

	case "t":
		return m.openPicker(), nil

	case "j", "down":
		if m.sidebar.selectedIdx < len(visible)-1 {
			m.sidebar.selectedIdx++
			return m, m.selectContact()
		}

	case "k", "up":
		if m.sidebar.selectedIdx > 0 {
			m.sidebar.selectedIdx--
			return m, m.selectContact()
		}

	case "n":
		_, _, page, totalPages := PageBounds(len(visible), m.sidebar.currentPage, m.sidebar.pageSize)
		if page < totalPages-1 {
			m.sidebar.selectedIdx = (page + 1) * m.sidebar.pageSize
			return m, m.selectContact()
		}

	case "p":
		_, _, page, _ := PageBounds(len(visible), m.sidebar.currentPage, m.sidebar.pageSize)
		if page > 0 {
			m.sidebar.selectedIdx = (page - 1) * m.sidebar.pageSize
			return m, m.selectContact()
		}

	case "1", "2", "3", "4", "5", "6", "7":
		m.listOpts.Filter = filterKeys[key]
		m.reselect(m.activeChat)
		if key == "5" {
			m.mentions.loading = true
			return m, m.loadMentionsCmd()
		}

	case "u":
		m.listOpts.UnreadOnly = !m.listOpts.UnreadOnly
		m.reselect(m.activeChat)

	case "o":
		m.listOpts.Sort = m.listOpts.Sort.Next()
		m.reselect(m.activeChat)

	case "r":
		if !m.live {
			m.flash = "Reload needs the bridge — showing sample data"
			return m, nil
		}
		m.flash = "↻ Reloading chats..."
		cmds := []tea.Cmd{m.loadChatsCmd()}
		if m.listOpts.Filter == FilterMentions {
			m.mentions.loading = true
			cmds = append(cmds, m.loadMentionsCmd())
		}
		if m.activeChat != "" {
			cmds = append(cmds, m.loadMessagesCmd(m.activeChat))
		}
		return m, tea.Batch(cmds...)

	case "d":
		return m, m.downloadCmd()

	case "a":
		return m.openAttach()

	case "f":
		return m.openForward()

	case "esc":
		m.replyToID = ""
		m.highlightID = ""

	// Scrolling the open chat needs no PgUp/PgDn or Home/End keys
	case " ", "pgdown":
		m.chatPane.PageDown()
		m.followBottom = m.chatPane.AtBottom()

	case "b", "pgup":
		m.chatPane.PageUp()
		m.followBottom = false

	case "ctrl+d":
		m.chatPane.HalfPageDown()
		m.followBottom = m.chatPane.AtBottom()

	case "ctrl+u":
		m.chatPane.HalfPageUp()
		m.followBottom = false

	case "G", "end":
		m.chatPane.GotoBottom()
		m.followBottom = true

	case "g", "home":
		m.chatPane.GotoTop()
		m.followBottom = false

	case "enter", "tab":
		var cmd tea.Cmd
		if sel := m.selectedJID(); sel != "" && sel != m.activeChat {
			cmd = m.openChat(sel)
		}
		if m.activeChat == "" {
			return m, cmd
		}
		if c, ok := m.contacts[m.activeChat]; ok && c.Unread > 0 && m.live {
			cmd = tea.Batch(cmd, m.markReadCmd(m.activeChat))
		}
		if note := readOnlyNote(m.activeChat); note != "" {
			m.flash = note
			return m, cmd
		}
		m.previewFocus = false // writing has its own focus; the pick stays the reply target
		m.mode = "input"
		m.input.Focus()
		return m, cmd
	}

	return m, nil
}

func (m *Model) findMentionCandidates(prefix string) []types.Contact {
	var out []types.Contact
	for _, c := range m.contacts {
		if strings.HasPrefix(strings.ToLower(c.Name), strings.ToLower(prefix)) {
			out = append(out, c)
		}
	}
	return out
}

// ---- chat list ----

// visibleChats is the chat list after the current filter, unread toggle and sort.
func (m Model) visibleChats() []types.Contact {
	contacts := m.sidebar.contacts
	if m.listOpts.Filter == FilterMentions {
		latest := make(map[string]types.Message)
		for _, msg := range m.mentions.items {
			if !mentionsYou(msg) {
				continue
			}
			current, ok := latest[msg.ChatJID]
			if !ok || msg.Timestamp.After(current.Timestamp) {
				latest[msg.ChatJID] = msg
			}
		}
		contacts = make([]types.Contact, 0, len(latest))
		for _, c := range m.sidebar.contacts {
			msg, ok := latest[c.JID]
			if !ok || !c.IsGroup || inUpdatesList(c) {
				continue
			}
			c.LastMsg = MessageBody(msg)
			if !msg.MentionedMe {
				c.LastMsg = "↪ " + c.LastMsg // a reply to your message
			}
			c.LastMessageTime = msg.Timestamp
			contacts = append(contacts, c)
		}
	}
	return FilterSortChats(contacts, m.listOpts)
}

// hasMention reports whether msg is already in the Mentions filter's list.
func (m Model) hasMention(msg types.Message) bool {
	for _, item := range m.mentions.items {
		if item.ID == msg.ID && item.ChatJID == msg.ChatJID {
			return true
		}
	}
	return false
}

// mentionsYou reports whether a message puts its group in the Mentions filter,
// like the @ WhatsApp shows on a group: someone else's message there that
// @mentions you or everyone, or replies to one of yours.
func mentionsYou(msg types.Message) bool {
	return !msg.IsOwn && strings.HasSuffix(msg.ChatJID, "@g.us") && (msg.MentionedMe || msg.QuotedOwn)
}

// selectedJID is the JID of the highlighted chat in the sidebar, or "".
func (m Model) selectedJID() string {
	visible := m.visibleChats()
	if m.sidebar.selectedIdx >= 0 && m.sidebar.selectedIdx < len(visible) {
		return visible[m.sidebar.selectedIdx].JID
	}
	return ""
}

// reselect moves the selection to jid if it is visible, otherwise clamps it.
func (m *Model) reselect(jid string) {
	visible := m.visibleChats()
	if idx := indexOfJID(visible, jid); idx >= 0 {
		m.sidebar.selectedIdx = idx
	} else if m.sidebar.selectedIdx >= len(visible) {
		m.sidebar.selectedIdx = len(visible) - 1
	}
	if m.sidebar.selectedIdx < 0 {
		m.sidebar.selectedIdx = 0
	}
	m.syncPage()
}

func (m *Model) syncPage() {
	if m.sidebar.pageSize <= 0 {
		m.sidebar.pageSize = 10
	}
	m.sidebar.currentPage = m.sidebar.selectedIdx / m.sidebar.pageSize
}

// selectContact opens the highlighted chat (j/k preview it straight away).
func (m *Model) selectContact() tea.Cmd {
	m.syncPage()
	jid := m.selectedJID()
	if jid == "" {
		return nil
	}
	return m.openChat(jid)
}

// openChat switches the conversation, saving the old draft and restoring the new one.
func (m *Model) openChat(jid string) tea.Cmd {
	if jid == m.activeChat {
		return nil
	}
	if m.activeChat != "" {
		m.saveDraft()
	}
	m.activeChat = jid
	m.input.SetValue(m.drafts[jid])
	m.input.CursorEnd()
	m.previewFocus = false
	m.replyToID = ""
	m.highlightID = ""
	m.scrollToID = ""
	m.followBottom = true

	if m.live {
		return m.loadMessagesCmd(jid)
	}
	if _, exists := m.messages[jid]; !exists {
		m.messages[jid] = []types.Message{}
	}
	return nil
}

func (m *Model) saveDraft() {
	if m.activeChat == "" {
		return
	}
	if v := m.input.Value(); strings.TrimSpace(v) != "" {
		m.drafts[m.activeChat] = v
	} else {
		delete(m.drafts, m.activeChat)
	}
}

func (m *Model) setUnread(jid string, n int) {
	if c, ok := m.contacts[jid]; ok {
		c.Unread = n
		m.contacts[jid] = c
	}
	for i := range m.sidebar.contacts {
		if m.sidebar.contacts[i].JID == jid {
			m.sidebar.contacts[i].Unread = n
		}
	}
}

// ---- conversation ----

func indexOfMessage(msgs []types.Message, id string) int {
	if id == "" {
		return -1
	}
	for i, msg := range msgs {
		if msg.ID == id {
			return i
		}
	}
	return -1
}

// focusPreview moves focus to the open chat's messages and picks the newest one,
// unless a message is already picked.
func (m *Model) focusPreview() {
	m.previewFocus = true
	if indexOfMessage(m.messages[m.activeChat], m.replyToID) < 0 {
		m.movePick(-1)
	}
}

// handlePreviewKey handles the keys that act differently while the messages
// have the focus, and reports whether it did. Every other key works as usual.
func (m *Model) handlePreviewKey(key string) bool {
	switch key {
	case "left":
		m.previewFocus = false // the pick stays, for d or Tab
	case "esc":
		m.previewFocus = false
		m.replyToID, m.highlightID = "", ""
	case "right":
	case "up", "k":
		m.movePick(-1)
	case "down", "j":
		// Stay on the newest message rather than dropping the pick
		msgs := m.messages[m.activeChat]
		if idx := indexOfMessage(msgs, m.replyToID); idx < 0 {
			m.movePick(-1)
		} else if idx < len(msgs)-1 {
			m.movePick(1)
		}
	default:
		return false
	}
	return true
}

// movePick moves the reply/quote target: delta -1 is older, +1 newer. Moving past
// the newest message clears the selection.
func (m *Model) movePick(delta int) {
	msgs := m.messages[m.activeChat]
	if m.activeChat == "" || len(msgs) == 0 {
		return
	}
	idx := indexOfMessage(msgs, m.replyToID)
	switch {
	case idx == -1 && delta < 0:
		idx = len(msgs) - 1
	case idx == -1:
		return
	default:
		idx += delta
	}
	if idx >= len(msgs) {
		m.replyToID = ""
		m.followBottom = true
		return
	}
	if idx < 0 {
		idx = 0
	}
	m.replyToID = msgs[idx].ID
	m.scrollToID = m.replyToID
	m.followBottom = false
}

// Why the chats in Updates can't be written in.
const (
	statusReadOnly  = "Status updates are read-only: reply to someone in your chat with them"
	channelReadOnly = "Channels are read-only: only the channel's admins can post"
)

// readOnlyNote says why jid can't be written in, or "" if it can. Sending in the
// status chat would post a status to all your contacts; a channel takes posts
// only from its admins.
func readOnlyNote(jid string) string {
	switch {
	case isStatusChat(jid):
		return statusReadOnly
	case isChannelChat(jid):
		return channelReadOnly
	}
	return ""
}

func parseMentions(text string) []string {
	re := regexp.MustCompile(`@([\w]+)`)
	matches := re.FindAllStringSubmatch(text, -1)
	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, m[1])
	}
	return names
}

func (m *Model) hasContactWithName(name string) bool {
	for _, c := range m.contacts {
		if strings.EqualFold(c.Name, name) {
			return true
		}
	}
	return false
}

func (m *Model) addContact(name string) {
	jid := strings.ReplaceAll(strings.ToLower(name), " ", "_") + "@unknown.watui"
	c := types.Contact{JID: jid, Name: name}
	m.contacts[jid] = c
	m.sidebar.contacts = append(m.sidebar.contacts, c)
}

func (m *Model) sendMessage(text string) tea.Cmd {
	if m.activeChat == "" {
		return nil
	}
	if note := readOnlyNote(m.activeChat); note != "" {
		m.flash = note
		return nil
	}

	replyToID := m.replyToID
	quoted, quotedFrom, quotedOwn := "", "", false
	if idx := indexOfMessage(m.messages[m.activeChat], replyToID); idx >= 0 {
		picked := m.messages[m.activeChat][idx]
		quoted, quotedOwn = MessageBody(picked), picked.IsOwn
		if !picked.IsOwn {
			quotedFrom = m.senderLabel(picked)
		}
	}

	// Create optimistic local message (not yet delivered)
	id := fmt.Sprintf("msg_%d", time.Now().UnixNano())
	msg := types.Message{
		ID:         id,
		From:       m.clientID,
		Text:       text,
		Timestamp:  time.Now(),
		Delivered:  false,
		Read:       true,
		IsOwn:      true,
		ChatJID:    m.activeChat,
		QuotedText: quoted,
		QuotedFrom: quotedFrom,
		QuotedOwn:  quotedOwn,
	}

	m.messages[m.activeChat] = append(m.messages[m.activeChat], msg)
	for _, name := range parseMentions(text) {
		if !m.hasContactWithName(name) {
			m.addContact(name)
		}
	}
	m.replyToID = ""
	m.followBottom = true

	// Return a command that performs the send and reports the result
	chatJID := m.activeChat
	client := m.waClient
	return func() tea.Msg {
		var success bool
		var responseMsg string
		var err error
		if replyToID != "" {
			success, responseMsg, err = client.SendReply(chatJID, text, replyToID)
		} else {
			success, responseMsg, err = client.SendMessage(chatJID, text)
		}
		if err != nil {
			return errorMsg{error: fmt.Errorf("failed to send message: %w", err), context: "sending message"}
		}
		if !success {
			return errorMsg{error: fmt.Errorf("send failed: %s", responseMsg), context: "sending message"}
		}
		return messageSentMsg{msgID: id, jid: chatJID}
	}
}

// mediaTarget is the picked message if it has media, else the newest media message.
func (m Model) mediaTarget() (types.Message, bool) {
	msgs := m.messages[m.activeChat]
	if idx := indexOfMessage(msgs, m.replyToID); idx >= 0 && msgs[idx].MediaType != "" {
		return msgs[idx], true
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].MediaType != "" && msgs[i].ID != "" {
			return msgs[i], true
		}
	}
	return types.Message{}, false
}

func (m *Model) downloadCmd() tea.Cmd {
	if m.activeChat == "" {
		return nil
	}
	// With the messages focused, d is for the picked message only
	if picked, ok := m.replyTarget(); ok && m.previewFocus && picked.MediaType == "" {
		m.flash = "No media in this message"
		return nil
	}
	target, ok := m.mediaTarget()
	if !ok {
		m.flash = "No media in this chat (→ then ↑↓ to pick a message)"
		return nil
	}
	if target.ViewOnce {
		m.flash = "View-once media opens only on your phone"
		return nil
	}
	if path, done := m.mediaPaths[target.ID]; done {
		m.lastDownload = path
		m.flash = "Already saved " + path + " — Ctrl+O to open"
		return nil
	}
	if !m.live {
		m.flash = "Media download needs the bridge"
		return nil
	}

	m.flash = "⬇ Downloading " + MediaLabel(target.MediaType) + "..."
	client, chat, dir := m.waClient, m.activeChat, m.downloadDir
	if dir == "" {
		dir = config.DefaultConfig().DownloadDir
	}
	return func() tea.Msg {
		ok, filename, path, err := client.DownloadMedia(target.ID, chat)
		if err != nil {
			return mediaDownloadedMsg{msgID: target.ID, err: err}
		}
		if !ok || path == "" {
			return mediaDownloadedMsg{msgID: target.ID, err: fmt.Errorf("the bridge could not download this media")}
		}
		// Copy next to your other downloads; keep the bridge path if that fails
		// (for example when the bridge runs on another machine).
		if dest, err := copyIntoDir(path, dir, filename); err == nil {
			path = dest
		}
		return mediaDownloadedMsg{msgID: target.ID, path: path}
	}
}

// copyIntoDir copies src into dir (created if needed) and returns the new path.
func copyIntoDir(src, dir, name string) (string, error) {
	if name == "" {
		name = filepath.Base(src)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := filepath.Base(name)
	dest := filepath.Join(dir, base)
	if abs, err := filepath.Abs(src); err == nil {
		if absDest, err := filepath.Abs(dest); err == nil && abs == absDest {
			return dest, nil
		}
	}

	// Never overwrite a different file with the same name ("image_<time>.jpg" can
	// repeat): number the copy instead, and reuse a copy of this same file
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; ; i++ {
		if _, err := os.Lstat(dest); os.IsNotExist(err) {
			break
		}
		if same, _ := sameContent(src, dest); same {
			return dest, nil
		}
		if i > 999 {
			return "", fmt.Errorf("too many files named %s in %s", base, dir)
		}
		dest = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
	}

	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return "", err
	}
	return dest, out.Close()
}

// sameContent reports whether two files hold the same bytes.
func sameContent(a, b string) (bool, error) {
	fa, err := os.Open(a)
	if err != nil {
		return false, err
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false, err
	}
	defer fb.Close()
	if sa, err := fa.Stat(); err != nil {
		return false, err
	} else if sb, err := fb.Stat(); err != nil || sa.Size() != sb.Size() || !sb.Mode().IsRegular() {
		return false, err
	}
	bufA, bufB := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		na, errA := io.ReadFull(fa, bufA)
		nb, errB := io.ReadFull(fb, bufB)
		if na != nb || string(bufA[:na]) != string(bufB[:nb]) {
			return false, nil
		}
		endA := errA == io.EOF || errA == io.ErrUnexpectedEOF
		endB := errB == io.EOF || errB == io.ErrUnexpectedEOF
		switch {
		case endA || endB:
			return endA && endB, nil
		case errA != nil:
			return false, errA
		case errB != nil:
			return false, errB
		}
	}
}

func (m *Model) openDownloaded() {
	path := m.mediaPaths[m.replyToID]
	if path == "" {
		path = m.lastDownload
	}
	if path == "" {
		m.flash = "Nothing downloaded yet — press d on a media message"
		return
	}
	if openFile(path) {
		m.flash = "Opened " + path
	} else {
		m.flash = "✗ Could not open " + path
	}
}

// ---- fuzzy finder ----

func (m Model) openFinder() Model {
	m.finder.open = true
	m.finder.returnMode = m.mode
	m.finder.items = buildFinderItems(m.sidebar.contacts, m.activeChat, m.messages[m.activeChat], m.senderLabel)
	m.finder.input.SetValue("")
	m.finder.input.Focus()
	m.finder.results = filterFinderItems(m.finder.items, "")
	m.finder.selected = 0
	m.input.Blur()
	return m
}

func (m *Model) closeFinder() {
	m.finder.open = false
	m.finder.input.Blur()
	m.mode = m.finder.returnMode
	if m.mode == "input" {
		m.input.Focus()
	}
}

func (m Model) handleFinderKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+k":
		m.closeFinder()
		return m, nil
	case "up", "ctrl+p":
		if m.finder.selected > 0 {
			m.finder.selected--
		}
		return m, nil
	case "down", "ctrl+n":
		if m.finder.selected < len(m.finder.results)-1 {
			m.finder.selected++
		}
		return m, nil
	case "enter":
		if len(m.finder.results) == 0 {
			return m, nil
		}
		item := m.finder.results[m.finder.selected]
		m.closeFinder()
		return m, m.jumpTo(item)
	}

	var cmd tea.Cmd
	m.finder.input, cmd = m.finder.input.Update(msg)
	m.finder.results = filterFinderItems(m.finder.items, m.finder.input.Value())
	m.finder.selected = 0
	return m, cmd
}

// jumpTo opens a finder result: a chat, or a message in the open chat.
func (m *Model) jumpTo(item finderItem) tea.Cmd {
	m.selectChatForJID(item.chatJID)
	cmd := m.openChat(item.chatJID)
	if item.kind == finderMessage {
		m.highlightID = item.msgID
		m.scrollToID = item.msgID
		m.followBottom = false
	}
	return cmd
}

func (m *Model) selectChatForJID(jid string) {
	if indexOfJID(m.visibleChats(), jid) == -1 {
		m.listOpts.Filter = FilterAll
		c, ok := m.contacts[jid]
		if !ok {
			c = types.Contact{JID: jid}
		}
		// All leaves out updates, and every filter but Archived leaves out archived chats
		switch {
		case c.IsArchived:
			m.listOpts.Filter = FilterArchived
		case inUpdatesList(c):
			m.listOpts.Filter = FilterUpdates
		}
		m.listOpts.UnreadOnly = false
	}
	m.reselect(jid)
}

// ---- theme picker ----

func (m Model) openPicker() Model {
	m.picker.open = true
	m.picker.selected = paletteIndex(m.themeID)
	return m
}

func (m Model) handlePickerKey(key string) (Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if m.picker.selected > 0 {
			m.picker.selected--
		}
		ApplyPalette(Palettes[m.picker.selected]) // live preview
	case "down", "j":
		if m.picker.selected < len(Palettes)-1 {
			m.picker.selected++
		}
		ApplyPalette(Palettes[m.picker.selected])
	case "enter":
		p := Palettes[m.picker.selected]
		ApplyPalette(p)
		m.themeID = p.ID
		m.picker.open = false
		if m.settingsPath != "" {
			if err := config.SaveSettings(m.settingsPath, config.Settings{Theme: p.ID}); err != nil {
				m.flash = "✗ Theme applied but not saved: " + err.Error()
				return m, nil
			}
			m.flash = "✓ Theme " + p.Label + " saved to " + m.settingsPath
		} else {
			m.flash = "✓ Theme " + p.Label
		}
	case "esc", "f2", "t", "q":
		ApplyPalette(PaletteByID(m.themeID)) // revert the preview
		m.picker.open = false
	}
	return m, nil
}
