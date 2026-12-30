package tui

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

// viewer shows a picture over the whole window.
type viewer struct {
	title, path string
	img         image.Image
	scaled      *image.RGBA
}

type mediaMsg struct {
	path  string
	name  string
	saved bool
	img   image.Image
	open  bool // give it to the system
}

// canOpen are the kinds of file that cannot run anything. A stranger can send
// any file, so everything else is only saved.
var canOpen = strings.Fields(".jpg .jpeg .png .gif .webp .bmp .heic .mp4 .mov .mkv .webm .3gp .m4v .ogg .oga .opus .mp3 .m4a .aac .wav .flac .pdf .txt")

// mediaName is a safe file name for something that someone sent.
func mediaName(a core.Attachment) string {
	s := strings.ReplaceAll(a.FileName, `\`, "/")
	s = s[strings.LastIndexByte(s, '/')+1:]
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || strings.ContainsRune(`<>:"|?*`, r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return -1 // also the marks that turn text around and hide an ending
		}
		return r
	}, s)
	s = strings.TrimRight(strings.TrimLeft(strings.ToValidUTF8(s, ""), ". "), ". ")
	for len(s) > 120 {
		ext := filepath.Ext(s)
		if len(ext) > 12 {
			ext = ""
		}
		r := []rune(strings.TrimSuffix(s, ext))
		s = string(r[:len(r)/2]) + ext
	}
	stem := strings.ToUpper(strings.TrimSuffix(s, filepath.Ext(s)))
	if slices.Contains(strings.Fields("CON PRN AUX NUL COM1 COM2 COM3 COM4 LPT1 LPT2 LPT3"), stem) {
		s = "_" + s
	}
	if s == "" {
		s = strings.ReplaceAll(strings.ToLower(mediaTitle(a)), " ", "-")
	}
	if filepath.Ext(s) == "" {
		def := map[core.AttachmentKind]string{core.KindPhoto: ".jpg", core.KindVideo: ".mp4", core.KindVoice: ".ogg", core.KindAudio: ".mp3", core.KindSticker: ".webp"}[a.Kind]
		if def == "" {
			if ext, _ := mime.ExtensionsByType(a.MimeType); len(ext) > 0 {
				def = ext[0]
			}
		}
		s += def
	}
	return s
}

// fetchMedia downloads an attachment once, then shows, opens or saves it.
func (m *Model) fetchMedia(q core.Message, save bool) tea.Cmd {
	a := q.Attachments[0]
	name := mediaName(a)
	dl, _ := m.plats[q.Platform].(core.Downloader)
	downloads, dir := m.set.Downloads, m.store.MediaDir()
	m.say(false, "Getting %s…", name)
	return func() tea.Msg {
		path := a.URL
		if st, err := os.Stat(path); path == "" || err != nil || !st.Mode().IsRegular() {
			if dl == nil {
				return errMsg{name, errors.New("this service cannot download files")}
			}
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return errMsg{name, err}
			}
			sum := sha256.Sum256([]byte(string(q.Platform) + "\x00" + q.ChatID + "\x00" + q.ID))
			path = filepath.Join(dir, fmt.Sprintf("%x-%s", sum[:6], name))
			if _, err := os.Stat(path); err != nil {
				ctx, cancel := context.WithTimeout(m.ctx, 5*time.Minute)
				defer cancel()
				if err := dl.Download(ctx, q, a, path+".part"); err != nil {
					_ = os.Remove(path + ".part")
					return errMsg{name + " could not be downloaded", err}
				}
				if err := os.Rename(path+".part", path); err != nil {
					return errMsg{name, err}
				}
			}
			_ = m.store.SetAttachmentPath(q, 0, path)
		}
		if save {
			to, err := copyInto(downloads, name, path)
			if err != nil {
				return errMsg{name + " could not be saved", err}
			}
			return mediaMsg{path: to, name: name, saved: true}
		}
		if a.Kind == core.KindPhoto || a.Kind == core.KindSticker {
			if im, err := media.Decode(path); err == nil {
				return mediaMsg{path: path, name: name, img: im}
			}
		}
		if !slices.Contains(canOpen, strings.ToLower(filepath.Ext(name))) {
			to, err := copyInto(downloads, name, path)
			if err != nil {
				return errMsg{name + " could not be saved", err}
			}
			return mediaMsg{path: to, name: name, saved: true}
		}
		return mediaMsg{path: path, name: name, open: true}
	}
}

// copyInto never overwrites a file and never leaves dir.
func copyInto(dir, name, from string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	src, err := os.Open(from)
	if err != nil {
		return "", err
	}
	defer src.Close()
	ext := filepath.Ext(name)
	for i := 0; i < 1000; i++ {
		to := filepath.Join(dir, name)
		if i > 0 {
			to = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext))
		}
		dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = io.Copy(dst, src)
		if err = errors.Join(err, dst.Close()); err != nil {
			_ = os.Remove(to)
			return "", err
		}
		return to, nil
	}
	return "", errors.New("too many files with this name")
}

