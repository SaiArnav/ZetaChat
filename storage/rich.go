package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

const uiSchema = `
CREATE TABLE IF NOT EXISTS drafts (
	platform   TEXT NOT NULL,
	chat_id    TEXT NOT NULL,
	text       TEXT NOT NULL DEFAULT '',
	reply_to   TEXT NOT NULL DEFAULT '',
	attachment TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (platform, chat_id)
);
CREATE TABLE IF NOT EXISTS ui_state (key TEXT PRIMARY KEY, value TEXT NOT NULL);
`

// visible hides messages deleted for this account only, and anything older
// than the last "clear history", even when a sync delivers them again.
const visible = `messages.status <> 'hidden' AND messages.ts > COALESCE((SELECT cleared_at FROM chats c
	WHERE c.platform = messages.platform AND c.id = messages.chat_id), 0) - (messages.ts = 0)
	AND (messages.expires = 0 OR messages.expires > unixepoch())`

const messageCols = `id, platform, sender_id, sender_name, sender_handle, text, ts, is_out, attachments, status, extra, expires`

type messageExtra struct {
	Reply     *core.Quote     `json:"reply,omitempty"`
	Reactions []core.Reaction `json:"reactions,omitempty"`
	Mentions  []core.Mention  `json:"mentions,omitempty"`
	Edited    bool            `json:"edited,omitempty"`
	Deleted   bool            `json:"deleted,omitempty"`
	Forwarded bool            `json:"forwarded,omitempty"`
	Me        bool            `json:"me,omitempty"`
}

// encodeExtra returns "" when there is nothing to say, which keeps what is
// stored. Telegram always sends the full current state, so there an empty
// value is a fact ("no reactions any more") and is written out.
func encodeExtra(m core.Message) string {
	b, _ := json.Marshal(messageExtra{m.ReplyTo, m.Reactions, m.Mentions, m.Edited, m.Deleted, m.Forwarded, m.MentionsMe})
	if string(b) == "{}" && m.Platform.Base() != core.PlatformTelegram {
		return ""
	}
	return string(b)
}

func decodeExtra(s string, m *core.Message) {
	if s == "" {
		return
	}
	var x messageExtra
	if json.Unmarshal([]byte(s), &x) != nil {
		return
	}
	m.ReplyTo, m.Reactions, m.Mentions = x.Reply, x.Reactions, x.Mentions
	m.Edited, m.Deleted, m.Forwarded, m.MentionsMe = x.Edited, x.Deleted, x.Forwarded, x.Me
	if x.Deleted {
		m.Text, m.Attachments = "", nil
	}
}

func chatFlags(c core.Chat) int {
	return boolInt(c.Pinned) | boolInt(c.Archived)<<1 | boolInt(c.MarkedUnread)<<2 | boolInt(c.Left)<<3 | boolInt(c.ReadOnly)<<4
}

func setChatFlags(c *core.Chat, f int) {
	c.Pinned, c.Archived, c.MarkedUnread, c.Left, c.ReadOnly = f&1 != 0, f&2 != 0, f&4 != 0, f&8 != 0, f&16 != 0
}

func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func statusOrSent(s core.MessageStatus) string {
	if s == "" {
		return string(core.StatusSent)
	}
	return string(s)
}

