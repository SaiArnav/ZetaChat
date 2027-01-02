package tui

import (
	"fmt"
	"testing"

	"github.com/SaiArnav/ZetaChat/adapters/demo"
	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/outbox"
	"github.com/SaiArnav/ZetaChat/storage"
)

// lan has no listeners that would race with the test.
type lan struct {
	*demo.Adapter
	name   string
	closed bool
}

func (q *lan) Events() <-chan core.Event           { return nil }
func (q *lan) Updates() <-chan core.Message        { return nil }
func (q *lan) Presence() <-chan core.PresenceEvent { return nil }
func (q *lan) Close() error                        { q.closed = true; return nil }

// localOff starts ZetaChat as somebody who never used Local.
func localOff(t *testing.T, w, h int) (*app, *[]*lan) {
	a := newApp(t, w, h, core.PlatformTelegram)
	var made []*lan
	a.m.opt.LocalName = "ZetaChat user 4821"
	a.m.opt.NewLocal = func(name string) core.LiveMessenger {
		made = append(made, &lan{Adapter: demo.New(core.PlatformLocal, a.m.opt.Now), name: name})
		return made[len(made)-1]
	}
	return a, &made
}

func (a *app) jobsDone() {
	done := make(chan struct{})
	a.m.job(func() { close(done) })
	<-done
}

func TestLocalIsOffUntilSwitchedOn(t *testing.T) {
	for _, size := range sizes {
		a, made := localOff(t, size[0], size[1])
		p := withFile(t, a)
		a.keys("4")
		a.mustShow("Local is off", "ZetaChat user 4821")
		a.keys("esc")
		if len(*made) != 0 || onDisk(t, p).Local == "on" {
			t.Fatal("on without being asked for")
		}
		a.keys("4", "ctrl+u")
		a.typeText("Sai")
		a.keys("enter")
		a.jobsDone()
		if s := onDisk(t, p); len(*made) != 1 || (*made)[0].name != "Sai" || s.Local != "on" || s.LocalName != "Sai" || a.m.plats[core.PlatformLocal] == nil || a.m.link != nil {
			t.Fatalf("%d %+v", len(*made), s)
		}
		// And off again, with what is still on its way from it.
		a.m.conn[core.PlatformLocal] = connState{known: true, on: true}
		a.keys("esc", "ctrl+k")
		a.typeText("turn local off")
		a.keys("enter")
		a.jobsDone()
		if s := onDisk(t, p); !(*made)[0].closed || s.Local != "off" || a.m.plats[core.PlatformLocal] != nil || a.m.worker.Send[core.PlatformLocal] != nil {
			t.Fatalf("%+v", s)
		}
		c := core.Chat{ID: "x", Platform: core.PlatformLocal}
		a.send(eventMsg{core.PlatformLocal, core.Event{Kind: core.EventConn, Platform: core.PlatformLocal}})
		a.send(presenceMsg{core.PlatformLocal, core.PresenceEvent{Platform: core.PlatformLocal, Chat: c, Online: true}})
		a.send(incomingMsg{plat: core.PlatformLocal, m: core.Message{ID: "1", Platform: core.PlatformLocal, ChatID: "x"}})
		a.keys("4")
		a.mustShow("Local is off")
	}
}

func TestFirstRunAsksForLocal(t *testing.T) {
	a, made := localOff(t, 80, 24)
	p := withFile(t, a)
	a.m.Init()
	a.keys("enter") // the look
	a.mustShow("your own network")
	a.keys("enter") // the first answer is no
	if len(*made) != 0 || onDisk(t, p).Local != "off" || a.m.pop != nil {
		t.Fatalf("%+v", onDisk(t, p))
	}
	b, made := localOff(t, 80, 24)
	_ = withFile(t, b)
	b.m.Init()
	b.keys("enter")
	b.choosing("Choose a name")
	b.mustShow("Local is off", "ZetaChat user 4821")
	b.keys("enter")
	if len(*made) != 1 {
		t.Fatal("not switched on")
	}
}

func TestOtherVersionIsSaid(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	c := a.m.chats[0]
	a.m.onSent(sentMsg{results: []outbox.Result{{Item: storage.OutboxItem{Platform: c.Platform, ChatID: c.ID}, Err: fmt.Errorf("local: delivery failed: %w", core.ErrOtherVersion)}}})
	a.mustShow("another version of ZetaChat")
}
