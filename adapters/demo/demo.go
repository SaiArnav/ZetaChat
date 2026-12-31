// Package demo is a made-up service with sample chats: for trying the
// interface without an account, for pictures, and for tests. Nothing leaves
// this computer.
package demo

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

// Self is the sample user.
const Self = "Nila"

type Adapter struct {
	plat  core.Platform
	now   func() time.Time
	Raw   bool          // downloads are not pictures, whatever they claim
	Delay time.Duration // before someone answers; 0 = nobody answers

	mu       sync.Mutex
	on       bool
	chats    map[string]core.Chat
	msgs     map[string][]core.Message
	groups   map[string]core.GroupInfo
	self     []core.SelfField
	seq      int
	done     chan struct{}
	closed   bool
	updates  chan core.Message
	events   chan core.Event
	presence chan core.PresenceEvent
	ready    chan struct{}
}

// New returns the sample service for p. now may be nil.
func New(p core.Platform, now func() time.Time) *Adapter {
	if now == nil {
		now = time.Now
	}
	a := &Adapter{
		plat: p, now: now, Delay: 2 * time.Second,
		chats: map[string]core.Chat{}, msgs: map[string][]core.Message{}, groups: map[string]core.GroupInfo{},
		done: make(chan struct{}), updates: make(chan core.Message, 64), events: make(chan core.Event, 64),
		presence: make(chan core.PresenceEvent, 64), ready: make(chan struct{}),
	}
	a.fill()
	return a
}

func (a *Adapter) PlatformName() core.Platform         { return a.plat }
func (a *Adapter) Updates() <-chan core.Message        { return a.updates }
func (a *Adapter) Events() <-chan core.Event           { return a.events }
func (a *Adapter) Presence() <-chan core.PresenceEvent { return a.presence }
func (a *Adapter) Ready() <-chan struct{}              { return a.ready }
func (a *Adapter) AuthErr() error                      { return nil }
func (a *Adapter) SelfName() string {
	if a.plat.Base() == core.PlatformDiscord {
		return Self
	}
	fs, _ := a.Profile(context.Background())
	return fs[0].Value
}
func (a *Adapter) Login() error   { return nil }
func (a *Adapter) Logout() error  { return nil }
func (a *Adapter) PeerCount() int { return 2 }

func (a *Adapter) Refresh() {
	a.mu.Lock()
	c := a.chats["leo"]
	a.mu.Unlock()
	if a.plat == core.PlatformLocal {
		a.presence <- core.PresenceEvent{Platform: a.plat, Chat: c, Online: true, PeerCount: 2}
	}
}

func (a *Adapter) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.closed {
		a.closed = true
		close(a.done)
	}
	return nil
}

func (a *Adapter) Connect(context.Context) {
	a.mu.Lock()
	first := !a.on
	a.on = true
	a.mu.Unlock()
	if first {
		close(a.ready)
	}
	a.events <- core.Event{Kind: core.EventConn, Platform: a.plat, On: true}
	a.Refresh()
}

// SetOnline cuts or restores the pretend connection.
func (a *Adapter) SetOnline(on bool) {
	a.mu.Lock()
	a.on = on
	a.mu.Unlock()
	a.events <- core.Event{Kind: core.EventConn, Platform: a.plat, On: on}
}

func (a *Adapter) Chats() ([]core.Chat, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]core.Chat, 0, len(a.chats))
	for _, c := range a.chats {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (a *Adapter) Chat(id string) (core.Chat, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.chats[id]
	return c, ok
}

func (a *Adapter) Messages(id string) ([]core.Message, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]core.Message(nil), a.msgs[id]...), nil
}

func (a *Adapter) Search(q string) ([]core.Message, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []core.Message
	for _, ms := range a.msgs {
		for _, m := range ms {
			if strings.Contains(strings.ToLower(m.Text), strings.ToLower(q)) {
				out = append(out, m)
			}
		}
	}
	return out, nil
}

func (a *Adapter) Group(id string) (core.GroupInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	g, ok := a.groups[id]
	if !ok {
		return g, core.ErrUnsupported
	}
	return g, nil
}

func (a *Adapter) LeaveGroup(id string) error {
	a.edit(id, func(c *core.Chat) { c.Left = true })
	return nil
}

func (a *Adapter) JoinGroup(string) error { return core.ErrUnsupported }

func (a *Adapter) SendTyping(string, bool) error { return nil }

func (a *Adapter) SendMessage(id, text string) error {
	_, err := a.Deliver(core.Outgoing{ChatID: id, Text: text})
	return err
}

func (a *Adapter) Deliver(o core.Outgoing) (core.Message, error) {
	a.mu.Lock()
	if !a.on || a.plat == core.PlatformLocal && o.ChatID == "leo" && a.Delay > 0 && a.seq == 0 {
		a.mu.Unlock()
		return core.Message{}, core.ErrOffline
	}
	out := core.Message{Text: o.Text, Out: true, ClientID: o.ClientID, Status: core.StatusSent, Timestamp: a.now()}
	if o.Attachment != "" {
		if in, err := media.Inspect(o.Attachment); err == nil {
			out.Attachments = []core.Attachment{{Kind: in.Kind, URL: o.Attachment, FileName: o.FileName(), MimeType: in.Mime, SizeBytes: in.Size, Width: in.Width, Height: in.Height, Seconds: int(in.Duration.Seconds())}}
		}
	}
	for _, q := range a.msgs[o.ChatID] {
		if o.ReplyTo != "" && q.ID == o.ReplyTo {
			out.ReplyTo = &core.Quote{ID: q.ID, Sender: q.Sender.DisplayName, Text: q.Preview()}
		}
	}
	m := a.addLocked(o.ChatID, out)
	c := a.chats[o.ChatID]
	a.mu.Unlock()
	if a.Delay > 0 && !c.ReadOnly {
		go a.answer(c, m)
	}
	return m, nil
}

