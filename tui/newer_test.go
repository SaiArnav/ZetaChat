package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/internal/update"
)

type fakeUpdater struct {
	st     update.State
	rel    *update.Release
	err    error
	asked  int
	got    string
	getErr error
	wait   bool // until it is stopped
}

func (f *fakeUpdater) Latest(context.Context) (*update.Release, error) {
	f.asked++
	return f.rel, f.err
}

func (f *fakeUpdater) Get(ctx context.Context, r *update.Release, tell func(done, all int64)) error {
	tell(r.Size/2, r.Size)
	if f.wait {
		<-ctx.Done()
		return ctx.Err()
	}
	f.got = r.Version
	return f.getErr
}
func (f *fakeUpdater) Load() update.State                  { return f.st }
func (f *fakeUpdater) Change(do func(*update.State)) error { do(&f.st); return nil }

func withUpdater(t *testing.T, f *fakeUpdater) *app {
	a := newApp(t, 100, 30, allPlatforms...)
	a.m.opt.Updater, a.m.opt.Version = f, "1.1.0"
	return a
}

func release() *update.Release {
	return &update.Release{Version: "1.2.0", Size: 33 << 20, Notes: "## What is new\r\n- Faster\x1b[2J\n", Page: update.Page + "/tag/v1.2.0"}
}

func TestNewVersionIsOfferedNotInstalled(t *testing.T) {
	f := &fakeUpdater{rel: release()}
	a := withUpdater(t, f)
	a.run(a.m.lookForNewer())
	a.mustShow("ZetaChat 1.2.0 is ready. Press ctrl+y to see it")
	if f.got != "" || a.m.pop != nil || f.st.Found != "1.2.0" {
		t.Fatal("did something without being asked")
	}
	a.keys("ctrl+y")
	a.mustShow("ZetaChat 1.2.0 is ready", "You have 1.1.0", "33", "Update and restart", "Later", "Skip this version", "What is new", "- Faster[2J")
	a.choosing("Later")
	if f.got != "" || a.m.Restart() {
		t.Fatal("installed it anyway")
	}

	a.keys("ctrl+y")
	a.choosing("Update and restart")
	a.settle()
	if f.got != "1.2.0" || !a.m.Restart() || !a.m.quitting {
		t.Fatal("no update", f.got, a.m.Restart())
	}
}

func TestLooksOnceADay(t *testing.T) {
	f := &fakeUpdater{err: errors.New("no network")}
	a := withUpdater(t, f)
	look := func(want int, why string) {
		t.Helper()
		a.run(a.m.lookForNewer())
		if f.asked != want {
			t.Fatalf("%s: asked %d times, want %d", why, f.asked, want)
		}
	}
	look(1, "the first start")
	if a.m.toast != "" && a.m.now().Before(a.m.toastUntil) {
		t.Fatal("offline is no news")
	}
	look(1, "right after a failure")
	a.clock = a.clock.Add(61 * time.Minute)
	f.err = nil
	look(2, "an hour after a failure")
	a.clock = a.clock.Add(23 * time.Hour)
	look(2, "the same day")
	a.m.newer = newer{} // the next start
	look(2, "another start on the same day")
	a.clock = a.clock.Add(2 * time.Hour)
	look(3, "the next day")

	a.clock = a.clock.Add(25 * time.Hour)
	a.m.set.Updates = false
	look(3, "switched off")
	a.m.set.Updates, a.m.opt.Updater = true, nil
	look(3, "built from source")
}

func TestSkippedVersionStaysQuiet(t *testing.T) {
	f := &fakeUpdater{rel: release()}
	a := withUpdater(t, f)
	a.keys("ctrl+y")
	a.choosing("Skip this version")
	a.clock = a.clock.Add(25 * time.Hour)
	a.run(a.m.lookForNewer())
	if strings.Contains(a.m.toast, "ready") {
		t.Fatal(a.m.toast)
	}
	f.rel = release()
	f.rel.Version = "1.3.0"
	a.clock = a.clock.Add(25 * time.Hour)
	a.run(a.m.lookForNewer())
	a.mustShow("ZetaChat 1.3.0 is ready")
}

func TestUpdateThatFailsOrIsStopped(t *testing.T) {
	f := &fakeUpdater{rel: release(), getErr: errors.New("the signature is wrong")}
	a := withUpdater(t, f)
	var opened string
	a.m.opt.Open = func(p string) error { opened = p; return nil }
	a.keys("ctrl+y")
	a.choosing("Update and restart")
	a.mustShow("The update did not work", "Your version is as it was", "the signature is wrong")
	a.choosing("Open the page")
	if a.m.Restart() || a.m.quitting || opened != release().Page {
		t.Fatal(a.m.Restart(), opened)
	}

	f.getErr, f.wait = nil, true
	a.keys("ctrl+y")
	a.choosing("Update and restart")
	a.mustShow("Getting ZetaChat 1.2.0")
	a.keys("esc")
	for end := time.Now().Add(5 * time.Second); a.m.newer.getting && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		a.settle()
	}
	a.mustShow("Stopped. Nothing was changed")
	if a.m.quitting || a.m.Restart() {
		t.Fatal("went on")
	}
}

func TestAboutPage(t *testing.T) {
	f := &fakeUpdater{}
	a := withUpdater(t, f)
	p := withFile(t, a)
	a.keys(",")
	a.choosing("About")
	a.mustShow("Version 1.1.0", "Look for updates", "Look now", "Unofficial client")
	a.choosing("Look for updates")
	if onDisk(t, p).Updates {
		t.Fatal("still on")
	}
	a.choosing("Look now")
	a.mustShow("You have the newest version, 1.1.0")
	if f.asked != 1 {
		t.Fatal(f.asked)
	}
	a.m.opt.Updater = nil
	a.keys("ctrl+y")
	a.mustShow("does not look for updates", "github.com/SaiArnav/ZetaChat/releases")
}
