// Package local implements core.LiveMessenger for offline, Bitchat-style
// ZetaChat-to-ZetaChat messaging on the same Wi-Fi / hotspot network.
// No internet, account, or server: peers find each other by UDP broadcast
// announcements and exchange messages over encrypted (ECDH P-256 +
// AES-256-GCM) TCP connections. Identity is a local keypair + display
// name generated once and persisted in the data directory.
package local

import (
	"bufio"
	"bytes"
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
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
	"github.com/SaiArnav/ZetaChat/storage"
)

const (
	chatPrefix   = "local-"
	RoomChatID   = chatPrefix + "room"
	defaultDisc  = 47821
	maxFrame     = 24 << 20 // 24 MiB encrypted frame cap (files included)
	maxFile      = 1 << 30
	maxInline    = 16 << 20 // what a ZetaChat without parts takes
	maxConns     = 64       // served at the same time
	maxFrom      = 16       // of one address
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
	// FreeSpace overrides how much the disk still takes (tests).
	FreeSpace func(dir string) (uint64, error)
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

	fileMu     sync.Mutex // the files being received
	mu         sync.Mutex
	priv       *ecdh.PrivateKey
	id         string
	name       string
	peers      map[string]*peer
	chats      map[string]core.Chat
	messages   map[string][]core.Message
	seen       map[string]bool   // seenKey
	people     map[string]person // by ID, mu
	mine       map[string]bool   // IDs that are on their way from here
	offers     []offer           // files of strangers, mu
	later      map[string]later  // files for the room that wait for a yes, mu
	faces      map[string]string // person -> version of their photo
	ready      chan struct{}
	updates    chan core.Message
	presence   chan core.PresenceEvent
	ifaceKey   string // snapshot of interface IPs at last check
	ctx        context.Context
	cancel     context.CancelFunc
	tcpLn      net.Listener
	udpConn    *net.UDPConn
	closed     bool
	runErr     error
	events     chan core.Event
	noReceipts atomic.Bool
	serving    int            // connections, mu
	from       map[string]int // the same for each address
	discErr    string         // last problem shown to the user, "" when fine
}

func New(opts Options) *Adapter {
	if opts.DiscoveryPort == 0 {
		opts.DiscoveryPort = defaultDisc
	}
	return &Adapter{
		opts: opts, store: opts.Store,
		peers: map[string]*peer{}, chats: map[string]core.Chat{},
		messages: map[string][]core.Message{}, seen: map[string]bool{}, mine: map[string]bool{}, people: map[string]person{}, faces: map[string]string{},
		ready: make(chan struct{}), updates: make(chan core.Message, 256),
		presence: make(chan core.PresenceEvent, 64), events: make(chan core.Event, 256),
	}
}

func (a *Adapter) PlatformName() core.Platform  { return core.PlatformLocal }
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
func (a *Adapter) Ready() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ready
}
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
	case <-a.Ready():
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
	a.dropOldParts()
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
		a.mu.Lock()
		a.ifaceKey = ifaceSnapshot(a.interfaces())
		a.mu.Unlock()
		a.startDiscovery()
		go a.networkMonitor()
	}
	go a.peerReaper()
	close(a.ready)
	a.report()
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
	a.emit(core.Event{Kind: core.EventConn, Err: err})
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
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, identityFile)
	var idn identity
	was, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("local-identity.json cannot be read: %w", err) // a new one would make this a new person
	}
	if err == nil && len(was) > 0 && json.Unmarshal(was, &idn) != nil {
		idn = identity{}
		if _, err := storage.PutAside(path); err != nil {
			return err
		}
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
	a.id = peerID(a.priv.PublicKey().Bytes())
	a.loadPeople()
	idn.ID = a.id
	name := a.opts.DisplayName
	if name == "" {
		name = idn.Name
	}
	if name == "" {
		name = SuggestName()
	}
	a.name = cleanName(name)
	idn.Name = a.name
	data, _ := json.MarshalIndent(idn, "", "  ")
	if !bytes.Equal(data, was) {
		if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
			return err
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			return err
		}
	}
	return os.Chmod(path, 0o600)
}

const identityFile = "local-identity.json"

// Used says whether Local has run with this data folder.
func Used(dataDir string) bool {
	_, err := os.Stat(filepath.Join(dataDir, identityFile))
	return err == nil
}

