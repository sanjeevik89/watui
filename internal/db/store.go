package db

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
	"github.com/sanjeevik89/watui/pkg/types"
)

// Store handles database operations
type Store struct {
	db *sql.DB
}

// NewStore creates a new database store
func NewStore(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+dbPath+"?cache=shared")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Test connection
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	s := &Store{db: db}

	// Initialize schema
	if err := s.initSchema(); err != nil {
		return nil, err
	}

	return s, nil
}

func (s *Store) initSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS contacts (
		jid TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		is_group INTEGER,
		presence INTEGER,
		last_msg TEXT,
		unread_count INTEGER,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS messages (
		id TEXT PRIMARY KEY,
		jid TEXT NOT NULL,
		from_jid TEXT NOT NULL,
		text TEXT,
		timestamp DATETIME NOT NULL,
		delivered INTEGER DEFAULT 0,
		read INTEGER DEFAULT 0,
		is_own INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY(jid) REFERENCES contacts(jid)
	);

	CREATE INDEX IF NOT EXISTS idx_messages_jid ON messages(jid);
	CREATE INDEX IF NOT EXISTS idx_messages_timestamp ON messages(timestamp);
	`

	_, err := s.db.Exec(schema)
	return err
}

// SaveContact saves or updates a contact
func (s *Store) SaveContact(contact types.Contact) error {
	query := `
	INSERT INTO contacts (jid, name, is_group, presence, last_msg, unread_count)
	VALUES (?, ?, ?, ?, ?, ?)
	ON CONFLICT(jid) DO UPDATE SET
		name = excluded.name,
		presence = excluded.presence,
		last_msg = excluded.last_msg,
		unread_count = excluded.unread_count,
		updated_at = CURRENT_TIMESTAMP
	`

	isGroup := 0
	if contact.IsGroup {
		isGroup = 1
	}

	presence := 0
	if contact.Presence {
		presence = 1
	}

	_, err := s.db.Exec(query, contact.JID, contact.Name, isGroup, presence, contact.LastMsg, contact.Unread)
	return err
}

// GetContact retrieves a contact by JID
func (s *Store) GetContact(jid string) (*types.Contact, error) {
	query := `SELECT jid, name, is_group, presence, last_msg, unread_count FROM contacts WHERE jid = ?`

	var c types.Contact
	var isGroup, presence int

	err := s.db.QueryRow(query, jid).Scan(&c.JID, &c.Name, &isGroup, &presence, &c.LastMsg, &c.Unread)
	if err != nil {
		return nil, err
	}

	c.IsGroup = isGroup == 1
	c.Presence = presence == 1
	if c.Presence {
		c.Icon = "🟢"
	} else {
		c.Icon = "⚫"
	}

	return &c, nil
}

// GetAllContacts retrieves all contacts
func (s *Store) GetAllContacts() ([]types.Contact, error) {
	query := `SELECT jid, name, is_group, presence, last_msg, unread_count FROM contacts ORDER BY updated_at DESC`

	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var contacts []types.Contact

	for rows.Next() {
		var c types.Contact
		var isGroup, presence int

		if err := rows.Scan(&c.JID, &c.Name, &isGroup, &presence, &c.LastMsg, &c.Unread); err != nil {
			return nil, err
		}

		c.IsGroup = isGroup == 1
		c.Presence = presence == 1
		if c.Presence {
			c.Icon = "🟢"
		} else {
			c.Icon = "⚫"
		}

		contacts = append(contacts, c)
	}

	return contacts, rows.Err()
}

// SaveMessage saves a message
func (s *Store) SaveMessage(msg types.Message) error {
	query := `
	INSERT INTO messages (id, jid, from_jid, text, timestamp, delivered, read, is_own)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`

	delivered := 0
	if msg.Delivered {
		delivered = 1
	}

	read := 0
	if msg.Read {
		read = 1
	}

	isOwn := 0
	if msg.IsOwn {
		isOwn = 1
	}

	_, err := s.db.Exec(query, msg.ID, msg.From, msg.From, msg.Text, msg.Timestamp, delivered, read, isOwn)
	return err
}

// GetMessages retrieves messages for a JID
func (s *Store) GetMessages(jid string, limit int) ([]types.Message, error) {
	query := `
	SELECT id, jid, from_jid, text, timestamp, delivered, read, is_own
	FROM messages
	WHERE jid = ?
	ORDER BY timestamp DESC
	LIMIT ?
	`

	rows, err := s.db.Query(query, jid, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []types.Message

	for rows.Next() {
		var m types.Message
		var delivered, read, isOwn int

		if err := rows.Scan(&m.ID, &m.From, &m.From, &m.Text, &m.Timestamp, &delivered, &read, &isOwn); err != nil {
			return nil, err
		}

		m.Delivered = delivered == 1
		m.Read = read == 1
		m.IsOwn = isOwn == 1

		messages = append(messages, m)
	}

	// Reverse to get chronological order
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}

	return messages, rows.Err()
}

// MarkMessageDelivered marks a message as delivered
func (s *Store) MarkMessageDelivered(msgID string) error {
	query := `UPDATE messages SET delivered = 1 WHERE id = ?`
	_, err := s.db.Exec(query, msgID)
	return err
}

// MarkMessageRead marks a message as read
func (s *Store) MarkMessageRead(msgID string) error {
	query := `UPDATE messages SET read = 1 WHERE id = ?`
	_, err := s.db.Exec(query, msgID)
	return err
}

// Close closes the database connection
func (s *Store) Close() error {
	return s.db.Close()
}
