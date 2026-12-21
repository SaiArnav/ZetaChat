// Package local implements core.LiveMessenger for offline, Bitchat-style
// ZetaChat-to-ZetaChat messaging on the same Wi-Fi / hotspot network.
// No internet, account, or server: peers find each other by UDP broadcast
// announcements and exchange messages over encrypted (ECDH P-256 +
// AES-256-GCM) TCP connections. Identity is a local keypair + display
// name generated once and persisted in the data directory.
package local

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
)

const (
	chatPrefix   = "local-"
	RoomChatID   = chatPrefix + "room"
	defaultDisc  = 47821
	maxFrame     = 24 << 20 // 24 MiB encrypted frame cap (files included)
	peerExpiry   = 12 * time.Second
	netCheckTick = 2 * time.Second
	announceTick = 3 * time.Second
)

// Options configures an Adapter. Zero values get production defaults;
// tests override ports/targets for loopback.
type Options struct {
	DataDir       string
	DisplayName   string // override; empty = persisted/generated
	Store         *storage.Store
	DiscoveryPort int      // UDP port to listen on (default 47821)
	AnnounceTo    []string // extra UDP targets host:port (tests/loopback)
	TCPPort       int      // 0 = ephemeral
	DisableDisc   bool     // no UDP discovery (tests use AddPeer)
	// Dial overrides TCP dialing (tests use net.Pipe where loopback TCP
	// is unavailable). Nil = net.DialTimeout.
	Dial func(addr string) (net.Conn, error)
	// Interfaces overrides local IPv4 interface enumeration (tests
	// simulate Wi-Fi switches). Nil = real interfaces.
	Interfaces func() []IfaceAddr
}

// IfaceAddr is one local IPv4 address + subnet mask, used for
// subnet-directed broadcast and network-change detection.
type IfaceAddr struct {
	IP   net.IP
	Mask net.IPMask
}

type peer struct {
	ID       string
	Name     string
	Addr     string // host:port of TCP listener
	Pub      []byte // P-256 public key bytes
	LastSeen time.Time
	Manual   bool // AddPeer: exempt from expiry / network-drop
}

type identity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Priv string `json:"priv"` // base64 P-256 private key bytes
}

type Adapter struct {
	opts  Options
	store *storage.Store

	mu       sync.Mutex
	priv     *ecdh.PrivateKey
	id       string
	name     string
	peers    map[string]*peer
	chats    map[string]core.Chat
	messages map[string][]core.Message
	seen     map[string]bool
	ready    chan struct{}
	updates  chan core.Message
	presence chan core.PresenceEvent
	ifaceKey string // snapshot of interface IPs at last check
	ctx      context.Context
	cancel   context.CancelFunc
	tcpLn    net.Listener
	udpConn  *net.UDPConn
	closed   bool
	runErr   error
}

func New(opts Options) *Adapter {
	if opts.DiscoveryPort == 0 {
		opts.DiscoveryPort = defaultDisc
	}
	return &Adapter{
		opts: opts, store: opts.Store,
		peers: map[string]*peer{}, chats: map[string]core.Chat{},
		messages: map[string][]core.Message{}, seen: map[string]bool{},
		ready: make(chan struct{}), updates: make(chan core.Message, 256),
		presence: make(chan core.PresenceEvent, 64),
	}
}

func (a *Adapter) PlatformName() core.Platform { return core.PlatformLocal }
func (a *Adapter) Updates() <-chan core.Message { return a.updates }

// Presence streams peer join/leave events for live UI refresh.
func (a *Adapter) Presence() <-chan core.PresenceEvent { return a.presence }

// Refresh rescans now: re-checks the network (rebinding discovery if
// it changed) and bursts announcements so peers answer immediately.
func (a *Adapter) Refresh() {
	if !a.checkNetwork() {
		a.mu.Lock()
		down := a.udpConn == nil && !a.opts.DisableDisc && a.ctx != nil
		a.mu.Unlock()
		if down {
			a.startDiscovery() // retry a failed bind; bursts itself
			return
		}
	}
	a.announceBurst()
}
func (a *Adapter) Ready() <-chan struct{}       { return a.ready }
func (a *Adapter) AuthErr() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runErr
}
func (a *Adapter) SelfName() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.name != "" {
		return a.name
	}
	return "local"
}