// SuggestName is a name that says nothing about the user or the computer.
func SuggestName() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(9000))
	return fmt.Sprint("ZetaChat user ", 1000+n.Int64())
}

// peerID derives the ID from the key, so nobody can claim another's ID.
func peerID(pub []byte) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:8])
}

// cleanName keeps names from the network printable and short.
func cleanName(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40])
	}
	if s == "" {
		return "ZetaChat user"
	}
	return s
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
				id, _, _ := strings.Cut(m.ID, "~")
				a.seen[seenKey(m.Sender.ID, id)] = true
			}
		}
	}
}

// seenKey: an ID counts only together with who sent it, because others can see
// and use it.
func seenKey(from, id string) string { return from + "\x00" + id }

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
		a.passedLocked(p.ID)
	}
	a.mu.Unlock()
	for _, c := range chats {
		a.emitPresence(c, false, n)
	}
}

// peerReaper expires silent peers promptly and notifies the UI, so a
// friend closing ZetaChat disappears live instead of lingering.
func (a *Adapter) peerReaper() {
	ticker, old := time.NewTicker(netCheckTick), time.NewTicker(time.Hour)
	defer ticker.Stop()
	defer old.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-old.C:
			a.dropOldParts()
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
	a.mu.Unlock()
	a.emitLeaves(removed)
	a.mu.Lock()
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
	Eph  string `json:"eph"` // base64 one-time key, new for every connection
	TCP  int    `json:"tcp,omitempty"`
	// Parts says that this side takes files in parts.
	Parts bool `json:"parts,omitempty"`
	// Face is the version of the profile photo, noFace without one.
	Face string `json:"face,omitempty"`
}

type wireMsg struct {
	Type     string `json:"type"` // "msg" | "part" | "event" | "ack"
	ID       string `json:"id"`
	Room     bool   `json:"room,omitempty"`
	FromID   string `json:"from_id"`
	FromName string `json:"from_name"`
	Text     string `json:"text,omitempty"`
	TS       int64  `json:"ts"`
	FileName string `json:"file_name,omitempty"`
	Mime     string `json:"mime,omitempty"`
	Data     string `json:"data,omitempty"` // base64 attachment bytes, or a part of them

	// Files in parts: where this part starts (in an answer: how much is
	// there), the whole size, and the checksum.
	Off   int64  `json:"off,omitempty"`
	Total int64  `json:"total,omitempty"`
	Sum   string `json:"sum,omitempty"`
	Err   string `json:"err,omitempty"`
	Wait  bool   `json:"wait,omitempty"` // in an answer: not now, the user is asked

	ReplyTo  *core.Quote    `json:"reply,omitempty"`
	Mentions []core.Mention `json:"mentions,omitempty"`
	Forward  bool           `json:"forward,omitempty"`

	// Events: Kind is typing, read, edit, delete or react; ID names the
	// message they are about.
	Kind string `json:"kind,omitempty"`
	On   bool   `json:"on,omitempty"`
}

// sessionKey mixes both long-term keys (who) with both one-time keys (this
// connection), so recorded traffic can neither be replayed nor decrypted
// with a long-term key stolen later.
func (a *Adapter) sessionKey(peerPub []byte, peerID string, eph *ecdh.PrivateKey, peerEph []byte) (cipher.AEAD, error) {
	pub, err := ecdh.P256().NewPublicKey(peerPub)
	if err != nil {
		return nil, err
	}
	epub, err := ecdh.P256().NewPublicKey(peerEph)
	if err != nil {
		return nil, err
	}
	who, err := a.priv.ECDH(pub)
	if err != nil {
		return nil, err
	}
	once, err := eph.ECDH(epub)
	if err != nil {
		return nil, err
	}
	sides := []string{a.id + ":" + hex.EncodeToString(eph.PublicKey().Bytes()), peerID + ":" + hex.EncodeToString(peerEph)}
	sort.Strings(sides)
	h := sha256.New()
	h.Write([]byte("zetachat-local-2"))
	h.Write(who)
	h.Write(once)
	h.Write([]byte(strings.Join(sides, "|")))
	block, err := aes.NewCipher(h.Sum(nil))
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
	// The memory grows with what really arrives.
	buf, err := io.ReadAll(io.LimitReader(r, int64(n)))
	if err != nil {
		return nil, err
	}
	if len(buf) < int(n) {
		return nil, io.ErrUnexpectedEOF
	}
	if len(buf) < gcm.NonceSize() {
		return nil, errors.New("local: short frame")
	}
	return gcm.Open(nil, buf[:gcm.NonceSize()], buf[gcm.NonceSize():], nil)
}

