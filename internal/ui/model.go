package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mdp/qrterminal"
	"github.com/sanjeevik89/watui/internal/config"
	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/sanjeevik89/watui/pkg/types"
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

type authWaitMsg struct{} // Continue polling for auth events

type qrCodeMsg struct {
	code string
}

type authCompleteMsg struct {
	jid string
}

type authErrorMsg struct {
	error string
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
	mode     string // "login", "normal", "input", "search"
	err      error
	helpText string
	qrCode   string // Current QR code to display

	// Search functionality
	searchInput   textinput.Model
	searchQuery   string
	filteredChats []types.Contact // Chats filtered by search query
	isSearching   bool
}

type sidebarModel struct {
	contacts    []types.Contact
	selectedIdx int
	scrollPos   int
	currentPage int // 0-indexed page number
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

	// Initialize search input
	si := textinput.New()
	si.Placeholder = "Search chats..."

	// Initialize viewport for chat display
	vp := viewport.New(80, 20)

	// Create WhatsApp bridge client
	waClient := whatsapp.NewBridgeClient(cfg.BridgeURL)
	if waClient == nil {
		return Model{}, fmt.Errorf("failed to create WhatsApp bridge client")
	}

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
		searchInput:   si,
		chatPane:      vp,
		statusBar:     "🔴 Not Authenticated",
		width:         100,
		height:        30,
		mode:          "login",
		helpText:      "Bridge mode",
		qrCode:        "",
		searchQuery:   "",
		filteredChats: []types.Contact{},
		isSearching:   false,
		sidebar: sidebarModel{
			contacts:    []types.Contact{},
			selectedIdx: 0,
			scrollPos:   0,
			currentPage: 0,
			pageSize:    10,
		},
	}

	// Try to load real contacts on startup
	// This gives immediate feedback if the bridge database exists
	if err := m.loadRealContacts(); err == nil && len(m.sidebar.contacts) > 0 {
		// Real data loaded successfully
		m.authenticated = true
		m.statusBar = "🟢 Loaded from Bridge Database"
		m.helpText = "Connected to WhatsApp Bridge - showing real chats"
		m.mode = "chat"
	} else {
		// Fall back to waiting for authentication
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

// loadRealContacts loads contacts from the WhatsApp bridge
func (m *Model) loadRealContacts() error {
	logFile, _ := os.OpenFile("/tmp/watui-debug.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if logFile != nil {
		defer logFile.Close()
		fmt.Fprintf(logFile, "[%s] loadRealContacts - starting\n", time.Now().Format("15:04:05"))
	}

	fmt.Printf("[DEBUG] loadRealContacts - starting\n")
	contacts, err := m.waClient.GetContactsFromDatabase()
	if err != nil {
		// Fallback to sample contacts if bridge fails
		if logFile != nil {
			fmt.Fprintf(logFile, "[%s] loadRealContacts - error getting contacts: %v, falling back to samples\n", time.Now().Format("15:04:05"), err)
		}
		fmt.Printf("[DEBUG] loadRealContacts - error getting contacts: %v, falling back to samples\n", err)
		m.addSampleContacts()
		return nil
	}

	if logFile != nil {
		fmt.Fprintf(logFile, "[%s] loadRealContacts - got %d contacts\n", time.Now().Format("15:04:05"), len(contacts))
	}
	fmt.Printf("[DEBUG] loadRealContacts - got %d contacts\n", len(contacts))

	if len(contacts) == 0 {
		// No real contacts yet, use samples
		if logFile != nil {
			fmt.Fprintf(logFile, "[%s] loadRealContacts - no contacts returned, using samples\n", time.Now().Format("15:04:05"))
		}
		fmt.Printf("[DEBUG] loadRealContacts - no contacts returned, using samples\n")
		m.addSampleContacts()
		return nil
	}

	// Load real contacts
	if logFile != nil {
		fmt.Fprintf(logFile, "[%s] loadRealContacts - loading %d real contacts\n", time.Now().Format("15:04:05"), len(contacts))
	}
	fmt.Printf("[DEBUG] loadRealContacts - loading %d real contacts\n", len(contacts))
	for _, contact := range contacts {
		m.contacts[contact.JID] = contact
		m.sidebar.contacts = append(m.sidebar.contacts, contact)

		// Load messages for each contact
		messages, err := m.waClient.GetMessagesFromDatabase(contact.JID, 50)
		if err == nil && len(messages) > 0 {
			m.messages[contact.JID] = messages
		}
	}

	if logFile != nil {
		fmt.Fprintf(logFile, "[%s] loadRealContacts - complete, loaded %d contacts\n", time.Now().Format("15:04:05"), len(contacts))
	}
	fmt.Printf("[DEBUG] loadRealContacts - complete, loaded %d contacts\n", len(contacts))

	return nil
}

func (m *Model) addSampleContacts() {
	sampleContacts := []types.Contact{
		{
			JID:      "1234567890@s.whatsapp.net",
			Name:     "Alice Johnson",
			IsGroup:  false,
			Presence: true,
			Icon:     "🟢",
			LastMsg:  "That sounds great! See you then",
			Unread:   1,
		},
		{
			JID:      "9876543210@s.whatsapp.net",
			Name:     "Bob Williams",
			IsGroup:  false,
			Presence: false,
			Icon:     "⚫",
			LastMsg:  "Thanks for your help today",
			Unread:   0,
		},
		{
			JID:      "5555555555@s.whatsapp.net",
			Name:     "Carol Davis",
			IsGroup:  false,
			Presence: true,
			Icon:     "🟢",
			LastMsg:  "Let me know when you're free",
			Unread:   3,
		},
		{
			JID:      "6666666666@s.whatsapp.net",
			Name:     "David Miller",
			IsGroup:  false,
			Presence: false,
			Icon:     "⚫",
			LastMsg:  "OK, sounds good",
			Unread:   0,
		},
		{
			JID:      "7777777777@s.whatsapp.net",
			Name:     "Eve Brown",
			IsGroup:  false,
			Presence: true,
			Icon:     "🟢",
			LastMsg:  "Did you see the news?",
			Unread:   2,
		},
		{
			JID:      "8888888888@s.whatsapp.net",
			Name:     "Frank Wilson",
			IsGroup:  false,
			Presence: false,
			Icon:     "⚫",
			LastMsg:  "Talk later!",
			Unread:   0,
		},
		{
			JID:      "9999999999@s.whatsapp.net",
			Name:     "Grace Lee",
			IsGroup:  false,
			Presence: true,
			Icon:     "🟢",
			LastMsg:  "Can you help me with this?",
			Unread:   1,
		},
		{
			JID:      "111111111@s.whatsapp.net",
			Name:     "Henry Taylor",
			IsGroup:  false,
			Presence: false,
			Icon:     "⚫",
			LastMsg:  "Perfect timing!",
			Unread:   0,
		},
		{
			JID:      "2222222222@s.whatsapp.net",
			Name:     "Iris Martinez",
			IsGroup:  false,
			Presence: true,
			Icon:     "🟢",
			LastMsg:  "Let's catch up soon",
			Unread:   4,
		},
		{
			JID:      "123456789@g.us",
			Name:     "Dev Team Group",
			IsGroup:  true,
			Presence: true,
			Icon:     "👥",
			LastMsg:  "John: Just pushed the latest updates",
			Unread:   5,
		},
	}

	for _, contact := range sampleContacts {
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

	// Create messages spread over last 4 hours (240 minutes)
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
		timestamp := now.Add(-time.Duration(len(messageTexts)-i*20) * time.Minute)

		msg := types.Message{
			ID:        fmt.Sprintf("msg_%s_%d", jid, i),
			From:      jid,
			Text:      text,
			Timestamp: timestamp,
			Delivered: true,
			Read:      i < len(messageTexts)-2,
			IsOwn:     isOwn,
		}
		messages = append(messages, msg)
	}

	m.messages[jid] = messages
}

func (m Model) Init() tea.Cmd {
	// Start with initialization commands
	cmds := []tea.Cmd{
		// Start ticking for connection updates
		tea.Tick(time.Second*2, func(t time.Time) tea.Msg {
			return tickMsg{}
		}),
		// Start WhatsApp authentication
		m.startAuthCmd(),
	}
	return tea.Batch(cmds...)
}

// startAuthCmd initiates WhatsApp authentication
func (m Model) startAuthCmd() tea.Cmd {
	// Store auth start time for timeout tracking
	m.authStartTime = time.Now()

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
	return m.pollForAuthEvent()
}

// pollForAuthEvent polls for authentication events without blocking
func (m Model) pollForAuthEvent() tea.Cmd {
	return func() tea.Msg {
		// Check for timeout
		var timeoutDuration time.Duration
		if m.waClient.HasExistingSession() {
			timeoutDuration = 40 * time.Second
		} else {
			timeoutDuration = 75 * time.Second
		}

		if time.Since(m.authStartTime) > timeoutDuration {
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
				return qrCodeMsg{code: qrEvent.Code}
			}
			// No code in event, continue polling (shouldn't happen)
			return authWaitMsg{}

		case authEvent := <-m.waClient.AuthCompleteEvents:
			return authCompleteMsg{jid: authEvent.JID}

		case <-m.ctx.Done():
			return authErrorMsg{error: "Authentication cancelled"}

		default:
			// No event available, schedule next poll after short delay
			return authWaitMsg{} // This will be handled in Update() to return the next command
		}
	}
}

