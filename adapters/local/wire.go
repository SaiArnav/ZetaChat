package local

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"sort"

	"github.com/SaiArnav/ZetaChat/core"
)

// wireVersion counts up when two versions cannot talk to each other.
const wireVersion = 3

// frames encrypts what goes over one connection. Each direction has its own
// key, and the number of a frame is part of it: one that is repeated, left
// out, moved or sent back does not open.
type frames struct {
	out, in         cipher.AEAD
	written, opened uint64
}

// newFrames mixes both long-term keys (who) with both one-time keys (this
// connection), so recorded traffic can neither be replayed nor decrypted with
// a long-term key stolen later. Both greetings are part of it, so nobody on
// the way can change a name or a version in them.
func (a *Adapter) newFrames(mine, theirs []byte, pub, peerEph []byte, eph *ecdh.PrivateKey) (*frames, error) {
	secret := []byte{}
	for _, k := range []struct {
		priv *ecdh.PrivateKey
		pub  []byte
	}{{a.priv, pub}, {eph, peerEph}} {
		p, err := ecdh.P256().NewPublicKey(k.pub)
		if err != nil {
			return nil, err
		}
		s, err := k.priv.ECDH(p)
		if err != nil {
			return nil, err
		}
		secret = append(secret, s...)
	}
	m, t := sha256.Sum256(mine), sha256.Sum256(theirs)
	sides := []string{string(m[:]), string(t[:])}
	sort.Strings(sides)
	key := func(from [32]byte) (cipher.AEAD, error) {
		k, err := hkdf.Key(sha256.New, secret, []byte(sides[0]+sides[1]), "zetachat-local-3 from "+string(from[:]), 32)
		if err != nil {
			return nil, err
		}
		block, err := aes.NewCipher(k)
		if err != nil {
			return nil, err
		}
		return cipher.NewGCM(block)
	}
	out, err := key(m)
	if err != nil {
		return nil, err
	}
	in, err := key(t)
	return &frames{out: out, in: in}, err
}

func nonce(g cipher.AEAD, n uint64) []byte {
	b := make([]byte, g.NonceSize())
	binary.BigEndian.PutUint64(b[len(b)-8:], n)
	return b
}

func writeFrame(w io.Writer, f *frames, payload []byte) error {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(payload)+f.out.Overhead()))
	b = f.out.Seal(b, nonce(f.out, f.written), payload, nil)
	f.written++
	_, err := w.Write(b)
	return err
}

func readFrame(r io.Reader, f *frames) ([]byte, error) {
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
	out, err := f.in.Open(nil, nonce(f.in, f.opened), buf, nil)
	f.opened++
	return out, err
}

// device is what connections are counted by. One device can have any number of
// IPv6 addresses within its network.
func device(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	a = a.Unmap().WithZone("")
	if a.Is4() {
		return a.String()
	}
	p, _ := a.Prefix(64)
	return p.String()
}

func versionError(v int) error {
	who := "an older"
	if v > wireVersion {
		who = "a newer"
	}
	return fmt.Errorf("%w: it is %s version. Both need the newest one", core.ErrOtherVersion, who)
}