// handshake exchanges hellos (plaintext identity only) and returns the
// encrypted session. Message content is never sent in plaintext.
func (a *Adapter) handshake(conn net.Conn) (hello, cipher.AEAD, *bufio.Reader, error) {
	eph, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return hello{}, nil, nil, err
	}
	_, face := a.myFace()
	a.mu.Lock()
	me := hello{Parts: true, Face: face, ID: a.id, Name: a.name, Pub: base64.StdEncoding.EncodeToString(a.priv.PublicKey().Bytes()),
		Eph: base64.StdEncoding.EncodeToString(eph.PublicKey().Bytes())}
	if a.tcpLn != nil {
		me.TCP = a.tcpLn.Addr().(*net.TCPAddr).Port
	}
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
	peerLine, err := br.ReadSlice('\n') // bounded by the buffer: a hello is under 1 KB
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
	if peerID(pub) != peer.ID {
		return hello{}, nil, nil, errors.New("local: peer ID does not match its key")
	}
	if err := a.sameKey(peer.ID, pub); err != nil {
		return hello{}, nil, nil, err
	}
	peerEph, err := base64.StdEncoding.DecodeString(peer.Eph)
	if err != nil {
		return hello{}, nil, nil, err
	}
	peer.Name = cleanName(peer.Name)
	gcm, err := a.sessionKey(pub, peer.ID, eph, peerEph)
	if err != nil {
		return hello{}, nil, nil, err
	}
	conn.SetDeadline(time.Time{})
	return peer, gcm, br, nil
}

// admit counts the connections that are served, all together and for each
// address, so that one device cannot keep the others out.
func (a *Adapter) admit(from string) (done func(), ok bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.serving >= maxConns || a.from[from] >= maxFrom {
		return nil, false
	}
	if a.from == nil {
		a.from = map[string]int{}
	}
	a.serving++
	a.from[from]++
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.serving--
		if a.from[from]--; a.from[from] == 0 {
			delete(a.from, from)
		}
	}, true
}

func (a *Adapter) acceptLoop(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		from, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
		done, ok := a.admit(from)
		if !ok {
			conn.Close()
			continue
		}
		go func() {
			defer done()
			a.serveConn(conn)
		}()
	}
}

func (a *Adapter) serveConn(conn net.Conn) {
	defer conn.Close()
	peerHello, gcm, br, err := a.handshake(conn)
	if err != nil {
		return
	}
	// A peer is registered only once it has proved it holds its key, which
	// the first frame that decrypts does.
	proved := false
	for {
		conn.SetDeadline(time.Now().Add(time.Minute))
		payload, err := readFrame(br, gcm)
		if err != nil {
			return
		}
		if !proved {
			proved = true
			a.inbound(peerHello, conn)
			a.sawFace(peerHello)
		}
		var wm wireMsg
		if json.Unmarshal(payload, &wm) != nil {
			continue
		}
		wm.FromID, wm.FromName = peerHello.ID, peerHello.Name
		answer := wireMsg{Type: "ack", ID: wm.ID}
		switch wm.Type {
		case "msg":
			if err := a.receive(wm); err != nil {
				answer.Err, answer.Wait = err.Error(), errors.Is(err, errWait)
			} else if !wm.Room {
				pub, _ := base64.StdEncoding.DecodeString(peerHello.Pub)
				a.remember(peerHello.ID, pub)
			}
		case "part":
			n, err := a.takePart(wm)
			if answer.Off = n; err != nil {
				answer.Err, answer.Wait = err.Error(), errors.Is(err, errWait)
			}
		case "face":
			b, _ := a.myFace()
			answer.Data = base64.StdEncoding.EncodeToString(b)
		case "event":
			a.receiveEvent(wm)
		default:
			continue
		}
		ack, _ := json.Marshal(answer)
		if writeFrame(conn, gcm, ack) != nil {
			return
		}
	}
}

