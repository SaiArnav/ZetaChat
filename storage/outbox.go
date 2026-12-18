package storage

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

// outboxSchema is created by migrate() on every Open.
const outboxSchema = `
CREATE TABLE IF NOT EXISTS outbox (
	id            TEXT PRIMARY KEY,
	platform      TEXT NOT NULL,
	chat_id       TEXT NOT NULL,
	text          TEXT NOT NULL DEFAULT '',
	attachment    TEXT,
	reply_to      TEXT,
	status        TEXT NOT NULL,
	attempts      INTEGER NOT NULL DEFAULT 0,
	next_retry_at INTEGER,
	last_error    TEXT,
	created_at    INTEGER NOT NULL,
	seq           INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_outbox_due ON outbox (status, next_retry_at);
CREATE INDEX IF NOT EXISTS idx_outbox_chat ON outbox (platform, chat_id, seq);
`

// OutboxItem is one queued outgoing message.
type OutboxItem struct {
	ID          string
	Platform    core.Platform
	ChatID      string
	Text        string
	Attachment  string // local copy path, "" for text-only
	ReplyTo     string
	Status      core.MessageStatus // queued | sending | failed
	Attempts    int
	NextRetryAt time.Time
	LastError   string
	CreatedAt   time.Time
	Seq         int64
}

// Message renders the item as a core.Message for display (clock/failed).
func (it OutboxItem) Message() core.Message {
	m := core.Message{
		ID:        "local-" + it.ID,
		ClientID:  it.ID,
		Platform:  it.Platform,
		ChatID:    it.ChatID,
		Text:      it.Text,
		Timestamp: it.CreatedAt,
		Out:       true,
		Status:    it.Status,
		Sender:    core.User{DisplayName: "You"},
	}
	if it.Attachment != "" {
		m.Attachments = []core.Attachment{{FileName: filepath.Base(it.Attachment), URL: it.Attachment}}
	}
	return m
}

// NewClientID returns a random 128-bit hex ID for an outbox message.
func NewClientID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// EnqueueOutbox inserts a queued message. If attachmentPath is set, the
// file is first copied into <dataDir>/outbox/ so delivery survives the
// original being moved or deleted. Returns the stored item.
func (s *Store) EnqueueOutbox(platform core.Platform, chatID, text, attachmentPath, replyTo string) (OutboxItem, error) {
	it := OutboxItem{
		ID:        NewClientID(),
		Platform:  platform,
		ChatID:    chatID,
		Text:      text,
		ReplyTo:   replyTo,
		Status:    core.StatusQueued,
		CreatedAt: time.Now(),
	}
	if attachmentPath != "" {
		dst, err := s.copyAttachment(it.ID, attachmentPath)
		if err != nil {
			return it, err
		}
		it.Attachment = dst
	}
	var seq int64
	err := s.db.QueryRow(
		`SELECT COALESCE(MAX(seq),0)+1 FROM outbox WHERE platform=? AND chat_id=?`,
		string(platform), chatID).Scan(&seq)
	if err != nil {
		return it, err
	}
	it.Seq = seq
	_, err = s.db.Exec(`INSERT INTO outbox
		(id, platform, chat_id, text, attachment, reply_to, status, attempts, next_retry_at, last_error, created_at, seq)
		VALUES (?,?,?,?,?,?,?,0,NULL,'',?,?)`,
		it.ID, string(platform), chatID, text, nullStr(it.Attachment), nullStr(replyTo),
		string(it.Status), it.CreatedAt.Unix(), seq)
	if err != nil && it.Attachment != "" {
		_ = os.Remove(it.Attachment)
	}
	return it, err
}

func (s *Store) copyAttachment(id, src string) (string, error) {
	dir := filepath.Join(s.Dir(), "outbox")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, id+"-"+filepath.Base(src))
	in, err := os.Open(src)
	if err != nil {
		return "", fmt.Errorf("outbox attachment: %w", err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return "", err
	}
	return dst, out.Close()
}

// ResetSendingOutbox returns rows stuck in "sending" (crash mid-send) to
// queued. Client-ID dedupe on the platform prevents double delivery.
func (s *Store) ResetSendingOutbox() error {
	_, err := s.db.Exec(`UPDATE outbox SET status='queued' WHERE status='sending'`)
	return err
}

// DueOutbox returns queued items whose retry time has arrived, ordered so
// per-chat FIFO holds (platform, chat, seq). Callers must still stop a
// chat's queue at its first failure.
func (s *Store) DueOutbox(now time.Time) ([]OutboxItem, error) {
	return s.queryOutbox(`WHERE status='queued' AND (next_retry_at IS NULL OR next_retry_at<=?)
		ORDER BY platform, chat_id, seq`, now.Unix())
}

