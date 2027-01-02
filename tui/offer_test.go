package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/adapters/demo"
	"github.com/SaiArnav/ZetaChat/core"
)

type offerSpy struct {
	*demo.Adapter
	offers  []core.Offer
	answers []string
}

func (s *offerSpy) Offers() []core.Offer { return slices.Clone(s.offers) }
func (s *offerSpy) AnswerOffer(o core.Offer, yes bool) error {
	s.answers = append(s.answers, o.ID+map[bool]string{true: " yes", false: " no"}[yes])
	s.offers = slices.DeleteFunc(s.offers, func(x core.Offer) bool { return x.ID == o.ID })
	return nil
}

func TestStrangersFileIsAQuestion(t *testing.T) {
	for _, size := range sizes {
		a := newApp(t, size[0], size[1], allPlatforms...)
		s := &offerSpy{Adapter: a.demo[core.PlatformLocal]}
		a.m.plats[core.PlatformLocal] = s
		cs, _ := s.Chats()
		c := core.Chat{ID: "local-stranger", Platform: core.PlatformLocal, Name: "Anna"}
		o := core.Offer{ID: "1", ChatID: c.ID, Name: "lease\x1b[2J.pdf", Size: 2_000_000, From: core.User{ID: "x", DisplayName: "Anna"}}
		two := o
		two.ID, two.Name = "2", "two.pdf"
		s.offers = []core.Offer{o, two}
		_ = cs
		a.send(eventMsg{plat: core.PlatformLocal, ev: core.Event{Kind: core.EventOffer, Platform: core.PlatformLocal, ChatID: c.ID, Chat: &c, Offer: &o}})
		a.mustShow("Anna wants to send")
		a.open(core.PlatformLocal, c.ID)
		a.mustShow("Accept or refuse")
		if strings.Contains(a.screen(), "\x1b[2J") {
			t.Fatal("a command for the terminal came through")
		}
		a.clickZone("offer", 0)
		a.mustShow("A file from Anna", "Decide later", "Refuse")
		a.keys("enter")
		if len(s.answers) != 0 || a.m.pop != nil {
			t.Fatalf("a hasty enter answered: %v", s.answers)
		}
		a.clickZone("offer", 0)
		a.choosing("Accept")
		a.clickZone("offer", 0) // the second one is the first now
		a.choosing("Refuse")
		if strings.Join(s.answers, ",") != "1 yes,2 no" || len(a.m.open.offers) != 0 {
			t.Fatalf("%v", s.answers)
		}
	}
}