func (m *Model) onMedia(r mediaMsg) tea.Cmd {
	m.reload()
	switch {
	case r.saved:
		m.say(false, "Saved to %s", r.path)
	case r.img != nil:
		m.toast = ""
		m.view = &viewer{title: r.name, path: r.path, img: r.img}
	case r.open:
		m.say(false, "Opening %s", r.name)
		return m.openOutside(r.path)
	}
	return nil
}

// openOutside gives a file to the system's own program for it.
func (m *Model) openOutside(path string) tea.Cmd {
	open := m.opt.Open
	if open == nil {
		open = systemOpen
	}
	return func() tea.Msg {
		if err := open(path); err != nil {
			return errMsg{"No program opened the file. It is " + path, err}
		}
		return nil
	}
}

func systemOpen(path string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	case "darwin":
		c = exec.Command("open", path)
	default:
		c = exec.Command("xdg-open", path)
	}
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

func (m *Model) viewKey(s string) tea.Cmd {
	v := m.view
	switch s {
	case "esc", "q", "enter", "left":
		m.view = nil
	case "o":
		return m.openOutside(v.path)
	case "s":
		dir := m.set.Downloads
		return func() tea.Msg {
			to, err := copyInto(dir, v.title, v.path)
			if err != nil {
				return errMsg{"Not saved", err}
			}
			return mediaMsg{path: to, saved: true}
		}
	}
	return nil
}

func (m *Model) drawViewer(c *Canvas) {
	v, t := m.view, m.theme
	c.fill(c.all(), t.Bg)
	r := Rect{1, 1, c.W - 2, c.H - 2}
	b := v.img.Bounds()
	w, h := r.W, r.W*b.Dy()/max(1, b.Dx())
	if h > 2*r.H {
		w, h = 2*r.H*b.Dx()/max(1, b.Dy()), 2*r.H
	}
	w, h = max(1, w), max(1, h)
	if v.scaled == nil || v.scaled.Bounds().Dx() != w || v.scaled.Bounds().Dy() != h {
		v.scaled = media.Scale(v.img, w, h)
	}
	at := r.center(w, (h+1)/2)
	c.pixels(at.X, at.Y, w, h, func(x, y int) Color {
		p := v.scaled.RGBAAt(x, y)
		return rgb(uint32(p.R)<<16 | uint32(p.G)<<8 | uint32(p.B))
	})
	c.fill(Rect{0, 0, c.W, 1}, t.Bar)
	c.textIn(2, 0, c.W-4, v.title, fg(t.Text).bold())
	c.zone(c.all(), "shut", 0)
}

// openFiles is a file browser: typing narrows, enter opens a folder or
// attaches a file.
func (m *Model) openFiles() tea.Cmd {
	if m.open == nil {
		return nil
	}
	dir := m.lastDir
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	p := &popup{title: "Attach a file", place: "Path or name", empty: "Nothing here has this name"}
	set := func(d string) {
		if !strings.HasSuffix(d, string(filepath.Separator)) {
			d += string(filepath.Separator)
		}
		p.query.set(d)
		p.sel, p.top = 0, 0
	}
	set(dir)
	var readDir string
	var entries []os.DirEntry
	p.list = func(q string) []choice {
		if f := media.CleanPath(q); f != "" {
			return []choice{{label: filepath.Base(f), note: "attach", run: func() tea.Cmd { m.attach(f); return nil }}}
		}
		if rest, ok := strings.CutPrefix(q, "~"); ok {
			home, _ := os.UserHomeDir()
			q = home + rest
		}
		d, part := filepath.Split(q)
		if d != readDir {
			readDir = d
			entries, _ = os.ReadDir(d)
		}
		var out []choice
		if up := filepath.Dir(filepath.Clean(d)); part == "" && up != filepath.Clean(d) {
			out = append(out, choice{label: "..", note: "up", stay: true, run: func() tea.Cmd { set(up); return nil }})
		}
		var files []choice
		for _, e := range entries {
			n := e.Name()
			if strings.HasPrefix(n, ".") && !strings.HasPrefix(part, ".") || !matches(n, part) {
				continue
			}
			full := filepath.Join(d, n)
			st, err := os.Stat(full)
			switch {
			case err != nil:
			case st.IsDir():
				out = append(out, choice{label: n + string(filepath.Separator), note: "folder", stay: true, run: func() tea.Cmd { set(full); return nil }})
			case st.Mode().IsRegular():
				files = append(files, choice{label: n, note: sizeText(st.Size()), run: func() tea.Cmd { m.attach(full); return nil }})
			}
		}
		return append(out, files...)
	}
	m.show(p)
	return nil
}

