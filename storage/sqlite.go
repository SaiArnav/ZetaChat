package storage

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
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
	for table, add := range map[string]map[string]string{
		"chats": {
			"last_text":   `ALTER TABLE chats ADD COLUMN last_text TEXT NOT NULL DEFAULT ''`,
			"last_sender": `ALTER TABLE chats ADD COLUMN last_sender TEXT NOT NULL DEFAULT ''`,
			"last_out":    `ALTER TABLE chats ADD COLUMN last_out INTEGER NOT NULL DEFAULT 0`,
			// handle: DM phone number ("+91…") for WhatsApp chats.
			"handle": `ALTER TABLE chats ADD COLUMN handle TEXT NOT NULL DEFAULT ''`,
		},
		"messages": {
			// attachments: JSON []core.Attachment (photo/file markers
			// must survive restart, not just the caption text).
			"attachments": `ALTER TABLE messages ADD COLUMN attachments TEXT NOT NULL DEFAULT ''`,
		},
	} {
		cols, err := tableColumns(db, table)
		if err != nil {
			return err
		}
		for col, ddl := range add {
			if !cols[col] {
				if _, err := db.Exec(ddl); err != nil {
					return err
				}
			}
		}
	}
	_, err := db.Exec(outboxSchema)
	return err
}

func tableColumns(db *sql.DB, table string) (map[string]bool, error) {
	cols := map[string]bool{}
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull, pk int
		var dflt interface{}
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

// SaveChats upserts chats into the cache. The upsert is monotonic:
// a stale/partial snapshot (e.g. a group list with no preview, or an
// older history chunk) must never erase a known name, phone, preview
// or last-activity time. Empty fields keep the stored value, and
// updated_at / last_* only move forward.
func (s *Store) SaveChats(chats []core.Chat) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT INTO chats (id, platform, name, handle, is_group, unread, updated_at, last_text, last_sender, last_out)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(platform, id) DO UPDATE SET
			name = CASE WHEN excluded.name = '' THEN chats.name ELSE excluded.name END,
			handle = CASE WHEN excluded.handle = '' THEN chats.handle ELSE excluded.handle END,
			is_group = excluded.is_group,
			unread = excluded.unread,
			updated_at = MAX(chats.updated_at, excluded.updated_at),
			last_text = CASE WHEN excluded.updated_at >= chats.updated_at
				AND (excluded.last_text <> '' OR excluded.last_sender <> '')
				THEN excluded.last_text ELSE chats.last_text END,
			last_sender = CASE WHEN excluded.updated_at >= chats.updated_at
				AND (excluded.last_text <> '' OR excluded.last_sender <> '')
				THEN excluded.last_sender ELSE chats.last_sender END,
			last_out = CASE WHEN excluded.updated_at >= chats.updated_at
				AND (excluded.last_text <> '' OR excluded.last_sender <> '')
				THEN excluded.last_out ELSE chats.last_out END`)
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
			if lastText == "" && len(c.LastMessage.Attachments) > 0 {
				lastText = "[file] " + c.LastMessage.Attachments[0].FileName
			}
			lastSender = c.LastMessage.Sender.DisplayName
			lastOut = boolInt(c.LastMessage.Out)
		}
		if _, err := stmt.Exec(c.ID, string(c.Platform), c.Name, c.Phone, boolInt(c.IsGroup),
			c.UnreadCount, updated.Unix(), lastText, lastSender, lastOut); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveMessages upserts messages into the cache. The primary key
// (platform, chat_id, id) dedupes re-delivered history/live copies of
// the same message; the upsert keeps known text/sender/attachments
// when a later copy carries less.
func (s *Store) SaveMessages(messages []core.Message) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT INTO messages
		(id, platform, chat_id, sender_id, sender_name, sender_handle, text, ts, is_out, attachments)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(platform, chat_id, id) DO UPDATE SET
			sender_id = CASE WHEN excluded.sender_id = '' THEN messages.sender_id ELSE excluded.sender_id END,
			sender_name = CASE WHEN excluded.sender_name = '' THEN messages.sender_name ELSE excluded.sender_name END,
			sender_handle = CASE WHEN excluded.sender_handle = '' THEN messages.sender_handle ELSE excluded.sender_handle END,
			text = CASE WHEN excluded.text = '' THEN messages.text ELSE excluded.text END,
			ts = CASE WHEN excluded.ts = 0 THEN messages.ts ELSE excluded.ts END,
			is_out = excluded.is_out,
			attachments = CASE WHEN excluded.attachments = '' THEN messages.attachments ELSE excluded.attachments END`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, m := range messages {
		atts := ""
		if len(m.Attachments) > 0 {
			if b, err := json.Marshal(m.Attachments); err == nil {
				atts = string(b)
			}
		}
		if _, err := stmt.Exec(
			m.ID, string(m.Platform), m.ChatID,
			m.Sender.ID, m.Sender.DisplayName, m.Sender.Handle,
			m.Text, m.Timestamp.Unix(), boolInt(m.Out), atts,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CachedChats reads all cached chats, most recent activity first.
func (s *Store) CachedChats() ([]core.Chat, error) {
	return s.cachedChats("")
}

// CachedChatsFor reads cached chats for one platform only (the
// WhatsApp adapter reloads its own history on start without pulling
// in Telegram rows).
func (s *Store) CachedChatsFor(platform core.Platform) ([]core.Chat, error) {
	return s.cachedChats(platform)
}

func (s *Store) cachedChats(platform core.Platform) ([]core.Chat, error) {
	rows, err := s.db.Query(`SELECT id, platform, name, handle, is_group, unread, updated_at, last_text, last_sender, last_out
		FROM chats WHERE (? = '' OR platform = ?) ORDER BY updated_at DESC, name ASC`,
		string(platform), string(platform))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	chats := make([]core.Chat, 0, 32)
	for rows.Next() {
		var (
			c          core.Chat
			plat       string
			isGroup    int
			updatedAt  int64
			lastText   string
			lastSender string
			lastOut    int
		)
		if err := rows.Scan(&c.ID, &plat, &c.Name, &c.Phone, &isGroup, &c.UnreadCount, &updatedAt, &lastText, &lastSender, &lastOut); err != nil {
			return nil, err
		}
		c.Platform = core.Platform(plat)
		if c.Platform == "" {
			c.Platform = core.PlatformTelegram // legacy rows
		}
		c.IsGroup = isGroup != 0
		if updatedAt > 0 {
			c.UpdatedAt = time.Unix(updatedAt, 0).UTC()
		}
		if lastText != "" || lastSender != "" {
			c.LastMessage = &core.Message{
				Platform: c.Platform, ChatID: c.ID, Text: lastText,
				Timestamp: c.UpdatedAt, Out: lastOut != 0,
				Sender: core.User{Platform: c.Platform, DisplayName: lastSender},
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
	rows, err := s.db.Query(`SELECT id, platform, sender_id, sender_name, sender_handle, text, ts, is_out, attachments
		FROM messages WHERE chat_id = ? AND (? = '' OR platform = ?)
		ORDER BY ts ASC, rowid ASC`, chatID, string(platform), string(platform))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows, chatID)
}

// SearchMessages finds cached messages on one platform whose text
// contains query (case-insensitive), oldest first, capped at limit
// (<=0 means 500). This is what makes persisted WhatsApp history
// searchable beyond the adapter's bounded in-memory window.
func (s *Store) SearchMessages(platform core.Platform, query string, limit int) ([]core.Message, error) {
	if limit <= 0 {
		limit = 500
	}
	esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query)
	rows, err := s.db.Query(`SELECT id, platform, sender_id, sender_name, sender_handle, text, ts, is_out, attachments, chat_id
		FROM messages WHERE platform = ? AND text LIKE ? ESCAPE '\'
		ORDER BY ts ASC, rowid ASC LIMIT ?`,
		string(platform), "%"+esc+"%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows, "")
}

// scanMessages reads message rows; chatID, when non-empty, is the
// known chat for every row (otherwise each row carries its own).
func scanMessages(rows *sql.Rows, chatID string) ([]core.Message, error) {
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
			atts       string
			rowChatID  string
		)
		dest := []interface{}{&m.ID, &plat, &senderID, &senderName, &handle, &m.Text, &ts, &isOut, &atts}
		if chatID == "" {
			dest = append(dest, &rowChatID)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		m.ChatID = chatID
		if m.ChatID == "" {
			m.ChatID = rowChatID
		}
		m.Platform = core.Platform(plat)
		m.Sender = core.User{ID: senderID, Platform: m.Platform, DisplayName: senderName, Handle: handle}
		if ts > 0 {
			m.Timestamp = time.Unix(ts, 0).UTC()
		}
		m.Out = isOut != 0
		m.Status = core.StatusSent
		if atts != "" {
			_ = json.Unmarshal([]byte(atts), &m.Attachments)
		}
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