// RecentMessages returns the newest limit messages of a chat, oldest first.
func (s *Store) RecentMessages(platform core.Platform, chatID string, limit int) ([]core.Message, error) {
	rows, err := s.db.Query(`SELECT `+messageCols+` FROM messages
		WHERE platform = ? AND chat_id = ? AND `+visible+` ORDER BY ts DESC, rowid DESC LIMIT ?`,
		string(platform), chatID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	msgs, err := scanMessages(rows, chatID)
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	return msgs, err
}

// Message returns one cached message; ok is false when it is not known.
func (s *Store) Message(platform core.Platform, chatID, id string) (core.Message, bool) {
	rows, err := s.db.Query(`SELECT `+messageCols+` FROM messages WHERE platform = ? AND chat_id = ? AND id = ?`,
		string(platform), chatID, id)
	if err != nil {
		return core.Message{}, false
	}
	defer rows.Close()
	msgs, err := scanMessages(rows, chatID)
	if err != nil || len(msgs) == 0 {
		return core.Message{}, false
	}
	return msgs[0], true
}

// CountFrom is how many messages RecentMessages must return to include id.
func (s *Store) CountFrom(platform core.Platform, chatID, id string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM messages, (SELECT ts AS t, rowid AS r FROM messages
		WHERE platform = ?1 AND chat_id = ?2 AND id = ?3) hit
		WHERE platform = ?1 AND chat_id = ?2 AND `+visible+`
		AND (messages.ts > hit.t OR (messages.ts = hit.t AND messages.rowid >= hit.r))`,
		string(platform), chatID, id).Scan(&n)
	return n, err
}

// Touched returns the messages that an event is about.
func (s *Store) Touched(ev core.Event) ([]core.Message, error) {
	var rows *sql.Rows
	var err error
	if ev.UpTo != "" {
		rows, err = s.db.Query(`SELECT `+messageCols+`, chat_id FROM messages WHERE platform = ? AND chat_id = ?
			AND is_out = 1 AND status <> ? AND CAST(id AS INTEGER) <= CAST(? AS INTEGER)`,
			string(ev.Platform), ev.ChatID, string(ev.Status), ev.UpTo)
	} else {
		ids, _ := json.Marshal(ev.MessageIDs)
		rows, err = s.db.Query(`SELECT `+messageCols+`, chat_id FROM messages WHERE platform = ?
			AND (? = '' OR chat_id = ?) AND id IN (SELECT value FROM json_each(?))`,
			string(ev.Platform), ev.ChatID, ev.ChatID, string(ids))
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows, "")
}

// ApplyEvent folds an edit, delete, reaction or receipt into the cache.
func (s *Store) ApplyEvent(ev core.Event) error {
	msgs, err := s.Touched(ev)
	if err != nil {
		return err
	}
	var gone []core.Message
	defer func() {
		s.dropFiles(gone)
		s.relist(gone)
	}()
	for i := range msgs {
		before := msgs[i]
		if msgs[i].Status == "hidden" || !ev.Apply(&msgs[i]) {
			continue
		}
		m := &msgs[i]
		if m.Deleted {
			gone = append(gone, before)
		}
		extra := encodeExtra(*m)
		if _, err := s.db.Exec(`UPDATE messages SET text = ?, status = ?, extra = ?,
			attachments = CASE WHEN ? THEN '' ELSE attachments END
			WHERE platform = ? AND chat_id = ? AND id = ?`,
			m.Text, statusOrSent(m.Status), extra, m.Deleted, string(m.Platform), m.ChatID, m.ID); err != nil {
			return err
		}
	}
	return nil
}

// SetAttachmentPath records where a downloaded attachment was saved.
func (s *Store) SetAttachmentPath(m core.Message, index int, path string) error {
	if index < 0 || index >= len(m.Attachments) {
		return nil
	}
	atts := append([]core.Attachment(nil), m.Attachments...)
	atts[index].URL = path
	b, err := json.Marshal(atts)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE messages SET attachments = ? WHERE platform = ? AND chat_id = ? AND id = ?`,
		string(b), string(m.Platform), m.ChatID, m.ID)
	return err
}

// HideMessage removes a message for this account only. The row stays as a
// marker so a later history sync cannot bring it back; its content goes.
func (s *Store) HideMessage(platform core.Platform, chatID, id string) error {
	if m, ok := s.Message(platform, chatID, id); ok {
		defer func() {
			s.dropFiles([]core.Message{m})
			s.relist([]core.Message{m})
		}()
	}
	_, err := s.db.Exec(`UPDATE messages SET status = 'hidden', text = '', attachments = '', extra = ''
		WHERE platform = ? AND chat_id = ? AND id = ?`, string(platform), chatID, id)
	return err
}

