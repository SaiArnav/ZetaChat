package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

// displayWidth measures terminal cells, ignoring ANSI escapes and
// counting wide (CJK/emoji) runes as 2.
func displayWidth(s string) int { return ansi.StringWidth(s) }

// truncateRight clips s to n terminal cells, ANSI-aware, with an ellipsis.
func truncateRight(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if displayWidth(s) <= n {
		return s
	}
	if n == 1 {
		return "…"
	}
	return ansi.Truncate(s, n, "…")
}

// padRight pads (or clips) s to exactly n cells. Padding uses plain
// spaces; callers that need a background wrap the result in a style.
func padRight(s string, n int) string {
	if n <= 0 {
		return ""
	}
	w := displayWidth(s)
	if w > n {
		return truncateRight(s, n)
	}
	return s + strings.Repeat(" ", n-w)
}

// wrapText soft-wraps plain text to w cells at word boundaries,
// preserving leading indentation and internal spacing (code snippets),
// and hard-splitting words longer than the line (URLs, hashes).
func wrapText(s string, w int) []string {
	if w < 1 {
		w = 1
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		para = strings.ReplaceAll(para, "\t", "    ")
		if strings.TrimSpace(para) == "" {
			out = append(out, "")
			continue
		}
		indent := para[:len(para)-len(strings.TrimLeft(para, " "))]
		if runewidth.StringWidth(indent) >= w {
			indent = ""
		}
		avail := w - runewidth.StringWidth(indent)
		words := splitKeepSpaces(strings.TrimLeft(para, " "))
		line := ""
		lineW := 0
		flush := func() {
			out = append(out, indent+strings.TrimRight(line, " "))
			line, lineW = "", 0
		}
		for _, word := range words {
			for runewidth.StringWidth(word) > avail {
				// Hard-split an over-long word across lines.
				room := avail - lineW
				if room <= 0 {
					flush()
					room = avail
				}
				head, rest := splitAtWidth(word, room)
				line += head
				word = rest
				flush()
			}
			ww := runewidth.StringWidth(word)
			if lineW+ww > avail && strings.TrimSpace(line) != "" {
				flush()
				word = strings.TrimLeft(word, " ")
				ww = runewidth.StringWidth(word)
			}
			line += word
			lineW += ww
		}
		flush()
	}
	return out
}

// splitKeepSpaces tokenizes into words each carrying their trailing spaces,
// so original spacing survives wrapping.
func splitKeepSpaces(s string) []string {
	var out []string
	cur := strings.Builder{}
	inSpace := false
	for _, r := range s {
		if r == ' ' {
			inSpace = true
			cur.WriteRune(r)
			continue
		}
		if inSpace {
			out = append(out, cur.String())
			cur.Reset()
			inSpace = false
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// splitAtWidth splits s so the head fits in w cells.
func splitAtWidth(s string, w int) (string, string) {
	if w < 1 {
		w = 1
	}
	width := 0
	for i, r := range s {
		rw := runewidth.RuneWidth(r)
		if width+rw > w {
			if i == 0 {
				// Single wide rune in a 1-cell slot: emit it anyway.
				return string(r), s[len(string(r)):]
			}
			return s[:i], s[i:]
		}
		width += rw
	}
	return s, ""
}

// wrapWords is kept for compatibility; returns wrapped lines joined.
func wrapWords(s string, w int) string {
	return strings.Join(wrapText(s, w), "\n")
}

// normalizeFrame forces a rendered frame to exactly w x h cells: every
// line truncated/padded to w, line count padded/clipped to h. This is
// the final guarantee that borders never drift or overflow.
func normalizeFrame(out string, w, h int) string {
	if w < 1 {
		w = 80
	}
	if h < 1 {
		h = 24
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	for i, ln := range lines {
		lines[i] = padRight(ln, w)
	}
	return strings.Join(lines, "\n")
}

// panel renders a titled, bordered pane of exactly w x h cells. The
// title is embedded in the top border (lazygit-style); content lines
// are clipped/padded to the inner area.
func panel(title, content string, w, h int, focused bool) string {
	if w < 4 {
		w = 4
	}
	if h < 3 {
		h = 3
	}
	border := lipgloss.NewStyle().Foreground(idleCol).Background(bg)
	titleStyle := dimStyle
	if focused {
		border = lipgloss.NewStyle().Foreground(focusCol).Background(bg)
		titleStyle = lipgloss.NewStyle().Foreground(accent).Background(bg).Bold(true)
	}
	innerW := w - 2
	innerH := h - 2

	t := truncateRight(title, w-5)
	dashes := w - 3 - displayWidth(t) // ╭─ + title + dashes + ╮ == w
	if dashes < 0 {
		dashes = 0
	}
	top := border.Render("╭─") + titleStyle.Render(t) +
		border.Render(strings.Repeat("─", dashes)+"╮")

	lines := strings.Split(content, "\n")
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	var b strings.Builder
	b.WriteString(top)
	for i := 0; i < innerH; i++ {
		ln := ""
		if i < len(lines) {
			ln = lines[i]
		}
		b.WriteString("\n" + border.Render("│") + padRight(ln, innerW) + border.Render("│"))
	}
	b.WriteString("\n" + border.Render("╰"+strings.Repeat("─", innerW)+"╯"))
	return b.String()
}

// cutCells returns the slice of s between cell offsets [left, right),
// ANSI-aware.
func cutCells(s string, left, right int) string {
	return ansi.Cut(s, left, right)
}