func (m *Model) attach(path string) {
	if m.open == nil {
		return
	}
	m.dropEdit()
	in, err := media.Inspect(path)
	if err != nil {
		m.say(true, "%s cannot be attached: %v", filepath.Base(path), err)
		return
	}
	m.attached, m.lastDir, m.focus = path, filepath.Dir(path), focusComposer
	m.pet.event(petFile, "got it!", m.now())
	a := core.Attachment{Kind: in.Kind}
	m.say(false, "%s attached, %s. Enter sends it", mediaTitle(a), sizeText(in.Size))
}

// recording is a voice message being spoken.
type recording struct {
	cmd   *exec.Cmd
	in    io.WriteCloser
	done  chan error
	path  string
	since time.Time
	send  bool // the user pressed enter
}

type recEndMsg struct {
	r   *recording
	err error
}

// recorder is the command that records the microphone into path until it
// reads a "q".
func recorder(path string) (*exec.Cmd, error) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, errors.New("recording needs the program ffmpeg, which is not installed")
	}
	src := []string{"-f", "pulse", "-i", "default"}
	switch runtime.GOOS {
	case "darwin":
		src = []string{"-f", "avfoundation", "-i", ":default"}
	case "windows":
		b, _ := exec.Command(bin, "-hide_banner", "-list_devices", "true", "-f", "dshow", "-i", "dummy").CombinedOutput()
		mic := ""
		for _, l := range strings.Split(string(b), "\n") {
			if p := strings.Split(l, `"`); len(p) == 3 && strings.Contains(p[2], "(audio)") && mic == "" {
				mic = p[1]
			}
		}
		if mic == "" {
			return nil, errors.New("no microphone was found")
		}
		src = []string{"-f", "dshow", "-i", "audio=" + mic}
	}
	args := append([]string{"-hide_banner", "-loglevel", "error"}, src...)
	return exec.Command(bin, append(args, "-ac", "1", "-c:a", "libopus", "-b:a", "24k", "-application", "voip", "-y", path)...), nil
}

func (m *Model) startRecording() tea.Cmd {
	if m.open == nil || m.rec != nil {
		return nil
	}
	mk := m.opt.Recorder
	if mk == nil {
		mk = recorder
	}
	if err := os.MkdirAll(m.store.MediaDir(), 0o700); err != nil {
		m.say(true, "%v", err)
		return nil
	}
	r := &recording{path: filepath.Join(m.store.MediaDir(), fmt.Sprintf("voice-%d.ogg", m.now().UnixNano())), since: m.now(), done: make(chan error, 1)}
	cmd, err := mk(r.path)
	if err == nil {
		r.cmd = cmd
		if r.in, err = cmd.StdinPipe(); err == nil {
			err = cmd.Start()
		}
	}
	if err != nil {
		m.say(true, "No recording: %v", err)
		return nil
	}
	m.rec = r
	go func() { r.done <- cmd.Wait() }()
	return tea.Batch(redrawIn(time.Second), func() tea.Msg { return recEndMsg{r, <-r.done} })
}

// recKey: while recording, enter sends and esc throws it away.
func (m *Model) recKey(s string) tea.Cmd {
	r := m.rec
	switch s {
	case "enter":
		r.send = true
		_, _ = io.WriteString(r.in, "q")
		_ = r.in.Close()
		m.say(false, "Finishing the recording…")
		t := time.AfterFunc(5*time.Second, func() { _ = r.cmd.Process.Kill() })
		return func() tea.Msg { t.Stop(); return nil }
	case "esc":
		m.dropRecording()
	}
	return nil
}

func (m *Model) dropRecording() {
	if r := m.rec; r != nil {
		m.rec = nil
		_ = r.cmd.Process.Kill()
		_ = os.Remove(r.path)
	}
}

func (m *Model) onRecorded(e recEndMsg) tea.Cmd {
	if m.rec != e.r {
		_ = os.Remove(e.r.path) // thrown away
		return nil
	}
	m.rec = nil
	if in, err := media.Inspect(e.r.path); err != nil || in.Kind != core.KindVoice {
		_ = os.Remove(e.r.path)
		m.say(true, "Nothing was recorded. Is a microphone connected and allowed?")
		return nil
	}
	if !e.r.send { // it stopped by itself: never send without being told to
		m.attach(e.r.path)
		return nil
	}
	defer os.Remove(e.r.path) // the queue keeps its own copy
	text := m.edit.text
	m.edit.set("")
	m.attached = e.r.path
	cmd := m.send()
	m.edit.set(text)
	return cmd
}