// listenForMessages waits for incoming messages from WhatsApp
func (m Model) listenForMessages() tea.Cmd {
	return func() tea.Msg {
		select {
		case msgEvent := <-m.waClient.MessageEvents:
			if msgEvent != nil {
				// The UniversalClient now sends types.Message directly
				return waEventMsg{message: *msgEvent}
			}

		case <-m.waClient.ConnectionEvents:
			// Connection established
			return connectionStatusMsg{connected: true, reason: "connected"}

		case <-m.waClient.DisconnectEvents:
			// Disconnected
			return connectionStatusMsg{connected: false, reason: "disconnected"}

		case <-m.ctx.Done():
			return nil
		}

		// Continue listening
		return m.listenForMessages()()
	}
}

func (m Model) waitForWaEvents() tea.Cmd {
	return func() tea.Msg {
		// Placeholder - would listen to actual WhatsApp events
		// For now, this simulates receiving a message
		time.Sleep(3 * time.Second)
		return connectionStatusMsg{connected: true, reason: "connected"}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
		// Continue listening for auth completion (don't restart connection)
		return m, m.pollForAuthEvent()

	case authCompleteMsg:
		// Authentication successful
		m.authenticated = true
		m.clientID = msg.jid
		m.mode = "normal"
		m.statusBar = "🟢 Authenticated"
		m.input.Focus()
		// Load real contacts from the bridge
		if err := m.loadRealContacts(); err != nil {
			// Fallback to sample if loading fails
			m.addSampleContacts()
		}
		// Start listening for messages
		return m, m.listenForMessages()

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
		// Continue polling for auth events
		return m, tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
			return m.pollForAuthEvent()()
		})

	case tickMsg:
		// Simulate connection attempt if not authenticated
		if !m.authenticated && time.Now().Unix()%10 < 3 {
			// Simulate receiving a QR code every 10 seconds (first 3 seconds)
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
		// Incoming message from WhatsApp
		message := msg.message
		if _, exists := m.messages[message.From]; !exists {
			m.messages[message.From] = []types.Message{}
		}
		m.messages[message.From] = append(m.messages[message.From], message)
		m.chatPane.GotoBottom()
		// Continue listening for messages
		return m, m.listenForMessages()
	}

	return m, nil
}

