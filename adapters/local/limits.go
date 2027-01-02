package local

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SaiArnav/ZetaChat/core"
)

// What one device on the network may put into the chats.
const (
	maxText     = 64 << 10
	maxQuote    = 1 << 10
	maxMentions = 100
	maxAhead    = 5 * time.Minute // a clock that runs a bit fast
	maxUnknown  = 200             // people the user never wrote to
	unknownLife = 7 * 24 * time.Hour
)

var errTooLong = fmt.Errorf("%w: a message in Local can have %d KB of text", core.ErrUnsupported, maxText>>10)

// short cuts text without breaking a letter.
func short(s string, most int) string {
	if len(s) <= most {
		return s
	}
	for most > 0 && !utf8.RuneStart(s[most]) {
		most--
	}
	return s[:most]
}

// limited refuses or cuts what is too much.
func limited(wm wireMsg) (wireMsg, error) {
	if len(wm.Text) > maxText {
		return wm, errTooLong
	}
	if q := wm.ReplyTo; q != nil {
		wm.ReplyTo = &core.Quote{ID: short(q.ID, 200), Sender: short(q.Sender, 200), Text: short(q.Text, maxQuote)}
	}
	wm.Mentions = slices.Clone(wm.Mentions[:min(len(wm.Mentions), maxMentions)])
	for i, m := range wm.Mentions {
		wm.Mentions[i] = core.Mention{ID: short(m.ID, 200), Name: short(m.Name, 200)}
	}
	if now := time.Now(); time.Unix(wm.TS, 0).After(now.Add(maxAhead)) {
		wm.TS = now.Unix()
	}
	return wm, nil
}

// placeLocked says whether somebody may begin a chat. Who fills the list
// keeps other strangers out for a while, never anybody the user wrote to.
func (a *Adapter) placeLocked(from string) error {
	if len(a.messages[chatPrefix+from]) > 0 {
		return nil
	}
	n := 0
	for id, c := range a.chats {
		if from, dm := strings.CutPrefix(id, chatPrefix); dm && len(a.messages[id]) > 0 && time.Since(c.UpdatedAt) < unknownLife && !a.wroteLocked(from) {
			n++
		}
	}
	if n >= maxUnknown {
		return errors.New("too many new people wrote already, try again in a few days")
	}
	return nil
}

// crowdedLocked says whether somebody new is not listed because of all the
// other strangers nearby.
func (a *Adapter) crowdedLocked(id string) bool {
	if len(a.peers) < maxUnknown || a.wroteLocked(id) {
		return false
	}
	n := 0
	for p := range a.peers {
		if !a.wroteLocked(p) {
			n++
		}
	}
	return n >= maxUnknown
}

// passedLocked forgets somebody who left and with whom nothing was written.
func (a *Adapter) passedLocked(id string) {
	c := a.chats[chatPrefix+id]
	offered := slices.ContainsFunc(a.offers, func(o offer) bool { return o.From.ID == id })
	if len(a.messages[c.ID]) == 0 && c.Passing() && !offered {
		delete(a.chats, c.ID)
	}
}
