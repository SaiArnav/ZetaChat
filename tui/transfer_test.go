package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/adapters/demo"
	"github.com/SaiArnav/ZetaChat/core"
)

// slowService downloads step by step, as told.
type slowService struct {
	*demo.Adapter
	step chan error // nil = write half of the file, an error = fail with it
	done chan struct{}
}

func (s *slowService) Download(ctx context.Context, _ core.Message, a core.Attachment, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	defer func() { s.done <- struct{}{} }()
	for i := 0; i < 2; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-s.step:
			if err != nil {
				return err
			}
			_, _ = f.Write(make([]byte, a.SizeBytes/2))
		}
	}
	return nil
}

func slow(t *testing.T) (*app, *slowService) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.m.set.Downloads = filepath.Join(t.TempDir(), "Downloads")
	s := &slowService{a.demo[wa], make(chan error), make(chan struct{}, 9)}
	a.m.plats[wa] = s
	a.open(wa, "mum")
	msg := core.Message{ID: "doc", Platform: wa, ChatID: "mum", Timestamp: a.clock, Attachments: []core.Attachment{{Kind: core.KindFile, FileName: "lease.docx", SizeBytes: 4_000_000}}}
	_ = a.m.store.SaveMessages([]core.Message{msg})
	a.m.reload()
	return a, s
}

func (a *app) pickLast() {
	a.m.reload()
	a.m.open.picked, a.m.focus = len(a.m.open.msgs)-1, focusMessages
}

// finish waits for the service and feeds its result to the interface.
func (a *app) finish(s *slowService) {
	a.t.Helper()
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
		a.t.Fatal("the download did not end")
	}
	a.wait("the result", func() bool { a.settle(); return a.m.running() == 0 })
}

func TestDownloadShowsProgressThenSaves(t *testing.T) {
	a, s := slow(t)
	a.pickLast()
	a.keys("s")
	a.mustShow("0%")
	s.step <- nil
	a.wait("half", func() bool { a.send(transferMsg{}); return strings.Contains(a.screen(), "50%") })
	s.step <- nil
	a.finish(s)
	fs, _ := os.ReadDir(a.m.set.Downloads)
	if len(fs) != 1 || fs[0].Name() != "lease.docx" {
		t.Fatalf("%v", fs)
	}
	if strings.Contains(a.screen(), "%") {
		t.Fatalf("progress stays\n%s", a.screen())
	}
}

func TestDownloadStops(t *testing.T) {
	a, s := slow(t)
	a.pickLast()
	a.keys("o")
	a.pickLast()
	a.keys("x")
	a.finish(s)
	a.mustShow("Stopped")
	left, _ := filepath.Glob(filepath.Join(a.m.store.MediaDir(), "*"))
	if len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func TestFailedDownloadSaysWhyAndTriesAgain(t *testing.T) {
	a, s := slow(t)
	a.pickLast()
	a.keys("o")
	s.step <- errors.New("the phone is switched off")
	a.finish(s)
	a.m.toast = ""
	a.mustShow("the phone is switched off", "o tries again")
	a.pickLast()
	a.keys("s")
	a.mustShow("0%")
	s.step <- nil
	s.step <- nil
	a.finish(s)
	if strings.Contains(a.screen(), "switched off") {
		t.Fatal("the old error stays")
	}
}

func TestSaveToAFolderOfMyChoice(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "Family", "2026"), 0o755)
	a.open(wa, "mum")
	a.addPhoto("big", photo(t, 60, 40))
	a.keys("S")
	if a.m.pop == nil {
		t.Fatalf("no folder list\n%s", a.screen())
	}
	a.keys("ctrl+u")
	a.typeText(filepath.Join(dir, "Family") + string(filepath.Separator))
	a.mustShow("Save here", "2026")
	a.keys("enter")
	saved := func(name string) func() bool {
		return func() bool { _, err := os.Stat(filepath.Join(dir, "Family", name)); return err == nil }
	}
	a.wait("the file", saved("holiday.png"))
	// Also from the picture itself, and it starts where the last one went.
	a.pickLast()
	a.keys("o")
	a.wait("the picture", func() bool { return a.m.view != nil })
	a.keys("S")
	a.mustShow("Save here", "Family")
	a.keys("enter")
	a.wait("the second file", saved("holiday (1).png"))
}