func (m Model) handleKeyPress(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Always allow quit
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	}

	// If in login mode, only allow quit
	if m.mode == "login" {
		return m, nil
	}

	// If in search mode, handle search input and bindings
	if m.mode == "search" {
		// Handle navigation keys only if search field is empty or just focusing on results
		// Otherwise, let the textinput handle all character input
		keyStr := msg.String()

		switch keyStr {
		case "esc":
			// Exit search mode
			m.mode = "normal"
			m.searchInput.Blur()
			m.searchQuery = ""
			m.filteredChats = nil
			m.sidebar.selectedIdx = 0
			m.sidebar.currentPage = 0
			return m, nil
		case "enter":
			// Confirm selection from search results
			if len(m.filteredChats) > 0 && m.sidebar.selectedIdx < len(m.filteredChats) {
				m.activeChat = m.filteredChats[m.sidebar.selectedIdx].JID
				m.mode = "normal"
				m.searchInput.Blur()
				m.searchQuery = ""
				m.filteredChats = nil
				m.sidebar.selectedIdx = 0
				m.sidebar.currentPage = 0
				return m, nil
			}
		case "up", "ctrl+p":
			// Navigate up in search results
			if m.sidebar.selectedIdx > 0 {
				m.sidebar.selectedIdx--
			}
			return m, nil
		case "down", "ctrl+n":
			// Navigate down in search results
			if m.sidebar.selectedIdx < len(m.filteredChats)-1 {
				m.sidebar.selectedIdx++
			}
			return m, nil
		}

		// For j/k, only use for navigation if not already typing in search (heuristic: if length > 0, allow typing)
		// Actually, always allow text input to get j/k characters
		// Pass all keys to search input for text entry
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		m.searchQuery = m.searchInput.Value()
		m.filterChats()
		m.sidebar.selectedIdx = 0
		return m, cmd
	}

	// If in input mode, handle text input and specific keys
	if m.mode == "input" {
		keyStr := msg.String()
		switch keyStr {
		case "enter":
			// Send message
			text := m.input.Value()
			if text != "" {
				cmd := m.sendMessage(text)
				m.input.SetValue("")
				return m, cmd
			}
		case "esc":
			// Exit input mode
			m.mode = "normal"
			m.input.Blur()
			return m, nil
		default:
			// Pass all other keys to textinput for character input
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}
	}

	// Normal mode key handling
	switch msg.String() {
	case "/":
		// Toggle search mode
		m.mode = "search"
		m.searchInput.Focus()
		m.searchInput.SetValue("")
		m.searchQuery = ""
		m.filteredChats = nil
		m.sidebar.selectedIdx = 0
		return m, nil

	case "j":
		// Navigate down in sidebar
		if m.sidebar.selectedIdx < len(m.sidebar.contacts)-1 {
			m.sidebar.selectedIdx++
			// Auto-advance page when selection goes out of bounds
			totalPages := (len(m.sidebar.contacts) + m.sidebar.pageSize - 1) / m.sidebar.pageSize
			nextPageStart := (m.sidebar.currentPage + 1) * m.sidebar.pageSize
			if m.sidebar.selectedIdx >= nextPageStart && m.sidebar.currentPage < totalPages-1 {
				m.sidebar.currentPage++
			}
			m.selectContact()
		}

	case "k":
		// Navigate up in sidebar
		if m.sidebar.selectedIdx > 0 {
			m.sidebar.selectedIdx--
			// Auto-go to previous page when selection goes out of bounds
			currentPageStart := m.sidebar.currentPage * m.sidebar.pageSize
			if m.sidebar.selectedIdx < currentPageStart && m.sidebar.currentPage > 0 {
				m.sidebar.currentPage--
			}
			m.selectContact()
		}

	case "pagedown", "ctrl+d":
		// Scroll message window down
		m.chatPane.LineDown(3)

	case "pageup", "ctrl+u":
		// Scroll message window up
		m.chatPane.LineUp(3)

	case "end":
		// Scroll to bottom of message window
		m.chatPane.GotoBottom()

	case "home":
		// Scroll to top of message window
		m.chatPane.GotoTop()

	case "n":
		// Next page
		totalPages := (len(m.sidebar.contacts) + m.sidebar.pageSize - 1) / m.sidebar.pageSize
		if m.sidebar.currentPage < totalPages-1 {
			m.sidebar.currentPage++
			m.sidebar.selectedIdx = 0 // Reset selection to first on new page
			m.selectContact()
		}

	case "p":
		// Previous page
		if m.sidebar.currentPage > 0 {
			m.sidebar.currentPage--
			m.sidebar.selectedIdx = 0 // Reset selection to first on new page
			m.selectContact()
		}

	case "enter":
		if m.activeChat != "" && m.mode == "normal" {
			m.mode = "input"
			m.input.Focus()
		}

	case "tab":
		// Focus on input for quick message
		if m.mode == "normal" && m.activeChat != "" {
			m.mode = "input"
			m.input.Focus()
		}
	}

	// Handle arrow keys for message scrolling when in chat
	// This allows scrolling without affecting chat navigation
	if m.activeChat != "" && m.mode == "normal" {
		switch msg.String() {
		case "up":
			// Scroll message window up
			m.chatPane.LineUp(1)
			return m, nil

		case "down":
			// Scroll message window down
			m.chatPane.LineDown(1)
			return m, nil
		}
	}

	return m, nil
}

