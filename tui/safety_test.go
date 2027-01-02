package tui

import (
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/adapters/demo"
	"github.com/SaiArnav/ZetaChat/core"
)

type safetySpy struct {
	*demo.Adapter
	checked map[string]bool
}

func (s *safetySpy) SafetyCode(string) (string, error) { return strings.Repeat("1234567890", 6), nil }
func (s *safetySpy) Checked(id string) bool            { return s.checked[id] }
func (s *safetySpy) SetChecked(id string, on bool) error {
	s.checked[id] = on
	return nil
}

func TestSafetyCodeOfALocalContact(t *testing.T) {
	for _, size := range sizes {
		a := newApp(t, size[0], size[1], allPlatforms...)
		s := &safetySpy{a.demo[core.PlatformLocal], map[string]bool{}}
		a.m.plats[core.PlatformLocal] = s
		var c core.Chat
		for _, x := range a.m.chats {
			if x.Platform == core.PlatformLocal && !x.IsGroup {
				c = x
			}
		}
		a.open(core.PlatformLocal, c.ID)
		a.mustShow("not checked")
		a.keys("ctrl+k")
		a.typeText("safety code")
		a.keys("enter")
		a.mustShow("12345  67890  12345  67890  12345", "Close")
		a.keys("enter") // the first choice changes nothing
		if s.checked[c.ID] {
			t.Fatal("a hasty enter marked somebody as checked")
		}
		a.m.openSafety(c)
		a.choosing("It is the same")
		if !s.checked[c.ID] || strings.Contains(a.screen(), "not checked") {
			t.Fatal(a.screen())
		}
	}
}
