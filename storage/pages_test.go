package storage

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

func TestHolesInHistory(t *testing.T) {
	s := openTest(t)
	run := func(from, to int) (ms []core.Message) {
		for i := from; i <= to; i++ {
			ms = append(ms, core.Message{ID: fmt.Sprint(i), Platform: core.PlatformTelegram, ChatID: "u1", Text: "x", Timestamp: time.Unix(int64(i)*10, 0)})
		}
		return ms
	}
	save := func(p Page, want string) {
		t.Helper()
		p.Platform, p.ChatID = core.PlatformTelegram, "u1"
		if err := s.SavePage(p); err != nil {
			t.Fatal(err)
		}
		h, err := s.Holes(core.PlatformTelegram, "u1")
		got := strings.Join(slices.Sorted(maps.Keys(h)), " ")
		if err != nil || got != want {
			t.Fatalf("holes before %q, want %q (%v)", got, want, err)
		}
	}
	save(Page{Messages: run(200, 299), Newest: true}, "")            // the first look
	save(Page{Messages: run(250, 349), Newest: true}, "")            // overlaps
	save(Page{Messages: run(500, 599), Newest: true}, "500")         // away for long
	save(Page{Messages: run(400, 499), Before: "500"}, "400")        // reads on
	save(Page{Messages: run(300, 399), Before: "400"}, "")           // meets the known part
	save(Page{Messages: run(50, 99)}, "200")                         // a search result far back
	save(Page{Messages: run(100, 199), Before: "200"}, "100")        // next to the known part, but nobody can tell
	save(Page{Messages: run(1, 99), Before: "100", Start: true}, "") // the beginning
	if ms, _ := s.RecentMessages(core.PlatformTelegram, "u1", 1000); len(ms) != 599 {
		t.Fatal(len(ms))
	}
	save(Page{Messages: run(900, 999), Newest: true}, "900")
	save(Page{Before: "900", Start: true}, "") // what was between is deleted
	save(Page{Messages: run(1200, 1299), Newest: true}, "1200")
	if err := s.DropPlatform(core.PlatformTelegram); err != nil {
		t.Fatal(err)
	}
	if h, _ := s.Holes(core.PlatformTelegram, "u1"); len(h) != 0 {
		t.Fatal(h)
	}
}
