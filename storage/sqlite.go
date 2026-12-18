package storage

import (
	"database/sql"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"github.com/SaiArnav/ZetaChat/core"
)

const schema = `
CREATE TABLE IF NOT EXISTS chats (
	id          TEXT NOT NULL,
	platform    TEXT NOT NULL,
	name        TEXT NOT NULL DEFAULT '',
	is_group    INTEGER NOT NULL DEFAULT 0,
	unread      INTEGER NOT NULL DEFAULT 0,
	updated_at  INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (platform, id)
);

CREATE TABLE IF NOT EXISTS messages (
	id           TEXT NOT NULL,
	platform     TEXT NOT NULL,
	chat_id      TEXT NOT NULL,
	sender_id    TEXT NOT NULL DEFAULT '',
	sender_name  TEXT NOT NULL DEFAULT '',
	sender_handle TEXT NOT NULL DEFAULT '',
	text         TEXT NOT NULL DEFAULT '',
	ts           INTEGER NOT NULL DEFAULT 0,
	is_out       INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (platform, chat_id, id)
);

CREATE INDEX IF NOT EXISTS idx_messages_chat ON messages (platform, chat_id, ts);
`

// Store wraps a local SQLite database used to cache chats and messages
// so the TUI is fast on startup and can show history offline.
type Store struct {
	db   *sql.DB
	path string
}

// Dir returns the directory holding the cache DB (outbox attachment
// copies live in Dir()/outbox).
func (s *Store) Dir() string {
	if s == nil || s.path == "" {
		return ""
	}
	return filepath.Dir(s.path)
}

// Open opens (and if needed, initializes) the SQLite database at path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite: single writer
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, path: path}, nil
}

