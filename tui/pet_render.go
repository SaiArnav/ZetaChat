package tui

import (
	"image"
	"image/color"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

// BuildStamp identifies this build in the footer/settings/log so a
// screenshot proves which zip is running. Override at build time:
// -ldflags "-X github.com/SaiArnav/ZetaChat/tui.BuildStamp=crab-v6"
var BuildStamp = "crab-v6"

var petImgCache = map[string]*image.RGBA{}
var petImgMu sync.Mutex

// face indexes muelleArt: neutral, happy, love, sad, sleep.
func (p *pet) face(now time.Time) int {
	switch p.state {
	case petAsleep:
		return 4
	case petOffline:
		return 3
	case petMessage, petFile, petSent, petPoke, petPeer, petHover:
		return 2 // love: Muelle's hover/poke face
	case petAct:
		return 1
	case petIdle:
		if !p.still && int(now.Sub(p.since)/(time.Second/6))%24 >= 22 {
			return 4 // blink
		}
	}
	return 0
}

func (p *pet) stepping(now time.Time) bool {
	if p.still {
		return false
	}
	switch {
	case p.walking() && p.state == petIdle:
		return int(math.Abs(p.back))%2 == 1
	case p.state == petTyping:
		return int(now.Sub(p.since)/(time.Second/6))%2 == 1
	case p.state == petHover, p.state == petPoke:
		return int(now.Sub(p.since)/(time.Second/6))%2 == 1
	}
	return false
}

// grid is the pet's current sprite cells plus its palette, with the act
// prop and the mail envelope composed in.
func (p *pet) grid(t *Theme, now time.Time) (sprite, map[byte]Color) {
	face, step := p.face(now), p.stepping(now)
	art := muelleArt["crab"]
	si := 0
	if step {
		si = 1
	}
	g, pal := art[face][si], muellePalette
	// Compose on a copy: prop above (3 extra rows), mail at the right.
	rows := make([][]byte, len(g)+3)
	w := len(g[0])
	carry := p.state == petMessage || p.state == petFile
	for y := range rows {
		rows[y] = make([]byte, w)
		for x := range rows[y] {
			rows[y][x] = '.'
		}
		if y >= 3 {
			copy(rows[y], g[y-3])
		}
	}
	if p.state == petAct && p.actKind == 0 {
		if prop, ok := muelleProp[p.kind]; ok {
			elapsed := now.Sub(p.since).Seconds()
			glint := (elapsed > 0.72 && elapsed < 0.9) || (elapsed > 2.09 && elapsed < 2.23)
			gi := 0
			if glint {
				gi = 1
			}
			// The prop drops in over the first half second, then lifts away.
			drop := 0
			switch {
			case elapsed < 0.5:
				drop = -int(math.Round(6 * (1 - elapsed/0.5) * (1 - elapsed/0.5)))
			case elapsed > 3.1:
				drop = -int(math.Round(6 * (elapsed - 3.1) / 0.5))
			}
			for y, row := range prop[gi] {
				for x := 0; x < len(row) && x < w; x++ {
					if row[x] != '.' && y+drop >= 0 && y+drop < len(rows) {
						rows[y+drop][x] = row[x]
					}
				}
			}
		}
	}
	if carry {
		mail := muelleMail
		top := len(rows) - len(mail)
		for y, row := range mail {
			for x := 0; x < len(row); x++ {
				if row[x] != '.' {
					rows[top+y][len(g[0])-len(row)+x] = row[x]
				}
			}
		}
	}
	out := make(sprite, len(rows))
	for i, r := range rows {
		out[i] = string(r)
	}
	return out, pal
}

// image renders Muelle's Clawd sprite crisp (nearest-neighbour, matching
// the approved preview) at the pixel size of a w x h cell footprint
// (queried cell pixel size). Transparent outside the pet.
func (p *pet) image(w, h int, t *Theme, now time.Time) *image.RGBA {
	phase := int(now.Sub(p.since) / (time.Second / 6))
	key := p.kind + "/" + string(rune('a'+p.state)) + "/" + string(rune('a'+p.face(now))) +
		"/" + string(rune('a'+p.actKind)) + "/" + itoa(phase) + "/" + itoa(int(math.Abs(p.hop)*2)) +
		"/" + itoa(w) + "x" + itoa(h) + "@" + func() string { cw, ch, _ := CellPixelSize(); return itoa(cw) + "x" + itoa(ch) }() + "/" + itoa(int(t.Accent)) + "/" + itoa(int(t.Ink))
	if p.stepping(now) {
		key += "/step"
	}
	petImgMu.Lock()
	img, ok := petImgCache[key]
	petImgMu.Unlock()
	if ok {
		return img
	}
	img = p.renderImage(w, h, t, now)
	petImgMu.Lock()
	if len(petImgCache) > 512 {
		clear(petImgCache)
	}
	petImgCache[key] = img
	petImgMu.Unlock()
	return img
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func (p *pet) renderImage(w, h int, t *Theme, now time.Time) *image.RGBA {
	g, pal := p.grid(t, now)
	// Crop empty margins so the pet fills its footprint.
	minX, minY, maxX, maxY := len(g[0]), len(g), -1, -1
	for y, row := range g {
		for x := 0; x < len(row); x++ {
			if row[x] != '.' {
				minX, minY = min(minX, x), min(minY, y)
				maxX, maxY = max(maxX, x), max(maxY, y)
			}
		}
	}
	if maxX < 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	gw, gh := maxX-minX+1, maxY-minY+1
	// Act transforms: spin flips, stretch squashes, sunglasses nod.
	flip, squash, nod := false, 1.0, 0.0
	if p.state == petAct && !p.still {
		elapsed := now.Sub(p.since).Seconds()
		switch p.actKind {
		case 1:
			flip = int(elapsed*4)%2 == 1
		case 2:
			squash = 1 + 0.18*math.Sin(elapsed*math.Pi*2)
		case 0:
			if elapsed > 0.8 && elapsed < 3.1 {
				nod = math.Sin((elapsed - 0.8) * math.Pi * 3)
			}
		}
	}
	up := math.Abs(p.hop) // hop, in old half-cell pixels
	px, py := footprintPx(w, h)
	img := image.NewRGBA(image.Rect(0, 0, px, py))
	// Fit the sprite into the footprint, feet on the bottom.
	scale := min(float64(px)/float64(gw), float64(py)/float64(gh))
	dw, dh := float64(gw)*scale, float64(gh)*scale*squash
	ox := (float64(px) - dw) / 2
	oy := float64(py) - dh - up*float64(py)/8
	for y := 0; y < py; y++ {
		for x := 0; x < px; x++ {
			// Nearest-neighbour, exactly as the preview Arnav approved:
			// Muelle's Clawd sprite scaled up crisp, hard alpha, no
			// area-averaging (that blurred it into mush in the app).
			fx := (float64(x) + 0.5 - ox) / scale
			fy := (float64(y) + 0.5 - oy) / (scale * squash)
			fx += nod * fy / float64(gh) * 1.5
			if flip {
				fx = float64(gw) - fx
			}
			cx, cy := int(math.Floor(fx))+minX, int(math.Floor(fy))+minY
			if cy < 0 || cy >= len(g) || cx < 0 || cx >= len(g[cy]) {
				continue
			}
			col, ok := pal[g[cy][cx]]
			if !ok || col == 0 {
				continue
			}
			cr, cg, cb := col.parts()
			img.SetRGBA(x, y, color.RGBA{uint8(cr), uint8(cg), uint8(cb), 255})
		}
	}
	return img
}

// detectGraphics decides the image protocol. Order: explicit opt-out,
// env signals, launcher signal, ancestor process names, other
// terminals, forced setting, then the Windows default: Sixel unless
// positively conhost-only (conhost.exe ancestor with no Windows
// Terminal/OpenConsole/WezTerm). Env/ancestor signals did not reach
// the exe on Arnav's WT 1.25, and Windows Terminal 1.22+ (Sixel) is
// the standard Windows terminal now, so guessing "cells" on Windows
// only produced the blurry fallback. Opt out with
// ZETACHAT_RENDER=cells. DA1 query deliberately skipped: Bubble Tea
// owns stdin, a query/response race can hang or eat keys.
func detectGraphics(goos, render string, env func(string) string, ancestors []string) (string, string) {
	if env("ZETACHAT_RENDER") == "cells" {
		return "", "cells fallback (opt-out ZETACHAT_RENDER=cells)"
	}
	anc := ""
	for _, a := range ancestors {
		anc += strings.ToLower(a) + ";"
	}
	wtAncestor := strings.Contains(anc, "windowsterminal.exe") || strings.Contains(anc, "openconsole.exe") || strings.Contains(anc, "wt.exe")
	conhostOnly := strings.Contains(anc, "conhost.exe") && !wtAncestor && !strings.Contains(anc, "wezterm")
	switch {
	case env("KITTY_WINDOW_ID") != "" || strings.Contains(env("TERM"), "kitty") ||
		strings.Contains(env("TERM"), "ghostty") || env("TERM_PROGRAM") == "ghostty" ||
		strings.Contains(anc, "kitty") || strings.Contains(anc, "ghostty"):
		return "kitty", "graphics:kitty"
	case env("WT_SESSION") != "" || env("WT_PROFILE_ID") != "":
		return "sixel", "graphics:sixel (Windows Terminal, env)"
	case env("ZETACHAT_IN_WT") == "1":
		return "sixel", "graphics:sixel (Windows Terminal, launcher)"
	case wtAncestor:
		return "sixel", "graphics:sixel (Windows Terminal, ancestor)"
	case env("TERM_PROGRAM") == "WezTerm" || env("TERM_PROGRAM") == "iTerm.app" ||
		strings.Contains(env("TERM"), "sixel") || strings.Contains(anc, "wezterm"):
		return "sixel", "graphics:sixel"
	case render == "graphics":
		return "sixel", "graphics:sixel (forced in settings)"
	case goos == "windows" && conhostOnly:
		return "", "cells fallback (conhost console, no Sixel)"
	case goos == "windows":
		return "sixel", "graphics:sixel (windows-default)"
	}
	if render == "cells" {
		return "", "cells fallback (saved setting, none detected)"
	}
	return "", "cells fallback (none detected)"
}

func (p *pet) graphicsProto() string {
	proto, _ := detectGraphics(runtime.GOOS, p.render, os.Getenv, ancestorNames())
	return proto
}

// GraphicsMode is the effective rendering mode + reason, for the
// settings screen, footer indicator and startup log line.
func GraphicsMode(render string) (string, string) {
	return detectGraphics(runtime.GOOS, render, os.Getenv, ancestorNames())
}

// AncestorNames exposes ancestor process names (names only) for the
// startup log line.
func AncestorNames() []string { return ancestorNames() }
