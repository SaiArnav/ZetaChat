package tui

import (
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/internal/figure"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
)

func BenchmarkFigure(b *testing.B) {
	for b.Loop() {
		figure.Draw(figure.King, figure.Pose{Level: 3}, 162, 144)
	}
}

// BenchmarkTyping is a letter in a chat, drawn and turned into text.
func BenchmarkTyping(b *testing.B) {
	for _, name := range []string{"aurora", cursed, limitless} {
		b.Run(name, func(b *testing.B) {
			a := newApp(&testing.T{}, 120, 35, allPlatforms...)
			a.m.setTheme(name, "dark")
			a.open(wa, "trek")
			b.ReportAllocs()
			for b.Loop() {
				a.clock = a.clock.Add(150 * time.Millisecond)
				if len(a.m.edit.text) > 60 {
					a.m.edit.set("")
				}
				a.typeText("x")
				_ = a.m.View()
			}
		})
	}
}

// BenchmarkIdle is one step of the scene while nobody does anything, down to
// the bytes for the terminal.
func BenchmarkIdle(b *testing.B) {
	for _, name := range []string{"aurora", cursed, limitless} {
		b.Run(name, func(b *testing.B) {
			g := newGlass(&testing.T{}, graphics.Sixel, 150, 45)
			g.m.setTheme(name, "dark")
			g.m.loading.Wait()
			b.ReportAllocs()
			for b.Loop() {
				g.pass(sceneStep)
				_, _ = g.s.Write([]byte(g.m.OnGlass().View()))
			}
		})
	}
}
