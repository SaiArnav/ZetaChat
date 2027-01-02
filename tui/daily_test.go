package tui

import (
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
)

const wa = core.PlatformWhatsApp

func (a *app) pickMsg(part string) core.Message {
	a.t.Helper()
	for i, m := range a.m.open.msgs {
		if strings.Contains(m.Preview(), part) {
			a.m.pick(i)
			return m
		}
	}
	a.t.Fatalf("no message with %q", part)
	return core.Message{}
}

func (a *app) lastMsg() core.Message { return a.m.open.msgs[len(a.m.open.msgs)-1] }

func (a *app) choosing(label string) {
	a.t.Helper()
	if a.m.pop == nil {
		a.t.Fatalf("no popup for %q\n%s", label, a.screen())
	}
	for i, c := range a.m.pop.choices() {
		if strings.HasPrefix(c.label, label) {
			a.run(a.m.choose(i))
			a.settle()
			return
		}
	}
	a.t.Fatalf("no choice %q\n%s", label, a.screen())
}

func writePNG(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReactEditDelete(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "trek")
	q := a.pickMsg("train leaves")
	a.keys("+")
	a.choosing("🔥")
	a.until(func() bool { got, _ := a.m.store.Message(wa, "trek", q.ID); return len(got.Reactions) > 0 })
	if got, _ := a.m.store.Message(wa, "trek", q.ID); len(got.Reactions) != 1 || got.Reactions[0].Emoji != "🔥" {
		t.Fatalf("reaction: %+v", got.Reactions)
	}
	a.mustShow("🔥 1")
	a.pickMsg("train leaves")
	a.keys("+")
	a.choosing("🔥") // takes it back
	if !a.until(func() bool { got, _ := a.m.store.Message(wa, "trek", q.ID); return len(got.Reactions) == 0 }) {
		got, _ := a.m.store.Message(wa, "trek", q.ID)
		t.Fatalf("still there: %+v", got.Reactions)
	}

	a.typeText("a draft")
	mine := a.pickMsg("I can bring the stove")
	a.keys("e")
	a.mustShow("Editing")
	a.typeText("!")
	a.keys("enter")
	a.until(func() bool { got, _ := a.m.store.Message(wa, "trek", mine.ID); return got.Edited && a.m.editing == nil })
	if got, _ := a.m.store.Message(wa, "trek", mine.ID); got.Text != mine.Text+"!" || !got.Edited {
		t.Fatalf("edit: %+v", got)
	}
	if a.m.edit.text != "a draft" || a.m.editing != nil {
		t.Fatalf("the draft is gone: %q", a.m.edit.text)
	}
	a.pickMsg("train leaves") // someone else's
	a.keys("e")
	if a.m.editing != nil {
		t.Fatal("edits other people's messages")
	}

	n := len(a.m.open.msgs)
	a.pickMsg("I can bring the stove")
	a.keys("d", "enter") // the safe answer is chosen first
	if len(a.m.open.msgs) != n || a.m.pop != nil {
		t.Fatal("enter right after d deletes")
	}
	a.pickMsg("I can bring the stove")
	a.keys("d")
	a.choosing("Delete for everyone")
	a.mustShow("Message deleted")
	a.pickMsg("train leaves")
	a.keys("d")
	for _, c := range a.m.pop.choices() {
		if strings.Contains(c.label, "everyone") {
			t.Fatal("offers to delete someone else's message for everyone")
		}
	}
	a.choosing("Delete only for me")
	if !a.until(func() bool { return len(a.m.open.msgs) == n-1 }) {
		t.Fatalf("%d messages, want %d", len(a.m.open.msgs), n-1)
	}
}

func TestForward(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "trek")
	a.pickMsg("train leaves")
	a.keys("f")
	a.typeText("mu")
	a.choosing("Mum")
	a.open(wa, "mum")
	if m := a.lastMsg(); m.Text != "train leaves 7:40" || !m.Forwarded {
		t.Fatalf("%+v", m)
	}
}

