package main

// Contact and chat names.
//
// WhatsApp delivers names apart from messages, and at different times:
//   - the address book arrives as app state; on the first full sync whatsmeow
//     bulk-inserts it into its contact store without per-contact events;
//   - push names (the name people set for themselves) come with messages and in a
//     PUSH_NAME history-sync chunk, and whatsmeow stores both asynchronously;
//   - group subjects come from group info;
//   - many chats and senders are addressed by LID (an opaque "…@lid" ID), while
//     the address book is keyed by phone number.
//
// So a name known when a chat is first stored is often just the number. Names are
// therefore resolved when chats and messages are read, through the LID↔phone
// mapping, and the stored names are backfilled when contacts or push names arrive.

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"
)

const (
	unknownContact = "Unknown contact"
	unnamedGroup   = "Unnamed group"
	unnamedChannel = "Unnamed channel"
)

// contactSource is the part of whatsmeow's device store that names are read from.
type contactSource interface {
	GetContact(ctx context.Context, jid types.JID) (types.ContactInfo, error)
	// GetAltJID maps a LID to its phone-number JID and back; EmptyJID if unknown.
	GetAltJID(ctx context.Context, jid types.JID) (types.JID, error)
}

// deviceContacts reads names from the client's device store. The store is looked up
// on every call because a new device only gets its stores once it is paired.
type deviceContacts struct{ device func() *store.Device }

func (d deviceContacts) GetContact(ctx context.Context, jid types.JID) (types.ContactInfo, error) {
	dev := d.device()
	if dev == nil || dev.Contacts == nil {
		return types.ContactInfo{}, nil
	}
	return dev.Contacts.GetContact(ctx, jid)
}

func (d deviceContacts) GetAltJID(ctx context.Context, jid types.JID) (types.JID, error) {
	dev := d.device()
	if dev == nil || dev.LIDs == nil {
		return types.EmptyJID, nil
	}
	return dev.GetAltJID(ctx, jid)
}

// NameResolver picks the name to show for chats and message senders.
// A nil resolver is valid and knows no contacts.
type NameResolver struct {
	src contactSource

	mu         sync.RWMutex
	groups     map[types.JID]string // group subjects and channel names
	groupTried map[types.JID]bool   // groups and channels already looked up on WhatsApp
}

func newNameResolver(src contactSource) *NameResolver {
	return &NameResolver{src: src, groups: map[types.JID]string{}, groupTried: map[types.JID]bool{}}
}

// lookup returns the contact entries for a user and its LID/phone alternative, and
// the phone-number JID when one is known.
func (r *NameResolver) lookup(ctx context.Context, jid types.JID) (infos []types.ContactInfo, phone types.JID) {
	jid = jid.ToNonAD()
	if jid.Server == types.DefaultUserServer {
		phone = jid
	}
	if r == nil || r.src == nil {
		return nil, phone
	}
	if info, err := r.src.GetContact(ctx, jid); err == nil {
		infos = append(infos, info)
	}
	if jid.Server == types.DefaultUserServer || jid.Server == types.HiddenUserServer {
		if alt, err := r.src.GetAltJID(ctx, jid); err == nil && !alt.IsEmpty() {
			alt = alt.ToNonAD()
			if info, err := r.src.GetContact(ctx, alt); err == nil {
				infos = append(infos, info)
			}
			if alt.Server == types.DefaultUserServer {
				phone = alt
			}
		}
	}
	return infos, phone
}

// PersonName is the best known name for a user, or "" if WhatsApp has sent none.
// Like WhatsApp itself it prefers your address book (full name, then first name),
// then a business's verified name, then the push name the person chose. Each field
// is checked under both the LID and the phone number before the next one.
func (r *NameResolver) PersonName(ctx context.Context, jid types.JID) string {
	infos, _ := r.lookup(ctx, jid)
	fields := []func(types.ContactInfo) string{
		func(c types.ContactInfo) string { return c.FullName },
		func(c types.ContactInfo) string { return c.FirstName },
		func(c types.ContactInfo) string { return c.BusinessName },
		func(c types.ContactInfo) string { return c.PushName },
	}
	for _, field := range fields {
		for _, info := range infos {
			if name := cleanName(field(info)); name != "" {
				return name
			}
		}
	}
	return ""
}