// PeerCount reports currently-discovered nearby peers (card presence).
func (a *Adapter) PeerCount() int {
	a.mu.Lock()
	removed := a.pruneLocked()
	n := len(a.peers)
	a.mu.Unlock()
	a.emitLeaves(removed)
	return n
}

// TCPAddr is the listening address (tests / manual peering).
func (a *Adapter) TCPAddr() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tcpLn == nil {
		return ""
	}
	return a.tcpLn.Addr().String()
}

// Identity returns (id, name, public key bytes) for manual peering.
func (a *Adapter) Identity() (string, string, []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.priv == nil {
		return a.id, a.name, nil
	}
	return a.id, a.name, a.priv.PublicKey().Bytes()
}

// AddPeer registers a peer manually (loopback tests, future QR/manual add).
func (a *Adapter) AddPeer(id, name, addr string, pub []byte) {
	a.mu.Lock()
	_, known := a.peers[id]
	a.peers[id] = &peer{ID: id, Name: name, Addr: addr, Pub: pub, LastSeen: time.Now(), Manual: true}
	c := a.ensureChatLocked(chatPrefix+id, name, false)
	n := len(a.peers)
	a.mu.Unlock()
	if !known {
		a.emitPresence(c, true, n)
	}
}

func (a *Adapter) Login() error {
	select {
	case <-a.ready:
		return a.AuthErr()
	case <-time.After(10 * time.Second):
		return errors.New("local: startup timed out")
	}
}

func (a *Adapter) Logout() error { return a.Close() }

func (a *Adapter) Close() error {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	cancel, ln, udp := a.cancel, a.tcpLn, a.udpConn
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if ln != nil {
		ln.Close()
	}
	if udp != nil {
		udp.Close()
	}
	return nil
}

// Connect loads/creates identity, restores cached history, starts the TCP
// listener and UDP discovery. Ready closes immediately after startup —
// Local is usable with zero peers (room + queued outbox).
func (a *Adapter) Connect(ctx context.Context) {
	a.ctx, a.cancel = context.WithCancel(ctx)
	go a.run()
}

func (a *Adapter) run() {
	if err := a.loadIdentity(); err != nil {
		a.fail(err)
		return
	}
	a.restoreCache()
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", a.opts.TCPPort))
	if err != nil {
		a.fail(fmt.Errorf("local listen: %w", err))
		return
	}
	a.mu.Lock()
	a.tcpLn = ln
	a.ensureChatLocked(RoomChatID, "Local room", true)
	a.mu.Unlock()
	go a.acceptLoop(ln)
	if !a.opts.DisableDisc {
		a.ifaceKey = ifaceSnapshot(a.interfaces())
		a.startDiscovery()
		go a.networkMonitor()
	}
	go a.peerReaper()
	close(a.ready)
}

func (a *Adapter) fail(err error) {
	a.mu.Lock()
	a.runErr = err
	a.mu.Unlock()
	select {
	case <-a.ready:
	default:
		close(a.ready)
	}
}

func (a *Adapter) loadIdentity() error {
	dir := a.opts.DataDir
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(home, ".zetachat")
		a.opts.DataDir = dir
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "local-identity.json")
	var idn identity
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &idn)
	}
	if idn.Priv != "" {
		raw, err := base64.StdEncoding.DecodeString(idn.Priv)
		if err == nil {
			if priv, err := ecdh.P256().NewPrivateKey(raw); err == nil {
				a.priv = priv
			}
		}
	}
	if a.priv == nil {
		priv, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		a.priv = priv
		idn.Priv = base64.StdEncoding.EncodeToString(priv.Bytes())
	}
	sum := sha256.Sum256(a.priv.PublicKey().Bytes())
	a.id = hex.EncodeToString(sum[:8])
	idn.ID = a.id
	name := a.opts.DisplayName
	if name == "" {
		name = idn.Name
	}
	if name == "" {
		if u := os.Getenv("USER"); u != "" {
			name = u
		} else if h, err := os.Hostname(); err == nil && h != "" {
			name = h
		} else {
			name = "ZetaChat user"
		}
	}
	a.name = name
	idn.Name = name
	data, _ := json.MarshalIndent(idn, "", "  ")
	return os.WriteFile(path, data, 0o600)
}