// DropExpired deletes the disappearing messages whose time is up and returns
// them. Their files go too. The chat list then shows what is left.
func (s *Store) DropExpired(now time.Time) ([]core.Message, error) {
	rows, err := s.db.Query(`SELECT `+messageCols+`, chat_id FROM messages WHERE expires > 0 AND expires <= ?`, now.Unix())
	if err != nil {
		return nil, err
	}
	gone, err := scanMessages(rows, "")
	rows.Close()
	if err != nil {
		return nil, err
	}
	lines, err := s.lateLines(now) // what is not in messages is known only from the list
	if err != nil || len(gone)+len(lines) == 0 {
		return nil, err
	}
	if _, err := s.db.Exec(`DELETE FROM messages WHERE expires > 0 AND expires <= ?`, now.Unix()); err != nil {
		return nil, err
	}
	s.dropFiles(gone)
	if _, err := s.db.Exec(`UPDATE chats SET last_text = '', last_sender = '', last_expires = 0
		WHERE last_expires > 0 AND last_expires <= ?`, now.Unix()); err != nil {
		return gone, err
	}
	s.relist(append(lines, gone...))
	return gone, nil
}

// lateLines are the chats whose line in the list shows what must be gone.
func (s *Store) lateLines(now time.Time) (ms []core.Message, err error) {
	rows, err := s.db.Query(`SELECT platform, id FROM chats WHERE last_expires > 0 AND last_expires <= ?`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m core.Message
		if err := rows.Scan(&m.Platform, &m.ChatID); err != nil {
			return nil, err
		}
		ms = append(ms, m)
	}
	return ms, rows.Err()
}

// relist takes messages that are gone out of the list of chats, and leaves no
// trace of them in the files.
func (s *Store) relist(gone []core.Message) {
	if len(gone) == 0 {
		return
	}
	defer s.settle()
	done := map[DraftKey]bool{}
	for _, m := range gone {
		k := DraftKey{m.Platform, m.ChatID}
		var shown string
		if done[k] || s.db.QueryRow(`SELECT last_text FROM chats WHERE platform = ? AND id = ?`, string(k.Platform), k.ChatID).Scan(&shown) != nil ||
			shown != "" && shown != m.Preview() {
			continue // it shows another one
		}
		done[k] = true
		var last core.Message
		if ms, err := s.RecentMessages(k.Platform, k.ChatID, 1); err == nil && len(ms) == 1 {
			last = ms[0]
		}
		text := ""
		if last.ID != "" {
			text = last.Preview()
		}
		_, _ = s.db.Exec(`UPDATE chats SET last_text = ?, last_sender = ?, last_out = ?, last_expires = ? WHERE platform = ? AND id = ?`,
			text, last.Sender.DisplayName, boolInt(last.Out), unixOrZero(last.Expires), string(k.Platform), k.ChatID)
	}
}

