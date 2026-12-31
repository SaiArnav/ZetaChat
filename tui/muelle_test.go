package tui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/settings"
)

// Every companion decodes: all faces, both steps, palette colours only.
func TestMuelleArtDecodes(t *testing.T) {
	for _, kind := range []string{"crab"} {
		art, ok := muelleArt[kind]
		if !ok {
			t.Fatalf("no art for %s", kind)
		}
		for face := 0; face < 5; face++ {
			for step := 0; step < 2; step++ {
				g := art[face][step]
				if len(g) == 0 || len(g[0]) == 0 {
					t.Fatalf("%s face %d step %d empty", kind, face, step)
				}
				solid := 0
				for _, row := range g {
					if len(row) != len(g[0]) {
						t.Fatalf("%s face %d: ragged row %q", kind, face, row)
					}
					for x := 0; x < len(row); x++ {
						if row[x] == '.' {
							continue
						}
						solid++
						if _, ok := muellePalette[row[x]]; !ok {
							t.Fatalf("%s: cell %q has no palette colour", kind, row[x])
						}
					}
				}
				if solid < 50 {
					t.Fatalf("%s face %d step %d: only %d solid cells", kind, face, step, solid)
				}
			}
		}
		if _, ok := muelleProp[kind]; !ok {
			t.Fatalf("no groove prop for %s", kind)
		}
	}
	if len(settings.Pets) != 1 {
		t.Fatalf("pets %v", settings.Pets)
	}
	for _, kind := range settings.Pets {
		if petNames[kind] == "" {
			t.Fatalf("no name for %s", kind)
		}
	}
}

// Hover waves once, acts fire when idle, and neither interrupts a message.
func TestPetHoverAndActs(t *testing.T) {
	now := time.Unix(2000, 0)
	p := newPet(now)
	p.hover(now)
	if p.state != petHover {
		t.Fatal("hover did not wave")
	}
	p.hover(now.Add(time.Second))
	if p.state != petHover {
		t.Fatal("hover throttle broke the wave")
	}
	p.advance(now.Add(2 * time.Second))
	if p.state != petIdle {
		t.Fatalf("not idle after hover: %d", p.state)
	}
	p.nextAct = now.Add(3 * time.Second)
	p.advance(now.Add(3 * time.Second))
	if p.state != petAct {
		t.Fatalf("no idle act: %d", p.state)
	}
	p.event(petMessage, "1 new", now.Add(4*time.Second))
	if p.state != petMessage {
		t.Fatal("a message must interrupt an act")
	}
	// Acts off means no acts.
	p2 := newPet(now)
	p2.acts = "off"
	p2.nextAct = now
	p2.advance(now.Add(time.Minute))
	if p2.state == petAct {
		t.Fatal("act with acts off")
	}
	// File carry face.
	p.event(petFile, "got it!", now.Add(10*time.Second))
	if p.state != petFile || p.face(now) != 2 {
		t.Fatal("file state")
	}
}

// The smooth image and both graphics encodings are well-formed.
func TestPetImageAndGraphics(t *testing.T) {
	now := time.Unix(3000, 0)
	th := newTheme("aurora", "dark", "auto")
	for _, kind := range settings.Pets {
		p := newPet(now)
		p.kind = kind
		// crab-v6 geometry: capped at ConPTY 10x20 cells, 18px bands.
		img := p.image(9, 4, th, now)
		if img.Bounds().Dx() != 90 || img.Bounds().Dy() != 72 {
			t.Fatalf("%s image %v", kind, img.Bounds())
		}
		solid := 0
		for y := 0; y < 72; y++ {
			for x := 0; x < 90; x++ {
				if img.RGBAAt(x, y).A > 128 {
					solid++
				}
			}
		}
		if solid < 500 {
			t.Fatalf("%s: only %d solid pixels", kind, solid)
		}
		if s := sixelImage(img); !strings.HasPrefix(s, "\x1bP0;1;0q\"1;1;") || !strings.HasSuffix(s, "\x1b\\") {
			t.Fatalf("%s sixel malformed", kind)
		}
		if s := kittyImage(img, 9, 4); !strings.HasPrefix(s, "\x1b_Ga=T,f=100,c=9,r=4") {
			t.Fatalf("%s kitty malformed", kind)
		}
	}
	// Sunglasses act composes the prop.
	p := newPet(now)
	p.state, p.since, p.actKind = petAct, now, 0
	g, _ := p.grid(th, now.Add(time.Second))
	found := false
	for _, row := range g {
		if strings.Contains(row, "q") {
			found = true
		}
	}
	if !found {
		t.Fatal("no sunglasses in the act grid")
	}

}