func (a *Adapter) restoreCache() {
	if a.store == nil {
		return
	}
	chats, err := a.store.CachedChats()
	if err != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range chats {
		if c.Platform != core.PlatformLocal {
			continue
		}
		a.chats[c.ID] = c
		if msgs, err := a.store.CachedMessagesFor(core.PlatformLocal, c.ID); err == nil {
			a.messages[c.ID] = msgs
			for _, m := range msgs {
				a.seen[m.ID] = true
			}
		}
	}
}

func (a *Adapter) ensureChatLocked(id, name string, group bool) core.Chat {
	c, ok := a.chats[id]
	if !ok {
		c = core.Chat{ID: id, Platform: core.PlatformLocal, IsGroup: group}
	}
	if name != "" {
		c.Name = name
	}
	a.chats[id] = c
	return c
}

// pruneLocked drops peers silent past peerExpiry, returning them so
// callers can emit leave events after unlocking.
func (a *Adapter) pruneLocked() []*peer {
	now := time.Now()
	var removed []*peer
	for id, p := range a.peers {
		if !p.Manual && now.Sub(p.LastSeen) > peerExpiry {
			delete(a.peers, id)
			removed = append(removed, p)
		}
	}
	return removed
}

func (a *Adapter) emitPresence(c core.Chat, online bool, peerCount int) {
	select {
	case a.presence <- core.PresenceEvent{Platform: core.PlatformLocal, Chat: c, Online: online, PeerCount: peerCount}:
	default: // UI not listening yet; next event/render reconciles
	}
}

func (a *Adapter) emitLeaves(removed []*peer) {
	if len(removed) == 0 {
		return
	}
	a.mu.Lock()
	n := len(a.peers)
	chats := make([]core.Chat, 0, len(removed))
	for _, p := range removed {
		chats = append(chats, a.ensureChatLocked(chatPrefix+p.ID, p.Name, false))
	}
	a.mu.Unlock()
	for _, c := range chats {
		a.emitPresence(c, false, n)
	}
}

// peerReaper expires silent peers promptly and notifies the UI, so a
// friend closing ZetaChat disappears live instead of lingering.
func (a *Adapter) peerReaper() {
	ticker := time.NewTicker(netCheckTick)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.mu.Lock()
			removed := a.pruneLocked()
			a.mu.Unlock()
			a.emitLeaves(removed)
		}
	}
}

