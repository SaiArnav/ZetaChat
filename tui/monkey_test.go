package tui

import (
	"fmt"
	"math/rand"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/settings"
)

// Somebody hits every key and clicks everywhere, on every platform, in every
// theme, while the services say all kinds of things. The screen always has to
// be exactly as large as the window, and nothing may stop the app.
func TestMonkey(t *testing.T) {
	keys := strings.Fields("up down left right enter esc tab shift+tab pgup pgdown home end backspace delete space " +
		"ctrl+k ctrl+f ctrl+g ctrl+t ctrl+o ctrl+b ctrl+p ctrl+r ctrl+v ctrl+a ctrl+e ctrl+w ctrl+u ctrl+n ctrl+l ctrl+s ctrl+d ctrl+x alt+enter alt+1 alt+2 alt+3 alt+4 alt+5 ctrl+up ctrl+down " +
		"1 2 3 4 5 ? , / : a c d e f g h i j k l m n o p r s t u v w x y z R S D")
	words := []string{"hello", "a", "👨‍👩‍👧 ok", "नमस्ते", "שלום", "\x1b[2J", "x\ny", "https://example.org/a?b=c", ":smile", "/help", strings.Repeat("long ", 80), "\u202Eabc", "\x00\x07"}
	sizes := [][2]int{{150, 45}, {80, 24}, {120, 35}, {60, 20}, {40, 10}, {20, 5}, {1, 1}, {250, 70}, {81, 24}, {110, 60}}
	seeds := 6
	if n, err := strconv.Atoi(os.Getenv("ZETA_SEEDS")); err == nil {
		seeds = n
	}
	for seed := range seeds {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewSource(int64(seed)))
			a := newApp(t, 120, 35, allPlatforms...)
			ls := looks()
			l := ls[r.Intn(len(ls))]
			a.m.setTheme(l.theme, l.mode)
			var done []string
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("%v after %q\n%s", p, done[max(0, len(done)-12):], debug.Stack())
				}
			}()
			steps := 0
			t.Cleanup(func() { t.Log(steps, "steps") })
			for ; steps < 400; steps++ {
				what := ""
				p := allPlatforms[r.Intn(len(allPlatforms))]
				cs, _ := a.demo[p].Chats()
				id := "nobody"
				if len(cs) > 0 {
					id = cs[r.Intn(len(cs))].ID
				}
				msg := "m1"
				if a.m.open != nil && len(a.m.open.msgs) > 0 {
					msg = a.m.open.msgs[r.Intn(len(a.m.open.msgs))].ID
					if r.Intn(2) == 0 {
						p, id = a.m.open.chat.Platform, a.m.open.chat.ID
					}
				}
				switch n := r.Intn(24); {
				case n < 9:
					what = keys[r.Intn(len(keys))]
					a.keys(what)
				case n < 11:
					what = words[r.Intn(len(words))]
					a.typeText(what)
				case n < 14:
					x, y := r.Intn(max(1, a.m.w)), r.Intn(max(1, a.m.h))
					b := []tea.MouseButton{tea.MouseButtonLeft, tea.MouseButtonLeft, tea.MouseButtonRight, tea.MouseButtonWheelUp, tea.MouseButtonWheelDown}[r.Intn(5)]
					what = fmt.Sprintf("mouse %v at %d,%d", b, x, y)
					a.send(tea.MouseMsg{X: x, Y: y, Button: b, Action: tea.MouseActionPress})
				case n == 14:
					s := sizes[r.Intn(len(sizes))]
					what = fmt.Sprint("size ", s)
					a.send(tea.WindowSizeMsg{Width: s[0], Height: s[1]})
				case n == 15:
					e := core.Event{Platform: p, ChatID: id, Kind: core.EventKind(1 + r.Intn(10)), MessageIDs: []string{msg}, Text: words[r.Intn(len(words))], Emoji: "👍", User: core.User{ID: "u", DisplayName: words[r.Intn(len(words))]}, On: r.Intn(3) > 0, At: a.clock}
					what = fmt.Sprintf("event %d", e.Kind)
					a.send(eventMsg{p, e})
				case n == 16:
					what = "message"
					a.demo[p].Say(id, words[r.Intn(len(words))], words[r.Intn(len(words))])
					a.settle()
				case n == 17:
					l := ls[r.Intn(len(ls))]
					what = l.theme + " " + l.mode
					a.m.setTheme(l.theme, l.mode)
				case n == 18:
					what = "focus"
					if r.Intn(2) == 0 {
						a.send(tea.BlurMsg{})
					} else {
						a.send(tea.FocusMsg{})
					}
				case n == 19:
					what = "online"
					a.demo[p].SetOnline(r.Intn(3) > 0)
					a.settle()
				case n == 20:
					a.m.set.Animation = settings.Moves[r.Intn(len(settings.Moves))]
					what = "animation " + a.m.set.Animation
					a.m.applySettings()
				case n == 21:
					what = "many messages"
					for range 30 {
						a.demo[p].Say(id, "Bo", words[r.Intn(len(words))])
					}
					a.settle()
				case n == 22:
					what = "runs out"
					q := core.Message{ID: fmt.Sprint("x", steps), Platform: p, ChatID: id, Text: words[r.Intn(len(words))], Timestamp: a.clock, Expires: a.clock.Add(time.Second)}
					_ = a.m.store.SaveMessages([]core.Message{q})
					a.send(incomingMsg{plat: p, m: q})
					a.clock = a.clock.Add(time.Duration(r.Intn(3)) * time.Second)
					a.dispatch(a.m.dropExpired()())
					if a.m.open != nil && r.Intn(2) == 0 {
						a.send(adMsg{a.m.openKey(), &core.Ad{ID: q.ID, Text: q.Text, Title: q.Text}})
					}
				default:
					what = "time"
					a.clock = a.clock.Add(time.Duration(r.Intn(5000)) * time.Millisecond)
					a.send(tickMsg{a.m.tickGen})
				}
				done = append(done, what)
				if a.m.quitting {
					return
				}
				_ = a.m.View()
				lines := rows(a.m.draw())
				if len(lines) != a.m.h {
					t.Fatalf("%d rows in a window of %d after %q", len(lines), a.m.h, done[max(0, len(done)-8):])
				}
				for y, row := range lines {
					if w := width(row); w != a.m.w {
						t.Fatalf("row %d is %d wide in a window of %d after %q\n%s", y, w, a.m.w, done[max(0, len(done)-8):], row)
					}
				}
			}
		})
	}
}
