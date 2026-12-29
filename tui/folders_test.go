package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

type withFolders struct {
	core.LiveMessenger
	folders []core.Folder
}

func (s *withFolders) Folders(context.Context) ([]core.Folder, error) { return s.folders, nil }

func TestArchivedChatsCanBeSeen(t *testing.T) {
	for _, theme := range []string{"aurora", "ledger", "frame"} {
		a := newApp(t, 100, 30, allPlatforms...)
		a.m.set.Theme = theme
		a.m.applySettings()
		a.m.putChats(core.Chat{ID: "old", Platform: wa, Name: "Old flatmates", IsGroup: true, Archived: true, UpdatedAt: time.Unix(5, 0)})
		a.keys("1")
		a.m.focus = focusList
		if a.mustShow("More"); strings.Contains(a.screen(), "Old flatmates") {
			t.Fatal("an archived chat is in the normal list")
		}
		a.keys("u", "u")
		a.mustShow("Groups")
		if strings.Contains(a.screen(), "Old flatmates") {
			t.Fatal("an archived chat is among the groups")
		}
		a.keys("u")
		a.mustShow("Archived", "Old flatmates")
		a.keys("u")
		if strings.Contains(a.screen(), "Old flatmates") {
			t.Fatal("still in the archive")
		}
		a.clickZone("filter", 3)
		a.mustShow("Which chats to show")
		a.choosing("Archived")
		a.mustShow("Old flatmates")
		// The last one leaves the archive: the list must not stay empty.
		a.m.putChats(core.Chat{ID: "old", Platform: wa, Name: "Old flatmates", UpdatedAt: time.Unix(5, 0)})
		a.mustShow("Weekend trek")
	}
}

func TestFoldersOfTheService(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	s := &withFolders{LiveMessenger: a.m.plats[core.PlatformTelegram]}
	a.m.plats[core.PlatformTelegram] = s
	now := time.Now()
	a.m.putChats(core.Chat{ID: "g1", Platform: core.PlatformTelegram, Name: "Standup", IsGroup: true, UnreadCount: 2, UpdatedAt: now},
		core.Chat{ID: "g2", Platform: core.PlatformTelegram, Name: "Lunch", IsGroup: true, UpdatedAt: now},
		core.Chat{ID: "u9", Platform: core.PlatformTelegram, Name: "The boss", UpdatedAt: now})
	s.folders = []core.Folder{{Name: "A folder with a very long name", Chats: []string{"u9"}, Kind: []string{"g1", "g2"}, NoRead: true}}
	a.run(a.m.loadChats(core.PlatformTelegram))
	a.keys("2")
	a.m.focus = focusList
	a.clickZone("filter", 3)
	a.choosing("A folder with")
	a.mustShow("A folder", "Standup", "The boss")
	if strings.Contains(a.screen(), "Lunch") {
		t.Fatal("a read chat is in a folder without read chats")
	}
	// The folder is known without a connection, too.
	a.m.folders = nil
	a.m.knownFolders()
	a.mustShow("Standup")
	// Gone in Telegram: back to all chats.
	s.folders = nil
	a.run(a.m.loadChats(core.PlatformTelegram))
	a.mustShow("Lunch")
}