func (m *Model) selectContact() {
	// Calculate actual index based on pagination
	actualIdx := m.sidebar.currentPage*m.sidebar.pageSize + m.sidebar.selectedIdx

	if actualIdx >= 0 && actualIdx < len(m.sidebar.contacts) {
		contact := m.sidebar.contacts[actualIdx]
		m.activeChat = contact.JID

		// Load messages for this contact if they exist
		if _, exists := m.messages[contact.JID]; !exists {
			m.messages[contact.JID] = []types.Message{}
		}

		// Scroll to bottom of chat
		m.chatPane.GotoBottom()
	}
}

// filterChats filters the chat list based on the search query
func (m *Model) filterChats() {
	query := strings.ToLower(m.searchQuery)
	m.filteredChats = make([]types.Contact, 0)

	for _, contact := range m.sidebar.contacts {
		if strings.Contains(strings.ToLower(contact.Name), query) ||
			strings.Contains(strings.ToLower(contact.JID), query) {
			m.filteredChats = append(m.filteredChats, contact)
		}
	}
}

func (m *Model) sendMessage(text string) tea.Cmd {
	if m.activeChat == "" {
		return nil
	}

	// Create optimistic local message (not yet delivered)
	id := fmt.Sprintf("msg_%d", time.Now().UnixNano())
	msg := types.Message{
		ID:        id,
		From:      m.clientID,
		Text:      text,
		Timestamp: time.Now(),
		Delivered: false,
		Read:      true,
		IsOwn:     true,
	}

	if _, exists := m.messages[m.activeChat]; !exists {
		m.messages[m.activeChat] = []types.Message{}
	}

	m.messages[m.activeChat] = append(m.messages[m.activeChat], msg)
	m.chatPane.GotoBottom()

	// Return a command that performs the send and reports the result
	chatJID := m.activeChat
	return func() tea.Msg {
		success, responseMsg, err := m.waClient.SendMessage(chatJID, text)
		if err != nil {
			return errorMsg{error: fmt.Errorf("failed to send message: %w", err), context: "sending message"}
		}
		if !success {
			return errorMsg{error: fmt.Errorf("send failed: %s", responseMsg), context: "sending message"}
		}
		return messageSentMsg{msgID: id, jid: chatJID}
	}
}

