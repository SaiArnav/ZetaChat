package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

type msgView struct {
	t     *Theme
	m     core.Message
	first bool // first of a group by the same person
	gap   bool // leave a free row above
	sel   bool
	group bool
	now   time.Time
	move  *transfer // its file is on the way
	pic   *preview
	face  *face // the sender, at the first message of several in a group
}

func (v msgView) name() string {
	if v.m.Out {
		return "You"
	}
	if n := v.m.Sender.DisplayName; n != "" {
		return n
	}
	if n := v.m.Sender.Handle; n != "" {
		return n
	}
	return "Unknown"
}

func (v msgView) clock() string {
	if v.m.Timestamp.IsZero() {
		return ""
	}
	return v.m.Timestamp.In(v.now.Location()).Format("15:04")
}

// state is how far an own message got: a word where it matters, else ticks.
func (v msgView) state() (string, Color) {
	if !v.m.Out || v.m.Deleted {
		return "", 0
	}
	switch v.m.Status {
	case core.StatusQueued:
		return "waiting", v.t.Warn
	case core.StatusSending:
		return "sending", v.t.Muted
	case core.StatusFailed:
		return "not sent", v.t.Bad
	case core.StatusDelivered:
		return "✓✓", v.t.Muted
	case core.StatusRead:
		return "✓✓", v.t.Link
	}
	return "✓", v.t.Muted
}

type lineKind int

const (
	lineText lineKind = iota
	lineNote
	lineQuoteName
	lineQuote
	linePic // one row of the picture, the first draws it
	lineMedia
	lineMediaInfo
	lineReact
)

type bodyLine struct {
	first bool
	kind  lineKind
	s     string
}

func mediaTitle(a core.Attachment) string {
	switch a.Kind {
	case core.KindPhoto:
		return "Photo"
	case core.KindVideo:
		if a.Animated {
			return "GIF"
		}
		return "Video"
	case core.KindVoice:
		return "Voice message"
	case core.KindAudio:
		return "Audio"
	case core.KindSticker:
		return "Sticker"
	}
	return "File"
}

func mediaInfo(a core.Attachment) string {
	var p []string
	if a.Once {
		p = append(p, "opens once, on your phone")
	}
	if a.Seconds > 0 {
		p = append(p, fmt.Sprintf("%d:%02d", a.Seconds/60, a.Seconds%60))
	}
	if a.Width > 0 && a.Height > 0 {
		p = append(p, fmt.Sprintf("%d x %d", a.Width, a.Height))
	}
	if a.SizeBytes > 0 {
		p = append(p, sizeText(a.SizeBytes))
	}
	return strings.Join(p, ", ")
}

// body is everything inside a message, as lines of at most w columns.
func (v msgView) body(w int) []bodyLine {
	var out []bodyLine
	add := func(k lineKind, s string) { out = append(out, bodyLine{kind: k, s: s}) }
	if v.m.Deleted {
		add(lineNote, "Message deleted")
		return out
	}
	if v.m.Forwarded {
		add(lineNote, "Forwarded")
	}
	if q := v.m.ReplyTo; q != nil {
		n, s := q.Sender, strings.Join(strings.Fields(q.Text), " ")
		if n == "" {
			n = "Reply"
		}
		if s == "" {
			s = "a message"
		}
		add(lineQuoteName, cut(n, w-2))
		add(lineQuote, cut(s, w-2))
	}
	if v.pic != nil {
		for i := range v.pic.rows {
			out = append(out, bodyLine{kind: linePic, s: strings.Repeat(" ", v.pic.cols), first: i == 0})
		}
	}
	for _, a := range v.m.Attachments {
		s := mediaTitle(a)
		if a.FileName != "" {
			s += "  " + a.FileName
		}
		add(lineMedia, cut(s, w-2))
		if v.move != nil {
			for _, s := range wrap(v.move.text(), w-2) {
				add(lineMediaInfo, s)
			}
		} else if s := mediaInfo(a); s != "" {
			add(lineMediaInfo, cut(s, w-2))
		}
	}
	if v.m.Text != "" || len(out) == 0 {
		for _, l := range wrap(v.m.Text, w) {
			add(lineText, l)
		}
	}
	return out
}

func (v msgView) reactions(w int) string {
	n := map[string]int{}
	var order []string
	for _, r := range v.m.Reactions {
		if n[r.Emoji] == 0 {
			order = append(order, r.Emoji)
		}
		n[r.Emoji] += max(1, r.Count)
	}
	var p []string
	for _, e := range order {
		p = append(p, fmt.Sprintf("%s %d", e, n[e]))
	}
	return cut(strings.Join(p, "  "), w)
}

