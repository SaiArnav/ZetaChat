package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
)

var errOutdated = errors.New("WhatsApp says this ZetaChat version is too old. Update ZetaChat, then retry")

// Connect loads the session and, if this device is already linked, goes
// online. When it is not linked it only reports core.ErrNeedsLink: pairing
// codes expire, so none is requested until StartLink.
func (a *Adapter) Connect(ctx context.Context) {
	a.mu.Lock()
	a.parent = ctx
	a.ctx, a.cancel = context.WithCancel(ctx)
	a.mu.Unlock()
	go a.run()
}

func (a *Adapter) run() {
	requestFullHistorySync()
	a.openCache()
	a.loadCached()
	device, err := a.loadDevice()
	if err != nil {
		a.markFailed(err)
		return
	}
	if device.ID == nil {
		a.markFailed(core.ErrNeedsLink)
		return
	}
	refreshWAVersion(a.context())
	client := a.newClient(device)
	a.mu.Lock()
	a.selfJID = device.ID.ToNonAD()
	a.selfName = "+" + a.selfJID.User
	if device.PushName != "" {
		a.selfName = device.PushName
	}
	a.mu.Unlock()
	client.InitialAutoReconnect = true // no internet at launch: keep trying
	if err := client.Connect(); err != nil && !errors.Is(err, whatsmeow.ErrAlreadyConnected) {
		a.markFailed(fmt.Errorf("could not reach WhatsApp: %w", err))
	}
}

func (a *Adapter) loadDevice() (*store.Device, error) {
	a.mu.Lock()
	container, logOut := a.container, a.logOut
	a.mu.Unlock()
	if container == nil {
		if err := storage.PrivateFile(a.storePath); err != nil {
			return nil, fmt.Errorf("WhatsApp session file: %w", err)
		}
		open := func() (err error) {
			container, err = sqlstore.New(a.context(), "sqlite",
				storage.FileURI(a.storePath)+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)",
				newFileLogger(logOut, "store", "ERROR"))
			return err
		}
		err := open()
		if storage.IsDamaged(err) { // it can only be linked again
			if _, err = storage.PutAside(a.storePath); err == nil {
				err = storage.PrivateFile(a.storePath)
			}
			if err == nil {
				err = open()
			}
		}
		if err != nil {
			return nil, fmt.Errorf("WhatsApp session file: %w", err)
		}
		a.mu.Lock()
		closed := a.closed
		if !closed {
			a.container = container
		}
		a.mu.Unlock()
		if closed {
			_ = container.Close()
			return nil, context.Canceled
		}
	}
	device, err := container.GetFirstDevice(a.context())
	if err != nil {
		return nil, fmt.Errorf("WhatsApp session: %w", err)
	}
	return device, nil
}

func (a *Adapter) newClient(device *store.Device) *whatsmeow.Client {
	a.mu.Lock()
	old, logOut := a.client, a.logOut
	a.mu.Unlock()
	if old != nil {
		old.RemoveEventHandlers()
		old.Disconnect()
	}
	client := whatsmeow.NewClient(device, newFileLogger(logOut, "client", "WARN"))
	client.EmitAppStateEventsOnFullSync = true // pins, mutes and archives set on the phone
	client.AddEventHandler(a.onEvent)
	a.mu.Lock()
	a.client = client
	a.names = clientNameStore{dev: client.Store}
	a.mu.Unlock()
	return client
}

// StartLink shows pairing codes until the phone scans one or StopLink is
// called. WhatsApp hands out a handful of codes per connection and then
// hangs up; that is not an error here, a new connection brings new codes.
func (a *Adapter) StartLink(ctx context.Context) {
	a.mu.Lock()
	if a.linkCancel != nil {
		a.linkCancel()
	}
	ctx, cancel := context.WithCancel(ctx)
	a.linkCancel = cancel
	a.ready = make(chan struct{})
	a.runErr = nil
	a.mu.Unlock()
drain:
	for {
		select {
		case <-a.qrCodes:
		default:
			break drain
		}
	}
	go a.pair(ctx)
}

// StopLink ends pairing when nobody is looking at the code any more.
func (a *Adapter) StopLink() {
	a.mu.Lock()
	cancel, client, paired := a.linkCancel, a.client, a.paired
	a.linkCancel = nil
	a.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	if !paired && client != nil && client.Store.ID == nil {
		client.Disconnect()
		a.markFailed(core.ErrNeedsLink)
	}
}

