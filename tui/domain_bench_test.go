package tui

import (
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/internal/figure"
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