// Chats: local room first-class + one DM per discovered/known peer,
// sorted by last activity.
func (a *Adapter) Chats() ([]core.Chat, error) {
	a.mu.Lock()
	removed := a.pruneLocked()
	defer a.emitLeaves(removed)
	defer a.mu.Unlock()
	a.ensureChatLocked(RoomChatID, "Local room", true)
	for _, p := range a.peers {
		a.ensureChatLocked(chatPrefix+p.ID, p.Name, false)
	}
	out := make([]core.Chat, 0, len(a.chats))
	for _, c := range a.chats {
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (a *Adapter) Messages(chatID string) ([]core.Message, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	msgs := a.messages[chatID]
	out := make([]core.Message, len(msgs))
	copy(out, msgs)
	return out, nil
}

func (a *Adapter) Search(query string) ([]core.Message, error) {
	q := strings.ToLower(query)
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []core.Message
	for _, msgs := range a.messages {
		for _, m := range msgs {
			if strings.Contains(strings.ToLower(m.Text), q) {
				out = append(out, m)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Timestamp.After(out[j].Timestamp) })
	return out, nil
}

// --- wire protocol ---

type hello struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Pub  string `json:"pub"` // base64
}

type wireMsg struct {
	Type     string `json:"type"` // "msg" | "ack"
	ID       string `json:"id"`
	Room     bool   `json:"room,omitempty"`
	FromID   string `json:"from_id"`
	FromName string `json:"from_name"`
	Text     string `json:"text,omitempty"`
	TS       int64  `json:"ts"`
	FileName string `json:"file_name,omitempty"`
	Mime     string `json:"mime,omitempty"`
	Data     string `json:"data,omitempty"` // base64 attachment bytes
}

func (a *Adapter) sessionKey(peerPub []byte, peerID string) (cipher.AEAD, error) {
	pub, err := ecdh.P256().NewPublicKey(peerPub)
	if err != nil {
		return nil, err
	}
	secret, err := a.priv.ECDH(pub)
	if err != nil {
		return nil, err
	}
	ids := []string{a.id, peerID}
	sort.Strings(ids)
	h := sha256.Sum256(append(secret, []byte(ids[0]+":"+ids[1])...))
	block, err := aes.NewCipher(h[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func writeFrame(w io.Writer, gcm cipher.AEAD, payload []byte) error {
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	sealed := gcm.Seal(nonce, nonce, payload, nil)
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(sealed)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(sealed)
	return err
}

func readFrame(r io.Reader, gcm cipher.AEAD) ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n > maxFrame {
		return nil, errors.New("local: frame too large")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	if len(buf) < gcm.NonceSize() {
		return nil, errors.New("local: short frame")
	}
	return gcm.Open(nil, buf[:gcm.NonceSize()], buf[gcm.NonceSize():], nil)
}

// handshake exchanges hellos (plaintext identity only) and returns the
// encrypted session. Message content is never sent in plaintext.
func (a *Adapter) handshake(conn net.Conn) (hello, cipher.AEAD, *bufio.Reader, error) {
	a.mu.Lock()
	me := hello{ID: a.id, Name: a.name, Pub: base64.StdEncoding.EncodeToString(a.priv.PublicKey().Bytes())}
	a.mu.Unlock()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	line, _ := json.Marshal(me)
	writeErr := make(chan error, 1)
	go func() {
		_, err := conn.Write(append(line, '\n'))
		writeErr <- err
	}()
	defer func() { <-writeErr }()
	br := bufio.NewReader(conn)
	peerLine, err := br.ReadBytes('\n')
	if err != nil {
		return hello{}, nil, nil, err
	}
	var peer hello
	if err := json.Unmarshal(peerLine, &peer); err != nil {
		return hello{}, nil, nil, err
	}
	pub, err := base64.StdEncoding.DecodeString(peer.Pub)
	if err != nil {
		return hello{}, nil, nil, err
	}
	gcm, err := a.sessionKey(pub, peer.ID)
	if err != nil {
		return hello{}, nil, nil, err
	}
	conn.SetDeadline(time.Time{})
	return peer, gcm, br, nil
}

func (a *Adapter) acceptLoop(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go a.serveConn(conn)
	}
}

func (a *Adapter) serveConn(conn net.Conn) {
	defer conn.Close()
	peerHello, gcm, br, err := a.handshake(conn)
	if err != nil {
		return
	}
	if pub, err := base64.StdEncoding.DecodeString(peerHello.Pub); err == nil {
		if host, _, err := net.SplitHostPort(conn.RemoteAddr().String()); err == nil && host != "" {
			// Their TCP port is unknown from an inbound conn; keep any
			// discovered addr, else record host so presence shows.
			a.mu.Lock()
			existing := a.peers[peerHello.ID]
			addr := host
			if existing != nil && existing.Addr != "" {
				addr = existing.Addr
			}
			known := existing != nil
			a.peers[peerHello.ID] = &peer{ID: peerHello.ID, Name: peerHello.Name, Addr: addr, Pub: pub, LastSeen: time.Now(), Manual: known && existing.Manual}
			c := a.ensureChatLocked(chatPrefix+peerHello.ID, peerHello.Name, false)
			n := len(a.peers)
			a.mu.Unlock()
			if !known {
				a.emitPresence(c, true, n)
			}
		}
	}
	for {
		payload, err := readFrame(br, gcm)
		if err != nil {
			return
		}
		var wm wireMsg
		if json.Unmarshal(payload, &wm) != nil || wm.Type != "msg" {
			continue
		}
		wm.FromID, wm.FromName = peerHello.ID, peerHello.Name
		a.receive(wm)
		ack, _ := json.Marshal(wireMsg{Type: "ack", ID: wm.ID})
		if writeFrame(conn, gcm, ack) != nil {
			return
		}
	}
}

func (a *Adapter) receive(wm wireMsg) {
	chatID := chatPrefix + wm.FromID
	name := wm.FromName
	group := false
	if wm.Room {
		chatID = RoomChatID
		name = "Local room"
		group = true
	}
	msg := core.Message{
		ID: wm.ID, Platform: core.PlatformLocal, ChatID: chatID,
		Text: wm.Text, Timestamp: time.Unix(wm.TS, 0).UTC(),
		Status: core.StatusSent,
		Sender: core.User{ID: wm.FromID, Platform: core.PlatformLocal, DisplayName: wm.FromName},
	}
	if wm.Data != "" {
		if data, err := base64.StdEncoding.DecodeString(wm.Data); err == nil {
			dir := filepath.Join(a.opts.DataDir, "local-files")
			_ = os.MkdirAll(dir, 0o755)
			safe := filepath.Base(wm.FileName)
			if safe == "." || safe == "/" || safe == "" {
				safe = "file"
			}
			path := filepath.Join(dir, wm.ID+"-"+safe)
			if os.WriteFile(path, data, 0o644) == nil {
				msg.Attachments = []core.Attachment{{FileName: safe, MimeType: wm.Mime, URL: path, SizeBytes: int64(len(data))}}
			}
		}
	}
	a.mu.Lock()
	if a.seen[msg.ID] {
		a.mu.Unlock()
		return
	}
	a.seen[msg.ID] = true
	c := a.ensureChatLocked(chatID, name, group)
	c.UpdatedAt = msg.Timestamp
	last := msg
	c.LastMessage = &last
	c.UnreadCount++
	a.chats[chatID] = c
	a.messages[chatID] = append(a.messages[chatID], msg)
	a.mu.Unlock()
	if a.store != nil {
		_ = a.store.SaveChats([]core.Chat{c})
		_ = a.store.SaveMessages([]core.Message{msg})
	}
	select {
	case a.updates <- msg:
	default:
	}
}

// SendMessage / SendMessageWithClientID: DM to one peer, or room =
// deliver to every currently discovered peer. Offline peer => retryable
// error so the outbox queues and redelivers on rediscovery.
func (a *Adapter) SendMessage(chatID, text string) error {
	return a.SendMessageWithClientID(chatID, text, "", "")
}

func (a *Adapter) SendMessageWithClientID(chatID, text, clientID, attachmentPath string) error {
	if err := core.GateSend(chatID, text); err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" && attachmentPath == "" {
		return errors.New("local: empty message")
	}
	id := clientID
	if id == "" {
		b := make([]byte, 8)
		rand.Read(b)
		id = "local-" + hex.EncodeToString(b)
	} else if !strings.HasPrefix(id, "local-") {
		id = "local-" + id
	}
	wm := wireMsg{Type: "msg", ID: id, Room: chatID == RoomChatID,
		FromID: a.id, FromName: a.SelfName(), Text: text, TS: time.Now().Unix()}
	var atts []core.Attachment
	if attachmentPath != "" {
		data, err := os.ReadFile(attachmentPath)
		if err != nil {
			return fmt.Errorf("local: read attachment: %w", err)
		}
		if len(data) > 16<<20 {
			return errors.New("local: attachment too large (max 16 MiB)")
		}
		wm.FileName = filepath.Base(attachmentPath)
		wm.Mime = mime.TypeByExtension(filepath.Ext(attachmentPath))
		wm.Data = base64.StdEncoding.EncodeToString(data)
		atts = []core.Attachment{{FileName: wm.FileName, MimeType: wm.Mime, URL: attachmentPath, SizeBytes: int64(len(data))}}
	}

	a.mu.Lock()
	removed := a.pruneLocked()
	defer a.emitLeaves(removed)
	var targets []*peer
	if wm.Room {
		for _, p := range a.peers {
			targets = append(targets, p)
		}
	} else {
		peerID := strings.TrimPrefix(chatID, chatPrefix)
		if p, ok := a.peers[peerID]; ok {
			targets = append(targets, p)
		}
	}
	a.mu.Unlock()

	if len(targets) == 0 {
		if wm.Room {
			return errors.New("local: no peers nearby yet — open ZetaChat on another device on the same Wi-Fi")
		}
		return errors.New("local: peer is offline — message stays queued until they reappear")
	}
	payload, _ := json.Marshal(wm)
	delivered := 0
	var lastErr error
	for _, p := range targets {
		if err := a.deliver(p, payload, id); err != nil {
			lastErr = err
			continue
		}
		delivered++
	}
	if delivered == 0 {
		return fmt.Errorf("local: delivery failed: %w", lastErr)
	}
	// Record our own copy once (dedupe by client ID makes outbox
	// crash-retries safe: peers dedupe, we dedupe).
	msg := core.Message{
		ID: id, Platform: core.PlatformLocal, ChatID: chatID, Text: text,
		Timestamp: time.Unix(wm.TS, 0).UTC(), Out: true, Status: core.StatusSent,
		Attachments: atts,
		Sender:      core.User{ID: a.id, Platform: core.PlatformLocal, DisplayName: a.SelfName()},
	}
	a.mu.Lock()
	if !a.seen[id] {
		a.seen[id] = true
		name := ""
		if !wm.Room && len(targets) > 0 {
			name = targets[0].Name
		}
		c := a.ensureChatLocked(chatID, name, wm.Room)
		c.UpdatedAt = msg.Timestamp
		last := msg
		c.LastMessage = &last
		a.chats[chatID] = c
		a.messages[chatID] = append(a.messages[chatID], msg)
		if a.store != nil {
			_ = a.store.SaveChats([]core.Chat{c})
			_ = a.store.SaveMessages([]core.Message{msg})
		}
	}
	a.mu.Unlock()
	return nil
}

func (a *Adapter) deliver(p *peer, payload []byte, id string) error {
	var conn net.Conn
	var err error
	if a.opts.Dial != nil {
		conn, err = a.opts.Dial(p.Addr)
	} else {
		conn, err = net.DialTimeout("tcp", p.Addr, 5*time.Second)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	_, gcm, br, err := a.handshake(conn)
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	if err := writeFrame(conn, gcm, payload); err != nil {
		return err
	}
	ackPayload, err := readFrame(br, gcm)
	if err != nil {
		return err
	}
	var ack wireMsg
	if json.Unmarshal(ackPayload, &ack) != nil || ack.Type != "ack" || ack.ID != id {
		return errors.New("local: bad ack")
	}
	return nil
}

// --- UDP broadcast discovery ---

type announce struct {
	V    int    `json:"v"`
	ID   string `json:"id"`
	Name string `json:"name"`
	TCP  int    `json:"tcp"`
	Pub  string `json:"pub"`
}

func (a *Adapter) startDiscovery() {
	// Close the old socket first: rebinding the same port while it is
	// still bound fails with "address already in use".
	a.mu.Lock()
	old := a.udpConn
	a.udpConn = nil
	a.mu.Unlock()
	if old != nil {
		old.Close()
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: a.opts.DiscoveryPort})
	if err != nil {
		// Discovery unavailable (port taken / restricted): Local still
		// works for known peers; don't fail the whole platform.
		// Refresh()/network change retries the bind.
		log.Printf("local: discovery listen failed: %v", err)
		return
	}
	a.mu.Lock()
	a.udpConn = conn
	a.mu.Unlock()
	go a.discoveryRead(conn)
	go a.discoveryAnnounce(conn)
	a.announceBurst()
}

func (a *Adapter) discoveryRead(conn *net.UDPConn) {
	buf := make([]byte, 4096)
	for {
		n, src, err := conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		a.handleAnnounce(buf[:n], src.IP.String())
	}
}

func (a *Adapter) discoveryAnnounce(conn *net.UDPConn) {
	ticker := time.NewTicker(announceTick)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.announceNow()
		}
	}
}

// interfaces lists usable local IPv4 addresses (up, non-loopback).
func (a *Adapter) interfaces() []IfaceAddr {
	if a.opts.Interfaces != nil {
		return a.opts.Interfaces()
	}
	var out []IfaceAddr
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, ad := range addrs {
			ipnet, ok := ad.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil || ip4.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, IfaceAddr{IP: ip4, Mask: ipnet.Mask})
		}
	}
	return out
}

