package local

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

// Anybody on the network can send. A file from somebody the user never wrote
// to is therefore stored only after a yes, and nobody can fill the disk.

const (
	maxOffers     = 50      // questions kept, answered ones included
	maxOffersFrom = 4       // of one person
	maxParts      = 4       // unfinished files of one person
	maxStrangers  = 2 << 30 // what files with a yes may add up to before they are here
	keepFree      = 1 << 30
	offerLife     = 24 * time.Hour
)

var (
	errWait    = errors.New("it waits for a yes on the other computer")
	errRefused = errors.New("the other person does not want this file")
	errFull    = errors.New("there is not enough free space")
	errTooMuch = errors.New("too many large files are on their way already")
)

type offer struct {
	core.Offer
	at       time.Time
	yes, no  bool
	answered bool
}

// wroteLocked: has the user ever written to this person?
func (a *Adapter) wroteLocked(id string) bool {
	return slices.ContainsFunc(a.messages[chatPrefix+id], func(m core.Message) bool { return m.Out })
}

// allow says whether a file may be stored. It asks the user if need be.
func (a *Adapter) allow(wm wireMsg, size int64) error {
	a.mu.Lock()
	i := a.offerLocked(wm.FromID, wm.ID)
	switch {
	case i >= 0 && a.offers[i].no:
		a.mu.Unlock()
		return errRefused
	case i >= 0 && a.offers[i].yes && size <= a.offers[i].Size, a.wroteLocked(wm.FromID):
		a.mu.Unlock()
		return nil
	case i >= 0:
		a.mu.Unlock()
		return errWait
	}
	a.offers = slices.DeleteFunc(a.offers, func(o offer) bool { return time.Since(o.at) > offerLife })
	n := 0
	for _, o := range a.offers {
		if o.From.ID == wm.FromID && !o.answered {
			n++
		}
	}
	if len(a.offers) >= maxOffers {
		if old := slices.IndexFunc(a.offers, func(o offer) bool { return o.no }); old >= 0 {
			a.offers = slices.Delete(a.offers, old, old+1)
		}
	}
	if n >= maxOffersFrom || len(a.offers) >= maxOffers {
		a.mu.Unlock()
		return errWait // it asks again later
	}
	o := offer{at: time.Now(), Offer: core.Offer{ID: wm.ID, ChatID: chatPrefix + wm.FromID, Name: safeFile(wm.FileName), Size: size,
		From: core.User{ID: wm.FromID, Platform: core.PlatformLocal, DisplayName: wm.FromName}}}
	c := core.Chat{}
	if wm.Room {
		o.ChatID = RoomChatID
		c = a.ensureChatLocked(RoomChatID, "", true)
	} else {
		c = a.ensureChatLocked(o.ChatID, wm.FromName, false)
		c.UpdatedAt = o.at.UTC()
		a.chats[o.ChatID] = c
	}
	a.offers = append(a.offers, o)
	a.mu.Unlock()
	a.emit(core.Event{Kind: core.EventOffer, ChatID: o.ChatID, Chat: &c, Offer: &o.Offer})
	return errWait
}

func (a *Adapter) offerLocked(from, id string) int {
	return slices.IndexFunc(a.offers, func(o offer) bool { return o.From.ID == from && o.ID == id })
}

// Offers lists the files that wait for an answer.
func (a *Adapter) Offers() []core.Offer {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []core.Offer
	for _, o := range a.offers {
		if !o.answered && !a.wroteLocked(o.From.ID) {
			out = append(out, o.Offer)
		}
	}
	return out
}

// AnswerOffer takes or refuses a file. After a yes the sender is told, and
// sends it.
func (a *Adapter) AnswerOffer(q core.Offer, yes bool) error {
	a.mu.Lock()
	i := a.offerLocked(q.From.ID, q.ID)
	if i < 0 {
		a.mu.Unlock()
		return errors.New("this file is no longer offered")
	}
	if yes {
		sum := a.offers[i].Size
		for _, o := range a.offers {
			if o.yes {
				sum += o.Size
			}
		}
		if sum > maxStrangers {
			a.mu.Unlock()
			return errTooMuch
		}
	}
	a.offers[i].answered, a.offers[i].yes, a.offers[i].no = true, yes, !yes
	p := a.peers[q.From.ID]
	a.mu.Unlock()
	if yes && p != nil {
		go func() { // best effort: the sender asks again by itself
			_ = a.deliver(p, wireMsg{Type: "event", Kind: "accept", ID: q.ID, Room: q.ChatID == RoomChatID}, nil, nil, 5*time.Second)
		}()
	}
	return nil
}

// later remembers a file for the room that one person was asked about.
type later struct {
	wm   wireMsg
	file *outFile
	at   time.Time
}

func (a *Adapter) keepForLater(p *peer, wm wireMsg, file *outFile) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, l := range a.later {
		if time.Since(l.at) > offerLife {
			delete(a.later, k)
		}
	}
	if a.later == nil {
		a.later = map[string]later{}
	}
	a.later[p.ID+"\x00"+wm.ID] = later{wm, file, time.Now()}
}

// accepted: the other side said yes to a file. One for the room is sent now,
// one for a chat is in the queue, which wakes when its person shows up.
func (a *Adapter) accepted(wm wireMsg) {
	a.mu.Lock()
	k := wm.FromID + "\x00" + wm.ID
	l, ok := a.later[k]
	delete(a.later, k)
	p, n := a.peers[wm.FromID], len(a.peers)
	c, known := a.chats[chatPrefix+wm.FromID]
	a.mu.Unlock()
	switch {
	case ok && p != nil:
		go func() {
			if err := a.deliver(p, l.wm, l.file, func(int64) {}, 15*time.Second); err != nil {
				a.keepForLater(p, l.wm, l.file)
			}
		}()
	case p != nil && known:
		a.emitPresence(c, true, n)
	}
}

// room makes sure that more bytes fit on the disk with enough left over.
func (a *Adapter) room(more int64) error {
	if err := os.MkdirAll(a.filesDir(), 0o700); err != nil {
		return errors.New("it cannot be stored")
	}
	free := a.opts.FreeSpace
	if free == nil {
		free = freeSpace
	}
	n, err := free(a.filesDir())
	if err != nil {
		return nil // unknown: the write itself will tell
	}
	if n < uint64(keepFree)+uint64(more) {
		return errFull
	}
	return nil
}

func waiting(why string) error { return fmt.Errorf("%w: %s", core.ErrOffline, why) }
