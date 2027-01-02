package tui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
	"github.com/SaiArnav/ZetaChat/outbox"
	"github.com/SaiArnav/ZetaChat/storage"
)

// transfer is a download that is under way, or that failed. Services write to
// a .part file, so its size is the progress whatever the service is.
type transfer struct {
	part       string
	got, total int64
	out        bool // being sent
	stop       context.CancelFunc
	failed     string
}

type (
	transferMsg struct{} // time to look at the sizes
	fetchMsg    struct {
		key string
		res tea.Msg // mediaMsg, or an error
		err error
	}
)

func mediaKey(q core.Message) string {
	return storage.MediaKey(q)
}

func (t *transfer) text() string {
	if t.failed != "" {
		return t.failed
	}
	if t.out {
		return fmt.Sprintf("Sending, %d%% of %s", t.got*100/max(1, t.total), sizeText(t.total))
	}
	if t.total <= 0 {
		return "Getting it, " + sizeText(t.got)
	}
	return fmt.Sprintf("Getting it, %d%% of %s", min(100, t.got*100/t.total), sizeText(t.total))
}

// sends is how much of the files on their way out is gone, by outbox ID. The
// outbox works beside the interface.
type sends struct {
	mu sync.Mutex
	m  map[string]*transfer
}

func (s *sends) set(id string, done, total int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]*transfer{}
	}
	s.m[id] = &transfer{out: true, got: done, total: total}
}

func (s *sends) get(id string) *transfer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[id]
}

func (s *sends) clear() {
	s.mu.Lock()
	s.m = nil
	s.mu.Unlock()
}

func (m *Model) sender(a core.LiveMessenger) outbox.Sender {
	return outbox.ProgressSender(a, m.sending.set, m.keepSent)
}

func (m *Model) running() int {
	n := 0
	for _, t := range m.transfers {
		if t.failed == "" {
			n++
		}
	}
	return n
}

// fileName is what an attachment is called on this computer.
func fileName(q core.Message) string {
	a := q.Attachments[0]
	// Services make up names for what has none.
	base := strings.TrimSuffix(a.FileName, filepath.Ext(a.FileName))
	if slices.Contains([]string{"", "photo", "video", "voice", "audio", "sticker", "video-note", "file", "document"}, base) {
		ext := filepath.Ext(mediaName(a))
		return strings.ToLower(mediaTitle(a)) + " " + q.Timestamp.Local().Format("2006-01-02 15.04") + ext
	}
	return mediaName(a)
}