// Logos render as smooth images for every platform, both sizes.
func TestLogoImages(t *testing.T) {
	th := newTheme("aurora", "dark", "auto")
	for _, p := range platformsInOrder {
		for _, wh := range [][2]int{{12, 6}, {8, 4}} {
			img := logoImage(p, wh[0], wh[1], th)
			solid := 0
			b := img.Bounds()
			for y := 0; y < b.Dy(); y++ {
				for x := 0; x < b.Dx(); x++ {
					if img.RGBAAt(x, y).A > 128 {
						solid++
					}
				}
			}
			if solid < b.Dx()*b.Dy()/4 {
				t.Fatalf("%s %v: only %d solid pixels", p, wh, solid)
			}
		}
	}
}

// Decoding the Sixel stream (as Windows Terminal would) reproduces the
// crab image pixel-for-pixel: exact palette, hard alpha, no blur.
func TestSixelRoundTrip(t *testing.T) {
	now := time.Unix(3000, 0)
	th := newTheme("aurora", "dark", "auto")
	p := newPet(now)
	img := p.image(11, 5, th, now)
	s := sixelImage(img)
	// Parse palette and bands back into pixels.
	palette := map[int][3]int{}
	px := map[[2]int][3]int{}
	x, band, cur := 0, 0, -1
	i := strings.Index(s, "q") + 1
	for i < len(s) {
		c := s[i]
		switch {
		case c == '"': // raster attributes, skip to next command
			for i < len(s) && s[i] != '#' && s[i] != '$' && s[i] != '-' {
				i++
			}
			continue
		case c == '#':
			j := i + 1
			for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == ';') {
				j++
			}
			parts := strings.Split(s[i+1:j], ";")
			n, _ := strconv.Atoi(parts[0])
			if len(parts) == 5 {
				r, _ := strconv.Atoi(parts[2])
				g, _ := strconv.Atoi(parts[3])
				b, _ := strconv.Atoi(parts[4])
				palette[n] = [3]int{r * 255 / 100, g * 255 / 100, b * 255 / 100}
			} else {
				cur = n
			}
			i = j
		case c == '$':
			x = 0
			i++
		case c == '-':
			x, band = 0, band+1
			i++
		case c == '!':
			j := i + 1
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			reps, _ := strconv.Atoi(s[i+1 : j])
			bits := int(s[j] - '?')
			for k := 0; k < reps; k++ {
				for dy := 0; dy < 6; dy++ {
					if bits&(1<<dy) != 0 {
						px[[2]int{x, band*6 + dy}] = palette[cur]
					}
				}
				x++
			}
			i = j + 1
		case c == 0x1b:
			i = len(s)
		default:
			bits := int(c - '?')
			for dy := 0; dy < 6; dy++ {
				if bits&(1<<dy) != 0 {
					px[[2]int{x, band*6 + dy}] = palette[cur]
				}
			}
			x++
			i++
		}
	}
	b := img.Bounds()
	mismatch := 0
	for y := 0; y < b.Dy(); y++ {
		for xx := 0; xx < b.Dx(); xx++ {
			src := img.RGBAAt(xx, y)
			got, ok := px[[2]int{xx, y}]
			if src.A < 128 {
				if ok {
					mismatch++
				}
				continue
			}
			if !ok || abs(got[0]-int(src.R)) > 3 || abs(got[1]-int(src.G)) > 3 || abs(got[2]-int(src.B)) > 3 {
				mismatch++
			}
		}
	}
	if mismatch > 0 {
		t.Fatalf("sixel round-trip: %d mismatched, palette %d px %d head %.120q", mismatch, len(palette), len(px), s)
	}
	// Crisp sprite: hard alpha only, few exact colours (no AA blur).
	cols := map[uint32]bool{}
	for y := 0; y < b.Dy(); y++ {
		for xx := 0; xx < b.Dx(); xx++ {
			p := img.RGBAAt(xx, y)
			if p.A != 0 && p.A != 255 {
				t.Fatalf("soft alpha %d at %d,%d", p.A, xx, y)
			}
			if p.A == 255 {
				cols[uint32(p.R)<<16|uint32(p.G)<<8|uint32(p.B)] = true
			}
		}
	}
	if len(cols) > 12 {
		t.Fatalf("crab has %d colours, want crisp sprite palette", len(cols))
	}
}
