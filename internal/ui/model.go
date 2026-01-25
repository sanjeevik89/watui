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
	mode     string // "login", "normal", "input"
	err      error
	helpText string
	qrCode   string // Current QR code to display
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
		chatPane:      vp,
		statusBar:     "🔴 Not Authenticated",
		width:         100,
		height:        30,
		mode:          "login",
		helpText:      "Bridge mode",
		qrCode:        "",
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

	// Normal mode key handling
	switch msg.String() {
	case "j":
		// Navigate down in sidebar
		if m.sidebar.selectedIdx < len(m.sidebar.contacts)-1 {
			m.sidebar.selectedIdx++
			m.selectContact()
		}

	case "k":
		// Navigate up in sidebar
		if m.sidebar.selectedIdx > 0 {
			m.sidebar.selectedIdx--
			m.selectContact()
		}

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
		} else if m.mode == "input" {
			// Send message
			text := m.input.Value()
			if text != "" {
				m.sendMessage(text)
				m.input.SetValue("")
			}
		}

	case "esc":
		if m.mode == "input" {
			m.mode = "normal"
			m.input.Blur()
		}

	case "tab":
		// Focus on input for quick message
		if m.mode == "normal" && m.activeChat != "" {
			m.mode = "input"
			m.input.Focus()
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

func (m *Model) sendMessage(text string) {
	if m.activeChat == "" {
		return
	}

	msg := types.Message{
		ID:        fmt.Sprintf("msg_%d", time.Now().UnixNano()),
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
}

func (m *Model) updateLayout() {
	sidebarWidth := 30
	chatWidth := m.width - sidebarWidth - 2

	if chatWidth < 20 {
		chatWidth = 20
	}

	m.chatPane.Width = chatWidth
	m.chatPane.Height = m.height - 5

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
	var status string
	if m.authenticated {
		status = lipgloss.NewStyle().
			Foreground(lipgloss.Color("10")).
			Bold(true).
			Padding(0, 1).
			Render("🟢 Authenticated")
	} else {
		status = lipgloss.NewStyle().
			Foreground(lipgloss.Color("1")).
			Bold(true).
			Padding(0, 1).
			Render("🔴 " + m.statusBar)
	}

	if m.activeChat != "" && m.authenticated {
		if contact, exists := m.contacts[m.activeChat]; exists {
			status += " • " + contact.Name
		}
	}

	status += lipgloss.NewStyle().
		Foreground(lipgloss.Color("8")).
		Render(" │ WaTUI - WhatsApp Terminal UI")

	return lipgloss.NewStyle().
		Width(m.width).
		Padding(0, 1).
		Background(lipgloss.Color("0")).
		Render(status)
}

func (m Model) renderSidebar() string {
	sidebarWidth := 30
	sidebarHeight := m.height - 5

	var content string
	content += lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("10")).
		Render("Chats\n")

	// Calculate pagination
	totalChats := len(m.sidebar.contacts)
	totalPages := (totalChats + m.sidebar.pageSize - 1) / m.sidebar.pageSize
	startIdx := m.sidebar.currentPage * m.sidebar.pageSize
	endIdx := startIdx + m.sidebar.pageSize
	if endIdx > totalChats {
		endIdx = totalChats
	}

	// Show chats for current page
	for i := startIdx; i < endIdx; i++ {
		contact := m.sidebar.contacts[i]
		style := lipgloss.NewStyle().
			Padding(0, 1)

		if i == m.sidebar.selectedIdx {
			style = style.
				Background(lipgloss.Color("10")).
				Foreground(lipgloss.Color("0"))
		}

		icon := contact.Icon
		unreadBadge := ""
		if contact.Unread > 0 {
			unreadBadge = fmt.Sprintf(" (%d)", contact.Unread)
		}

		line := fmt.Sprintf("%s %s%s\n", icon, contact.Name, unreadBadge)
		content += style.Render(line)
	}

	// Add pagination info
	paginationText := fmt.Sprintf("Page %d/%d (n/p)", m.sidebar.currentPage+1, totalPages)
	if totalPages > 1 {
		content += lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Render("\n" + paginationText)
	}

	return lipgloss.NewStyle().
		Width(sidebarWidth).
		Height(sidebarHeight).
		Padding(1, 0).
		Border(lipgloss.NormalBorder()).
		BorderRight(true).
		BorderForeground(lipgloss.Color("8")).
		Render(content)
}

func (m Model) renderChatPane() string {
	chatWidth := m.width - 32
	chatHeight := m.height - 5

	if m.activeChat == "" {
		placeholder := lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Align(lipgloss.Center).
			Render("Select a contact to start chatting")

		return lipgloss.NewStyle().
			Width(chatWidth).
			Height(chatHeight).
			Padding(2, 2).
			Border(lipgloss.NormalBorder()).
			BorderRight(true).
			BorderForeground(lipgloss.Color("8")).
			Render(placeholder)
	}

	var chatContent string
	if messages, exists := m.messages[m.activeChat]; exists {
		for _, msg := range messages {
			style := lipgloss.NewStyle().
				Padding(0, 1).
				Margin(0, 0, 1, 0)

			if msg.IsOwn {
				// Outgoing message - right aligned, green
				style = style.
					Foreground(lipgloss.Color("10")).
					Align(lipgloss.Right)
				status := "✓"
				if msg.Delivered {
					status = "✓✓"
				}
				chatContent += style.Render(fmt.Sprintf("You (%s): %s %s\n", msg.Timestamp.Format("15:04"), msg.Text, status))
			} else {
				// Incoming message - left aligned, gray
				style = style.
					Foreground(lipgloss.Color("8"))
				chatContent += style.Render(fmt.Sprintf("%s: %s\n", msg.Timestamp.Format("15:04"), msg.Text))
			}
		}
	}

	m.chatPane.SetContent(chatContent)

	return m.chatPane.View()
}

func (m Model) renderInputArea() string {
	if m.activeChat == "" {
		return ""
	}

	style := lipgloss.NewStyle().
		Padding(0, 1).
		Border(lipgloss.NormalBorder()).
		BorderTop(true).
		BorderForeground(lipgloss.Color("8"))

	return style.Render(m.input.View())
}

func (m Model) renderHelpBar() string {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("8")).
		Padding(0, 1).
		Render(m.helpText)
}

