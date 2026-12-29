package emoji

import (
	"slices"
	"testing"
)

func chars(es []Emoji) (out []string) {
	for _, e := range es {
		out = append(out, e.Char)
	}
	return out
}

func TestSearch(t *testing.T) {
	for q, want := range map[string]string{
		"thumbsup": "👍", ":+1:": "👍", "laugh": "😂", "party": "🎉", "red heart": "❤️", "India": "🇮🇳", "FIRE": "🔥", "wave": "👋", "+1": "👍",
	} {
		if got := chars(Search(q)); !slices.Contains(got[:min(8, len(got))], want) {
			t.Errorf("%q: %v", q, got[:min(8, len(got))])
		}
	}
	if got := Search("fire"); got[0].Char != "🔥" {
		t.Errorf("the exact name comes first: %v", got[0])
	}
	if got := Search("no such thing"); len(got) != 0 {
		t.Error(got)
	}
	if got := Search(""); got != nil {
		t.Error("nothing typed is no search")
	}
}

func TestDatasetIsWhole(t *testing.T) {
	n := 0
	for i, c := range Categories {
		es := In(i)
		if len(es) == 0 || c.Icon == "" {
			t.Errorf("%s is empty", c.Name)
		}
		n += len(es)
	}
	if n != len(All()) || n < 1800 {
		t.Fatal(n, len(All()))
	}
}

func TestSkinTones(t *testing.T) {
	wave, _ := Find("👋")
	if got := wave.In(3); got != "👋🏽" {
		t.Errorf("%q", got)
	}
	if got := wave.In(0); got != "👋" {
		t.Errorf("%q", got)
	}
	fire, _ := Find("🔥")
	if got := fire.In(3); got != "🔥" {
		t.Errorf("%q", got)
	}
	victory, _ := Find("✌️") // the tone takes the place of the variation mark
	if got := victory.In(1); got != "✌🏻" {
		t.Errorf("%q", got)
	}
}

func TestSame(t *testing.T) {
	for _, p := range [][2]string{{"❤", "❤️"}, {"👍🏽", "👍"}, {"❤‍🔥", "❤️‍🔥"}} {
		if !Same(p[0], p[1]) {
			t.Errorf("%q %q", p[0], p[1])
		}
		if _, ok := Find(p[0]); !ok {
			t.Errorf("%q not found", p[0])
		}
	}
	if Same("👍", "👎") {
		t.Error("different")
	}
}

func TestShortcodes(t *testing.T) {
	if e, ok := Code("tada"); !ok || e.Char != "🎉" {
		t.Error(e)
	}
	if got := Complete("smi"); len(got) == 0 || got[0].Code("smi") != "smile" {
		t.Error(got[:min(3, len(got))])
	}
	if got := Complete("zzzz"); len(got) != 0 {
		t.Error(got)
	}
}
