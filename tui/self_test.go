package tui

import (
	"context"
	"errors"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/core"
)

// ownSelf is a service that lets the user change things about themselves.
type ownSelf struct {
	core.LiveMessenger
	fields []core.SelfField
	set    []string
	err    error
	asked  int
}

func (o *ownSelf) Profile(context.Context) ([]core.SelfField, error) {
	o.asked++
	return slices.Clone(o.fields), o.err
}

func (o *ownSelf) SelfName() string { return o.fields[0].Value }

func (o *ownSelf) SetProfile(_ context.Context, id, v string) error {
	if o.err != nil {
		return o.err
	}
	o.set = append(o.set, id+"="+v)
	for i := range o.fields {
		if o.fields[i].ID == id {
			o.fields[i].Value = v
		}
	}
	return nil
}

func withSelf(a *app, p core.Platform) *ownSelf {
	o := &ownSelf{LiveMessenger: a.m.plats[p], fields: []core.SelfField{
		{ID: "name", Label: "Name", Value: "Mo", Least: 1, Most: 10, Note: "People see it."},
		{ID: "about", Label: "About", Value: "Busy", Most: 139},
		{ID: "photo", Label: "Photo", Kind: core.SelfPhoto},
		{ID: "last", Label: "Last seen", Value: "all", Kind: core.SelfChoice, Privacy: true,
			Choices: []core.SelfOption{{Value: "all", Label: "Everyone"}, {Value: "none", Label: "Nobody"}}},
	}}
	a.m.plats[p] = o
	return o
}

func TestChangeMyName(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	o := withSelf(a, wa)
	a.keys(",")
	a.choosing("Profile")
	a.choosing("WhatsApp")
	a.mustShow("Name", "Mo", "About", "Busy", "Photo", "none")
	if strings.Contains(a.screen(), "Last seen") {
		t.Fatal("privacy is another page")
	}
	a.choosing("Name")
	a.mustShow("People see it.")
	a.keys("ctrl+u")
	a.typeText("far too long a name")
	a.keys("enter")
	a.mustShow("at most 10")
	if len(o.set) != 0 || a.m.pop == nil {
		t.Fatal("a wrong name was sent, or the text is gone")
	}
	a.keys("ctrl+u", "enter")
	a.mustShow("cannot be empty")
	a.typeText("Mo Two")
	a.keys("enter")
	a.settle()
	if len(o.set) != 1 || o.set[0] != "name=Mo Two" || a.m.names[wa] != "Mo Two" {
		t.Fatal(o.set, a.m.names[wa])
	}
	a.mustShow("Mo Two", "About") // back on the page, with the new name
	a.keys("esc")
	a.mustShow("WhatsApp", "Telegram") // one step back, not out
	a.keys("esc", "esc")
	if a.m.pop != nil {
		t.Fatal("still open")
	}
}

func TestPrivacyAtTheService(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	o := withSelf(a, wa)
	a.keys(",")
	a.choosing("Privacy")
	a.mustShow("Others see that I am typing")
	a.choosing("WhatsApp")
	a.mustShow("Last seen", "Everyone")
	a.choosing("Last seen")
	a.choosing("Nobody")
	if len(o.set) != 1 || o.set[0] != "last=none" {
		t.Fatal(o.set)
	}
	a.mustShow("Last seen", "Nobody")
	o.err = errors.New("WhatsApp asks to wait")
	a.choosing("Last seen")
	a.choosing("Everyone")
	a.mustShow("WhatsApp asks to wait", "Nobody")
}

func TestPhotoAtTheService(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	o := withSelf(a, wa)
	file := photo(t, 300, 300)
	a.keys(",")
	a.choosing("Profile")
	a.choosing("WhatsApp")
	a.choosing("Photo")
	a.m.pop.query.set(file)
	a.keys("enter")
	a.settle()
	if len(o.set) != 1 || o.set[0] != "photo="+file {
		t.Fatal(o.set, a.screen())
	}
	a.choosing("Photo")
	a.choosing("Remove")
	if o.set[1] != "photo=" {
		t.Fatal(o.set)
	}
}

// An answer that comes after the page was left must not open it again.
func TestLateProfileIsNotShown(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	withSelf(a, wa)
	cmd := a.m.openSelf(wa, false)
	a.mustShow("One moment")
	a.keys("esc", "esc", "esc")
	a.run(cmd)
	if a.m.pop != nil {
		t.Fatal(a.screen())
	}
}

func TestProfileOfAServiceThatIsOff(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	o := withSelf(a, wa)
	o.err = core.ErrOffline
	a.run(a.m.openSelf(wa, false))
	a.mustShow("WhatsApp", "offline")
	a.keys("esc")
	a.mustShow("Profile")
}

func TestLocalNameIsKept(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	withSelf(a, core.PlatformLocal)
	p := withFile(t, a)
	a.run(a.m.openSelf(core.PlatformLocal, false))
	a.choosing("Name")
	a.keys("ctrl+u")
	a.typeText("Mo Two")
	a.keys("enter")
	a.settle()
	if onDisk(t, p).LocalName != "Mo Two" {
		t.Fatal("gone after the next start")
	}
}

func TestAFileThatIsNoPicture(t *testing.T) {
	a := newApp(t, 100, 30, allPlatforms...)
	withSelf(a, core.PlatformLocal)
	a.run(a.m.selfChanged(core.PlatformLocal, &core.SelfField{Label: "Photo"}, "x", image.ErrFormat))
	a.mustShow("Photo not changed", "cannot be shown")
}