func bodyWidth(ls []bodyLine) int {
	n := 0
	for _, l := range ls {
		lw := width(l.s)
		if l.kind != lineText && l.kind != lineNote && l.kind != linePic {
			lw += 2
		}
		n = max(n, lw)
	}
	return n
}

func (v msgView) drawLine(c *Canvas, x, y int, l bodyLine) {
	t := v.t
	switch l.kind {
	case linePic:
		if l.first {
			v.pic.draw(c, x, y)
		}
	case lineNote:
		c.text(x, y, l.s, fg(t.Muted).italic())
	case lineQuoteName:
		c.text(x, y, "│ ", fg(t.Accent))
		c.text(x+2, y, l.s, fg(t.accentText()).bold())
	case lineQuote:
		c.text(x, y, "│ ", fg(t.Accent))
		c.text(x+2, y, l.s, fg(t.Muted))
	case lineMedia:
		c.text(x, y, "▣ ", fg(t.Link))
		c.text(x+2, y, l.s, fg(t.Text).bold())
	case lineMediaInfo:
		c.text(x+2, y, l.s, fg(t.Muted))
	default:
		v.rich(c, x, y, l.s)
	}
}

// rich colours links and mentions inside a line of text.
func (v msgView) rich(c *Canvas, x, y int, s string) {
	for _, w := range strings.SplitAfter(s, " ") {
		st := fg(v.t.Text)
		bare := strings.TrimRight(w, " ")
		switch {
		case isLink(bare):
			st = fg(v.t.Link).under()
		case strings.HasPrefix(bare, "@") && len(bare) > 1:
			st = fg(v.t.accentText()).bold()
		}
		x += c.text(x, y, bare, st)
		if len(bare) < len(w) {
			x += c.text(x, y, w[len(bare):], fg(v.t.Text))
		}
	}
}

func isLink(w string) bool {
	w = strings.TrimLeft(w, "(<\"'")
	return strings.HasPrefix(w, "https://") || strings.HasPrefix(w, "http://") || strings.HasPrefix(w, "www.") && strings.Count(w, ".") > 1
}

// item is one thing in the transcript: a message, or a line between them.
type item struct {
	day   string
	news  int  // unread messages below
	hole  bool // messages are missing here
	msg   *msgView
	ad    *core.Ad
	offer *core.Offer
	id    string
	idx   int
}

const groupWithin = 5 * time.Minute

// items turns messages into what is shown, with days, groups and the line
// above the first unread message.
func (cv *conversation) items(t *Theme, now time.Time) []item {
	var out []item
	day := ""
	var prev *core.Message
	if cv.reading {
		out = append(out, item{day: "Reading older messages…"})
	}
	for i := range cv.msgs {
		m := &cv.msgs[i]
		if cv.holes[m.ID] {
			out, prev = append(out, item{hole: true}), nil
		}
		if d := dayName(m.Timestamp, now); d != day && !m.Timestamp.IsZero() {
			day, prev = d, nil
			out = append(out, item{day: d})
		}
		if m.ID == cv.newFrom && cv.newCount > 0 {
			out = append(out, item{news: cv.newCount})
			prev = nil
		}
		same := prev != nil && prev.Out == m.Out && prev.Sender.ID == m.Sender.ID && prev.Sender.DisplayName == m.Sender.DisplayName &&
			m.Timestamp.Sub(prev.Timestamp) < groupWithin
		out = append(out, item{id: m.ID, idx: i, msg: &msgView{
			t: t, m: *m, first: !same, gap: !same && prev != nil, sel: cv.picked == i, group: cv.chat.IsGroup, now: now, move: cv.move(m),
		}})
		if cv.preview != nil {
			out[len(out)-1].msg.pic = cv.preview(*m, cv.picW, cv.picH)
			if p := out[len(out)-1].msg.pic; p != nil {
				p.chosen = cv.picked == i
			}
		}
		if cv.model != nil && cv.chat.IsGroup && !m.Out {
			out[len(out)-1].msg.face = &face{m: cv.model, plat: m.Platform, id: m.Sender.ID, name: out[len(out)-1].msg.name()}
		}
		prev = m
	}
	for i := range cv.offers {
		out = append(out, item{offer: &cv.offers[i], idx: i})
	}
	if cv.ad != nil {
		out = append(out, item{ad: cv.ad})
	}
	return out
}

