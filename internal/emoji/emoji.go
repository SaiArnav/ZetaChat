// Package emoji finds emoji by category, name and keyword. The data comes
// from emojibase-data (MIT licence, see LICENSE.emojibase); gen.go wrote it.
package emoji

import (
	_ "embed"
	"slices"
	"strconv"
	"strings"
	"sync"
)

//go:embed emoji.tsv
var data string

type Emoji struct {
	Char    string
	Name    string
	Aliases []string // short codes, without the colons
	tones   []string // five, or none
	cat     int
	words   []string
}

type Category struct{ Name, Icon string }

var Categories = []Category{
	{"Smileys", "😀"}, {"People", "👋"}, {"Nature", "🐻"}, {"Food", "🍔"}, {"Travel", "🚗"},
	{"Activities", "⚽"}, {"Objects", "💡"}, {"Symbols", "💯"}, {"Flags", "🏁"},
}

// Tones are the names of the skin tones; 0 is the plain yellow.
var Tones = []string{"plain", "light", "medium light", "medium", "medium dark", "dark"}

var toneMarks = strings.NewReplacer("🏻", "", "🏼", "", "🏽", "", "🏾", "", "🏿", "", "\ufe0f", "")

var load = sync.OnceValues(func() ([]Emoji, map[string]int) {
	var all []Emoji
	by := map[string]int{}
	split := func(r rune) bool { return strings.ContainsRune(" _-:,", r) }
	for line := range strings.Lines(data) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		cat, _ := strconv.Atoi(f[1])
		if cat > 2 { // group 2 is not in the data
			cat--
		}
		e := Emoji{Char: f[0], Name: f[2], Aliases: strings.Fields(f[3]), tones: strings.Fields(f[4]), cat: cat}
		e.words = strings.FieldsFunc(strings.ToLower(f[2]+" "+f[3]+" "+f[5]), split)
		by[toneMarks.Replace(e.Char)] = len(all)
		all = append(all, e)
	}
	return all, by
})

func All() []Emoji { all, _ := load(); return all }

func In(cat int) (out []Emoji) {
	for _, e := range All() {
		if e.cat == cat {
			out = append(out, e)
		}
	}
	return out
}

// Same compares without skin tones and variation marks, which services leave
// out or add as they like.
func Same(a, b string) bool { return toneMarks.Replace(a) == toneMarks.Replace(b) }

func Find(char string) (Emoji, bool) {
	all, by := load()
	i, ok := by[toneMarks.Replace(char)]
	if !ok {
		return Emoji{Char: char}, false
	}
	return all[i], true
}

// In is the emoji in a skin tone, or as it is if it has none.
func (e Emoji) In(tone int) string {
	if tone < 1 || tone > len(e.tones) {
		return e.Char
	}
	return e.tones[tone-1]
}

// Search ranks: a short code that is the text, then starts of codes, starts
// of words in names and keywords, and the rest.
func Search(q string) []Emoji {
	q = strings.Trim(strings.ToLower(strings.TrimSpace(q)), ":")
	if q == "" {
		return nil
	}
	parts := strings.Fields(strings.ReplaceAll(q, "_", " "))
	var ranks [4][]Emoji
	for _, e := range All() {
		if r := e.rank(q, parts); r < len(ranks) {
			ranks[r] = append(ranks[r], e)
		}
	}
	return slices.Concat(ranks[:]...)
}

func (e Emoji) rank(q string, parts []string) int {
	if slices.Contains(e.Aliases, strings.ReplaceAll(q, " ", "_")) || strings.EqualFold(e.Name, q) {
		return 0
	}
	if slices.ContainsFunc(e.Aliases, func(a string) bool { return strings.HasPrefix(a, q) }) {
		return 1
	}
	worst := 2
	for _, p := range parts {
		switch {
		case slices.ContainsFunc(e.words, func(w string) bool { return strings.HasPrefix(w, p) }):
		case len(p) > 2 && slices.ContainsFunc(e.words, func(w string) bool { return strings.Contains(w, p) }):
			worst = 3
		default:
			return 4
		}
	}
	return worst
}

// Code finds an emoji by its short code.
func Code(code string) (Emoji, bool) {
	for _, e := range All() {
		if slices.Contains(e.Aliases, code) {
			return e, true
		}
	}
	return Emoji{}, false
}

// Complete lists the emoji whose short code starts with q, the shortest first.
func Complete(q string) []Emoji {
	var out []Emoji
	for _, e := range All() {
		if e.Code(q) != "" {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(a, b Emoji) int { return len(a.Code(q)) - len(b.Code(q)) })
	return out
}

// Code is the short code that starts with q, "" if none does.
func (e Emoji) Code(q string) string {
	for _, a := range e.Aliases {
		if strings.HasPrefix(a, q) {
			return a
		}
	}
	return ""
}