func ifaceSnapshot(ifaces []IfaceAddr) string {
	parts := make([]string, 0, len(ifaces))
	for _, ia := range ifaces {
		parts = append(parts, ia.IP.String()+"/"+net.IP(ia.Mask).String())
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

// broadcastTargets: global broadcast PLUS each subnet's directed
// broadcast. On Windows with several interfaces the global broadcast
// often leaves via the wrong adapter; directed broadcasts reach the
// Wi-Fi/hotspot subnet the peer is actually on.
func (a *Adapter) broadcastTargets() []string {
	targets := []string{fmt.Sprintf("255.255.255.255:%d", a.opts.DiscoveryPort)}
	seen := map[string]bool{targets[0]: true}
	for _, ia := range a.interfaces() {
		ip4 := ia.IP.To4()
		if ip4 == nil || len(ia.Mask) != net.IPv4len {
			continue
		}
		bc := make(net.IP, net.IPv4len)
		for i := 0; i < net.IPv4len; i++ {
			bc[i] = ip4[i] | ^ia.Mask[i]
		}
		t := fmt.Sprintf("%s:%d", bc.String(), a.opts.DiscoveryPort)
		if !seen[t] {
			seen[t] = true
			targets = append(targets, t)
		}
	}
	return append(targets, a.opts.AnnounceTo...)
}

// announceNow sends one discovery datagram to every broadcast target.
func (a *Adapter) announceNow() {
	a.mu.Lock()
	conn, ln := a.udpConn, a.tcpLn
	a.mu.Unlock()
	if conn == nil || ln == nil {
		return
	}
	data := a.announceBytes()
	for _, t := range a.broadcastTargets() {
		if addr, err := net.ResolveUDPAddr("udp4", t); err == nil {
			conn.WriteToUDP(data, addr)
		}
	}
}

// announceBurst announces immediately a few times so a peer who just
// joined (or a network that just changed) is found in ~1s, not on the
// next 3s tick.
func (a *Adapter) announceBurst() {
	if a.opts.DisableDisc || a.ctx == nil {
		return
	}
	go func() {
		a.announceNow()
		for _, d := range []time.Duration{300 * time.Millisecond, 700 * time.Millisecond} {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(d):
				a.announceNow()
			}
		}
	}()
}

// networkMonitor watches for Wi-Fi switches (college Wi-Fi -> hotspot):
// the discovery socket and peer table from the old network are useless
// on the new one, so rebind + re-announce the moment IPs change.
func (a *Adapter) networkMonitor() {
	ticker := time.NewTicker(netCheckTick)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.checkNetwork()
		}
	}
}

