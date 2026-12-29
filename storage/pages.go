package storage

import (
	"database/sql"
	"errors"

	"github.com/SaiArnav/ZetaChat/core"
)

// A row says that messages are missing right before this one.
const holesSchema = `
CREATE TABLE IF NOT EXISTS holes (
	platform TEXT NOT NULL,
	chat_id  TEXT NOT NULL,
	id       TEXT NOT NULL,
	PRIMARY KEY (platform, chat_id, id)
);
`

// Page is a run of messages of one chat, oldest first, with none missing in
// between.
type Page struct {
	Platform core.Platform
	ChatID   string
	Messages []core.Message
	Start    bool   // the chat begins here
	Newest   bool   // the chat ends here
	Before   string // this known message follows directly
}

// SavePage stores a page and keeps track of where messages are missing.
func (s *Store) SavePage(p Page) error {
	plat := string(p.Platform)
	drop := func(id string) error {
		_, err := s.db.Exec(`DELETE FROM holes WHERE platform = ? AND chat_id = ? AND id = ?`, plat, p.ChatID, id)
		return err
	}
	add := func(id string) error {
		_, err := s.db.Exec(`INSERT OR IGNORE INTO holes VALUES (?,?,?)`, plat, p.ChatID, id)
		return err
	}
	if len(p.Messages) == 0 {
		if p.Start && p.Before != "" {
			return drop(p.Before)
		}
		return nil
	}
	known := func(id string) (ok bool) {
		_ = s.db.QueryRow(`SELECT 1 FROM messages WHERE platform = ? AND chat_id = ? AND id = ?`, plat, p.ChatID, id).Scan(&ok)
		return ok
	}
	next := func(m core.Message, q string) (id string, err error) {
		err = s.db.QueryRow(`SELECT id FROM messages WHERE platform = ? AND chat_id = ? AND ts `+q+` LIMIT 1`, plat, p.ChatID, unixOrZero(m.Timestamp)).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return id, err
	}
	first, last := p.Messages[0], p.Messages[len(p.Messages)-1]
	firstKnown, lastKnown := known(first.ID), known(last.ID)
	if err := s.SaveMessages(p.Messages); err != nil {
		return err
	}
	var errs []error
	for _, m := range p.Messages[1:] {
		errs = append(errs, drop(m.ID))
	}
	switch {
	case p.Start:
		errs = append(errs, drop(first.ID))
	case !firstKnown:
		older, err := next(first, `< ? ORDER BY ts DESC, rowid DESC`)
		if errs = append(errs, err); older != "" {
			errs = append(errs, add(first.ID))
		}
	}
	switch {
	case p.Before != "":
		errs = append(errs, drop(p.Before))
	case !p.Newest && !lastKnown:
		newer, err := next(last, `> ? ORDER BY ts, rowid`)
		if errs = append(errs, err); newer != "" {
			errs = append(errs, add(newer))
		}
	}
	return errors.Join(errs...)
}

// Holes are the messages before which others are missing.
func (s *Store) Holes(p core.Platform, chatID string) (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT id FROM holes WHERE platform = ? AND chat_id = ?`, string(p), chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