func (cv *conversation) move(m *core.Message) *transfer {
	if t := cv.moves[mediaKey(*m)]; t != nil {
		return t
	}
	if cv.sending != nil && (m.Status == core.StatusSending || m.Status == core.StatusQueued) {
		return cv.sending.get(m.ClientID)
	}
	return nil
}

func (cv *conversation) height(w int, it item) int {
	if it.ad != nil {
		return drawAd(nil, Rect{0, 0, w, 1 << 20}, it.ad, nil)
	}
	if it.offer != nil {
		return drawOffer(nil, Rect{0, 0, w, 1 << 20}, *it.offer, nil)
	}
	if it.msg == nil {
		return 1
	}
	return drawMessage(nil, Rect{0, 0, w, 1 << 20}, *it.msg)
}

// drawTranscript fills r from the bottom up. scroll is the number of rows
// between the newest message and the bottom edge.
func (cv *conversation) draw(c *Canvas, r Rect, t *Theme, now time.Time) {
	w := r.W - 1 // one column for the scroll mark
	cv.picW, cv.picH = min(previewCols, w-13), min(previewRows, r.H/2)
	its := cv.items(t, now)
	hs := make([]int, len(its))
	total := 0
	for i, it := range its {
		hs[i] = cv.height(w, it)
		total += hs[i]
	}
	if cv.scroll > 0 && cv.scroll == cv.anchorAt { // not moved since: what is being read stays put
		for i, below := len(its)-1, 0; i >= 0; i-- {
			if its[i].id == cv.anchor && cv.anchor != "" {
				cv.scroll = max(1, below+min(cv.anchorOff, hs[i]-1))
				break
			}
			below += hs[i]
		}
	}
	cv.rows = total
	if cv.reveal {
		cv.reveal = false
		below := 0
		for i := len(its) - 1; i >= 0; i-- {
			if its[i].msg != nil && its[i].idx == cv.picked {
				if below < cv.scroll {
					cv.scroll = below
				} else if below+hs[i] > cv.scroll+r.H {
					cv.scroll = below + hs[i] - r.H
				}
				break
			}
			below += hs[i]
		}
	}
	cv.scroll = max(0, min(cv.scroll, total-r.H))
	cv.atTop = cv.scroll >= total-r.H
	cv.anchor, cv.anchorAt = "", cv.scroll
	for i, below := len(its)-1, 0; i >= 0 && cv.anchor == ""; i-- {
		if below += hs[i]; below > cv.scroll && its[i].id != "" {
			cv.anchor, cv.anchorOff = its[i].id, cv.scroll-(below-hs[i]) // less than 0 with a line below it
		}
	}
	y := r.Y + r.H + cv.scroll
	if total < r.H {
		y = r.Y + total // short chats start at the top
	}
	c.within(r, func() {
		for i := len(its) - 1; i >= 0 && y > r.Y; i-- {
			y -= hs[i]
			if y >= r.Y+r.H {
				continue
			}
			it := its[i]
			row := Rect{r.X, y, w, hs[i]}
			switch {
			case it.ad != nil:
				drawAd(c, row, it.ad, t)
				c.zone(row, "ad", 0)
				cv.adShown = cv.adShown || y >= r.Y && y+hs[i] <= r.Y+r.H // all of it
			case it.offer != nil:
				drawOffer(c, row, *it.offer, t)
				c.zone(row, "offer", it.idx)
			case it.day != "":
				c.middle(row, y, it.day, fg(t.Muted))
			case it.hole:
				c.middle(row, y, "Messages are missing here; scroll up and they are fetched", fg(t.Warn))
			case it.news > 0:
				c.edgeH(r.X+1, y, w-2, fg(t.Accent))
				c.middle(row, y, " "+plural(it.news, "new message", "new messages")+" ", fg(t.accentText()).bold())
			default:
				drawMessage(c, row, *it.msg)
				c.zone(row, "msg", it.idx)
			}
		}
	})
	if total > r.H {
		knob := max(1, r.H*r.H/total)
		top := (r.H - knob) * (total - r.H - cv.scroll) / max(1, total-r.H)
		c.vline(r.X+r.W-1, r.Y, r.H, "│", fg(mix(t.Bg, t.Faint, .5)))
		c.vline(r.X+r.W-1, r.Y+top, knob, "┃", fg(t.Muted))
	}
}

// faceRoom is the space n kept free for photos of senders in a group.
func (v msgView) faceRoom(n int) int {
	if v.group {
		return n
	}
	return 0
}