// stored is the file behind an attachment, if this computer has it.
func (m *Model) stored(a core.Attachment) string {
	if a.URL == "" {
		return ""
	}
	// The second is for rows written while the outbox moved the file.
	for _, p := range []string{a.URL, filepath.Join(m.store.MediaDir(), filepath.Base(a.URL))} {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

// fetchMedia gets an attachment once, then shows or opens it, or saves it in
// dir if there is one.
func (m *Model) fetchMedia(q core.Message, dir string) tea.Cmd {
	a, name, key := q.Attachments[0], fileName(q), mediaKey(q)
	if a.Once {
		m.say(false, "This opens only once: see it on your phone")
		return nil
	}
	if t := m.transfers[key]; t != nil && t.failed == "" {
		m.say(false, "%s is on its way", name)
		return nil
	}
	if dir == "" {
		m.opened[key] = true
	}
	dl, _ := m.plats[q.Platform].(core.Downloader)
	media, downloads := m.store.MediaDir(), m.set.Downloads
	path, have := m.stored(a), true
	ctx, stop := context.WithTimeout(m.ctx, 30*time.Minute)
	t := &transfer{stop: stop, total: a.SizeBytes}
	if path == "" {
		have = false
		path = m.mediaPath(q)
		if _, err := os.Stat(path); err == nil {
			have = true
		}
		t.part = path + ".part"
	}
	m.transfers[key] = t
	work := func() tea.Msg {
		defer stop()
		if !have {
			if dl == nil {
				return fetchMsg{key: key, err: errors.New("the file is no longer on this computer")}
			}
			err := os.MkdirAll(media, 0o700)
			if err == nil {
				err = dl.Download(ctx, q, a, t.part)
			}
			if err == nil {
				err = os.Rename(t.part, path)
			}
			if err != nil {
				_ = os.Remove(t.part)
				if errors.Is(ctx.Err(), context.Canceled) {
					err = context.Canceled // stopped by the user
				} else {
					log.Printf("download: %s %s: %s", q.Platform.Base(), a.Kind, logText(err))
				}
				return fetchMsg{key: key, err: err}
			}
		}
		if path != a.URL {
			_ = m.store.SetAttachmentPath(q, 0, path)
		}
		return fetchMsg{key: key, res: deliverFile(q, path, name, dir, downloads)}
	}
	if have {
		return work
	}
	return tea.Batch(work, m.watchTransfers())
}

// deliverFile does with a file on this computer what was asked for.
func deliverFile(q core.Message, path, name, dir, downloads string) tea.Msg {
	save := func(dir string) tea.Msg {
		to, err := copyInto(dir, name, path)
		if err != nil {
			return errMsg{name + " could not be saved", err}
		}
		return mediaMsg{path: to, name: name, saved: true}
	}
	if dir != "" {
		return save(dir)
	}
	if isPicture(q.Attachments[0]) {
		if im, err := still(path, q.Out, true); err == nil {
			return mediaMsg{path: path, name: name, img: im, msg: q}
		} else if errors.Is(err, media.ErrTooLarge) {
			return errMsg{name, fmt.Errorf("%w. Save it to open it with another program", err)}
		} else {
			log.Printf("download: %s %s arrived, but cannot be shown here: %s", q.Platform.Base(), q.Attachments[0].Kind, logText(err))
		}
	}
	may := func(n string) bool { return slices.Contains(canOpen, strings.ToLower(filepath.Ext(n))) }
	if !may(path) || !may(name) { // the system goes by the file, the user by the name
		return save(downloads)
	}
	return mediaMsg{path: path, name: name, open: true}
}

func (m *Model) watchTransfers() tea.Cmd {
	if m.watching {
		return nil
	}
	m.watching = true
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg { return transferMsg{} })
}

func (m *Model) onTransfers() tea.Cmd {
	m.watching = false
	for _, t := range m.transfers {
		if st, err := os.Stat(t.part); err == nil {
			t.got = st.Size()
		}
	}
	if m.running() == 0 && !m.delivering {
		return nil
	}
	return m.watchTransfers()
}

func (m *Model) onFetched(r fetchMsg) tea.Cmd {
	t := m.transfers[r.key]
	delete(m.transfers, r.key)
	switch {
	case errors.Is(r.err, context.Canceled):
		m.say(false, "Stopped")
		return nil
	case r.err != nil:
		if t != nil {
			t.failed = "Not here: " + exactly(r.err) + ". " + m.key("open") + " tries again"
			m.transfers[r.key] = t
		}
		m.say(true, "The download failed: %s", exactly(r.err))
		return nil
	}
	m.reels.again()
	return m.update(r.res)
}

func (m *Model) stopTransfer(q core.Message) tea.Cmd {
	if t := m.transfers[mediaKey(q)]; t != nil {
		t.stop()
	}
	return nil
}

var addressRe = regexp.MustCompile(`https?://[^\s"]+`)

// plain says what went wrong without the words of a program library. What our
// own services say is plain already; the log keeps the original.
func plain(err error) string {
	var dns *net.DNSError
	var op *net.OpError
	var slow net.Error
	switch {
	case errors.Is(err, image.ErrFormat):
		return "the file is damaged or of a kind that cannot be shown"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &slow) && slow.Timeout():
		return "it took too long"
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return "the connection broke off"
	case errors.As(err, &dns):
		return "no connection to the internet"
	case errors.As(err, &op):
		return "the other side cannot be reached"
	case errors.Is(err, os.ErrPermission):
		return "this computer does not allow it"
	case errors.Is(err, os.ErrNotExist):
		return "the file is no longer there"
	}
	return err.Error()
}

// exactly adds to plain words what the program that failed said, for whoever
// has to find out why.
func exactly(err error) string {
	s, root := plain(err), err
	for e := errors.Unwrap(root); e != nil; e = errors.Unwrap(e) {
		root = e
	}
	if cause := logText(root); cause != "" && !strings.Contains(s, cause) {
		s += " (" + cut(cause, 90) + ")"
	}
	return s
}

// logText is an error with everything behind it, but without what does not
// belong in a log: addresses that open a file, and the user's folder.
func logText(err error) string {
	s := err.Error()
	for e := errors.Unwrap(err); e != nil; e = errors.Unwrap(e) {
		if t := e.Error(); !strings.Contains(s, t) {
			s += ": " + t
		}
	}
	s = addressRe.ReplaceAllStringFunc(s, func(a string) string {
		if u, err := url.Parse(a); err == nil {
			return u.Host
		}
		return "address"
	})
	if home, err := os.UserHomeDir(); err == nil && len(home) > 1 {
		s = strings.ReplaceAll(s, home, "~")
	}
	return s
}
