package tui

import (
	"testing"

	"github.com/muesli/termenv"
)

// The penguin redraws the screen a few times a second, so a frame has to be cheap.
func BenchmarkFrame(b *testing.B) {
	for _, home := range []bool{true, false} {
		name := "chat"
		if home {
			name = "home"
		}
		a := newApp(&testing.T{}, 120, 35, allPlatforms...)
		if !home {
			a.open(wa, "trek")
		}
		b.Run(name+"/draw", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				a.m.draw()
			}
		})
		c := a.m.draw()
		b.Run(name+"/encode", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				c.encode(termenv.TrueColor)
			}
		})
	}
}
