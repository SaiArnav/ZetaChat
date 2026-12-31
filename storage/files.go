package storage

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SaiArnav/ZetaChat/core"
)

// MediaKey names one message's picture or file.
func MediaKey(m core.Message) string {
	return string(m.Platform) + "\x00" + m.ChatID + "\x00" + m.ID
}

// FilePrefix begins the names of the files that MediaDir keeps for a message.
func FilePrefix(m core.Message) string {
	sum := sha256.Sum256([]byte(MediaKey(m)))
	return fmt.Sprintf("%x-", sum[:6])
}

func (s *Store) withFiles(where string, args ...any) []core.Message {
	rows, err := s.db.Query(`SELECT `+messageCols+`, chat_id FROM messages WHERE attachments <> '' AND `+where, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	ms, _ := scanMessages(rows, "")
	return ms
}

// dropFiles deletes what this folder keeps of messages that are gone. Files of
// the user's own, wherever they are, stay.
func (s *Store) dropFiles(ms []core.Message) {
	prefix := map[string]bool{}
	for _, m := range ms {
		for _, a := range m.Attachments {
			prefix[FilePrefix(m)] = true
			for _, dir := range []string{s.MediaDir(), filepath.Join(s.Dir(), "local-files")} {
				if strings.HasPrefix(a.URL, dir+string(filepath.Separator)) && filepath.Clean(a.URL) == a.URL {
					_ = os.Remove(a.URL)
				}
			}
		}
	}
	if len(prefix) == 0 {
		return
	}
	for _, dir := range []string{s.MediaDir(), filepath.Join(s.MediaDir(), "previews")} {
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			if p, _, ok := strings.Cut(e.Name(), "-"); ok && prefix[p+"-"] {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
}
