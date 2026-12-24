package ui

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mdp/qrterminal"
	"github.com/sanjeevik89/watui/internal/config"
	"github.com/sanjeevik89/watui/internal/notify"
	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/sanjeevik89/watui/pkg/types"
)

// appVersion is shown in the status bar.
const appVersion = "v0.7.0"

const (
	pollInterval      = 2 * time.Second // live update polling while the bridge is healthy
	pollRetryInterval = 5 * time.Second // back-off after a failed poll
	notifyWindow      = 2 * time.Minute // only notify for messages newer than this (skips history sync)
	maxDesktopToasts  = 3               // per poll batch
	messageLimit      = 50              // messages fetched per chat
	sidebarWidth      = 30              // sidebar width inside its border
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

type messageSentMsg struct {
	msgID string
	jid   string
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

// themePickerState backs the colour theme modal (F2).
type themePickerState struct {
	open     bool
	selected int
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
	err      error
	helpText string
	qrCode   string // Current QR code to display
	flash    string // one-line feedback (download saved, errors); cleared on the next key

	// Chat list view: filter (1/2/3), unread-only (u), sort (o)
	listOpts ChatListOptions

	// Conversation state
	drafts       map[string]string // unsent input per chat, restored when you come back
	replyToID    string            // message quoted by the next send (Ctrl+↑/↓ to pick)
	highlightID  string            // message highlighted by a finder jump
	scrollToID   string            // one-shot: scroll this message into view
	followBottom bool              // keep the transcript pinned to the newest message

	// Media
	mediaPaths   map[string]string // message ID -> downloaded file
	lastDownload string
	downloadDir  string

	// Modals
	finder finderState
	picker themePickerState

	// Theme and persisted settings
	themeID      string
	settingsPath string

	// Live bridge data (as opposed to offline samples) enables polling and read receipts
	live         bool
	polling      bool
	updateCursor int64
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
		BridgeURL: "http://localhost:8080",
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
	fi.Prompt = "🔎 "

	// Initialize viewport for chat display
	vp := viewport.New(80, 20)

	// Create WhatsApp bridge client
	waClient := whatsapp.NewBridgeClient(cfg.BridgeURL)
	if waClient == nil {
		return Model{}, fmt.Errorf("failed to create WhatsApp bridge client")
	}

	// Theme: saved setting, then config, then the default palette
	themeID := cfg.Theme
	if cfg.SettingsPath != "" {
		if saved := config.LoadSettings(cfg.SettingsPath).Theme; saved != "" {
			themeID = saved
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
		themeID:       palette.ID,
		settingsPath:  cfg.SettingsPath,
		followBottom:  true,
		updateCursor:  -1,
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
			title := msg.ChatName
			if title == "" || title == msg.ChatJID {
				title = FormatPeerLabel(msg.ChatJID)
			}
			subtitle := ""
			if strings.HasSuffix(msg.ChatJID, "@g.us") {
				subtitle = FormatPeerLabel(msg.From)
			}
			notifyDesktop(title, subtitle, SanitizeLine(MessageBody(msg)))
		}
		return nil
	}
}

// ---- update ----

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
		m.messages[msg.jid] = msg.messages
		return m, nil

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
		return m, next
	}

	cmds := []tea.Cmd{next, m.loadChatsCmd()}
	activeTouched, activeIncoming, toNotify := splitUpdates(msg.messages, m.activeChat, time.Now())
	for _, um := range msg.messages {
		if !SameChat(um.ChatJID, m.activeChat) {
			// Cached history for other chats is stale; it reloads when opened
			delete(m.messages, um.ChatJID)
		}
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
// incoming message), and which messages deserve a notification — incoming, in
// another chat, and recent enough not to be a history-sync replay.
func splitUpdates(msgs []types.Message, activeChat string, now time.Time) (activeTouched, activeIncoming bool, toNotify []types.Message) {
	for _, um := range msgs {
		if SameChat(um.ChatJID, activeChat) {
			activeTouched = true
			if !um.IsOwn {
				activeIncoming = true
			}
			continue
		}
		if !um.IsOwn && now.Sub(um.Timestamp) < notifyWindow {
			toNotify = append(toNotify, um)
		}
	}
	return activeTouched, activeIncoming, toNotify
}

// ---- keys ----

func isOlderKey(key, mode string) bool {
	return key == "ctrl+up" || key == "alt+up" || (mode != "input" && key == "K")
}

func isNewerKey(key, mode string) bool {
	return key == "ctrl+down" || key == "alt+down" || (mode != "input" && key == "J")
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

	if m.picker.open {
		return m.handlePickerKey(key)
	}
	if m.finder.open {
		return m.handleFinderKey(msg)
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
	switch msg.String() {
	case "enter":
		text := m.input.Value()
		if strings.TrimSpace(text) == "" {
			return m, nil
		}
		cmd := m.sendMessage(text)
		m.input.SetValue("")
		delete(m.drafts, m.activeChat)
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
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m Model) handleNormalKey(key string) (Model, tea.Cmd) {
	visible := m.visibleChats()

	switch key {
	case "q":
		return m, tea.Quit

	case "/":
		return m.openFinder(), nil

	case "j":
		if m.sidebar.selectedIdx < len(visible)-1 {
			m.sidebar.selectedIdx++
			return m, m.selectContact()
		}

	case "k":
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

	case "1", "2", "3":
		m.listOpts.Filter = map[string]ChatFilter{"1": FilterAll, "2": FilterDirect, "3": FilterGroups}[key]
		m.reselect(m.activeChat)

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
		if m.activeChat != "" {
			cmds = append(cmds, m.loadMessagesCmd(m.activeChat))
		}
		return m, tea.Batch(cmds...)

	case "d":
		return m, m.downloadCmd()

	case "esc":
		m.replyToID = ""
		m.highlightID = ""

	case "pagedown", "ctrl+d":
		m.chatPane.LineDown(3)
		m.followBottom = m.chatPane.AtBottom()

	case "pageup", "ctrl+u":
		m.chatPane.LineUp(3)
		m.followBottom = false

	case "end":
		m.chatPane.GotoBottom()
		m.followBottom = true

	case "home":
		m.chatPane.GotoTop()
		m.followBottom = false

	case "up":
		if m.activeChat != "" {
			m.chatPane.LineUp(1)
			m.followBottom = false
		}

	case "down":
		if m.activeChat != "" {
			m.chatPane.LineDown(1)
			m.followBottom = m.chatPane.AtBottom()
		}

	case "enter", "tab":
		var cmd tea.Cmd
		if sel := m.selectedJID(); sel != "" && sel != m.activeChat {
			cmd = m.openChat(sel)
		}
		if m.activeChat == "" {
			return m, cmd
		}
		m.mode = "input"
		m.input.Focus()
		if c, ok := m.contacts[m.activeChat]; ok && c.Unread > 0 && m.live {
			cmd = tea.Batch(cmd, m.markReadCmd(m.activeChat))
		}
		return m, cmd
	}

	return m, nil
}

// ---- chat list ----

// visibleChats is the chat list after the current filter, unread toggle and sort.
func (m Model) visibleChats() []types.Contact {
	return FilterSortChats(m.sidebar.contacts, m.listOpts)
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

func (m *Model) sendMessage(text string) tea.Cmd {
	if m.activeChat == "" {
		return nil
	}

	replyToID := m.replyToID
	quoted := ""
	if idx := indexOfMessage(m.messages[m.activeChat], replyToID); idx >= 0 {
		quoted = MessageBody(m.messages[m.activeChat][idx])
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
	}

	m.messages[m.activeChat] = append(m.messages[m.activeChat], msg)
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
	target, ok := m.mediaTarget()
	if !ok {
		m.flash = "No media in this chat (Ctrl+↑ to pick a message)"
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
	dest := filepath.Join(dir, filepath.Base(name))
	if abs, err := filepath.Abs(src); err == nil {
		if absDest, err := filepath.Abs(dest); err == nil && abs == absDest {
			return dest, nil
		}
	}

	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return "", err
	}
	return dest, out.Close()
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
	if indexOfJID(m.visibleChats(), item.chatJID) == -1 {
		// Make the chat selectable again
		m.listOpts.Filter = FilterAll
		m.listOpts.UnreadOnly = false
	}
	m.reselect(item.chatJID)
	cmd := m.openChat(item.chatJID)
	if item.kind == finderMessage {
		m.highlightID = item.msgID
		m.scrollToID = item.msgID
		m.followBottom = false
	}
	return cmd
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
	case "esc", "f2", "q":
		ApplyPalette(PaletteByID(m.themeID)) // revert the preview
		m.picker.open = false
	}
	return m, nil
}

// ---- layout ----

type layoutDims struct {
	contentH   int // height of the sidebar + chat row
	chatOuterW int // chat pane width including its border
	chatInnerW int // text width inside the chat pane
	viewportH  int // transcript height
}

func (m Model) dims() layoutDims {
	statusH := lipgloss.Height(m.renderStatusBar())
	helpH := lipgloss.Height(m.renderHelpBar())
	inputH := 0
	if m.activeChat != "" {
		inputH = lipgloss.Height(m.renderInputArea())
	}

	d := layoutDims{}
	d.contentH = m.height - statusH - helpH - inputH
	if d.contentH < 8 {
		d.contentH = 8
	}
	d.chatOuterW = m.width - (sidebarWidth + 2)
	if d.chatOuterW < 24 {
		d.chatOuterW = 24
	}
	// border (2) + horizontal padding (2)
	d.chatInnerW = d.chatOuterW - 4
	// border (2) + vertical padding (2) + chat header
	d.viewportH = d.contentH - 4 - lipgloss.Height(m.renderChatHeader(d.chatInnerW))
	if d.viewportH < 3 {
		d.viewportH = 3
	}
	return d
}

func (m *Model) updateLayout() {
	m.input.Width = m.width - 10
	if m.input.Width < 10 {
		m.input.Width = 10
	}
	m.finder.input.Width = 50
	m.refreshChat()
}

// refreshChat re-renders the transcript into the viewport and applies scrolling.
func (m *Model) refreshChat() {
	d := m.dims()
	m.chatPane.Width = d.chatInnerW
	m.chatPane.Height = d.viewportH

	// Chats per page: up to 10, fewer when the terminal is short. Rows left after
	// border (2), padding (2), header + filter line + divider (3) and page line (1).
	rows := d.contentH - 8
	if rows > 10 {
		rows = 10
	}
	if rows < 3 {
		rows = 3
	}
	if rows != m.sidebar.pageSize {
		m.sidebar.pageSize = rows
		m.syncPage()
	}

	if m.activeChat == "" {
		m.chatPane.SetContent("")
		return
	}

	content, offsets := m.renderMessages(d.chatInnerW)
	m.chatPane.SetContent(content)

	switch {
	case m.scrollToID != "":
		if off, ok := offsets[m.scrollToID]; ok {
			target := off - d.viewportH/3
			if target < 0 {
				target = 0
			}
			m.chatPane.SetYOffset(target)
		}
		m.scrollToID = ""
	case m.followBottom:
		m.chatPane.GotoBottom()
	}
}

// formatTime shows HH:MM for today and "Jan 2 15:04" for older messages.
func formatTime(t time.Time) string {
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("Jan 2 15:04")
}

// peerName resolves a sender to a contact name where possible.
func (m Model) peerName(from string) string {
	for _, key := range []string{from, from + "@s.whatsapp.net"} {
		if c, ok := m.contacts[key]; ok && strings.TrimSpace(c.Name) != "" && c.Name != c.JID {
			return c.Name
		}
	}
	return FormatPeerLabel(from)
}

// senderLabel is how a message's author is shown: "You", the contact's name in a
// direct chat, or the participant's name/number in a group.
func (m Model) senderLabel(msg types.Message) string {
	if msg.IsOwn {
		return "You"
	}
	if c, ok := m.contacts[m.activeChat]; ok && !c.IsGroup {
		return displayName(c)
	}
	return m.peerName(msg.From)
}

// renderMessages renders the active chat and returns the first line of each message.
func (m Model) renderMessages(width int) (string, map[string]int) {
	offsets := map[string]int{}
	msgs, exists := m.messages[m.activeChat]
	if !exists {
		return StyleSubtitle.Padding(1, 2).Render("⏳ Loading messages..."), offsets
	}
	if len(msgs) == 0 {
		return StyleSubtitle.Padding(1, 2).Render("✨ No messages in the last 2 hours. Start a conversation!"), offsets
	}

	var b strings.Builder
	lines := 0
	for _, msg := range msgs {
		if msg.ID != "" {
			offsets[msg.ID] = lines
		}

		picked := msg.ID != "" && msg.ID == m.replyToID
		highlighted := msg.ID != "" && msg.ID == m.highlightID

		body := SanitizeLine(MessageBody(msg))
		if !IsValidUTF8(body) {
			body = "[Unable to decode message - invalid UTF-8]"
		}
		if path, ok := m.mediaPaths[msg.ID]; ok && path != "" {
			body += "  [Ctrl+O to open]"
		} else if msg.MediaType != "" {
			body += "  [d to download]"
		}

		line := m.senderLabel(msg) + ": " + body
		style, align := StyleMessageOther, lipgloss.Left
		if msg.IsOwn {
			status := "✓"
			if msg.Delivered {
				status = "✓✓"
			}
			line += " " + status
			style, align = StyleMessageOwn, lipgloss.Right
		}
		if picked || highlighted {
			style = style.Bold(true).Underline(true)
		}

		// "▶ [12:04] " column on the left, message (and any quote) beside it
		marker := "  "
		if picked {
			marker = "▶ "
		}
		prefix := marker + StyleMessageTimestamp.Render("["+formatTime(msg.Timestamp)+"]")
		bodyW := width - lipgloss.Width(prefix)
		if bodyW < 10 {
			bodyW = 10
		}
		main := style.Width(bodyW).Render(line)
		if msg.QuotedText != "" {
			quote := StyleSubtitle.Padding(0, 2).Width(bodyW).Align(align).
				Render("↪ " + TruncateString(SanitizeLine(msg.QuotedText), bodyW-8))
			main = lipgloss.JoinVertical(align, quote, main)
		}

		block := lipgloss.JoinHorizontal(lipgloss.Top, prefix, main)
		b.WriteString(block)
		b.WriteString("\n")
		lines += lipgloss.Height(block)
	}
	return strings.TrimRight(b.String(), "\n"), offsets
}

// ---- view ----

func (m Model) View() string {
	if m.mode == "login" {
		return m.renderLoginView()
	}

	var middle string
	switch {
	case m.finder.open:
		middle = m.renderModal(m.renderFinder())
	case m.picker.open:
		middle = m.renderModal(m.renderPicker())
	default:
		middle = lipgloss.JoinHorizontal(lipgloss.Top, m.renderSidebar(), m.renderChatPane())
		if input := m.renderInputArea(); input != "" {
			middle = lipgloss.JoinVertical(lipgloss.Left, middle, input)
		}
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.renderStatusBar(),
		middle,
		m.renderHelpBar(),
	)
}

// renderModal centres a box in the space between the status and help bars.
func (m Model) renderModal(box string) string {
	h := m.height - lipgloss.Height(m.renderStatusBar()) - lipgloss.Height(m.renderHelpBar())
	if h < lipgloss.Height(box) {
		h = lipgloss.Height(box)
	}
	return lipgloss.Place(m.width, h, lipgloss.Center, lipgloss.Center, box)
}

func badge(text, bg string) string {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("15")).
		Bold(true).
		Background(lipgloss.Color(bg)).
		Padding(0, 1).
		Render(text)
}

func (m Model) renderStatusBar() string {
	authBadge := badge("✗ Not Authenticated", theme.Error)
	if m.authenticated {
		authBadge = badge("✓ Authenticated", theme.OK)
	}

	connBadge := badge("● Offline", theme.Warn)
	if m.connected {
		connBadge = badge("● Connected", theme.OK)
	}

	var contactBadge string
	if m.activeChat != "" && m.authenticated {
		if contact, exists := m.contacts[m.activeChat]; exists {
			contactBadge = lipgloss.NewStyle().
				Foreground(fg(theme.Accent)).
				Bold(true).
				Render(" ◆ " + displayName(contact))
		}
	}

	unreadTotal := 0
	for _, c := range m.sidebar.contacts {
		unreadTotal += c.Unread
	}
	unreadBadge := ""
	if unreadTotal > 0 {
		unreadBadge = lipgloss.NewStyle().Foreground(fg(theme.Unread)).Bold(true).
			Render(fmt.Sprintf(" ✉ %d unread", unreadTotal))
	}

	appInfo := lipgloss.NewStyle().
		Foreground(fg(theme.FgDim)).
		Render(" │ " + appVersion)

	statusContent := authBadge + " " + connBadge + contactBadge + unreadBadge + appInfo

	return StyleStatusBar.
		Width(m.width - 2).
		Render(statusContent)
}

func (m Model) renderSidebar() string {
	d := m.dims()
	visible := m.visibleChats()
	start, end, page, totalPages := PageBounds(len(visible), m.sidebar.currentPage, m.sidebar.pageSize)

	var b strings.Builder
	b.WriteString(StyleSidebarHeader.Margin(0).Width(sidebarWidth - 2).Align(lipgloss.Center).Render("📱 CHATS"))
	b.WriteString("\n")

	state := m.listOpts.Filter.String() + " · " + m.listOpts.Sort.String()
	if m.listOpts.UnreadOnly {
		state += " · Unread"
	}
	b.WriteString(StyleSubtitle.Width(sidebarWidth - 2).Align(lipgloss.Center).Render(state))
	b.WriteString("\n")
	b.WriteString(StyleDivider.Render(strings.Repeat("─", sidebarWidth-1)))
	b.WriteString("\n")

	if len(visible) == 0 {
		b.WriteString(StyleSubtitle.Padding(1, 1).Width(sidebarWidth - 2).
			Render("No chats match.\n1/2/3: filter  u: unread"))
		b.WriteString("\n")
	}

	for i := start; i < end; i++ {
		contact := visible[i]

		icon := contact.Icon
		if contact.IsGroup {
			icon = "👥"
		}
		if icon == "" {
			icon = "💬"
		}

		unreadBadge := ""
		if contact.Unread > 0 {
			unreadBadge = fmt.Sprintf(" <%d>", contact.Unread)
		}

		name := displayName(contact)
		nameWidth := sidebarWidth - 10 - RuneLen(unreadBadge)
		if nameWidth < 6 {
			nameWidth = 6
		}
		if RuneLen(name) > nameWidth {
			name = TruncateString(name, nameWidth-1)
		}
		line := fmt.Sprintf("%s %s%s", icon, name, unreadBadge)
		if contact.JID == m.activeChat {
			line = "▸" + line
		}

		style := StyleContactUnselected
		switch {
		case i == m.sidebar.selectedIdx:
			style = StyleContactSelected
		case contact.Unread > 0:
			style = StyleContactUnread
		}
		b.WriteString(style.Width(sidebarWidth - 2).Render(line))
		b.WriteString("\n")
	}

	if totalPages > 1 {
		b.WriteString(StyleSubtitle.Align(lipgloss.Center).Width(sidebarWidth - 2).
			Render(fmt.Sprintf("Page %d of %d  (n/p)", page+1, totalPages)))
	}

	return lipgloss.NewStyle().
		Width(sidebarWidth).
		Height(d.contentH-2).
		MaxHeight(d.contentH).
		Padding(1, 0).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(fg(theme.Border)).
		Render(strings.TrimRight(b.String(), "\n"))
}

func (m Model) renderChatHeader(width int) string {
	name := ""
	if c, ok := m.contacts[m.activeChat]; ok {
		name = displayName(c)
		if c.IsGroup {
			name += " · group"
		}
	} else if m.activeChat != "" {
		name = FormatPeerLabel(m.activeChat)
	}
	return StyleChatHeader.Width(width).Align(lipgloss.Center).Render("💬 " + name)
}

func (m Model) renderChatPane() string {
	d := m.dims()
	pane := lipgloss.NewStyle().
		Width(d.chatOuterW-2).
		Height(d.contentH-2).
		MaxHeight(d.contentH).
		Padding(1, 1).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(fg(theme.Border))

	if m.activeChat == "" {
		placeholder := StyleSubtitle.
			Width(d.chatInnerW).
			Align(lipgloss.Center).
			Render(" \n\n 📱 Select a contact to begin\n\n j/k: navigate  Enter: open  Ctrl+K: find\n\n")
		return pane.Render(placeholder)
	}

	// Size the transcript for this exact frame (bars above/below can change height)
	vp := m.chatPane
	vp.Width, vp.Height = d.chatInnerW, d.viewportH
	return pane.Render(lipgloss.JoinVertical(lipgloss.Left, m.renderChatHeader(d.chatInnerW), vp.View()))
}

func (m Model) renderInputArea() string {
	if m.activeChat == "" {
		return ""
	}

	content := m.input.View()
	if idx := indexOfMessage(m.messages[m.activeChat], m.replyToID); idx >= 0 {
		quoted := m.messages[m.activeChat][idx]
		who := "yourself"
		if !quoted.IsOwn {
			who = m.peerName(quoted.From)
			if c, ok := m.contacts[m.activeChat]; ok && !c.IsGroup {
				who = displayName(c)
			}
		}
		banner := StyleSubtitle.Render("↪ Replying to " + who + ": " +
			TruncateString(SanitizeLine(MessageBody(quoted)), 50) + "  (Esc to cancel)")
		content = banner + "\n" + content
	}

	return StyleInputBox.
		Width(m.width - 2).
		Render(content)
}

func (m Model) renderHelpBar() string {
	var help string
	switch {
	case m.finder.open:
		help = "type to search  ↑↓: move  Enter: open  Esc: close"
	case m.picker.open:
		help = "↑↓/j/k: preview theme  Enter: apply & save  Esc: cancel"
	case m.mode == "input":
		help = "Enter: send  Esc: back  Ctrl+↑/↓: reply to  Ctrl+K: find  Ctrl+O: open"
	default:
		help = "j/k chats  n/p page  1/2/3 all/direct/groups  u unread  o sort  / find  " +
			"Tab write  K/J pick  d download  F2 theme  r reload  q quit"
	}

	out := StyleHelpBar.Width(m.width - 2).Render("⌨  " + help)
	if m.flash != "" {
		out = lipgloss.NewStyle().Foreground(fg(theme.Accent)).Padding(0, 1).
			Width(m.width-2).Render(m.flash) + "\n" + out
	}
	return out
}

func (m Model) renderFinder() string {
	width := 60
	if m.width-8 < width {
		width = m.width - 8
	}
	if width < 30 {
		width = 30
	}

	var b strings.Builder
	b.WriteString(StyleTitle.Render("Find chats & messages"))
	b.WriteString("\n")
	b.WriteString(m.finder.input.View())
	b.WriteString("\n")
	b.WriteString(StyleDivider.Render(strings.Repeat("─", width-4)))
	b.WriteString("\n")

	maxRows := m.height - 14
	if maxRows < 5 {
		maxRows = 5
	}
	if maxRows > 15 {
		maxRows = 15
	}
	start := 0
	if m.finder.selected >= maxRows {
		start = m.finder.selected - maxRows + 1
	}

	if len(m.finder.results) == 0 {
		b.WriteString(StyleSubtitle.Render("No matches"))
	}
	for i := start; i < len(m.finder.results) && i < start+maxRows; i++ {
		it := m.finder.results[i]
		prefix := "💬 "
		if it.kind == finderMessage {
			prefix = "✉  "
		}
		label := TruncateString(it.label, width-20)
		line := prefix + label + "  " + StyleSubtitle.Render(it.detail)
		if i == m.finder.selected {
			line = lipgloss.NewStyle().Foreground(fg(theme.Accent)).Bold(true).Render("› " + prefix + label + "  " + it.detail)
		} else {
			line = "  " + line
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(StyleSubtitle.Render(fmt.Sprintf("%d result(s) · chats, plus messages in the open chat", len(m.finder.results))))

	return lipgloss.NewStyle().
		Width(width).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(fg(theme.Accent)).
		Render(b.String())
}

func (m Model) renderPicker() string {
	var b strings.Builder
	b.WriteString(StyleTitle.Render("Colour theme (F2)"))
	b.WriteString("\n\n")
	for i, p := range Palettes {
		swatch := ""
		for _, c := range []string{p.Fg, p.Accent, p.SelfMsg, p.PeerMsg, p.Unread} {
			swatch += lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render("■")
		}
		label := fmt.Sprintf("%-20s", p.Label)
		current := ""
		if p.ID == m.themeID {
			current = StyleSubtitle.Render(" (current)")
		}
		if i == m.picker.selected {
			b.WriteString(lipgloss.NewStyle().Foreground(fg(theme.Accent)).Bold(true).Render("› "+label) + " " + swatch + current)
		} else {
			b.WriteString("  " + label + " " + swatch + current)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(StyleSubtitle.Render("Saved to ~/.watui/settings.json"))

	return lipgloss.NewStyle().
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(fg(theme.Accent)).
		Render(b.String())
}

func (m Model) renderLoginView() string {
	// Professional title section
	title := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("15")).
		Background(lipgloss.Color("6")).
		Padding(2, 4).
		Align(lipgloss.Center).
		Render("╔════════════════════════════════╗\n║  📱 WaTUI Terminal              ║\n║  WhatsApp on the Command Line   ║\n╚════════════════════════════════╝")

	// Status indicator
	var statusLine string
	if m.waClient.HasExistingSession() {
		statusLine = lipgloss.NewStyle().
			Foreground(lipgloss.Color("10")).
			Padding(1, 2).
			Align(lipgloss.Center).
			Bold(true).
			Render("↻ Reconnecting with saved session...")
	} else {
		statusLine = lipgloss.NewStyle().
			Foreground(lipgloss.Color("11")).
			Padding(1, 2).
			Align(lipgloss.Center).
			Bold(true).
			Render("⧖ Initializing WhatsApp connection...")
	}

	var content string
	if m.qrCode == "" {
		// Loading state
		var loadingMsg string
		if m.waClient.HasExistingSession() {
			loadingMsg = "Reconnecting to WhatsApp servers...\n\nPlease wait..."
		} else {
			loadingMsg = "Initializing connection...\n\nWaiting for QR code..."
		}

		content = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Padding(4, 2).
			Align(lipgloss.Center).
			Render("⏳\n" + loadingMsg)
	} else {
		// QR code display
		var buf strings.Builder
		qrterminal.GenerateHalfBlock(m.qrCode, qrterminal.H, &buf)

		qrDisplay := lipgloss.NewStyle().
			Padding(2, 4).
			Align(lipgloss.Center).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("6")).
			Render(buf.String())

		instructions := lipgloss.NewStyle().
			Foreground(lipgloss.Color("10")).
			Bold(true).
			Padding(1, 2).
			Align(lipgloss.Center).
			Render("✓ Scan the QR code above with WhatsApp on your phone\n\n[Ctrl+C] to cancel")

		content = lipgloss.JoinVertical(lipgloss.Center, qrDisplay, instructions)
	}

	// Error display (if any)
	errorMsg := ""
	if m.authErr != "" {
		errorMsg = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("1")).
			Bold(true).
			Padding(1, 2).
			Align(lipgloss.Center).
			Render("✗ Error: " + m.authErr)
	}

	view := lipgloss.JoinVertical(
		lipgloss.Center,
		title,
		statusLine,
		content,
		errorMsg,
	)

	return lipgloss.NewStyle().
		Width(m.width).
		Height(m.height).
		Padding(1, 0).
		Align(lipgloss.Center).
		Render(view)
}