// settle moves what was changed into the main file and empties the journal,
// where the old text would stay for a while.
func (s *Store) settle() { _, _ = s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`) }

// ClearChat deletes a chat's history up to and including t.
func (s *Store) ClearChat(platform core.Platform, chatID string, t time.Time) error {
	if _, err := s.db.Exec(`UPDATE chats SET cleared_at = ?, last_text = '', last_sender = '', unread = 0
		WHERE platform = ? AND id = ?`, t.Unix(), string(platform), chatID); err != nil {
		return err
	}
	s.dropFiles(s.withFiles(`platform = ? AND chat_id = ? AND ts <= ?`, string(platform), chatID, t.Unix()))
	_, err := s.db.Exec(`DELETE FROM messages WHERE platform = ? AND chat_id = ? AND ts <= ?`,
		string(platform), chatID, t.Unix())
	s.settle()
	return err
}

// ClearCache deletes cached chats, messages and media. The outbox and drafts are
// the user's unsent work and are kept.
func (s *Store) ClearCache() error {
	_, err := s.db.Exec(`DELETE FROM messages; DELETE FROM chats; DELETE FROM holes; VACUUM`)
	s.settle()
	return errors.Join(err, s.dropLost(), os.RemoveAll(s.MediaDir()), os.RemoveAll(filepath.Join(s.Dir(), "local-files")), os.RemoveAll(filepath.Join(s.Dir(), "faces")))
}

// dropLost deletes databases that were put aside, and copies in the outbox that
// nothing waits for any more.
func (s *Store) dropLost() error {
	its, err := s.ListOutbox()
	if err != nil {
		return err
	}
	waits := map[string]bool{}
	for _, it := range its {
		waits[filepath.Base(it.Attachment)] = true
	}
	var errs []error
	drop := func(dir string, lost func(name string) bool) {
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			if e.Type().IsRegular() && lost(e.Name()) {
				errs = append(errs, os.Remove(filepath.Join(dir, e.Name())))
			}
		}
	}
	drop(s.Dir(), func(n string) bool { return strings.HasPrefix(n, filepath.Base(s.path)+".damaged-") })
	drop(filepath.Join(s.Dir(), "outbox"), func(n string) bool { return !waits[n] })
	return errors.Join(errs...)
}

// DropPlatform forgets one account's chats, messages, queue and drafts.
func (s *Store) DropPlatform(p core.Platform) error {
	s.dropFiles(s.withFiles(`platform = ?`, string(p)))
	its, _ := s.queryOutbox(`WHERE platform = ?`, string(p))
	for _, it := range its {
		if it.Attachment != "" { // always a copy, see EnqueueOutbox
			_ = os.Remove(it.Attachment)
		}
	}
	defer s.settle()
	for _, t := range []string{"messages", "chats", "outbox", "drafts", "holes"} {
		if _, err := s.db.Exec(`DELETE FROM `+t+` WHERE platform = ?`, string(p)); err != nil {
			return err
		}
	}
	return os.RemoveAll(s.FaceDir(p))
}

// FaceDir holds the profile photos of one account.
func (s *Store) FaceDir(p core.Platform) string { return filepath.Join(s.Dir(), "faces", string(p)) }

type DraftKey struct {
	Platform core.Platform
	ChatID   string
}

type Draft struct {
	Text       string
	ReplyTo    string
	Attachment string
}

// SaveDraft stores unsent composer content; an empty draft is removed.
func (s *Store) SaveDraft(p core.Platform, chatID string, d Draft) error {
	if d == (Draft{}) {
		_, err := s.db.Exec(`DELETE FROM drafts WHERE platform = ? AND chat_id = ?`, string(p), chatID)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO drafts (platform, chat_id, text, reply_to, attachment) VALUES (?,?,?,?,?)
		ON CONFLICT(platform, chat_id) DO UPDATE SET text=excluded.text, reply_to=excluded.reply_to, attachment=excluded.attachment`,
		string(p), chatID, d.Text, d.ReplyTo, d.Attachment)
	return err
}

func (s *Store) Drafts() (map[DraftKey]Draft, error) {
	rows, err := s.db.Query(`SELECT platform, chat_id, text, reply_to, attachment FROM drafts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[DraftKey]Draft{}
	for rows.Next() {
		var k DraftKey
		var d Draft
		if err := rows.Scan(&k.Platform, &k.ChatID, &d.Text, &d.ReplyTo, &d.Attachment); err != nil {
			return nil, err
		}
		out[k] = d
	}
	return out, rows.Err()
}

// SetState and State keep small UI facts (last chat, scroll position).
func (s *Store) SetState(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO ui_state (key, value) VALUES (?,?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Store) State(key string) string {
	var v string
	_ = s.db.QueryRow(`SELECT value FROM ui_state WHERE key = ?`, key).Scan(&v)
	return v
}

// Wrote says whether the user has sent something in this chat.
func (s *Store) Wrote(p core.Platform, chatID string) bool {
	var one int
	return s.db.QueryRow(`SELECT 1 FROM messages WHERE platform = ? AND chat_id = ? AND is_out = 1 LIMIT 1`, string(p), chatID).Scan(&one) == nil
}