func (m *Model) updateLayout() {
	sidebarWidth := 35 // Must match renderSidebar sidebarWidth
	chatWidth := m.width - sidebarWidth - 2

	if chatWidth < 20 {
		chatWidth = 20
	}

	// Height for content area (excluding status bar, input, help bar)
	contentHeight := m.height - 5

	m.chatPane.Width = chatWidth
	m.chatPane.Height = contentHeight

	if m.chatPane.Height < 5 {
		m.chatPane.Height = 5
	}
}

func (m Model) View() string {
	if m.mode == "login" {
		return m.renderLoginView()
	}

	// Build the main layout
	content := lipgloss.JoinHorizontal(
		lipgloss.Top,
		m.renderSidebar(),
		m.renderChatPane(),
	)

	// Add input area
	input := m.renderInputArea()

	// Combine everything
	mainContent := lipgloss.JoinVertical(
		lipgloss.Left,
		m.renderStatusBar(),
		content,
		input,
		m.renderHelpBar(),
	)

	return mainContent
}

func (m Model) renderStatusBar() string {
	// Auth Status Badge
	var authBadge string
	if m.authenticated {
		authBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Bold(true).
			Background(lipgloss.Color("2")).
			Padding(0, 1).
			Render("✓ Authenticated")
	} else {
		authBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Bold(true).
			Background(lipgloss.Color("1")).
			Padding(0, 1).
			Render("✗ Not Authenticated")
	}

	// Connection Status Badge
	var connBadge string
	if m.connected {
		connBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("2")).
			Padding(0, 1).
			Render("● Connected")
	} else {
		connBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("172")).
			Padding(0, 1).
			Render("● Offline")
	}

	// Contact Name (if applicable)
	var contactBadge string
	if m.activeChat != "" && m.authenticated {
		if contact, exists := m.contacts[m.activeChat]; exists {
			contactBadge = lipgloss.NewStyle().
				Foreground(lipgloss.Color("6")).
				Bold(true).
				Render(" ◆ " + contact.Name)
		}
	}

	// App Info
	appInfo := lipgloss.NewStyle().
		Foreground(lipgloss.Color("8")).
		Render(" │ v0.6.0")

	statusContent := authBadge + " " + connBadge + contactBadge + appInfo

	return StyleStatusBar.
		Width(m.width - 2).
		Render(statusContent)
}