func (a *Adapter) edit(id string, f func(*core.Chat)) {
	a.mu.Lock()
	c, ok := a.chats[id]
	if ok {
		f(&c)
		a.chats[id] = c
	}
	a.mu.Unlock()
	if ok {
		a.events <- core.Event{Kind: core.EventChat, Platform: a.plat, ChatID: id, Chat: &c}
	}
}

func (a *Adapter) MarkChatRead(id, _ string) error {
	a.edit(id, func(c *core.Chat) { c.UnreadCount, c.MarkedUnread = 0, false })
	return nil
}
func (a *Adapter) SetPinned(id string, on bool) error {
	a.edit(id, func(c *core.Chat) { c.Pinned = on })
	return nil
}
func (a *Adapter) SetArchived(id string, on bool) error {
	a.edit(id, func(c *core.Chat) { c.Archived = on })
	return nil
}
func (a *Adapter) SetMuted(id string, t time.Time) error {
	a.edit(id, func(c *core.Chat) { c.MutedUntil = t })
	return nil
}
func (a *Adapter) SetUnread(id string, on bool) error {
	a.edit(id, func(c *core.Chat) { c.MarkedUnread = on })
	return nil
}
func (a *Adapter) ClearHistory(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.msgs, id)
	return nil
}

func (a *Adapter) change(ev core.Event) error {
	ev.Platform = a.plat
	a.mu.Lock()
	for i := range a.msgs[ev.ChatID] {
		ev.Apply(&a.msgs[ev.ChatID][i])
	}
	a.mu.Unlock()
	a.events <- ev
	return nil
}

func (a *Adapter) React(id, msg, emoji string) error {
	return a.change(core.Event{Kind: core.EventReaction, ChatID: id, MessageIDs: []string{msg}, Emoji: emoji, Mine: true, User: core.User{ID: "me"}})
}
func (a *Adapter) EditMessage(id, msg, text string) error {
	return a.change(core.Event{Kind: core.EventEdited, ChatID: id, MessageIDs: []string{msg}, Text: text})
}
func (a *Adapter) DeleteMessage(id, msg string, all bool) error {
	if !all {
		return nil
	}
	return a.change(core.Event{Kind: core.EventDeleted, ChatID: id, MessageIDs: []string{msg}})
}

func (a *Adapter) ForwardMessage(from, msg, to string) (core.Message, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, m := range a.msgs[from] {
		if m.ID == msg {
			return a.addLocked(to, core.Message{Text: m.Text, Attachments: m.Attachments, Out: true, Forwarded: true, Status: core.StatusSent, Timestamp: a.now()}), nil
		}
	}
	return core.Message{}, fmt.Errorf("message not found")
}

// Download paints a picture; the other sample files are only text.
func (a *Adapter) Download(_ context.Context, _ core.Message, att core.Attachment, path string) error {
	if a.Raw || att.Kind != core.KindPhoto {
		return os.WriteFile(path, []byte("A sample file from the ZetaChat demo.\n"), 0o600)
	}
	const w, h = 240, 160
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{uint8(250 - y/2), uint8(170 + y/4), uint8(110 + y), 255} // evening sky
			if dx, dy := x-170, y-50; dx*dx+dy*dy < 400 {
				c = color.RGBA{255, 236, 170, 255}
			}
			if y > 105 { // balcony wall
				c = color.RGBA{120, 72, 58, 255}
			}
			for i, px := range []int{50, 110, 185} { // tomato plants
				if dx, dy := x-px, y-85; dx*dx+dy*dy < 700 {
					c = color.RGBA{44, 120, 62, 255}
					if (x+i*3)%17 < 6 && (y+i*5)%19 < 6 {
						c = color.RGBA{214, 50, 40, 255}
					}
				}
			}
			im.Set(x, y, c)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(png.Encode(f, im), f.Close())
}

func (a *Adapter) wait(d time.Duration) bool {
	select {
	case <-a.done:
		return false
	case <-time.After(d):
		return true
	}
}

// answer pretends someone reads, types and replies.
func (a *Adapter) answer(c core.Chat, m core.Message) {
	who := c.Name
	if g, ok := a.groups[c.ID]; ok {
		who = g.Members[1].DisplayName
	}
	if !a.wait(a.Delay / 2) {
		return
	}
	_ = a.change(core.Event{Kind: core.EventReceipt, ChatID: c.ID, MessageIDs: []string{m.ID}, Status: core.StatusRead})
	u := core.User{ID: who, DisplayName: who}
	a.events <- core.Event{Kind: core.EventTyping, Platform: a.plat, ChatID: c.ID, User: u, On: true}
	if !a.wait(a.Delay) {
		return
	}
	a.Say(c.ID, who, "Got it: "+m.Text)
}

// Say makes someone write a message.
func (a *Adapter) Say(id, who, text string) {
	a.mu.Lock()
	m := a.addLocked(id, core.Message{Text: text, Sender: core.User{ID: who, DisplayName: who}, Timestamp: a.now()})
	c := a.chats[id]
	c.UnreadCount++
	a.chats[id] = c
	a.mu.Unlock()
	a.updates <- m
}

func (a *Adapter) addLocked(id string, m core.Message) core.Message {
	a.seq++
	m.ID, m.ChatID, m.Platform = fmt.Sprintf("%s-n%d", id, a.seq), id, a.plat
	if m.Out {
		m.Sender = core.User{ID: "me", DisplayName: Self}
	}
	a.msgs[id] = append(a.msgs[id], m)
	c := a.chats[id]
	c.LastMessage, c.UpdatedAt = &m, m.Timestamp
	a.chats[id] = c
	return m
}
