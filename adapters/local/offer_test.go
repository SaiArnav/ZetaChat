package local

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/outbox"
)

// known makes b somebody a has written to.
func known(t *testing.T, a, b *Adapter) {
	t.Helper()
	if err := a.SendMessage(chatPrefix+b.id, "hi"); err != nil {
		t.Fatal(err)
	}
	waitMsg(t, b, "hi")
}

func onDisk(a *Adapter) (n int64) {
	_ = filepath.Walk(a.filesDir(), func(_ string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() {
			n += i.Size()
		}
		return nil
	})
	return n
}

func TestStrangersFileWaitsForAYes(t *testing.T) {
	a, b := startNode(t, "Anna"), startNode(t, "b")
	peerUp(a, b)
	p, want := bigFile(t, 1<<20)
	o := core.Outgoing{ChatID: chatPrefix + b.id, Text: "film", ClientID: "c", Attachment: p}
	if _, err := a.Deliver(o); !errors.Is(err, core.ErrOffline) {
		t.Fatalf("it has to wait in the queue: %v", err)
	}
	ev := waitEvent(t, b, core.EventOffer)
	if ev.Offer == nil || ev.Offer.Name != "film.bin" || ev.Offer.Size != int64(len(want)) || ev.Offer.From.DisplayName != "Anna" || ev.Offer.ChatID != chatPrefix+a.id {
		t.Fatalf("%+v", ev.Offer)
	}
	if n := onDisk(b); n != 0 || len(b.Offers()) != 1 {
		t.Fatalf("%d bytes before the yes, %d questions", n, len(b.Offers()))
	}
	if _, err := a.Deliver(o); err == nil || len(b.Offers()) != 1 {
		t.Fatal("asked twice, or taken without a yes")
	}
	for len(a.presence) > 0 {
		<-a.presence
	}
	b.AnswerOffer(*ev.Offer, true)
	waitPresence(t, a, true) // that is what wakes the queue
	if _, err := a.Deliver(o); err != nil {
		t.Fatal(err)
	}
	received(t, b, want)
	o.ClientID, o.Text = "d", "film two"
	if _, err := a.Deliver(o); err == nil {
		t.Fatal("one yes is for one file")
	}
	known(t, b, a)
	if _, err := a.Deliver(o); err != nil {
		t.Fatalf("somebody I wrote to: %v", err)
	}
	if len(b.Offers()) != 0 {
		t.Fatal("the question stays after it is settled")
	}
}

func TestRefusedFileFailsForGood(t *testing.T) {
	a, b := startNode(t, "a"), startNode(t, "b")
	peerUp(a, b)
	p, _ := bigFile(t, 1000)
	o := core.Outgoing{ChatID: chatPrefix + b.id, Text: "film", ClientID: "c", Attachment: p}
	_, _ = a.Deliver(o)
	b.AnswerOffer(b.Offers()[0], false)
	_, err := a.Deliver(o)
	if err == nil || errors.Is(err, core.ErrOffline) || !outbox.IsPermanent(err) || len(b.Offers()) != 0 || onDisk(b) != 0 {
		t.Fatalf("%v, %d questions", err, len(b.Offers()))
	}
}

// In the room the others have the file already; the one who was asked gets it
// after the yes, without the sender doing anything.
func TestRoomFileFollowsAfterTheYes(t *testing.T) {
	a, b, c := startNode(t, "a"), startNode(t, "b"), startNode(t, "c")
	peerUp(a, b)
	peerUp(a, c)
	known(t, c, a)
	p, want := bigFile(t, 300<<10)
	if _, err := a.Deliver(core.Outgoing{ChatID: RoomChatID, Text: "film", ClientID: "c", Attachment: p}); err != nil {
		t.Fatal(err)
	}
	received(t, c, want)
	if of := b.Offers(); len(of) != 1 || of[0].ChatID != RoomChatID {
		t.Fatalf("%+v", of)
	}
	b.AnswerOffer(b.Offers()[0], true)
	received(t, b, want)
}