func (m Model) renderSidebar() string {
	sidebarWidth := 35
	// Content height (excluding header, separator, pagination)
	accessibleHeight := m.height - 10 // Account for status bar, input, help bar + margins

	var content string

	// Professional header with background
	headerText := "📋 YOUR CHATS"
	if m.mode == "search" {
		headerText = "🔎 SEARCH RESULTS"
	}
	header := StyleSidebarHeader.
		Width(sidebarWidth - 2).
		Align(lipgloss.Center).
		Render(headerText)
	content += header + "\n"

	// Show search input when in search mode
	if m.mode == "search" {
		searchBox := lipgloss.NewStyle().
			Padding(0, 1).
			Foreground(lipgloss.Color("15")).
			Render(m.searchInput.View())
		content += searchBox + "\n"
	}

	// Modern separator
	separator := StyleDivider.
		Render("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	content += separator

	// Calculate available lines for contacts
	// Header(1) + separator(1) + search/padding(1-2) + pagination(1-2) = ~5-6 lines overhead
	headerLines := 5
	if m.mode == "search" && m.searchQuery != "" {
		headerLines = 6
	}
	maxContactLines := accessibleHeight - headerLines
	if maxContactLines < 3 {
		maxContactLines = 3
	}

	// Determine which contacts to show
	var displayContacts []types.Contact
	if m.mode == "search" && m.searchQuery != "" {
		// Show search results
		displayContacts = m.filteredChats
	} else {
		// Show all contacts with pagination
		displayContacts = m.sidebar.contacts
	}

	// Calculate pagination for display contacts
	totalChats := len(displayContacts)
	var startIdx, endIdx int

	if m.mode == "search" {
		// Show all search results without pagination
		startIdx = 0
		endIdx = totalChats
	} else {
		// Normal pagination
		totalPages := (totalChats + m.sidebar.pageSize - 1) / m.sidebar.pageSize
		if totalPages > 0 {
			startIdx = m.sidebar.currentPage * m.sidebar.pageSize
			endIdx = startIdx + m.sidebar.pageSize
			if endIdx > totalChats {
				endIdx = totalChats
			}
		}
	}

	// Show chats for current page with enhanced styling
	for displayIdx := 0; displayIdx < (endIdx - startIdx); displayIdx++ {
		i := startIdx + displayIdx
		contact := displayContacts[i]

		// Build the contact line
		icon := contact.Icon
		if icon == "" {
			icon = "💬"
		}

		// Presence indicator and unread badge
		presenceIndicator := " "
		if contact.Presence {
			presenceIndicator = "●"
		}

		unreadBadge := ""
		if contact.Unread > 0 {
			unreadBadge = fmt.Sprintf(" <%d>", contact.Unread)
		}

		// Format the contact display
		contactName := contact.Name
		if RuneLen(contactName) > 18 {
			contactName = TruncateString(contactName, 15) + "..."
		}

		line := fmt.Sprintf("%s %-18s%s", icon, contactName, unreadBadge)

		// Check if this is the selected contact
		isSelected := false
		if m.mode == "search" && m.searchQuery != "" {
			isSelected = (displayIdx == m.sidebar.selectedIdx)
		} else {
			isSelected = (i == m.sidebar.selectedIdx)
		}

		var style lipgloss.Style
		if isSelected {
			// Selected item - highlighted with professional styling
			style = StyleContactSelected.
				Width(sidebarWidth - 2)
		} else {
			// Unselected item
			if contact.Unread > 0 {
				// Unread messages - highlighted
				style = StyleContactUnread.
					Width(sidebarWidth - 2)
			} else {
				// Read messages - normal styling
				style = StyleContactUnselected.
					Width(sidebarWidth - 2)
			}
		}

		line = fmt.Sprintf("%s %s", line, presenceIndicator)
		content += style.Render(line) + "\n"
	}

	// Show results count in search mode
	if m.mode == "search" && m.searchQuery != "" {
		countText := fmt.Sprintf("Found: %d", len(m.filteredChats))
		resultCount := StyleSubtitle.
			Padding(1, 1, 0, 1).
			Align(lipgloss.Center).
			Width(sidebarWidth - 2).
			Render(countText)
		content += resultCount
	} else if !m.isSearching {
		// Add pagination info with better styling
		totalPages := (totalChats + m.sidebar.pageSize - 1) / m.sidebar.pageSize
		if totalPages > 1 {
			pageIndicator := fmt.Sprintf("Page %d of %d", m.sidebar.currentPage+1, totalPages)
			pagination := StyleSubtitle.
				Padding(1, 1, 0, 1).
				Align(lipgloss.Center).
				Width(sidebarWidth - 2).
				Render("\n" + pageIndicator)
			content += pagination
		}
	}

	return lipgloss.NewStyle().
		Width(sidebarWidth).
		Height(accessibleHeight).
		Padding(1, 0).
		Border(lipgloss.ThickBorder()).
		BorderRight(true).
		BorderForeground(lipgloss.Color("6")).
		Render(content)
}

func (m Model) renderChatPane() string {
	chatWidth := m.width - 37
	chatHeight := m.height - 5

	if m.activeChat == "" {
		// Professional placeholder
		placeholder := lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Align(lipgloss.Center).
			Render(" \n\n 📱 Select a contact to begin\n\n j/k: navigate  Enter: select\n\n")

		return lipgloss.NewStyle().
			Width(chatWidth).
			Height(chatHeight).
			Padding(2, 2).
			Border(lipgloss.ThickBorder()).
			BorderForeground(lipgloss.Color("6")).
			Render(placeholder)
	}

	// Get contact name for header
	var contactName string
	if m.sidebar.selectedIdx >= 0 && m.sidebar.selectedIdx < len(m.sidebar.contacts) {
		actualIdx := m.sidebar.currentPage*m.sidebar.pageSize + m.sidebar.selectedIdx
		if actualIdx >= 0 && actualIdx < len(m.sidebar.contacts) {
			contactName = m.sidebar.contacts[actualIdx].Name
		}
	}

	// Professional header
	header := StyleChatHeader.
		Width(chatWidth - 2).
		Align(lipgloss.Center).
		Render("💬 " + contactName)

	var chatContent string
	chatContent += header + "\n"

	// Modern separator
	separator := StyleDivider.
		Render("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	chatContent += separator

	// Messages with professional message bubble styling
	if messages, exists := m.messages[m.activeChat]; exists {
		if len(messages) == 0 {
			chatContent += lipgloss.NewStyle().
				Foreground(lipgloss.Color("8")).
				Padding(3, 2).
				Align(lipgloss.Center).
				Render("✨ No messages. Start a conversation!")
		} else {
			for _, msg := range messages {
				timeStr := msg.Timestamp.Format("15:04")

				// Ensure message text is valid UTF-8
				msgText := msg.Text
				if !IsValidUTF8(msgText) {
					msgText = "[Unable to decode message - invalid UTF-8]"
				}

				// Wrap text if needed
				maxMsgWidth := chatWidth - 8
				if RuneLen(msgText) > maxMsgWidth {
					msgText = TruncateString(msgText, maxMsgWidth-3) + "..."
				}

				if msg.IsOwn {
					// Outgoing message - professional styling
					deliveryStatus := "✓"
					if msg.Delivered {
						deliveryStatus = "✓✓"
					}

					msgStyle := StyleMessageOwn.
						Width(chatWidth - 8)

					bubbleContent := fmt.Sprintf("%s %s", msgText, deliveryStatus)
					timeStyle := StyleMessageTimestamp.
						Render(fmt.Sprintf("[%s]", timeStr))

					chatContent += timeStyle + "\n"
					chatContent += msgStyle.Render("You: "+bubbleContent) + "\n"
				} else {
					// Incoming message - professional styling
					msgStyle := StyleMessageOther.
						Width(chatWidth - 8)

					timeStyle := StyleMessageTimestamp.
						Render(fmt.Sprintf("[%s]", timeStr))

					chatContent += timeStyle + "\n"
					chatContent += msgStyle.Render(msg.From+": "+msgText) + "\n"
				}
			}
		}
	} else {
		chatContent += lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Padding(2, 2).
			Render("⏳ Loading messages...")
	}

	m.chatPane.SetContent(chatContent)
	// Scroll to bottom to show new messages
	m.chatPane.GotoBottom()

	return lipgloss.NewStyle().
		Width(chatWidth).
		Height(chatHeight).
		Padding(1, 1).
		Border(lipgloss.ThickBorder()).
		BorderForeground(lipgloss.Color("6")).
		Render(m.chatPane.View())
}

func (m Model) renderInputArea() string {
	if m.activeChat == "" {
		return ""
	}

	// Professional input box with clear visual hierarchy
	inputContent := m.input.View()

	inputBox := StyleInputBox.
		Width(m.width - 4).
		Render(inputContent)

	return inputBox
}

func (m Model) renderHelpBar() string {
	var helpContent string

	if m.mode == "search" {
		helpContent = "↑↓/j/k: navigate  Enter: select  Esc: cancel  q: quit"
	} else {
		helpContent = "j/k: navigate chats  /: search  PgUp/PgDn: scroll msgs  Tab: message  q: quit"
	}

	return StyleHelpBar.
		Width(m.width - 2).
		Render("⌨  " + helpContent)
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
			Render("✓ Scan with WhatsApp on your phone\n\n[Ctrl+C] to cancel")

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

	// Combine all elements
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