func TestNamelessFilesGetTheDate(t *testing.T) {
	ts := time.Date(2026, 10, 14, 19, 45, 0, 0, time.UTC)
	for in, want := range map[core.Attachment]string{
		{Kind: core.KindPhoto}:                          "photo 2026-10-14 19.45.jpg",
		{Kind: core.KindPhoto, FileName: "photo.jpg"}:   "photo 2026-10-14 19.45.jpg",
		{Kind: core.KindVoice, FileName: "voice.ogg"}:   "voice message 2026-10-14 19.45.ogg",
		{Kind: core.KindFile, FileName: "Contract.pdf"}: "Contract.pdf",
	} {
		if got := fileName(core.Message{Timestamp: ts, Attachments: []core.Attachment{in}}); got != want {
			t.Errorf("%+v: %q, want %q", in, got, want)
		}
	}
}

func TestLogLineHasReasonButNoAddressOrHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	got := logText(errors.Join(errors.New(`Get "https://mmg.whatsapp.net/v/t62/abc?oh=SECRET&oe=1": timeout`), errors.New("open "+filepath.Join(home, "x"))))
	if !strings.Contains(got, "timeout") || !strings.Contains(got, "mmg.whatsapp.net") || strings.Contains(got, "SECRET") || strings.Contains(got, home) {
		t.Fatal(got)
	}
}

// slowSender reports how much of a file is sent, step by step.
type slowSender struct {
	*demo.Adapter
	step chan int64
}

func (s *slowSender) Deliver(o core.Outgoing) (core.Message, error) {
	for n := range s.step {
		o.Progress(n, 100)
	}
	return s.Adapter.Deliver(o)
}

func TestSendingAFileShowsProgress(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	s := &slowSender{a.demo[core.PlatformLocal], make(chan int64)}
	a.m.plats[core.PlatformLocal] = s
	a.m.worker.Send[core.PlatformLocal] = a.m.sender(s)
	a.open(core.PlatformLocal, a.m.chats[slices.IndexFunc(a.m.chats, func(c core.Chat) bool { return c.Platform == core.PlatformLocal })].ID)
	f := filepath.Join(t.TempDir(), "film.bin")
	_ = os.WriteFile(f, make([]byte, 100), 0o600)
	a.m.attach(f)
	a.m.focus = focusComposer
	a.keys("enter")
	s.step <- 37
	a.wait("37%", func() bool { a.send(transferMsg{}); return strings.Contains(a.screen(), "Sending, 37%") })
	close(s.step)
	a.wait("sent", func() bool { a.settle(); a.m.reload(); return !strings.Contains(a.screen(), "Sending, ") })
}

// What is opened is the file, so the ending of the file counts, whatever the
// name next to it says.
func TestOnlyTheRealEndingIsOpened(t *testing.T) {
	dir := t.TempDir()
	for file, name := range map[string]string{"id-x.appinstaller": "x.pdf", "id-x.exe": "x.txt", "id-x.pdf": "x.exe", "id-x": "x.pdf"} {
		path := filepath.Join(dir, file)
		_ = os.WriteFile(path, []byte("x"), 0o600)
		q := core.Message{Platform: core.PlatformLocal, Attachments: []core.Attachment{{Kind: core.KindFile, FileName: name, URL: path}}}
		if r, ok := deliverFile(q, path, name, "", filepath.Join(dir, "saved")).(mediaMsg); !ok || r.open || !r.saved {
			t.Errorf("%s as %s: %+v", file, name, r)
		}
	}
	path := filepath.Join(dir, "id-lease.pdf")
	_ = os.WriteFile(path, []byte("%PDF"), 0o600)
	q := core.Message{Platform: core.PlatformLocal, Attachments: []core.Attachment{{Kind: core.KindFile, FileName: "lease.pdf", URL: path}}}
	if r, _ := deliverFile(q, path, "lease.pdf", "", dir).(mediaMsg); !r.open {
		t.Errorf("a PDF is not opened: %+v", r)
	}
}

func TestPictureTooLargeToShow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "id-x.gif")
	_ = os.WriteFile(path, []byte("GIF89a\x28\x23\x28\x23\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;"), 0o600) // 9000 x 9000
	q := core.Message{Platform: core.PlatformLocal, Attachments: []core.Attachment{{Kind: core.KindPhoto, FileName: "x.gif", URL: path}}}
	e, ok := deliverFile(q, path, "x.gif", "", filepath.Join(dir, "saved")).(errMsg)
	if !ok || !strings.Contains(e.err.Error(), "too large to show here") {
		t.Fatalf("%+v", e)
	}
	if r, _ := deliverFile(q, path, "x.gif", filepath.Join(dir, "saved"), "").(mediaMsg); !r.saved {
		t.Fatal("it can still be saved")
	}
}
