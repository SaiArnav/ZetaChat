package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"github.com/SaiArnav/ZetaChat/core"
)

const (
	photoPace = 120 * time.Millisecond // between two questions, so that a long list is no burst
	photoRest = 2 * time.Minute        // after WhatsApp said "too many"
	photoMax  = 10 << 20
)

type photoClient interface {
	GetProfilePictureInfo(ctx context.Context, jid types.JID, params *whatsmeow.GetProfilePictureParams) (*types.ProfilePictureInfo, error)
}

func (a *Adapter) Avatar(ctx context.Context, id, known string, big bool, path string) (string, error) {
	a.mu.Lock()
	client, paired := a.client, a.paired
	a.mu.Unlock()
	if client == nil || !paired || !client.IsConnected() {
		return "", core.ErrOffline
	}
	return a.avatar(ctx, client, id, known, big, path)
}

func (a *Adapter) avatar(ctx context.Context, c photoClient, id, known string, big bool, path string) (string, error) {
	jid, err := parseJID(strings.TrimPrefix(id, chatIDPrefix))
	if err != nil {
		return "", err
	}
	jid = jid.ToNonAD()
	switch jid.Server {
	case types.DefaultUserServer, types.HiddenUserServer, types.GroupServer:
	default: // status, broadcast lists and channels
		return "", nil
	}
	if err := a.photoTurn(ctx); err != nil {
		return "", err
	}
	info, err := c.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{Preview: !big, ExistingID: known})
	switch {
	case errors.Is(err, whatsmeow.ErrProfilePictureUnauthorized), errors.Is(err, whatsmeow.ErrProfilePictureNotSet):
		return "", nil // hidden from me, or there is none
	case errors.Is(err, whatsmeow.ErrIQRateOverLimit):
		a.photoMu.Lock()
		a.photoNext = time.Now().Add(photoRest)
		a.photoMu.Unlock()
		return "", err
	case err != nil:
		return "", err
	case info == nil: // unchanged
		return known, nil
	}
	return info.ID, fetchPhoto(ctx, info.URL, path)
}

// photoTurn waits until the next question may go out.
func (a *Adapter) photoTurn(ctx context.Context) error {
	a.photoMu.Lock()
	wait := time.Until(a.photoNext)
	if wait > photoRest/4 {
		a.photoMu.Unlock()
		return errors.New("WhatsApp asked for fewer questions about profile photos; trying again later")
	}
	a.photoNext = time.Now().Add(max(0, wait) + photoPace)
	a.photoMu.Unlock()
	select {
	case <-time.After(wait):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func fetchPhoto(ctx context.Context, url, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return errors.New("whatsapp: bad photo address")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("whatsapp: the photo could not be fetched") // the full error has the private address
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("whatsapp: photo: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, photoMax+1))
	if err != nil {
		return err
	}
	if len(b) > photoMax {
		return errors.New("whatsapp: the photo is too large")
	}
	return os.WriteFile(path, b, 0o600)
}

// photoChanged reports it for the chat and for the person as a sender.
func (a *Adapter) photoChanged(e *events.Picture) {
	id := e.JID.ToNonAD().String()
	a.emit(core.Event{Kind: core.EventAvatar, ChatID: a.chatID(e.JID, types.EmptyJID)})
	a.emit(core.Event{Kind: core.EventAvatar, ChatID: id})
}
