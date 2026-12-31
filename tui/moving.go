package tui

import (
	"fmt"
	"image"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

// Stickers and GIFs move three times when they are first seen, and again when
// their message is chosen. After that they rest: a chat full of them must not
// keep the computer busy. They follow the clock of the stage, so they wait
// while someone types or scrolls.

const (
	reelRounds = 3
	reelsLive  = 3  // at the same time
	reelFrames = 32 // of one sticker
	reelsKept  = 24 // ready at the same time

	remakeAfter = 10 * time.Second // when frames had to make room for others
)

type reel struct {
	small []*image.RGBA // for terminals without pictures, and as a start
	step  time.Duration
	made  time.Time // or rather asked for
}

type reels struct {
	mu    sync.Mutex
	ready map[string]*reel // nil: it does not move
	busy  map[string]bool
	order []string
	line  chan struct{} // one is made at a time

	began  map[string]time.Duration // when it began to move, on the stage
	rested map[string]bool
	drawn  map[string]bool // in this frame
	chosen string
	soon   time.Duration // the shortest step on the screen now
}

// turn begins a frame. What was not in the last one has left the screen: it gives
// its place to others, and moves anew when it comes back.
func (rs *reels) turn() {
	for k := range rs.began {
		if !rs.drawn[k] {
			delete(rs.began, k)
		}
	}
	if len(rs.rested) > 1000 {
		clear(rs.rested)
	}
	rs.drawn, rs.soon = map[string]bool{}, 0
}

// moves: may the picture of a message be one that moves?
func moves(a core.Attachment) bool {
	return a.Kind == core.KindSticker || a.Animated || a.Kind == core.KindPhoto && a.MimeType == "image/gif"
}

// nextReel is when a moving picture on the screen needs its next frame.
func (m *Model) nextReel() time.Duration {
	if m.open == nil || m.wide() || m.busy() {
		if m.reels.soon > 0 && m.focused && m.pop == nil && m.view == nil && !m.wide() {
			return max(time.Millisecond, m.stage.busyAt.Add(busyFor).Sub(m.now()))
		}
		return 0
	}
	return m.reels.soon
}

// reelFrame is which frame of a picture shows now, and what it is called; ok is
// false when it rests.
func (m *Model) reelFrame(key string, chosen bool, r *reel) (int, bool) {
	rs := &m.reels
	rs.drawn[key] = true
	if m.set.Animation == "off" {
		return 0, false
	}
	if chosen && rs.chosen != key {
		rs.chosen = key
		delete(rs.rested, key)
		delete(rs.began, key)
	} else if !chosen && rs.chosen == key {
		rs.chosen = ""
	}
	if rs.rested[key] || m.set.Animation == "reduced" && !chosen {
		return 0, false
	}
	at, on := rs.began[key]
	if !on {
		live := 0
		for k := range rs.began {
			if !rs.rested[k] {
				live++
			}
		}
		if live >= reelsLive && !chosen {
			return 0, false
		}
		at = m.stage.at
		rs.began[key] = at
	}
	n := int((m.stage.at - at) / r.step)
	if n >= reelRounds*len(r.small) {
		rs.rested[key] = true
		return 0, false
	}
	return n % len(r.small), true
}

// reel makes the frames ready beside the interface.
func (m *Model) reel(key string, j picJob, find func() string) *reel {
	rs := &m.reels
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if rs.ready == nil {
		rs.ready, rs.busy, rs.line = map[string]*reel{}, map[string]bool{}, make(chan struct{}, 1)
	}
	if r, known := rs.ready[key]; known || rs.busy[key] {
		return r
	}
	if len(rs.busy) > 8 {
		return nil // asked again when it is drawn again
	}
	rs.busy[key] = true
	asked := m.now()
	m.loading.Add(1)
	go func() {
		defer m.loading.Done()
		var r *reel
		select {
		case rs.line <- struct{}{}:
			if r = m.makeReel(key, j, find); r != nil {
				r.made = asked
			}
			<-rs.line
		case <-m.ctx.Done():
		}
		rs.mu.Lock()
		delete(rs.busy, key)
		rs.ready[key] = r
		rs.order = append(rs.order, key)
		if len(rs.order) > reelsKept {
			delete(rs.ready, rs.order[0])
			m.opt.Screen.Forget(rs.order[0] + " #")
			rs.order = rs.order[1:]
		}
		rs.mu.Unlock()
		select {
		case m.pics.done <- struct{}{}:
		default:
		}
	}()
	return nil
}

// again looks once more for the whole files: one has just arrived.
func (rs *reels) again() {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	for k, r := range rs.ready {
		if r == nil {
			delete(rs.ready, k)
		}
	}
	rs.order = slices.DeleteFunc(rs.order, func(k string) bool { return rs.ready[k] == nil })
}

// forget lets a reel be made once more.
func (rs *reels) forget(key string) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	delete(rs.ready, key)
	rs.order = slices.DeleteFunc(rs.order, func(k string) bool { return k == key })
}

func (m *Model) makeReel(key string, j picJob, find func() string) *reel {
	path := find()
	if path == "" {
		return nil
	}
	s := m.opt.Screen
	cw, ch := s.Cell()
	clip, err := media.ReadClip(path, max(j.cols*cw, j.rows*ch), reelFrames)
	if err != nil || len(clip.Frames) < 2 {
		return nil // it does not move; the still picture is there
	}
	r := &reel{step: clip.Step}
	part := centre(clip.Frames[0].Rect, float64(j.cols*cw)/float64(j.rows*ch))
	for i, f := range clip.Frames {
		if m.ctx.Err() != nil {
			return nil
		}
		r.small = append(r.small, media.ScaleOn(f, part, 2*j.cols, 2*j.rows, rgba(j.on)))
		if s.Proto != graphics.None {
			_ = s.Prepare(fmt.Sprintf("%s #%d", key, i), media.ScaleOn(f, part, j.cols*cw, j.rows*ch, rgba(j.on)), j.cols, j.rows)
		}
	}
	return r
}

// moving draws the frame of this moment. It says no while there is none.
func (p *preview) moving(c *Canvas, r Rect, j picJob) bool {
	m := p.m
	if m == nil || m.set.Animation == "off" || j.on == 0 {
		return false
	}
	key := j.key + " moving"
	q := m.reel(key, j, p.find)
	if q == nil {
		return false
	}
	n, on := m.reelFrame(key, p.chosen, q)
	if !on {
		return false
	}
	if m.reels.soon == 0 || q.step < m.reels.soon {
		m.reels.soon = q.step
	}
	name := fmt.Sprintf("%s #%d", key, n)
	if p.l.screen.Proto != graphics.None && !c.mono && !p.l.screen.Ready(name) {
		if m.now().Sub(q.made) > remakeAfter { // thrown out to make room for others
			m.reels.forget(key)
		}
		return false
	}
	c.place(p.l.screen, name, r, q.small[n])
	return true
}

// fullFile is where the whole file of a message is, "" if it is not here.
func (m *Model) fullFile(q core.Message) string {
	if p := m.stored(q.Attachments[0]); p != "" {
		return p
	}
	if p := m.mediaPath(q); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