func TestSearchJumpsToAnOldMessage(t *testing.T) {
	a := newApp(t, 80, 24, allPlatforms...)
	var ms []core.Message
	for i := range 400 {
		text := "filler"
		if i == 3 {
			text = "the needle in it"
		}
		ms = append(ms, core.Message{ID: "old" + strings.Repeat("x", i), Platform: wa, ChatID: "mum", Text: text, Timestamp: a.clock.Add(time.Duration(i-1000) * time.Hour), Sender: core.User{DisplayName: "Mum"}})
	}
	if err := a.m.store.SaveMessages(ms); err != nil {
		t.Fatal(err)
	}
	a.send(tea.KeyMsg{Type: tea.KeyCtrlF})
	a.mustShow("Search messages")
	for _, r := range "needle" {
		a.send(keyMsg(string(r)))
	}
	a.mustShow("the needle in it", "Mum")
	a.keys("enter")
	if a.m.open == nil || a.m.open.chat.ID != "mum" || a.m.open.msgs[a.m.open.picked].Text != "the needle in it" {
		t.Fatal("did not jump")
	}
	a.mustShow("the needle in it")
	a.send(tea.KeyMsg{Type: tea.KeyCtrlF})
	for _, r := range "zzqq" {
		a.send(keyMsg(string(r)))
	}
	a.mustShow("No message has these words")
	a.keys("esc")
	if a.m.pop != nil {
		t.Fatal("esc does not close it")
	}
}

func TestPhotoOpensAndSaves(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.m.set.Downloads = t.TempDir()
	a.open(wa, "mum")
	a.pickMsg("Photo")
	a.keys("o")
	if a.m.view == nil {
		t.Fatalf("no picture\n%s", a.screen())
	}
	a.mustShow("balcony.jpg", "open in another program")
	a.keys("s", "s", "esc")
	fs, _ := os.ReadDir(a.m.set.Downloads)
	if a.m.view != nil || len(fs) != 2 || fs[1].Name() != "balcony.jpg" || fs[0].Name() != "balcony (1).jpg" {
		t.Fatalf("saved: %v", fs)
	}
}

func TestVoiceOpensAndUnknownFilesAreOnlySaved(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.m.set.Downloads = t.TempDir()
	var opened []string
	a.m.opt.Open = func(p string) error { opened = append(opened, p); return nil }
	a.open(core.PlatformTelegram, "crit")
	a.pickMsg("Voice")
	a.keys("o")
	if len(opened) != 1 || filepath.Ext(opened[0]) != ".ogg" {
		t.Fatalf("opened %v", opened)
	}
	bad := core.Message{ID: "bad", Platform: wa, ChatID: "mum", Timestamp: a.clock, Attachments: []core.Attachment{{Kind: core.KindPhoto, FileName: "../../x/photo.jpg.exe"}}}
	_ = a.m.store.SaveMessages([]core.Message{bad})
	a.demo[wa].Raw = true
	a.open(wa, "mum")
	a.m.pick(len(a.m.open.msgs) - 1)
	a.keys("o")
	fs, _ := os.ReadDir(a.m.set.Downloads)
	if len(opened) != 1 || len(fs) != 1 || fs[0].Name() != "photo.jpg.exe" {
		t.Fatalf("a program was started: %v, saved %v", opened, fs)
	}
}

func TestMediaNames(t *testing.T) {
	for in, want := range map[string]string{
		"../../etc/passwd": "passwd.jpg", `C:\Windows\a.png`: "a.png", "": "photo.jpg", "...": "photo.jpg", "CON": "_CON.jpg", "a\u202egpj.exe": "agpj.exe", "x:y.png": "xy.png",
	} {
		if got := mediaName(core.Attachment{Kind: core.KindPhoto, FileName: in}); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if n := mediaName(core.Attachment{FileName: strings.Repeat("ö", 500) + ".pdf"}); len(n) > 130 || !strings.HasSuffix(n, ".pdf") {
		t.Errorf("long name: %q", n)
	}
}

func TestSendFiles(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	dir := t.TempDir()
	p := writePNG(t, filepath.Join(dir, "sun set.png"))
	_ = os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "sub", "notes.pdf"), []byte("%PDF-1.4"), 0o600)
	a.open(wa, "mum")
	a.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("'" + p + "'"), Paste: true}) // dropped on the window
	a.mustShow("sun set.png goes with this message")
	a.typeText("look")
	a.keys("enter")
	if m := a.lastMsg(); m.Text != "look" || len(m.Attachments) != 1 || m.Attachments[0].Kind != core.KindPhoto || m.Attachments[0].Width != 40 {
		t.Fatalf("%+v", m)
	}
	a.m.lastDir = dir
	a.send(tea.KeyMsg{Type: tea.KeyCtrlO})
	a.choosing("sub")
	a.choosing("notes.pdf")
	a.keys("enter")
	if m := a.lastMsg(); len(m.Attachments) != 1 || m.Attachments[0].Kind != core.KindFile {
		t.Fatalf("%+v", m)
	}
	if a.m.attached != "" {
		t.Fatal("still attached")
	}
}

