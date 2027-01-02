package storage

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

func TestPeopleWhoWalkedPastAreForgotten(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cache.db")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	c := func(id string, f func(*core.Chat)) core.Chat {
		c := core.Chat{ID: id, Platform: core.PlatformLocal, Name: id}
		f(&c)
		return c
	}
	none := func(*core.Chat) {}
	if err := s.SaveChats([]core.Chat{
		c("passer", none), c("draft", none), c("queued", none),
		c("room", func(c *core.Chat) { c.IsGroup = true }),
		c("pinned", func(c *core.Chat) { c.Pinned = true }),
		c("wrote", func(c *core.Chat) { c.UpdatedAt = time.Now() }),
		c("other", func(c *core.Chat) { c.Platform = core.PlatformWhatsApp }),
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDraft(core.PlatformLocal, "draft", Draft{Text: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO outbox (id, platform, chat_id, status, created_at, seq) VALUES ('1', 'local', 'queued', 'pending', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = Open(p); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cs, _ := s.CachedChats()
	var ids []string
	for _, c := range cs {
		ids = append(ids, c.ID)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"draft", "other", "pinned", "queued", "room", "wrote"}) {
		t.Fatal(ids)
	}
}
