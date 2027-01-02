package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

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

	// Damaged is where a file that could not be read was put aside, "" if all
	// was well.
	Damaged string
}

// Dir returns the directory holding the cache DB (outbox attachment
// copies live in Dir()/outbox).
func (s *Store) Dir() string {
	if s == nil || s.path == "" {
		return ""
	}
	return filepath.Dir(s.path)
}

// FileURI writes a path the way SQLite reads it: "#", "?" and "%" in a
// folder's name must not cut it short.
func FileURI(path string) string {
	return "file:" + strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(path))
}

// IsDamaged: the file is there, but it is no database, or no longer.
func IsDamaged(err error) bool {
	var e *sqlite.Error
	if !errors.As(err, &e) {
		return false
	}
	c := e.Code() & 0xff
	return c == sqlite3.SQLITE_NOTADB || c == sqlite3.SQLITE_CORRUPT
}

// PutAside gives a file that cannot be read another name, so a new one can
// take its place. Nothing is deleted.
func PutAside(path string) (string, error) {
	to := path + ".damaged-" + time.Now().Format("20060102-150405.000")
	for _, end := range []string{"-wal", "-shm"} { // they belong to the old one
		if err := os.Rename(path+end, to+end); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	_ = os.Chmod(path, 0o600)
	return to, os.Rename(path, to)
}

// Open opens (and if needed, initializes) the SQLite database at path. A
// damaged one is put aside.
func Open(path string) (*Store, error) {
	s, err := open(path)
	if !IsDamaged(err) {
		return s, err
	}
	old, e := PutAside(path)
	if e != nil {
		return nil, errors.Join(err, e)
	}
	if s, err = open(path); err == nil {
		s.Damaged = old
	}
	return s, err
}

func open(path string) (*Store, error) {
	if err := PrivateFile(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", FileURI(path)+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=secure_delete(1)")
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

// PrivateFile creates path if needed and restricts it (and its folder) to
// the current user. SQLite gives its -wal/-shm files the same mode.
func PrivateFile(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	_ = os.Chmod(dir, 0o700)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	f.Close()
	return os.Chmod(path, 0o600)
}

// migrate adds columns/tables introduced after the first schema version.
// Idempotent: safe on every Open.
func migrate(db *sql.DB) error {
	if _, err := db.Exec(outboxSchema + uiSchema + holesSchema); err != nil {
		return err
	}
	for table, add := range map[string]map[string]string{
		"chats": {
			"last_text":   `ALTER TABLE chats ADD COLUMN last_text TEXT NOT NULL DEFAULT ''`,
			"last_sender": `ALTER TABLE chats ADD COLUMN last_sender TEXT NOT NULL DEFAULT ''`,
			"last_out":    `ALTER TABLE chats ADD COLUMN last_out INTEGER NOT NULL DEFAULT 0`,
			// handle: DM phone number ("+91…") for WhatsApp chats.
			"handle":     `ALTER TABLE chats ADD COLUMN handle TEXT NOT NULL DEFAULT ''`,
			"flags":      `ALTER TABLE chats ADD COLUMN flags INTEGER NOT NULL DEFAULT 0`,
			"mute_until": `ALTER TABLE chats ADD COLUMN mute_until INTEGER NOT NULL DEFAULT 0`,
			"cleared_at": `ALTER TABLE chats ADD COLUMN cleared_at INTEGER NOT NULL DEFAULT 0`,
			// last_expires: when last_text must be gone, 0 = never.
			"last_expires": `ALTER TABLE chats ADD COLUMN last_expires INTEGER NOT NULL DEFAULT 0`,
		},
		"messages": {
			// attachments: JSON []core.Attachment (photo/file markers
			// must survive restart, not just the caption text).
			"attachments": `ALTER TABLE messages ADD COLUMN attachments TEXT NOT NULL DEFAULT ''`,
			"status":      `ALTER TABLE messages ADD COLUMN status TEXT NOT NULL DEFAULT 'sent'`,
			// extra: JSON of messageExtra (reply, reactions, flags).
			"expires": `ALTER TABLE messages ADD COLUMN expires INTEGER NOT NULL DEFAULT 0`,
			"extra":   `ALTER TABLE messages ADD COLUMN extra TEXT NOT NULL DEFAULT ''`,
		},
		"outbox": {
			"mentions": `ALTER TABLE outbox ADD COLUMN mentions TEXT NOT NULL DEFAULT ''`,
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
	_, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_messages_expires ON messages (expires) WHERE expires > 0`)
	if err != nil {
		return err
	}
	// People who were only nearby and with whom nothing was ever written
	// (core.Chat.Passing) come back by themselves when they are near.
	if _, err := db.Exec(`DELETE FROM chats WHERE platform = 'local' AND is_group = 0 AND updated_at <= 0 AND last_text = '' AND last_sender = ''
		AND flags = 0 AND mute_until = 0 AND cleared_at = 0
		AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.platform = chats.platform AND m.chat_id = chats.id)
		AND NOT EXISTS (SELECT 1 FROM outbox o WHERE o.platform = chats.platform AND o.chat_id = chats.id)
		AND NOT EXISTS (SELECT 1 FROM drafts d WHERE d.platform = chats.platform AND d.chat_id = chats.id)`); err != nil {
		return err
	}
	// Before version 1, deleted text stayed in the free parts of the file.
	var v int
	if db.QueryRow(`PRAGMA user_version`).Scan(&v) == nil && v < 1 {
		if _, err := db.Exec(`VACUUM; PRAGMA user_version = 1; PRAGMA wal_checkpoint(TRUNCATE)`); err != nil && IsDamaged(err) {
			return err
		} // no room for it now: again at the next start
	}
	return nil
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

	stmt, err := tx.Prepare(`INSERT INTO chats (id, platform, name, handle, is_group, unread, updated_at, last_text, last_sender, last_out, flags, mute_until, last_expires)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(platform, id) DO UPDATE SET
			name = CASE WHEN excluded.name = '' THEN chats.name ELSE excluded.name END,
			handle = CASE WHEN excluded.handle = '' THEN chats.handle ELSE excluded.handle END,
			is_group = excluded.is_group,
			unread = excluded.unread,
			flags = excluded.flags,
			mute_until = excluded.mute_until,
			updated_at = MAX(chats.updated_at, excluded.updated_at),
			last_text = CASE WHEN excluded.updated_at >= chats.updated_at
				AND (excluded.last_text <> '' OR excluded.last_sender <> '')
				THEN excluded.last_text ELSE chats.last_text END,
			last_sender = CASE WHEN excluded.updated_at >= chats.updated_at
				AND (excluded.last_text <> '' OR excluded.last_sender <> '')
				THEN excluded.last_sender ELSE chats.last_sender END,
			last_out = CASE WHEN excluded.updated_at >= chats.updated_at
				AND (excluded.last_text <> '' OR excluded.last_sender <> '')
				THEN excluded.last_out ELSE chats.last_out END,
			last_expires = CASE WHEN excluded.updated_at >= chats.updated_at
				AND (excluded.last_text <> '' OR excluded.last_sender <> '')
				THEN excluded.last_expires ELSE chats.last_expires END`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, c := range chats {
		updated := c.UpdatedAt
		var lastText, lastSender string
		var lastOut int
		var lastExpires int64
		if c.LastMessage != nil && !c.LastMessage.Gone(time.Now()) {
			if updated.IsZero() {
				updated = c.LastMessage.Timestamp
			}
			lastText = c.LastMessage.Preview()
			lastSender = c.LastMessage.Sender.DisplayName
			lastOut = boolInt(c.LastMessage.Out)
			lastExpires = unixOrZero(c.LastMessage.Expires)
		}
		if _, err := stmt.Exec(c.ID, string(c.Platform), c.Name, c.Phone, boolInt(c.IsGroup),
			c.UnreadCount, unixOrZero(updated), lastText, lastSender, lastOut, chatFlags(c), unixOrZero(c.MutedUntil), lastExpires); err != nil {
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
		(id, platform, chat_id, sender_id, sender_name, sender_handle, text, ts, is_out, attachments, status, extra, expires)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(platform, chat_id, id) DO UPDATE SET
			sender_id = CASE WHEN excluded.sender_id = '' THEN messages.sender_id ELSE excluded.sender_id END,
			sender_name = CASE WHEN excluded.sender_name = '' THEN messages.sender_name ELSE excluded.sender_name END,
			sender_handle = CASE WHEN excluded.sender_handle = '' THEN messages.sender_handle ELSE excluded.sender_handle END,
			text = CASE WHEN messages.status = 'hidden' THEN '' WHEN excluded.text = '' THEN messages.text ELSE excluded.text END,
			ts = CASE WHEN excluded.ts = 0 THEN messages.ts ELSE excluded.ts END,
			is_out = excluded.is_out,
			attachments = CASE WHEN messages.status = 'hidden' THEN '' WHEN excluded.attachments = '' THEN messages.attachments
				-- a file already saved on this computer stays linked
				-- (a service may only remember where it was before)
				WHEN CASE WHEN json_valid(messages.attachments) THEN json_extract(messages.attachments, '$[0].URL') END <> '' THEN messages.attachments
				ELSE excluded.attachments END,
			expires = CASE WHEN excluded.expires = 0 THEN messages.expires ELSE excluded.expires END,
			extra = CASE WHEN excluded.extra = '' THEN messages.extra ELSE excluded.extra END,
			status = CASE WHEN instr('sent delivered read hidden', excluded.status) >= instr('sent delivered read hidden', messages.status)
				THEN excluded.status ELSE messages.status END`)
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
			m.Text, unixOrZero(m.Timestamp), boolInt(m.Out), atts, statusOrSent(m.Status), encodeExtra(m), unixOrZero(m.Expires),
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
	rows, err := s.db.Query(`SELECT id, platform, name, handle, is_group, unread, updated_at, last_text, last_sender, last_out, flags, mute_until, last_expires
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
			flags      int
			muteUntil  int64
			expires    int64
		)
		if err := rows.Scan(&c.ID, &plat, &c.Name, &c.Phone, &isGroup, &c.UnreadCount, &updatedAt, &lastText, &lastSender, &lastOut, &flags, &muteUntil, &expires); err != nil {
			return nil, err
		}
		c.Platform = core.Platform(plat)
		if c.Platform == "" {
			c.Platform = core.PlatformTelegram // legacy rows
		}
		c.IsGroup = isGroup != 0
		setChatFlags(&c, flags)
		if muteUntil > 0 {
			c.MutedUntil = time.Unix(muteUntil, 0).UTC()
		}
		if updatedAt > 0 {
			c.UpdatedAt = time.Unix(updatedAt, 0).UTC()
		}
		if lastText != "" || lastSender != "" {
			c.LastMessage = &core.Message{
				Platform: c.Platform, ChatID: c.ID, Text: lastText,
				Timestamp: c.UpdatedAt, Out: lastOut != 0,
				Sender: core.User{Platform: c.Platform, DisplayName: lastSender},
			}
			if expires > 0 {
				c.LastMessage.Expires = time.Unix(expires, 0).UTC()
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
	rows, err := s.db.Query(`SELECT id, platform, sender_id, sender_name, sender_handle, text, ts, is_out, attachments, status, extra, expires
		FROM messages WHERE chat_id = ? AND (? = '' OR platform = ?) AND `+visible+`
		ORDER BY ts ASC, rowid ASC`, chatID, string(platform), string(platform))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows, chatID)
}

// SearchMessages finds cached messages on one platform whose text
// contains query (case-insensitive), newest first, capped at limit
// (<=0 means 500). An empty platform searches everything, so search works
// offline and across platforms.
func (s *Store) SearchMessages(platform core.Platform, query string, limit int) ([]core.Message, error) {
	if limit <= 0 {
		limit = 500
	}
	esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query)
	rows, err := s.db.Query(`SELECT id, platform, sender_id, sender_name, sender_handle, text, ts, is_out, attachments, status, extra, expires, chat_id
		FROM messages WHERE (? = '' OR platform = ?) AND text LIKE ? ESCAPE '\' AND `+visible+`
		ORDER BY ts DESC, rowid DESC LIMIT ?`,
		string(platform), string(platform), "%"+esc+"%", limit)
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
			expires    int64
			isOut      int
			atts       string
			status     string
			extra      string
			rowChatID  string
		)
		dest := []interface{}{&m.ID, &plat, &senderID, &senderName, &handle, &m.Text, &ts, &isOut, &atts, &status, &extra, &expires}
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
		if expires > 0 {
			m.Expires = time.Unix(expires, 0).UTC()
		}
		m.Out = isOut != 0
		m.Status = core.MessageStatus(status)
		decodeExtra(extra, &m)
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
	err := s.db.Close()
	// What is being asked right now keeps the file open a little longer.
	for end := time.Now().Add(2 * time.Second); s.db.Stats().OpenConnections > 0 && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	return err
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