func TestRecordAndSendVoice(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "mum")
	a.m.opt.Recorder = func(path string) (*exec.Cmd, error) { // a tone in place of the microphone
		return exec.Command(ff, "-loglevel", "error", "-f", "lavfi", "-i", "sine=duration=2", "-c:a", "libopus", "-y", path), nil
	}
	for _, send := range []bool{false, true} {
		n := len(a.m.open.msgs)
		a.m.update(tea.KeyMsg{Type: tea.KeyCtrlR})
		r := a.m.rec
		if r == nil {
			t.Fatalf("not recording\n%s", a.screen())
		}
		a.mustShow("Recording 0:00", "throw away")
		if send {
			err := <-r.done
			r.done <- err
			a.typeText("ignored while recording")
			a.m.update(keyMsg("enter"))
		} else {
			a.m.update(keyMsg("esc"))
		}
		a.run(a.m.onRecorded(recEndMsg{r, <-r.done}))
		if !send && len(a.m.open.msgs) != n {
			t.Fatal("sent although thrown away")
		}
	}
	a.settle()
	if m := a.lastMsg(); len(m.Attachments) != 1 || m.Attachments[0].Kind != core.KindVoice || m.Attachments[0].Seconds != 2 {
		t.Fatalf("%+v\n%s", m, a.screen())
	}
	a.m.opt.Recorder = func(string) (*exec.Cmd, error) { return nil, errors.New("no microphone was found") }
	a.send(tea.KeyMsg{Type: tea.KeyCtrlR})
	a.mustShow("no microphone was found")
}

func TestNotifications(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	var got []string
	a.m.opt.Notify = func(title, body string, _ bool) error { got = append(got, title+"|"+body); return nil }
	say := func(chat, who, text string) []string {
		got = nil
		a.clock = a.clock.Add(10 * time.Second)
		a.demo[wa].Say(chat, who, text)
		a.settle()
		return got
	}
	if g := say("mum", "Mum", "hi there"); len(g) != 1 || g[0] != "Mum|hi there" {
		t.Fatalf("%v", g)
	}
	if g := say("trek", "Mina", "who has the map"); len(g) != 1 || g[0] != "Weekend trek|Mina: who has the map" {
		t.Fatalf("%v", g)
	}
	if g := say("book", "Sam", "muted chat"); len(g) != 0 {
		t.Fatalf("muted: %v", g)
	}
	a.m.set.Notify.Preview = false
	if g := say("mum", "Mum", "secret"); len(g) != 1 || strings.Contains(g[0], "secret") || strings.Contains(g[0], "Mum") {
		t.Fatalf("preview is off: %v", g)
	}
	a.m.set.Notify.QuietFrom, a.m.set.Notify.QuietTo = "19:00", "21:00"
	if g := say("mum", "Mum", "x"); len(g) != 0 {
		t.Fatalf("quiet hours: %v", g)
	}
	a.m.set.Notify.QuietFrom = ""
	a.open(wa, "mum")
	if g := say("mum", "Mum", "x"); len(g) != 0 {
		t.Fatalf("already looking at it: %v", g)
	}
	a.send(tea.BlurMsg{})
	if g := say("mum", "Mum", "x"); len(g) != 1 {
		t.Fatalf("window in the background: %v", g)
	}
	a.m.set.Notify.On = false
	if g := say("mum", "Mum", "x"); len(g) != 0 {
		t.Fatalf("off: %v", g)
	}
}

type countReads struct {
	core.LiveMessenger
	reads, typing int
}

func (c *countReads) MarkChatRead(string, string) error { c.reads++; return nil }
func (c *countReads) SendTyping(string, bool) error     { c.typing++; return nil }