// ListOutbox returns every queued/sending/failed item, oldest first.
func (s *Store) ListOutbox() ([]OutboxItem, error) {
	return s.queryOutbox(`ORDER BY created_at, seq`)
}

// OutboxForChat returns pending items for one chat in send order.
func (s *Store) OutboxForChat(platform core.Platform, chatID string) ([]OutboxItem, error) {
	return s.queryOutbox(`WHERE platform=? AND chat_id=? ORDER BY seq`, string(platform), chatID)
}

// OutboxCounts returns (queued+sending, failed) totals for the status bar.
func (s *Store) OutboxCounts() (queued, failed int, err error) {
	rows, err := s.db.Query(`SELECT status, COUNT(*) FROM outbox GROUP BY status`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return 0, 0, err
		}
		if st == string(core.StatusFailed) {
			failed += n
		} else {
			queued += n
		}
	}
	return queued, failed, rows.Err()
}

func (s *Store) queryOutbox(where string, args ...interface{}) ([]OutboxItem, error) {
	rows, err := s.db.Query(`SELECT id, platform, chat_id, text, attachment, reply_to,
		status, attempts, next_retry_at, last_error, created_at, seq FROM outbox `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OutboxItem
	for rows.Next() {
		var it OutboxItem
		var plat, status string
		var attachment, replyTo, lastErr sql.NullString
		var nextRetry sql.NullInt64
		var created int64
		if err := rows.Scan(&it.ID, &plat, &it.ChatID, &it.Text, &attachment, &replyTo,
			&status, &it.Attempts, &nextRetry, &lastErr, &created, &it.Seq); err != nil {
			return nil, err
		}
		it.Platform = core.Platform(plat)
		it.Status = core.MessageStatus(status)
		it.Attachment = attachment.String
		it.ReplyTo = replyTo.String
		it.LastError = lastErr.String
		it.CreatedAt = time.Unix(created, 0)
		if nextRetry.Valid {
			it.NextRetryAt = time.Unix(nextRetry.Int64, 0)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ClaimOutbox marks an item sending; false if it was no longer queued
// (another worker / edit / delete got there first).
func (s *Store) ClaimOutbox(id string) (bool, error) {
	res, err := s.db.Exec(`UPDATE outbox SET status='sending' WHERE id=? AND status='queued'`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// CompleteOutbox deletes a delivered item and its attachment copy.
func (s *Store) CompleteOutbox(it OutboxItem) error {
	if _, err := s.db.Exec(`DELETE FROM outbox WHERE id=?`, it.ID); err != nil {
		return err
	}
	if it.Attachment != "" {
		_ = os.Remove(it.Attachment)
	}
	return nil
}

// FailOutbox records a send failure: either requeue with a retry time or
// mark permanently failed.
func (s *Store) FailOutbox(id string, attempts int, nextRetry time.Time, permanent bool, cause error) error {
	status := core.StatusQueued
	var retry interface{}
	if permanent {
		status = core.StatusFailed
	} else {
		retry = nextRetry.Unix()
	}
	msg := ""
	if cause != nil {
		msg = cause.Error()
	}
	_, err := s.db.Exec(`UPDATE outbox SET status=?, attempts=?, next_retry_at=?, last_error=? WHERE id=?`,
		string(status), attempts, retry, msg, id)
	return err
}

// RetryOutbox manually requeues a failed item.
func (s *Store) RetryOutbox(id string) error {
	_, err := s.db.Exec(`UPDATE outbox SET status='queued', attempts=0, next_retry_at=NULL, last_error=''
		WHERE id=? AND status='failed'`, id)
	return err
}

// UpdateOutboxText edits a queued/failed item and requeues it.
func (s *Store) UpdateOutboxText(id, text string) error {
	res, err := s.db.Exec(`UPDATE outbox SET text=?, status='queued', attempts=0,
		next_retry_at=NULL, last_error='' WHERE id=? AND status IN ('queued','failed')`, text, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("outbox: message already sending or gone")
	}
	return nil
}

// DeleteOutbox removes a queued/failed item and its attachment copy.
func (s *Store) DeleteOutbox(id string) error {
	var attachment sql.NullString
	err := s.db.QueryRow(`SELECT attachment FROM outbox WHERE id=? AND status IN ('queued','failed')`, id).Scan(&attachment)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("outbox: message already sending or gone")
	}
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM outbox WHERE id=?`, id); err != nil {
		return err
	}
	if attachment.Valid && attachment.String != "" {
		_ = os.Remove(attachment.String)
	}
	return nil
}

func nullStr(s string) interface{} {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