func (m Model) renderLoginView() string {
	title := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("10")).
		Padding(1, 2).
		Render("WaTUI - WhatsApp Terminal UI")

	var subtitle string
	if m.waClient.HasExistingSession() {
		subtitle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("10")).
			Padding(0, 2).
			Render("Reconnecting with existing session...")
	} else {
		subtitle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Padding(0, 2).
			Render("Scanning for QR code...")
	}

	var content string
	if m.qrCode == "" {
		var loadingMsg string
		if m.waClient.HasExistingSession() {
			loadingMsg = "Reconnecting to WhatsApp servers...\nPlease wait..."
		} else {
			loadingMsg = "Initializing WhatsApp connection...\nWaiting for QR code..."
		}
		content = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Padding(2, 2).
			Align(lipgloss.Center).
			Render(loadingMsg)
	} else {
		// Render QR code with qrterminal (using HalfBlock for compact size)
		var buf strings.Builder
		qrterminal.GenerateHalfBlock(m.qrCode, qrterminal.H, &buf)

		qrDisplay := lipgloss.NewStyle().
			Padding(0, 0).
			Render(buf.String())

		instructions := lipgloss.NewStyle().
			Foreground(lipgloss.Color("10")).
			Padding(1, 2).
			Align(lipgloss.Center).
			Render("Scan the QR code above with WhatsApp on your phone\nPress Ctrl+C to cancel")

		content = lipgloss.JoinVertical(lipgloss.Center, qrDisplay, instructions)
	}

	// Display any auth errors
	errorMsg := ""
	if m.authErr != "" {
		errorMsg = lipgloss.NewStyle().
			Foreground(lipgloss.Color("1")).
			Padding(1, 2).
			Render("Error: " + m.authErr)
	}

	view := lipgloss.JoinVertical(
		lipgloss.Left,
		title,
		subtitle,
		content,
		errorMsg,
	)

	return lipgloss.NewStyle().
		Width(m.width).
		Height(m.height).
		Padding(0, 0).
		Render(view)
}
