package local

import (
	"bufio"
	"cmp"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SaiArnav/ZetaChat/core"
)

// Files travel in parts over the connection that carries their message. The
// receiver keeps what it has in a .part file and says how much that is, so a
// transfer that broke goes on from there. The message comes last, with a
// checksum; only then does the file appear.

const partSize = 256 << 10

// outFile is a file to send.
type outFile struct {
	path string
	size int64
	sum  string
}

func openOutFile(path string) (*outFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return nil, err
	}
	return &outFile{path, n, hex.EncodeToString(h.Sum(nil))}, nil
}

// dropped marks a connection that broke: the message waits for the peer.
func dropped(err error) error {
	return fmt.Errorf("%w: the other computer went away: %v", core.ErrOffline, err)
}

// ask sends one frame and waits for its answer.
func ask(conn net.Conn, br *bufio.Reader, gcm cipher.AEAD, wm wireMsg, limit time.Duration) (wireMsg, error) {
	payload, err := json.Marshal(wm)
	if err != nil {
		return wireMsg{}, err
	}
	// Room for slow Wi-Fi: at least 100 KB/s.
	_ = conn.SetDeadline(time.Now().Add(limit + time.Duration(len(payload)/100_000)*time.Second))
	if err := writeFrame(conn, gcm, payload); err != nil {
		return wireMsg{}, dropped(err)
	}
	b, err := readFrame(br, gcm)
	if err != nil {
		return wireMsg{}, dropped(err)
	}
	var ack wireMsg
	if json.Unmarshal(b, &ack) != nil || ack.Type != "ack" || ack.ID != wm.ID {
		return wireMsg{}, errors.New("local: bad ack")
	}
	if ack.Wait {
		return wireMsg{}, waiting(cleanName(ack.Err))
	}
	if ack.Err != "" {
		return wireMsg{}, fmt.Errorf("the other computer could not take it: %s", cleanName(ack.Err))
	}
	return ack, nil
}

func sendParts(conn net.Conn, br *bufio.Reader, gcm cipher.AEAD, wm wireMsg, file *outFile, tell func(done int64)) error {
	f, err := os.Open(file.path)
	if err != nil {
		return err
	}
	defer f.Close()
	ack, err := ask(conn, br, gcm, wireMsg{Type: "part", ID: wm.ID, Total: file.size, FileName: wm.FileName, Room: wm.Room}, 15*time.Second)
	if err != nil {
		return err
	}
	tell(ack.Off)
	buf := make([]byte, partSize)
	for at := ack.Off; at < file.size; {
		n, err := f.ReadAt(buf, at)
		if n == 0 {
			return fmt.Errorf("local: read attachment: %w", err)
		}
		ack, err := ask(conn, br, gcm, wireMsg{Type: "part", ID: wm.ID, Total: file.size, Off: at, Data: base64.StdEncoding.EncodeToString(buf[:n])}, 30*time.Second)
		if err != nil {
			return err
		}
		if ack.Off <= at {
			return errors.New("local: the other computer does not store the file")
		}
		at = ack.Off
		tell(at)
	}
	return nil
}

func (a *Adapter) filesDir() string { return filepath.Join(a.opts.DataDir, "local-files") }

// partPath keeps the files of different people apart, whatever IDs they use.
func (a *Adapter) partPath(from, id string) string {
	return filepath.Join(a.filesDir(), partOwner(from)+peerID([]byte(from+"\x00"+id))+".part")
}

// partOwner starts the name of all unfinished files of one person.
func partOwner(from string) string { return peerID([]byte(from)) + "-" }

// takePart stores a part and returns how much of the file is here.
func (a *Adapter) takePart(wm wireMsg) (int64, error) {
	if wm.ID == "" || len(wm.ID) > 100 || wm.Total < 0 || wm.Total > maxFile {
		return 0, errors.New("the file is too big")
	}
	a.mu.Lock()
	dup := a.seen[seenKey(wm.FromID, wm.ID)]
	a.mu.Unlock()
	if dup {
		return wm.Total, nil // it arrived, only the answer was lost
	}
	if err := a.allow(wm, wm.Total); err != nil {
		return 0, err
	}
	a.fileMu.Lock()
	defer a.fileMu.Unlock()
	path := a.partPath(wm.FromID, wm.ID)
	have := int64(0)
	if st, err := os.Stat(path); err == nil {
		have = st.Size()
	}
	if have > wm.Total {
		_ = os.Remove(path)
		have = 0
	}
	if wm.Data == "" {
		return have, nil
	}
	data, err := base64.StdEncoding.DecodeString(wm.Data)
	if err != nil || wm.Off != have || have+int64(len(data)) > wm.Total {
		return have, errors.New("a part does not fit")
	}
	if err := a.room(wm.Total - have); err != nil {
		return have, err
	}
	if have == 0 {
		a.dropExtraParts(wm.FromID)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return have, errors.New("it cannot be stored")
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Truncate(path, have) // disk full
		return have, errors.New("it cannot be stored")
	}
	return have + int64(len(data)), nil
}

// finishFile turns the parts into a file, or forgets them if they are damaged.
func (a *Adapter) finishFile(wm wireMsg) (string, error) {
	a.fileMu.Lock()
	defer a.fileMu.Unlock()
	path := a.partPath(wm.FromID, wm.ID)
	if wm.Total == 0 {
		_ = os.MkdirAll(a.filesDir(), 0o700)
		_ = os.WriteFile(path, nil, 0o600)
	}
	got, err := openOutFile(path)
	if err != nil || got.size != wm.Total || got.sum != wm.Sum {
		_ = os.Remove(path)
		return "", errors.New("the file was damaged on the way, it has to be sent again")
	}
	to := filepath.Join(a.filesDir(), peerID([]byte(wm.FromID+"\x00"+wm.ID))+"-"+safeFile(wm.FileName))
	if err := os.Rename(path, to); err != nil {
		return "", errors.New("it cannot be stored")
	}
	return to, nil
}

// dropOldParts forgets transfers that nobody finished.
func (a *Adapter) dropOldParts() {
	friends := map[string]bool{}
	a.mu.Lock()
	for id := range a.chats {
		if id = strings.TrimPrefix(id, chatPrefix); a.wroteLocked(id) {
			friends[partOwner(id)] = true
		}
	}
	a.mu.Unlock()
	parts, _ := filepath.Glob(filepath.Join(a.filesDir(), "*.part"))
	for _, p := range parts {
		life := 24 * time.Hour
		if owner := strings.LastIndexByte(filepath.Base(p), '-') + 1; friends[filepath.Base(p)[:owner]] {
			life *= 7
		}
		if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > life {
			_ = os.Remove(p)
		}
	}
}

// dropExtraParts makes room for one more unfinished file of a person.
func (a *Adapter) dropExtraParts(from string) {
	parts, _ := filepath.Glob(filepath.Join(a.filesDir(), partOwner(from)+"*.part"))
	age := func(p string) int64 {
		if st, err := os.Stat(p); err == nil {
			return st.ModTime().UnixNano()
		}
		return 0
	}
	slices.SortFunc(parts, func(x, y string) int { return cmp.Compare(age(x), age(y)) })
	for len(parts) >= maxParts {
		_ = os.Remove(parts[0])
		parts = parts[1:]
	}
}