// migrate adds columns/tables introduced after the first schema version.
// Idempotent: safe on every Open.
func migrate(db *sql.DB) error {
	cols := map[string]bool{}
	rows, err := db.Query(`PRAGMA table_info(chats)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull, pk int
		var dflt interface{}
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		cols[name] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for col, ddl := range map[string]string{
		"last_text":   `ALTER TABLE chats ADD COLUMN last_text TEXT NOT NULL DEFAULT ''`,
		"last_sender": `ALTER TABLE chats ADD COLUMN last_sender TEXT NOT NULL DEFAULT ''`,
		"last_out":    `ALTER TABLE chats ADD COLUMN last_out INTEGER NOT NULL DEFAULT 0`,
	} {
		if !cols[col] {
			if _, err := db.Exec(ddl); err != nil {
				return err
			}
		}
	}
	_, err = db.Exec(outboxSchema)
	return err
}

// SaveChats upserts chats into the cache.
func (s *Store) SaveChats(chats []core.Chat) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT INTO chats (id, platform, name, is_group, unread, updated_at, last_text, last_sender, last_out)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(platform, id) DO UPDATE SET
			name = excluded.name,
			is_group = excluded.is_group,
			unread = excluded.unread,
			updated_at = excluded.updated_at,
			last_text = excluded.last_text,
			last_sender = excluded.last_sender,
			last_out = excluded.last_out`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, c := range chats {
		updated := c.UpdatedAt
		var lastText, lastSender string
		var lastOut int
		if c.LastMessage != nil {
			if updated.IsZero() {
				updated = c.LastMessage.Timestamp
			}
			lastText = c.LastMessage.Text
			lastSender = c.LastMessage.Sender.DisplayName
			lastOut = boolInt(c.LastMessage.Out)
		}
		if _, err := stmt.Exec(c.ID, string(c.Platform), c.Name, boolInt(c.IsGroup),
			c.UnreadCount, updated.Unix(), lastText, lastSender, lastOut); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveMessages upserts messages into the cache.
func (s *Store) SaveMessages(messages []core.Message) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT INTO messages
		(id, platform, chat_id, sender_id, sender_name, sender_handle, text, ts, is_out)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(platform, chat_id, id) DO UPDATE SET
			sender_name = excluded.sender_name,
			sender_handle = excluded.sender_handle,
			text = excluded.text,
			ts = excluded.ts,
			is_out = excluded.is_out`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, m := range messages {
		if _, err := stmt.Exec(
			m.ID, string(m.Platform), m.ChatID,
			m.Sender.ID, m.Sender.DisplayName, m.Sender.Handle,
			m.Text, m.Timestamp.Unix(), boolInt(m.Out),
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CachedChats reads all cached chats.
func (s *Store) CachedChats() ([]core.Chat, error) {
	rows, err := s.db.Query(`SELECT id, platform, name, is_group, unread, updated_at, last_text, last_sender, last_out FROM chats ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	chats := make([]core.Chat, 0, 32)
	for rows.Next() {
		var (
			c          core.Chat
			platform   string
			isGroup    int
			updatedAt  int64
			lastText   string
			lastSender string
			lastOut    int
		)
		if err := rows.Scan(&c.ID, &platform, &c.Name, &isGroup, &c.UnreadCount, &updatedAt, &lastText, &lastSender, &lastOut); err != nil {
			return nil, err
		}
		c.Platform = core.Platform(platform)
		if c.Platform == "" {
			c.Platform = core.PlatformTelegram // legacy rows
		}
		c.IsGroup = isGroup != 0
		if updatedAt > 0 {
			c.UpdatedAt = time.Unix(updatedAt, 0)
		}
		if lastText != "" {
			c.LastMessage = &core.Message{
				Platform: c.Platform, ChatID: c.ID, Text: lastText,
				Timestamp: c.UpdatedAt, Out: lastOut != 0,
				Sender: core.User{DisplayName: lastSender},
			}
		}
		chats = append(chats, c)
	}
	return chats, rows.Err()
}

// CachedMessages reads cached messages for a chat, oldest first.
func (s *Store) CachedMessages(chatID string) ([]core.Message, error) {
	return s.CachedMessagesFor("", chatID)
}

// CachedMessagesFor is CachedMessages scoped to one platform, so identical
// chat IDs on different platforms never mix. Empty platform matches any
// (legacy callers); the returned messages always carry their real platform.
func (s *Store) CachedMessagesFor(platform core.Platform, chatID string) ([]core.Message, error) {
	rows, err := s.db.Query(`SELECT id, platform, sender_id, sender_name, sender_handle, text, ts, is_out
		FROM messages WHERE chat_id = ? AND (? = '' OR platform = ?)
		ORDER BY ts ASC, rowid ASC`, chatID, string(platform), string(platform))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	msgs := make([]core.Message, 0, 64)
	for rows.Next() {
		var (
			m          core.Message
			plat       string
			senderID   string
			senderName string
			handle     string
			ts         int64
			isOut      int
		)
		if err := rows.Scan(&m.ID, &plat, &senderID, &senderName, &handle, &m.Text, &ts, &isOut); err != nil {
			return nil, err
		}
		m.ChatID = chatID
		m.Platform = core.Platform(plat)
		m.Sender = core.User{ID: senderID, DisplayName: senderName, Handle: handle}
		m.Timestamp = time.Unix(ts, 0)
		m.Out = isOut != 0
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

// Close closes the database.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ChatCount is one platform's cached chat/unread totals.
type ChatCount struct {
	Chats  int
	Unread int
}

// ChatCounts returns cached chat + unread totals grouped by platform,
// so opening-page cards show strictly their own platform's numbers.
// Legacy rows with an empty platform count as Telegram (they predate
// the platform tag, when Telegram was the only platform).
func (s *Store) ChatCounts() (map[core.Platform]ChatCount, error) {
	rows, err := s.db.Query(`SELECT
		CASE WHEN platform = '' THEN 'telegram' ELSE platform END AS p,
		COUNT(*), COALESCE(SUM(unread), 0)
		FROM chats GROUP BY p`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[core.Platform]ChatCount{}
	for rows.Next() {
		var p string
		var c ChatCount
		if err := rows.Scan(&p, &c.Chats, &c.Unread); err != nil {
			return nil, err
		}
		out[core.Platform(p)] = c
	}
	return out, rows.Err()
}