func (a *Adapter) pair(ctx context.Context) {
	refreshWAVersion(ctx)
	fail := func(err error) {
		if ctx.Err() == nil {
			a.markFailed(err)
		}
	}
	for ctx.Err() == nil {
		device, err := a.loadDevice()
		if err != nil {
			fail(err)
			return
		}
		client := a.newClient(device)
		if device.ID != nil { // linked meanwhile, e.g. retry after a drop
			if err := client.Connect(); err != nil {
				fail(fmt.Errorf("could not reach WhatsApp: %w", err))
			}
			return
		}
		codes, err := client.GetQRChannel(ctx)
		if err != nil {
			fail(fmt.Errorf("could not start pairing: %w", err))
			return
		}
		if err := client.Connect(); err != nil {
			fail(fmt.Errorf("could not reach WhatsApp. Check your internet connection (%w)", err))
			return
		}
		expired := false
		for !expired {
			var item whatsmeow.QRChannelItem
			var ok bool
			select {
			case item, ok = <-codes:
			case <-time.After(75 * time.Second): // longer than any code lives
				fail(errors.New("WhatsApp did not answer. Check your internet connection"))
				client.Disconnect()
				return
			case <-ctx.Done():
				return
			}
			switch {
			case !ok || item.Event == whatsmeow.QRChannelTimeout.Event:
				expired = true
			case item.Event == whatsmeow.QRChannelEventCode:
				select {
				case a.qrCodes <- item.Code:
				case <-ctx.Done():
					return
				}
			case item.Event == whatsmeow.QRChannelSuccess.Event:
				select {
				case a.qrCodes <- "":
				default:
				}
				return // Connected arrives on the event handler
			case item.Event == whatsmeow.QRChannelClientOutdated.Event:
				fail(errOutdated)
				return
			case item.Event == whatsmeow.QRChannelScannedWithoutMultidevice.Event:
				fail(errors.New("that phone's WhatsApp is too old to link devices. Update WhatsApp on the phone"))
				return
			case item.Event == whatsmeow.QRChannelEventError:
				fail(fmt.Errorf("WhatsApp rejected the pairing: %w", item.Error))
				return
			case item.Event == whatsmeow.QRChannelEventPasskeyRequest:
				fail(errors.New("this WhatsApp account asks for a passkey to link devices, which a terminal app cannot provide"))
				return
			case item.Event == whatsmeow.QRChannelErrUnexpectedEvent.Event:
				expired = true
			}
		}
		client.Disconnect()
		select { // never hammer the server if it hangs up immediately
		case <-time.After(time.Second):
		case <-ctx.Done():
		}
	}
}

func (a *Adapter) markConnected() {
	a.mu.Lock()
	a.paired, a.runErr = true, nil
	a.linkCancel = nil
	closeOnce(a.ready)
	client := a.client
	a.mu.Unlock()
	if client != nil && client.Store.PushName != "" {
		a.mu.Lock()
		a.selfName = client.Store.PushName
		a.mu.Unlock()
	}
	a.emit(core.Event{Kind: core.EventConn, On: true})
}

func (a *Adapter) markFailed(err error) {
	a.mu.Lock()
	a.runErr = err
	closeOnce(a.ready)
	a.mu.Unlock()
	if !errors.Is(err, core.ErrNeedsLink) {
		a.logf("whatsapp: %v", err)
	}
	a.emit(core.Event{Kind: core.EventConn, Err: err})
}

func closeOnce(c chan struct{}) {
	select {
	case <-c:
	default:
		close(c)
	}
}

func (a *Adapter) emit(ev core.Event) {
	ev.Platform = a.plat
	select {
	case a.events <- ev:
	default: // UI far behind; everything durable is already in the cache
	}
}

// retryAfter is how long to wait when the server itself said no.
var retryAfter = time.Minute

// retryLater tries again by itself, unless something else happened meanwhile.
func (a *Adapter) retryLater(why error) {
	a.mu.Lock()
	ctx, parent := a.ctx, a.parent
	a.mu.Unlock()
	if ctx == nil {
		return
	}
	go func() {
		select {
		case <-ctx.Done():
		case <-time.After(retryAfter):
			if a.AuthErr() == why && ctx.Err() == nil {
				a.Reconnect(parent)
			}
		}
	}()
}

// Reconnect starts over after a failure on a linked session.
func (a *Adapter) Reconnect(ctx context.Context) {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	a.ready = make(chan struct{})
	a.runErr = nil
	a.mu.Unlock()
	a.Connect(ctx)
}