// inbound learns a peer from its own connection, so replies work even where
// the network drops broadcasts in one direction.
func (a *Adapter) inbound(h hello, conn net.Conn) {
	pub, err := base64.StdEncoding.DecodeString(h.Pub)
	if err != nil {
		return
	}
	host, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err != nil || host == "" || h.TCP == 0 {
		return
	}
	a.learn(h.ID, h.Name, net.JoinHostPort(host, fmt.Sprint(h.TCP)), pub)
}

func (a *Adapter) receive(wm wireMsg) error {
	wm, err := limited(wm)
	if err != nil {
		return err
	}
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
		Status: core.StatusSent, ReplyTo: wm.ReplyTo, Mentions: wm.Mentions, Forwarded: wm.Forward,
		Sender: core.User{ID: wm.FromID, Platform: core.PlatformLocal, DisplayName: wm.FromName},
	}
	for _, m := range wm.Mentions {
		msg.MentionsMe = msg.MentionsMe || m.ID == a.id
	}
	a.mu.Lock()
	dup := a.seen[seenKey(wm.FromID, wm.ID)]
	a.mu.Unlock()
	if dup || len(wm.ID) > 100 || strings.Contains(wm.ID, "~") {
		return nil
	}
	if !wm.Room {
		a.mu.Lock()
		err := a.placeLocked(wm.FromID)
		a.mu.Unlock()
		if err != nil {
			return err
		}
	}
	if wm.Sum != "" || wm.Data != "" {
		size := wm.Total
		if wm.Sum == "" {
			size = int64(base64.StdEncoding.DecodedLen(len(wm.Data)))
			if err := a.room(size); err != nil {
				return err
			}
		}
		if err := a.allow(wm, size); err != nil {
			return err
		}
	}
	if wm.Sum != "" {
		path, err := a.finishFile(wm)
		if err != nil {
			return err
		}
		msg.Attachments = []core.Attachment{attachment(path, safeFile(wm.FileName))}
	} else if wm.Data != "" {
		if data, err := base64.StdEncoding.DecodeString(wm.Data); err == nil {
			dir := a.filesDir()
			_ = os.MkdirAll(dir, 0o700)
			safe := safeFile(wm.FileName)
			path := filepath.Join(dir, peerID([]byte(wm.FromID+"\x00"+wm.ID))+"-"+safe)
			if os.WriteFile(path, data, 0o600) == nil {
				msg.Attachments = []core.Attachment{attachment(path, safe)}
			}
		}
	}
	a.mu.Lock()
	if a.seen[seenKey(wm.FromID, wm.ID)] {
		a.mu.Unlock()
		return nil
	}
	a.seen[seenKey(wm.FromID, wm.ID)] = true
	if a.mine[wm.ID] || slices.ContainsFunc(a.messages[chatID], func(m core.Message) bool { return m.ID == wm.ID }) {
		msg.ID += "~" + wm.FromID // the ID is somebody else's already
	}
	if i := a.offerLocked(wm.FromID, wm.ID); i >= 0 {
		a.offers = slices.Delete(a.offers, i, i+1)
	}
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
	return nil
}

// safeFile is a safe name for a file from the network.
func safeFile(name string) string {
	if s := media.SafeName(name); s != "" {
		return s
	}
	return "file"
}

func attachment(path, name string) core.Attachment {
	at := core.Attachment{FileName: name, URL: path, Kind: core.KindFile}
	if in, err := media.InspectReceived(path); err == nil {
		at.Kind, at.MimeType, at.SizeBytes = in.Kind, in.Mime, in.Size
		at.Width, at.Height, at.Seconds = in.Width, in.Height, int(in.Duration.Seconds()+0.5)
	}
	return at
}

// SendMessage / SendMessageWithClientID: DM to one peer, or room =
// deliver to every currently discovered peer. Offline peer => retryable
// error so the outbox queues and redelivers on rediscovery.
func (a *Adapter) SendMessage(chatID, text string) error {
	return a.SendMessageWithClientID(chatID, text, "", "")
}

func (a *Adapter) SendMessageWithClientID(chatID, text, clientID, attachmentPath string) error {
	_, err := a.Deliver(core.Outgoing{ChatID: chatID, Text: text, ClientID: clientID, Attachment: attachmentPath})
	return err
}