// Phone is the user's number as +E.164, or "" when only a LID is known.
func (r *NameResolver) Phone(ctx context.Context, jid types.JID) string {
	if _, phone := r.lookup(ctx, jid); !phone.IsEmpty() && digitsOnly.MatchString(phone.User) {
		return "+" + phone.User
	}
	return ""
}

// fallbackLabel is shown for a user with no name: the phone number when known,
// WhatsApp's redacted number for LID group members ("+1∙∙∙∙∙∙∙∙80"), and otherwise
// "Unknown contact". Raw LID digits are never shown, since they are not a number.
func (r *NameResolver) fallbackLabel(ctx context.Context, jid types.JID) string {
	infos, phone := r.lookup(ctx, jid)
	if !phone.IsEmpty() && digitsOnly.MatchString(phone.User) {
		return "+" + phone.User
	}
	for _, info := range infos {
		if p := strings.TrimSpace(info.RedactedPhone); p != "" {
			return p
		}
	}
	return unknownContact
}

// SetGroupName records a group's subject or a channel's name.
func (r *NameResolver) SetGroupName(jid types.JID, name string) {
	if r == nil || cleanName(name) == "" {
		return
	}
	r.mu.Lock()
	r.groups[jid.ToNonAD()] = cleanName(name)
	r.mu.Unlock()
}

