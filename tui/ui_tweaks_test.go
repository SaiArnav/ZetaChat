package tui

import "testing"

// Bigger bordered chat box, compactable sidebar, smaller crab.
func TestSidebarCompactToggle(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "trek")
	expanded := a.m.regions()
	if expanded.Rail.W != 14 {
		t.Fatalf("expanded rail %d wide, want 14", expanded.Rail.W)
	}
	a.m.toggleSidebar()
	if !a.m.set.SidebarCompact {
		t.Fatal("toggle did not set SidebarCompact")
	}
	compact := a.m.regions()
	if compact.Rail.W != 7 {
		t.Fatalf("compact rail %d wide, want 7 (icons only)", compact.Rail.W)
	}
	if compact.Body.W <= expanded.Body.W {
		t.Fatalf("compact sidebar gave no width back: body %d -> %d", expanded.Body.W, compact.Body.W)
	}
	// The toggle button is clickable at the top of the rail and header.
	a.m.draw()
	found := false
	for _, z := range a.m.canvas.zones {
		if z.ID == "sidebar" {
			found = true
		}
	}
	if !found {
		t.Fatal("no sidebar toggle button zone")
	}
	a.m.click(Zone{ID: "sidebar"})
	if a.m.set.SidebarCompact {
		t.Fatal("clicking the toggle did not expand the sidebar")
	}
}

func TestComposerBiggerAndBordered(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 35}, {150, 45}} {
		a := newApp(t, size[0], size[1], allPlatforms...)
		a.open(wa, "trek")
		g := a.m.regions()
		want := 2
		if size[1] >= 30 {
			want = 3
		}
		if g.Composer.H < want {
			t.Fatalf("%v: composer %d rows, want at least %d", size, g.Composer.H, want)
		}
		if g.Body.H < 4 {
			t.Fatalf("%v: only %d rows for messages", size, g.Body.H)
		}
		// Border row sits directly above the composer text.
		if g.Border.Y+g.Border.H != g.Composer.Y {
			t.Fatalf("%v: border %v not above composer %v", size, g.Border, g.Composer)
		}
		a.m.draw()
		for y, r := range rows(a.m.canvas) {
			if width(r) != size[0] {
				t.Fatalf("%v: row %d is %d wide", size, y, width(r))
			}
		}
	}
}