// targets lists who receives something sent to chatID right now.
func (a *Adapter) targets(chatID string) ([]*peer, error) {
	a.mu.Lock()
	removed := a.pruneLocked()
	defer a.emitLeaves(removed)
	defer a.mu.Unlock()
	var out []*peer
	if chatID == RoomChatID {
		for _, p := range a.peers {
			out = append(out, p)
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("%w: nobody is nearby yet", core.ErrOffline)
		}
		return out, nil
	}
	p, ok := a.peers[strings.TrimPrefix(chatID, chatPrefix)]
	if !ok {
		return nil, fmt.Errorf("%w: this person is not nearby", core.ErrOffline)
	}
	return []*peer{p}, nil
}

// Deliver sends to one peer, or for the room to everyone nearby.
func (a *Adapter) Deliver(o core.Outgoing) (core.Message, error) {
	if err := core.GateSend(o.ChatID, o.Text); err != nil {
		return core.Message{}, err
	}
	if strings.TrimSpace(o.Text) == "" && o.Attachment == "" {
		return core.Message{}, errors.New("local: empty message")
	}
	if len(o.Text) > maxText {
		return core.Message{}, errTooLong
	}
	id := o.ClientID
	if id == "" {
		b := make([]byte, 8)
		rand.Read(b)
		id = "local-" + hex.EncodeToString(b)
	} else if !strings.HasPrefix(id, "local-") {
		id = "local-" + id
	}
	wm := wireMsg{Type: "msg", ID: id, Room: o.ChatID == RoomChatID, Mentions: o.Mentions,
		FromID: a.id, FromName: a.SelfName(), Text: o.Text, TS: time.Now().Unix()}
	if o.ReplyTo != "" {
		wm.ReplyTo = &core.Quote{ID: o.ReplyTo}
		if m, ok := a.find(o.ChatID, o.ReplyTo); ok {
			wm.ReplyTo.Sender, wm.ReplyTo.Text = m.Sender.DisplayName, m.Preview()
		}
	}
	var atts []core.Attachment
	var file *outFile
	if o.Attachment != "" {
		st, err := os.Stat(o.Attachment)
		if err != nil {
			return core.Message{}, fmt.Errorf("local: read attachment: %w", err)
		}
		if st.Size() > maxFile {
			return core.Message{}, fmt.Errorf("unsupported: Local mode sends files up to %d GB", maxFile>>30)
		}
		if file, err = openOutFile(o.Attachment); err != nil {
			return core.Message{}, fmt.Errorf("local: read attachment: %w", err)
		}
		wm.FileName = o.FileName()
		atts = []core.Attachment{attachment(o.Attachment, wm.FileName)}
	}
	targets, err := a.targets(o.ChatID)
	if err != nil {
		return core.Message{}, err
	}
	a.mu.Lock()
	a.mine[id] = true // before anybody can answer with it
	a.mu.Unlock()
	delivered := 0
	var lastErr error
	for i, p := range targets {
		tell := func(done int64) {
			if o.Progress != nil {
				o.Progress((int64(i)*file.size+done)/int64(len(targets)), file.size)
			}
		}
		if err := a.deliver(p, wm, file, tell, 15*time.Second); err != nil {
			lastErr = err
			if wm.Room && file != nil && errors.Is(err, core.ErrOffline) {
				a.keepForLater(p, wm, file)
			}
			continue
		}
		delivered++
		if !wm.Room {
			a.remember(p.ID, p.Pub)
		}
	}
	if delivered == 0 {
		return core.Message{}, fmt.Errorf("local: delivery failed: %w", lastErr)
	}
	// Record our own copy once (dedupe by client ID makes outbox
	// crash-retries safe: peers dedupe, we dedupe).
	msg := core.Message{
		ID: id, Platform: core.PlatformLocal, ChatID: o.ChatID, Text: o.Text,
		Timestamp: time.Unix(wm.TS, 0).UTC(), Out: true, Status: core.StatusDelivered,
		Attachments: atts, ReplyTo: wm.ReplyTo, Mentions: o.Mentions,
		Sender: core.User{ID: a.id, Platform: core.PlatformLocal, DisplayName: a.SelfName()},
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if k := seenKey(a.id, id); !a.seen[k] {
		a.seen[k] = true
		name := ""
		if !wm.Room {
			name = targets[0].Name
		}
		c := a.ensureChatLocked(o.ChatID, name, wm.Room)
		c.UpdatedAt = msg.Timestamp
		last := msg
		c.LastMessage = &last
		a.chats[o.ChatID] = c
		a.messages[o.ChatID] = append(a.messages[o.ChatID], msg)
		if a.store != nil {
			_ = a.store.SaveChats([]core.Chat{c})
			_ = a.store.SaveMessages([]core.Message{msg})
		}
	}
	return msg, nil
}

// dial connects to someone and makes sure that it is them.
func (a *Adapter) dial(p *peer) (conn net.Conn, h hello, gcm cipher.AEAD, br *bufio.Reader, err error) {
	if a.opts.Dial != nil {
		conn, err = a.opts.Dial(p.Addr)
	} else {
		conn, err = net.DialTimeout("tcp", p.Addr, 5*time.Second)
	}
	if err != nil {
		return nil, h, nil, nil, fmt.Errorf("%w: %v", core.ErrOffline, err)
	}
	if h, gcm, br, err = a.handshake(conn); err == nil && h.ID != p.ID { // the address now belongs to someone else
		err = errors.New("local: a different device answered")
	}
	if err != nil {
		conn.Close()
		return nil, h, nil, nil, err
	}
	return conn, h, gcm, br, nil
}

func (a *Adapter) deliver(p *peer, wm wireMsg, file *outFile, tell func(done int64), limit time.Duration) error {
	conn, h, gcm, br, err := a.dial(p)
	if err != nil {
		return err
	}
	defer conn.Close()
	switch {
	case file == nil:
	case h.Parts:
		if err := sendParts(conn, br, gcm, wm, file, tell); err != nil {
			return err
		}
		wm.Total, wm.Sum = file.size, file.sum
	case file.size > maxInline:
		return fmt.Errorf("unsupported: the ZetaChat on the other computer is older and takes files up to %d MB", maxInline>>20)
	default:
		data, err := os.ReadFile(file.path)
		if err != nil {
			return err
		}
		wm.Data = base64.StdEncoding.EncodeToString(data)
	}
	_, err = ask(conn, br, gcm, wm, limit)
	return err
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
		a.report()
		return
	}
	a.mu.Lock()
	a.udpConn = conn
	a.mu.Unlock()
	go a.discoveryRead(conn)
	go a.discoveryAnnounce(conn)
	a.report()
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
			a.mu.Lock()
			replaced := a.udpConn != conn
			a.mu.Unlock()
			if replaced {
				return // a rebind started its own ticker
			}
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
			if !a.checkNetwork() {
				a.mu.Lock()
				down := a.udpConn == nil
				a.mu.Unlock()
				if down {
					a.startDiscovery() // the port may be free again
				}
			}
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
	a.ifaceKey = snap
	var removed []*peer
	for id, p := range a.peers {
		if !p.Manual {
			delete(a.peers, id)
			removed = append(removed, p)
		}
	}
	a.mu.Unlock()
	log.Printf("local: network changed; rescanning for peers")
	a.emitLeaves(removed)
	a.startDiscovery() // rebinds socket + bursts
	return true
}