func (r *NameResolver) groupName(jid types.JID) string {
	if r == nil {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.groups[jid.ToNonAD()]
}

// KnownChatName is the real name of a chat, or "" if only a fallback label exists.
// This is what gets stored: candidates (a history-sync conversation name, the
// sender's push name in a direct chat) are used when the contact store has nothing.
func (r *NameResolver) KnownChatName(ctx context.Context, jid types.JID, candidates ...string) string {
	switch jid.Server {
	case types.GroupServer, types.NewsletterServer:
		if name := r.groupName(jid); name != "" {
			return name
		}
	case types.DefaultUserServer, types.HiddenUserServer:
		if name := r.PersonName(ctx, jid); name != "" {
			return name
		}
	}
	for _, c := range candidates {
		if !isPlaceholderName(c, jid) {
			return cleanName(c)
		}
	}
	return ""
}

// ChatName is the name shown for a chat. It is never empty: a chat stored with a
// bare number (by this bridge before names were resolved, or before contacts
// synced) is re-resolved every time.
func (r *NameResolver) ChatName(ctx context.Context, chatJID, stored string) string {
	jid, err := types.ParseJID(chatJID)
	if err != nil || jid.User == "" && jid.Server == "" {
		if strings.TrimSpace(stored) != "" {
			return stored
		}
		return chatJID
	}
	switch jid.Server {
	case types.GroupServer, types.NewsletterServer:
		if !isPlaceholderName(stored, jid) {
			return cleanName(stored)
		}
		if name := r.groupName(jid); name != "" {
			return name
		}
		if jid.Server == types.NewsletterServer {
			// A channel's ID is a long number, not a phone number: never show it
			return unnamedChannel
		}
		return unnamedGroup
	case types.DefaultUserServer, types.HiddenUserServer:
		if name := r.KnownChatName(ctx, jid, stored); name != "" {
			return name
		}
		return r.fallbackLabel(ctx, jid)
	case types.BroadcastServer:
		if jid.User == types.StatusBroadcastJID.User {
			return "Status"
		}
	}
	if !isPlaceholderName(stored, jid) {
		return cleanName(stored)
	}
	return chatJID
}

// SenderName is the name of a message's author. senderJID is the full JID when
// known; sender is the stored sender (bare digits for live messages, a full JID for
// history); pushName is the push name the message carried, if any.
func (r *NameResolver) SenderName(ctx context.Context, senderJID, sender, pushName string) string {
	jid := senderJIDFrom(senderJID, sender)
	if jid.Server == types.NewsletterServer {
		// A channel posts as itself
		return r.ChatName(ctx, jid.String(), "")
	}
	if !jid.IsEmpty() {
		if name := r.PersonName(ctx, jid); name != "" {
			return name
		}
		if !strings.Contains(senderJID+sender, "@") {
			// Bare digits from an old row: they may be a LID
			if name := r.PersonName(ctx, types.NewJID(jid.User, types.HiddenUserServer)); name != "" {
				return name
			}
		}
	}
	if name := cleanName(pushName); name != "" {
		return name
	}
	if jid.IsEmpty() {
		return ""
	}
	return r.fallbackLabel(ctx, jid)
}

func senderJIDFrom(senderJID, sender string) types.JID {
	for _, s := range []string{senderJID, sender} {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !strings.Contains(s, "@") {
			if digitsOnly.MatchString(s) {
				return types.NewJID(s, types.DefaultUserServer)
			}
			continue
		}
		if jid, err := types.ParseJID(s); err == nil {
			return jid.ToNonAD()
		}
	}
	return types.EmptyJID
}

var (
	digitsOnly  = regexp.MustCompile(`^\d+$`)
	phoneLike   = regexp.MustCompile(`^\+?[\d\s\-().]+$`)
	invisibleRe = regexp.MustCompile("[\u200B-\u200F\u2028-\u202F\uFEFF\u00AD]")
)

// cleanName trims a name and drops WhatsApp's "-" placeholder and invisible characters.
func cleanName(name string) string {
	name = strings.TrimSpace(invisibleRe.ReplaceAllString(name, ""))
	if name == "-" {
		return ""
	}
	return name
}

// isPlaceholderName reports names that are really an ID: empty, the JID, its digits
// (with or without "+"), any phone-number-like string, or the old "Group <id>".
func isPlaceholderName(name string, jid types.JID) bool {
	n := cleanName(name)
	switch {
	case n == "", n == jid.String(), n == jid.User, n == "+"+jid.User,
		n == "Group "+jid.User, n == unknownContact, n == unnamedGroup, n == unnamedChannel:
		return true
	case strings.Contains(n, "@") && !strings.Contains(n, " "):
		return true // some other JID
	}
	return phoneLike.MatchString(n)
}

// ---- storing and refreshing names ----

// SetChatName updates the stored name of an existing chat (it never creates one).
func (store *MessageStore) SetChatName(jid, name string) error {
	if strings.TrimSpace(name) == "" {
		return nil
	}
	_, err := store.db.Exec("UPDATE chats SET name = ? WHERE jid = ? AND COALESCE(name, '') <> ?", name, jid, name)
	return err
}

// storedChatName is the name in the chats table, or "".
func (store *MessageStore) storedChatName(jid string) string {
	var name sql.NullString
	if err := store.db.QueryRow("SELECT name FROM chats WHERE jid = ?", jid).Scan(&name); err != nil {
		return ""
	}
	return name.String
}

// BackfillChatNames rewrites stored chat names that the resolver now knows better:
// numbers saved before contacts synced, and old "Group <id>" placeholders. Real
// names from the contact store replace whatever is stored for direct chats. Other
// readers of messages.db (such as the MCP server) see the names too.
func (store *MessageStore) BackfillChatNames(ctx context.Context) (int, error) {
	rows, err := store.db.Query("SELECT jid, COALESCE(name, '') FROM chats")
	if err != nil {
		return 0, err
	}
	type row struct{ jid, name string }
	var chats []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.jid, &r.name); err != nil {
			rows.Close()
			return 0, err
		}
		chats = append(chats, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	updated := 0
	for _, c := range chats {
		jid, err := types.ParseJID(c.jid)
		if err != nil {
			continue
		}
		var name string
		switch jid.Server {
		case types.GroupServer, types.NewsletterServer:
			if isPlaceholderName(c.name, jid) {
				name = store.names.groupName(jid)
			}
		case types.DefaultUserServer, types.HiddenUserServer:
			name = store.names.PersonName(ctx, jid)
		}
		if name == "" || name == c.name {
			continue
		}
		if _, err := store.db.Exec("UPDATE chats SET name = ? WHERE jid = ?", name, c.jid); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}

// groupInfoSource is the part of the WhatsApp client that group subjects come from.
type groupInfoSource interface {
	GetGroupInfo(ctx context.Context, jid types.JID) (*types.GroupInfo, error)
}

// groupSource is the client as a groupInfoSource, or nil when there is no client.
func groupSource(client *whatsmeow.Client) groupInfoSource {
	if client == nil {
		return nil
	}
	return client
}

// groupLookupTimeout bounds a background group-info request; whatsmeow's own
// limit is 75 seconds.
var groupLookupTimeout = 20 * time.Second

// groupSubject is a group's name: from the resolver's cache, the stored chat or a
// hint (a history-sync conversation name). When none of them has one, it asks
// WhatsApp once per group, in the background, and stores the subject when it
// arrives.
//
// It never waits on WhatsApp because it runs inside whatsmeow's event handler,
// which handles one incoming message at a time: a slow request would hold up every
// message behind it. Only real groups (@g.us) have a subject. Status updates and
// broadcast lists look like groups to whatsmeow, but asking WhatsApp for their
// group info never gets an answer.
func groupSubject(store *MessageStore, src groupInfoSource, jid types.JID, hint string) string {
	if jid.Server != types.GroupServer {
		return ""
	}
	var lookup func()
	if src != nil {
		lookup = func() { lookupGroupSubject(store, src, jid) }
	}
	return nameOrLookup(store, jid, hint, lookup)
}

// nameOrLookup is a group's or channel's name from the resolver's cache, a hint or
// the stored chat. When none of them has one, it runs lookup in the background,
// once per chat, and returns "".
func nameOrLookup(store *MessageStore, jid types.JID, hint string, lookup func()) string {
	r := store.names
	if name := r.groupName(jid); name != "" {
		return name
	}
	if !isPlaceholderName(hint, jid) {
		r.SetGroupName(jid, hint)
		return cleanName(hint)
	}
	if stored := store.storedChatName(jid.String()); !isPlaceholderName(stored, jid) {
		r.SetGroupName(jid, stored)
		return cleanName(stored)
	}
	if r == nil || lookup == nil {
		return ""
	}
	r.mu.Lock()
	tried := r.groupTried[jid]
	r.groupTried[jid] = true
	r.mu.Unlock()
	if !tried {
		go lookup()
	}
	return ""
}

// lookupGroupSubject asks WhatsApp for a group's subject and stores it.
func lookupGroupSubject(store *MessageStore, src groupInfoSource, jid types.JID) {
	ctx, cancel := context.WithTimeout(context.Background(), groupLookupTimeout)
	defer cancel()
	info, err := src.GetGroupInfo(ctx, jid)
	if err != nil || info == nil {
		return
	}
	setChatTitle(store, jid, info.Name)
}

// setChatTitle records a group's subject or a channel's name, and stores it on
// the chat if the chat exists.
func setChatTitle(store *MessageStore, jid types.JID, name string) {
	store.names.SetGroupName(jid, name)
	if name := store.names.groupName(jid); name != "" {
		store.SetChatName(jid.String(), name)
	}
}

// channelInfoSource is the part of the WhatsApp client that channel names come from.
type channelInfoSource interface {
	GetNewsletterInfo(ctx context.Context, jid types.JID) (*types.NewsletterMetadata, error)
}

// channelSource is the client as a channelInfoSource, or nil when there is no client.
func channelSource(client *whatsmeow.Client) channelInfoSource {
	if client == nil {
		return nil
	}
	return client
}

// channelName is a channel's name, found the way groupSubject finds a group's:
// cached, hinted or stored, else asked for once in the background. A channel
// (an @newsletter chat) posts as itself and has no contact behind it, so its
// ID, a long number, must never be shown as if it were a phone number.
func channelName(store *MessageStore, src channelInfoSource, jid types.JID, hint string) string {
	if jid.Server != types.NewsletterServer {
		return ""
	}
	var lookup func()
	if src != nil {
		lookup = func() { lookupChannelName(store, src, jid) }
	}
	return nameOrLookup(store, jid, hint, lookup)
}

// lookupChannelName asks WhatsApp for a channel's name and stores it.
func lookupChannelName(store *MessageStore, src channelInfoSource, jid types.JID) {
	ctx, cancel := context.WithTimeout(context.Background(), groupLookupTimeout)
	defer cancel()
	meta, err := src.GetNewsletterInfo(ctx, jid)
	if err != nil || meta == nil {
		return
	}
	setChatTitle(store, jid, meta.ThreadMeta.Name.Text)
}

// broadcastName is the name stored for a broadcast chat: "Status" for status
// updates. Broadcast lists get none, so the list's ID is shown.
func broadcastName(jid types.JID) string {
	if jid.User == types.StatusBroadcastJID.User {
		return "Status"
	}
	return ""
}

// debouncer runs fn once things have been quiet for delay.
type debouncer struct {
	mu    sync.Mutex
	delay time.Duration
	fn    func()
	timer *time.Timer
}

func (d *debouncer) Trigger() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.timer == nil {
		d.timer = time.AfterFunc(d.delay, d.fn)
		return
	}
	d.timer.Reset(d.delay)
}

// refreshNames backfills the stored chat names and logs how many changed.
func refreshNames(store *MessageStore, logger waLog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	n, err := store.BackfillChatNames(ctx)
	if err != nil {
		logger.Warnf("Failed to refresh chat names: %v", err)
	} else if n > 0 {
		logger.Infof("Updated the names of %d chats", n)
	}
}

// syncNamesAfterConnect loads every group subject and, for a session whose contact
// store has no address-book names (linked by an older bridge, or the sync was cut
// short), re-fetches the address book once. Then it backfills the stored names.
func syncNamesAfterConnect(client *whatsmeow.Client, store *MessageStore, resynced *sync.Once, logger waLog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if groups, err := client.GetJoinedGroups(ctx); err != nil {
		logger.Warnf("Failed to load group names: %v", err)
	} else {
		for _, g := range groups {
			if g != nil {
				setChatTitle(store, g.JID, g.Name)
			}
		}
	}

	if channels, err := client.GetSubscribedNewsletters(ctx); err != nil {
		logger.Warnf("Failed to load channel names: %v", err)
	} else {
		for _, ch := range channels {
			if ch != nil {
				setChatTitle(store, ch.ID, ch.ThreadMeta.Name.Text)
			}
		}
	}

	if client.Store != nil && client.Store.Contacts != nil {
		contacts, err := client.Store.Contacts.GetAllContacts(ctx)
		if err == nil && countAddressBookNames(contacts) == 0 {
			resynced.Do(func() {
				logger.Infof("No address-book names stored yet: fetching contacts from WhatsApp")
				if err := client.FetchAppState(ctx, appstate.WAPatchCriticalUnblockLow, true, false); err != nil {
					logger.Warnf("Failed to fetch contacts: %v", err)
				}
			})
		}
	}

	refreshNames(store, logger)
}

func countAddressBookNames(contacts map[types.JID]types.ContactInfo) int {
	n := 0
	for _, c := range contacts {
		if cleanName(c.FullName) != "" || cleanName(c.FirstName) != "" {
			n++
		}
	}
	return n
}
