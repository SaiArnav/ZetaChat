package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

var petEvents = map[string]func(p *pet, now time.Time){
	"idle":    func(p *pet, now time.Time) {},
	"typing":  func(p *pet, now time.Time) { p.event(petTyping, "", now) },
	"message": func(p *pet, now time.Time) { p.event(petMessage, "3 new", now) },
	"peer":    func(p *pet, now time.Time) { p.event(petPeer, "Leo is nearby", now) },
	"sent":    func(p *pet, now time.Time) { p.event(petSent, "sent to Leo!", now) },
	"poke":    func(p *pet, now time.Time) { p.event(petPoke, "squeak!", now) },
	"offline": func(p *pet, now time.Time) { p.setOffline(true, now) },
	"asleep":  func(p *pet, now time.Time) { p.lastBusy = now.Add(-time.Hour) },
	"hover":   func(p *pet, now time.Time) { p.hover(now) },
	"act":     func(p *pet, now time.Time) { p.nextAct = now; p.advance(now) },
	"file":    func(p *pet, now time.Time) { p.event(petFile, "got it!", now) },
}

// Every written cell without the penguin is the same with it: it only ever
// stands on free cells, in every theme, size, state and frame.
func TestPetNeverCoversText(t *testing.T) {
	for _, size := range sizes {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Parallel()
			petCovers(t, size)
		})
	}
}

func petCovers(t *testing.T, size [2]int) {
	{
		a := newApp(t, size[0], size[1], allPlatforms...)
		for _, id := range []string{"trek", "asha"} {
			p := core.PlatformWhatsApp
			if id == "asha" {
				p = core.PlatformTelegram
			}
			a.open(p, id)
			a.typeText("On it, six seats by the window")
			eachLook(func(name, mode string) {
				a.m.setTheme(name, mode)
				for what, ev := range petEvents {
					for _, kind := range []string{"crab"} {
						for _, big := range []string{"small", "large"} {
							if big == "large" && size[1] < 45 {
								continue // looks the same there
							}
							a.m.set.Pet.Kind, a.m.set.Pet.Size = kind, big
							a.m.pet = newPet(a.clock)
							a.m.applySettings()
							ev(a.m.pet, a.clock)
							start := a.clock
							for f := 0; f < 8; f++ {
								a.m.pet.on = false
								plain := a.m.draw()
								a.m.pet.on = true
								with := a.m.draw()
								border := a.m.regions().Border
								for i, cl := range plain.cells {
									if cl.s == " " || i/plain.W == border.Y {
										continue
									}
									if with.cells[i] != cl {
										t.Fatalf("%s %s %s %s %v frame %d: covers %q at %d,%d", name, what, kind, big, size, f, cl.s, i%plain.W, i/plain.W)
									}
								}
								a.clock = a.clock.Add(170 * time.Millisecond)
							}
							a.clock = start
						}
					}
				}
			})
		}
	}
}

func TestPetTakesNoSpace(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(core.PlatformWhatsApp, "trek")
	eachLook(func(name, mode string) {
		a.m.setTheme(name, mode)
		a.m.set.Pet.On = true
		a.m.applySettings()
		with := a.m.regions()
		a.m.draw()
		shown := false
		for _, z := range a.m.canvas.zones {
			if z.ID == "pet" {
				shown = true
				if z.Y+z.H-1 != with.Border.Y || z.W > 11 || z.H > 6 {
					t.Errorf("%s: penguin at %v, border row %d", name, z.Rect, with.Border.Y)
				}
			}
		}
		if !shown {
			t.Errorf("%s: no penguin", name)
		}
		a.m.set.Pet.On = false
		a.m.applySettings()
		if a.m.regions() != with {
			t.Errorf("%s: the layout depends on the penguin", name)
		}
		a.m.set.Pet.On = true
	})
}

func TestPetPriority(t *testing.T) {
	now := time.Unix(1000, 0)
	p := newPet(now)
	p.event(petMessage, "1 new", now)
	p.event(petTyping, "", now.Add(100*time.Millisecond))
	if p.state != petMessage {
		t.Fatalf("typing interrupted a message: %d", p.state)
	}
	p.event(petPoke, "squeak!", now.Add(200*time.Millisecond))
	if p.state != petPoke {
		t.Fatal("a poke must win")
	}
	p.advance(now.Add(5 * time.Second))
	if p.state != petIdle {
		t.Fatalf("not back to idle: %d", p.state)
	}
	p.advance(now.Add(4 * time.Minute))
	if p.state != petAsleep {
		t.Fatalf("not asleep: %d", p.state)
	}
	p.setOffline(true, now.Add(5*time.Minute))
	p.advance(now.Add(6 * time.Minute))
	if p.state != petOffline {
		t.Fatalf("not offline: %d", p.state)
	}
}

func TestPetStopsWithoutFocus(t *testing.T) {
	now := time.Unix(1000, 0)
	p := newPet(now)
	if p.next(now) == 0 {
		t.Fatal("an idle penguin moves")
	}
	p.focused = false
	if p.next(now) != 0 {
		t.Fatal("timer without focus")
	}
	p.focused, p.on = true, false
	if p.next(now) != 0 {
		t.Fatal("timer while off")
	}
}

func TestPetReducedMotionHasNoTimer(t *testing.T) {
	now := time.Unix(1000, 0)
	p := newPet(now)
	p.still = true
	if d := p.next(now); d != 0 {
		t.Fatalf("idle timer %v", d)
	}
	p.event(petMessage, "1 new", now)
	if d := p.next(now); d != 3*time.Second {
		t.Fatalf("only one wake-up, when the state ends: %v", d)
	}
	if p.hop != 0 || p.hopVel != 0 {
		t.Fatal("it hops")
	}
}

func TestBubbleRateLimit(t *testing.T) {
	now := time.Unix(1000, 0)
	p := newPet(now)
	p.event(petMessage, "1 new", now)
	now = now.Add(5 * time.Second)
	p.event(petMessage, "2 new", now)
	if p.say != "" {
		t.Fatalf("a second bubble after 5 s: %q", p.say)
	}
	p.event(petPoke, "squeak!", now)
	if p.say != "squeak!" {
		t.Fatal("a poke always answers")
	}
	now = now.Add(21 * time.Second)
	p.event(petMessage, "3 new", now)
	if p.say != "3 new" {
		t.Fatalf("no bubble after 21 s: %q", p.say)
	}
	p.bubbles = false
	now = now.Add(time.Minute)
	p.event(petPoke, "squeak!", now)
	if p.say != "" {
		t.Fatal("bubbles are off")
	}
}

func TestPetClickPokes(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.clickZone("pet", 0)
	if a.m.pet.state != petPoke {
		t.Fatal("home")
	}
	a.open(core.PlatformWhatsApp, "trek")
	a.clock = a.clock.Add(10 * time.Second)
	a.clickZone("pet", 0)
	if a.m.pet.state != petPoke || a.m.pet.say != "squeak!" {
		t.Fatal("chat")
	}
}

// The springs settle: no endless hopping, and never below the border.
func TestPetHopLands(t *testing.T) {
	now := time.Unix(1000, 0)
	p := newPet(now)
	p.event(petMessage, "", now)
	top := 0.0
	for i := 0; i < 40; i++ {
		now = now.Add(petStep)
		p.advance(now)
		top = max(top, p.hop)
	}
	if top < 1.5 || top > 5 {
		t.Errorf("hop height %.1f pixels", top)
	}
	if p.hop != 0 || p.hopVel != 0 {
		t.Errorf("still in the air: %.2f %.2f", p.hop, p.hopVel)
	}
}