func TestStrangersCannotFillTheDisk(t *testing.T) {
	b := startNode(t, "b")
	data := base64.StdEncoding.EncodeToString(make([]byte, 1<<20))
	for i := range 200 {
		from := fmt.Sprintf("stranger%d", i/20)
		if _, err := b.takePart(wireMsg{FromID: from, FromName: from, ID: fmt.Sprint(i), Total: maxFile, Data: data}); err == nil {
			t.Fatal("a part was taken from a stranger")
		}
		if err := b.receive(wireMsg{FromID: from, FromName: from, ID: fmt.Sprint("m", i), FileName: "x", Data: data}); err == nil {
			t.Fatal("a whole file was taken from a stranger")
		}
	}
	if n, q := onDisk(b), len(b.Offers()); n != 0 || q > maxOffers || q < 10 {
		t.Fatalf("%d bytes on disk, %d questions", n, q)
	}
	of := map[string]int{}
	for _, o := range b.Offers() {
		of[o.From.ID]++
	}
	for who, n := range of {
		if n > maxOffersFrom {
			t.Errorf("%s asks %d times", who, n)
		}
	}
	// Two files of 1 GB are as much as strangers may have under way.
	for i, o := range b.Offers()[:3] {
		if ok := b.AnswerOffer(o, true) == nil; ok != (i < 2) {
			t.Errorf("file %d: %v", i, ok)
		}
	}
}

func TestDiskIsNeverFilledToTheBrim(t *testing.T) {
	b := startNode(t, "b")
	a := startNode(t, "a")
	peerUp(a, b)
	known(t, b, a)
	free := uint64(keepFree + 5)
	b.opts.FreeSpace = func(string) (uint64, error) { return free, nil }
	m := wireMsg{FromID: a.id, ID: "x", Total: 6, Data: "YWJjZGVm"}
	if _, err := b.takePart(m); err == nil || !strings.Contains(err.Error(), "space") {
		t.Fatal(err)
	}
	if free++; true {
		if _, err := b.takePart(m); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUnfinishedFilesAreForgotten(t *testing.T) {
	b, a := startNode(t, "b"), startNode(t, "a")
	peerUp(a, b)
	known(t, b, a)
	put := func(from, id string, age time.Duration) string {
		p := b.partPath(from, id)
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		_ = os.WriteFile(p, []byte("x"), 0o600)
		_ = os.Chtimes(p, time.Now().Add(-age), time.Now().Add(-age))
		return p
	}
	gone := []string{put("stranger", "1", 25*time.Hour), put(a.id, "2", 8*24*time.Hour)}
	kept := []string{put("stranger", "3", 23*time.Hour), put(a.id, "4", 6*24*time.Hour)}
	b.dropOldParts()
	for i, p := range append(gone, kept...) {
		if _, err := os.Stat(p); (err == nil) != (i >= len(gone)) {
			t.Errorf("file %d: %v", i, err)
		}
	}
	for i := range 6 { // the oldest make room, so nothing ever blocks
		if _, err := b.takePart(wireMsg{FromID: a.id, ID: fmt.Sprint("n", i), Total: 9, Data: "YWJj"}); err != nil {
			t.Fatal(err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(b.filesDir(), partOwner(a.id)+"*.part")); len(left) != maxParts {
		t.Fatalf("%d unfinished files of one person", len(left))
	}
}

// Only the one who was asked can have a file sent again.
func TestAcceptFromSomebodyElseDoesNothing(t *testing.T) {
	a, b, c := startNode(t, "a"), startNode(t, "b"), startNode(t, "c")
	peerUp(a, b)
	peerUp(a, c)
	p, _ := bigFile(t, 1000)
	_, _ = a.Deliver(core.Outgoing{ChatID: chatPrefix + b.id, Text: "film", ClientID: "c", Attachment: p})
	_ = c.tell(chatPrefix+a.id, wireMsg{Kind: "accept", ID: "local-c"})
	time.Sleep(50 * time.Millisecond)
	if len(c.Offers()) != 0 {
		t.Fatal("the file was offered to somebody else")
	}
}
