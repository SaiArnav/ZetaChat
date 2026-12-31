package local

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
)

const (
	noFace  = "-" // hello.Face of someone without a photo; older versions send nothing
	maxFace = 2 << 20
)

func (a *Adapter) facePath() string { return filepath.Join(a.opts.DataDir, "my-photo.jpg") }

// myFace is my photo and its version, noFace if there is none.
func (a *Adapter) myFace() (data []byte, version string) {
	b, err := os.ReadFile(a.facePath())
	if err != nil {
		return nil, noFace
	}
	sum := sha256.Sum256(b)
	return b, hex.EncodeToString(sum[:8])
}

// SetAvatar makes a picture my photo in the local network; "" takes it away.
func (a *Adapter) SetAvatar(path string) error {
	if path == "" {
		if err := os.Remove(a.facePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	} else {
		b, err := media.Portrait(path, 640)
		if err != nil {
			return err
		}
		if err := os.WriteFile(a.facePath(), b, 0o600); err != nil {
			return err
		}
	}
	a.emit(core.Event{Kind: core.EventAvatar, ChatID: a.id})
	go func() { _ = a.tell(RoomChatID, wireMsg{Kind: "face"}) }() // the greeting has the new version
	return nil
}

// Profile is what people nearby see: a name and a photo.
func (a *Adapter) Profile(context.Context) ([]core.SelfField, error) {
	photo := core.SelfField{ID: "photo", Label: "Photo", Kind: core.SelfPhoto}
	if _, v := a.myFace(); v != noFace {
		photo.Value = v
	}
	return []core.SelfField{{ID: "name", Label: "Name", Value: a.SelfName(), Least: 1, Most: 40, Note: "People nearby see it."}, photo}, nil
}

func (a *Adapter) SetProfile(_ context.Context, id, v string) error {
	switch id {
	case "photo":
		return a.SetAvatar(v)
	case "name":
		if strings.TrimSpace(v) == "" {
			return errors.New("the name cannot be empty")
		}
		v = cleanName(v)
		a.mu.Lock()
		a.name = v
		a.mu.Unlock()
		go func() { _ = a.tell(RoomChatID, wireMsg{Kind: "face"}) }() // the greeting has the new name
		return nil
	}
	return core.ErrUnsupported
}

// sawFace notes the version in someone's greeting.
func (a *Adapter) sawFace(h hello) {
	if h.Face == "" {
		return
	}
	a.mu.Lock()
	old, ok := a.faces[h.ID]
	a.faces[h.ID] = h.Face
	a.mu.Unlock()
	if old != h.Face && (ok || h.Face != noFace) {
		a.emit(core.Event{Kind: core.EventAvatar, ChatID: chatPrefix + h.ID})
		a.emit(core.Event{Kind: core.EventAvatar, ChatID: h.ID})
	}
}

func (a *Adapter) Avatar(_ context.Context, id, known string, _ bool, path string) (string, error) {
	id = strings.TrimPrefix(id, chatPrefix)
	if chatPrefix+id == RoomChatID || id == RoomChatID {
		return "", nil
	}
	if id == a.id {
		b, v := a.myFace()
		if v == noFace {
			return "", nil
		}
		if v == known {
			return v, nil
		}
		return v, os.WriteFile(path, b, 0o600)
	}
	ps, err := a.targets(chatPrefix + id)
	if err != nil {
		return "", err
	}
	if len(ps) == 0 {
		return "", core.ErrOffline
	}
	conn, h, gcm, br, err := a.dial(ps[0])
	if err != nil {
		return "", err
	}
	defer conn.Close()
	switch h.Face {
	case "", noFace:
		return "", nil
	case known:
		return known, nil
	}
	ans, err := ask(conn, br, gcm, wireMsg{Type: "face", ID: "face"}, 15*time.Second)
	if err != nil {
		return "", err
	}
	b, err := base64.StdEncoding.DecodeString(ans.Data)
	if err != nil || len(b) == 0 || len(b) > maxFace {
		return "", errors.New("local: the photo did not arrive whole")
	}
	return h.Face, os.WriteFile(path, b, 0o600)
}
