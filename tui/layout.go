package tui

// Layout is the single source of truth for pane geometry, computed once
// from the terminal size. Every pane is rendered at exactly these
// dimensions, so borders align by construction at any size.
//
//	>=130 cols: [Chats][Messages+Composer][Info]
//	70..129:    [Chats][Messages+Composer]
//	<70:        single pane (chats OR messages+composer)
type Layout struct {
	W, H       int
	HeaderH    int // platform tabs bar
	FooterH    int // status / key hints
	BodyH      int
	SidebarW   int // 0 in single-pane chat mode
	MessagesW  int
	InfoW      int // 0 when collapsed
	ComposerH  int // including borders
	MessagesH  int // messages panel incl. borders
	SinglePane bool
	ShowChats  bool // single-pane: true = chat list, false = conversation
}

func (m Model) layout() Layout {
	w, h := m.width, m.height
	if w < 1 {
		w = 80
	}
	if h < 1 {
		h = 24
	}
	l := Layout{W: w, H: h, HeaderH: 1, FooterH: 1}
	l.BodyH = h - l.HeaderH - l.FooterH
	if l.BodyH < 3 {
		l.BodyH = 3
	}
	l.ComposerH = m.composerHeight() + 2
	l.MessagesH = l.BodyH - l.ComposerH
	if l.MessagesH < 3 {
		l.MessagesH = 3
		l.ComposerH = l.BodyH - l.MessagesH
		if l.ComposerH < 3 {
			l.ComposerH = 3
		}
	}

	if w < 70 {
		l.SinglePane = true
		l.ShowChats = !m.narrowChat && m.focus == PaneSidebar
		if l.ShowChats {
			l.SidebarW = w
		} else {
			l.MessagesW = w
		}
		return l
	}

	sidebar := m.sidebarWidth
	if sidebar < 24 {
		sidebar = 24
	}
	if sidebar > 40 {
		sidebar = 40
	}
	if sidebar > w-30 {
		sidebar = w - 30
	}
	l.SidebarW = sidebar
	rest := w - sidebar
	if w >= 130 {
		l.InfoW = 28
		rest -= l.InfoW
	}
	l.MessagesW = rest
	return l
}

// messageInnerW is the drawable width inside the messages panel.
func (l Layout) messageInnerW() int {
	w := l.MessagesW - 2
	if w < 1 {
		return 1
	}
	return w
}

// messageInnerH is the viewport height inside the messages panel
// (minus the chat header line rendered above the viewport).
func (l Layout) messageInnerH() int {
	h := l.MessagesH - 3 // borders + header line
	if h < 1 {
		return 1
	}
	return h
}