func TestReadReceiptsAndTypingBothWays(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	spy := &countReads{LiveMessenger: a.demo[wa]}
	a.m.plats[wa] = spy
	a.open(wa, "trek")
	if spy.reads != 1 {
		t.Fatalf("%d receipts after reading", spy.reads)
	}
	if a.send(keyMsg("h")); spy.typing == 0 {
		t.Fatal("nobody hears that I am typing")
	}
	n := spy.typing
	a.m.set.Privacy.Typing = false
	a.clock = a.clock.Add(time.Minute)
	a.send(keyMsg("x"))
	if spy.typing != n {
		t.Fatal("tells it although it is off")
	}
	a.run(a.m.onEvent(wa, core.Event{Kind: core.EventTyping, Platform: wa, ChatID: "trek", On: true, User: core.User{DisplayName: "Mina"}}))
	a.mustShow("Mina is typing…")
	a.keys("enter")
	mine := a.lastMsg()
	for _, st := range []core.MessageStatus{core.StatusDelivered, core.StatusRead, core.StatusDelivered} {
		ev := core.Event{Kind: core.EventReceipt, Platform: wa, ChatID: "trek", MessageIDs: []string{mine.ID}, Status: st}
		_ = a.m.store.ApplyEvent(ev)
		a.run(a.m.onEvent(wa, ev))
	}
	if a.lastMsg().Status != core.StatusRead {
		t.Fatalf("status %s", a.lastMsg().Status)
	}
	a.mustShow("✓✓")
}

func TestDropAndReconnect(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "mum")
	a.demo[wa].SetOnline(false)
	a.settle()
	a.mustShow("Offline")
	a.typeText("are you there")
	a.keys("enter")
	a.mustShow("waiting")
	a.demo[wa].SetOnline(true)
	a.settle()
	if m := a.lastMsg(); m.Text != "are you there" || m.Status != core.StatusSent {
		t.Fatalf("%+v", m)
	}
}

func TestUnlink(t *testing.T) {
	for _, wipe := range []bool{false, true} {
		a := linkable(t, 120, 35)
		a.wa.done()
		a.wa.SetOnline(true)
		a.pump()
		a.m.goHome()
		a.press("ctrl+k")
		a.typeText("unlink")
		a.choosing("Unlink WhatsApp")
		a.press("enter") // the safe answer comes first
		if !a.m.conn[wa].on {
			t.Fatal("enter alone unlinks")
		}
		a.run(a.m.askUnlink(wa))
		if wipe {
			a.choosing("Unlink and delete")
		} else {
			a.choosing("Unlink, keep")
		}
		a.pump()
		if !isNotLinked(a.m.conn[wa].err) || !a.m.home {
			t.Fatalf("%+v", a.m.conn[wa])
		}
		left := 0
		for _, c := range a.m.chats {
			if c.Platform == wa {
				left++
			}
		}
		if wipe != (left == 0) {
			t.Fatalf("wipe %v, %d chats left", wipe, left)
		}
		a.press("3")
		a.mustShow("Link WhatsApp")
	}
}

func TestChatCommands(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "mum")
	a.keys("ctrl+k")
	a.typeText("mute")
	a.keys("enter")
	if c, _ := a.demo[wa].Chat("mum"); !c.Muted(a.clock) {
		t.Fatal("not muted on the platform")
	}
	a.keys("ctrl+k")
	a.typeText("asha")
	a.keys("enter")
	if a.m.open.chat.ID != "asha" {
		t.Fatal("typing a name does not open the chat")
	}
}

// Popups fit every window and look, and a click outside closes them.
func TestPopupsFit(t *testing.T) {
	for _, size := range sizes {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			a := newApp(t, size[0], size[1], allPlatforms...)
			a.open(wa, "mum")
			a.m.pick(1)
			eachLook(func(theme, mode string) {
				a.m.setTheme(theme, mode)
				for _, open := range []func() tea.Cmd{a.m.openCommands, a.m.openSearch, a.m.openFiles, func() tea.Cmd { a.m.pick(1); return a.m.openActions() }} {
					open()
					if n := len(rows(a.m.draw())); n != size[1] {
						t.Fatalf("%d rows", n)
					}
					a.mustShow("esc closes")
					a.send(tea.MouseMsg{X: 0, Y: size[1] - 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
					if a.m.pop != nil {
						t.Fatal("a click outside does not close it")
					}
				}
			})
		})
	}
}