// checkNetwork detects an interface-IP change and, on change, drops
// old-network peers, rebinds discovery, and bursts announcements.
// Returns true when a change was handled.
func (a *Adapter) checkNetwork() bool {
	if a.opts.DisableDisc {
		return false
	}
	snap := ifaceSnapshot(a.interfaces())
	a.mu.Lock()
	if snap == a.ifaceKey {
		a.mu.Unlock()
		return false
	}
	old := a.ifaceKey
	a.ifaceKey = snap
	var removed []*peer
	for id, p := range a.peers {
		if !p.Manual {
			delete(a.peers, id)
			removed = append(removed, p)
		}
	}
	a.mu.Unlock()
	log.Printf("local: network changed (%q -> %q); rescanning for peers", old, snap)
	a.emitLeaves(removed)
	a.startDiscovery() // rebinds socket + bursts
	return true
}

// handleAnnounce registers a peer from one discovery datagram.
func (a *Adapter) handleAnnounce(data []byte, srcIP string) {
	var ann announce
	if json.Unmarshal(data, &ann) != nil || ann.ID == "" || ann.ID == a.id {
		return
	}
	pub, err := base64.StdEncoding.DecodeString(ann.Pub)
	if err != nil {
		return
	}
	addr := net.JoinHostPort(srcIP, fmt.Sprint(ann.TCP))
	a.mu.Lock()
	existing := a.peers[ann.ID]
	changed := existing == nil || existing.Addr != addr || existing.Name != ann.Name
	manual := existing != nil && existing.Manual
	a.peers[ann.ID] = &peer{ID: ann.ID, Name: ann.Name, Addr: addr, Pub: pub, LastSeen: time.Now(), Manual: manual}
	c := a.ensureChatLocked(chatPrefix+ann.ID, ann.Name, false)
	n := len(a.peers)
	a.mu.Unlock()
	if changed {
		log.Printf("local: peer nearby: %s (%s)", ann.Name, addr)
		a.emitPresence(c, true, n)
	}
}

// announceBytes builds this adapter's discovery datagram.
func (a *Adapter) announceBytes() []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	tcp := 0
	if a.tcpLn != nil {
		tcp = a.tcpLn.Addr().(*net.TCPAddr).Port
	}
	data, _ := json.Marshal(announce{V: 1, ID: a.id, Name: a.name, TCP: tcp,
		Pub: base64.StdEncoding.EncodeToString(a.priv.PublicKey().Bytes())})
	return data
}