// handleAnnounce registers a peer from one discovery datagram.
func (a *Adapter) handleAnnounce(data []byte, srcIP string) {
	var ann announce
	if json.Unmarshal(data, &ann) != nil || ann.ID == a.id || ann.TCP <= 0 || ann.TCP > 65535 {
		return
	}
	pub, err := base64.StdEncoding.DecodeString(ann.Pub)
	if err != nil || peerID(pub) != ann.ID {
		return
	}
	a.learn(ann.ID, cleanName(ann.Name), net.JoinHostPort(srcIP, fmt.Sprint(ann.TCP)), pub)
}

// learn records where a peer is and tells the UI when that is news.
func (a *Adapter) learn(id, name, addr string, pub []byte) {
	if a.sameKey(id, pub) != nil {
		return
	}
	a.mu.Lock()
	old := a.peers[id]
	if old == nil && a.crowdedLocked(id) {
		a.mu.Unlock()
		return
	}
	p := &peer{ID: id, Name: name, Addr: addr, Pub: pub, LastSeen: time.Now()}
	if old != nil && old.Manual {
		p.Manual, p.Addr = true, old.Addr
	}
	changed := old == nil || old.Addr != p.Addr || old.Name != name
	a.peers[id] = p
	c := a.ensureChatLocked(chatPrefix+id, name, false)
	n := len(a.peers)
	a.mu.Unlock()
	if changed {
		log.Printf("local: peer nearby (%d in total)", n)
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
