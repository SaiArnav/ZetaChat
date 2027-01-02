package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Settled is how long a new version has to run until it counts as good.
const Settled = 20 * time.Second

// State is what ZetaChat remembers about updates, in update.json.
type State struct {
	Looked time.Time `json:"looked,omitzero"` // the last question to GitHub
	Found  string    `json:"found,omitempty"` // and the version it named
	Skip   string    `json:"skip,omitempty"`  // the user does not want this one

	From    string `json:"from,omitempty"` // the last swap
	To      string `json:"to,omitempty"`
	Started bool   `json:"started,omitempty"` // To has been started
	Good    bool   `json:"good,omitempty"`    // and kept running
}

// Store keeps the state, and knows the program.
type Store struct {
	Path string // update.json
	Exe  string // "" = this program
}

func (s Store) Load() (st State) {
	if b, err := os.ReadFile(s.Path); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

var changing sync.Mutex

// Change reads, changes and writes the state.
func (s Store) Change(f func(*State)) error {
	changing.Lock()
	defer changing.Unlock()
	st := s.Load()
	f(&st)
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path)
}

// self is read at the start: after a swap the system may name the old file.
var self, selfErr = func() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}()

// program is the file that runs, not a link to it.
func (s Store) program() (string, error) {
	if s.Exe != "" {
		return s.Exe, nil
	}
	return self, selfErr
}

// Folder is where the program is, if an update can be put there.
func (s Store) Folder() (string, error) {
	p, err := s.program()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(p)
	f, err := os.CreateTemp(dir, ".zetachat-try-*")
	if err != nil {
		return "", fmt.Errorf("ZetaChat may not write into its own folder %s, so download the new version by hand", dir)
	}
	f.Close()
	return dir, os.Remove(f.Name())
}

// Install puts a checked program in the place of the running one, which stays
// beside it with the ending .old.
func (s Store) Install(fresh, from, to string) error {
	exe, err := s.program()
	if err != nil {
		return err
	}
	// First the note: after a power cut it does no harm without the swap.
	if err := s.Change(func(st *State) { st.From, st.To, st.Started, st.Good = from, to, false, false }); err != nil {
		return err
	}
	if err := swap(exe, fresh, exe+".old"); err != nil {
		_ = s.Change(func(st *State) { st.From, st.To = "", "" })
		_ = os.Remove(fresh)
		return err
	}
	return nil
}

// swap moves exe away and fresh into its place, or changes nothing. Windows
// lets a running program be renamed, but not overwritten.
func swap(exe, fresh, away string) error {
	if err := os.Remove(away); err != nil && !errors.Is(err, os.ErrNotExist) {
		// Still running in another window: it keeps its file under another name.
		if err := os.Rename(away, fmt.Sprintf("%s-%d", away, time.Now().UnixNano())); err != nil {
			return fmt.Errorf("the program from before the last update is still in the way: %w", err)
		}
	}
	if err := os.Rename(exe, away); err != nil {
		return fmt.Errorf("the running version could not be moved: %w", err)
	}
	if err := os.Rename(fresh, exe); err != nil {
		if back := os.Rename(away, exe); back != nil {
			return fmt.Errorf("the new version could not be put in place (%w), and the old one is now called %s: rename it back", err, filepath.Base(away))
		}
		return fmt.Errorf("the new version could not be put in place: %w", err)
	}
	return nil
}

// Begin is called at every start with the running version. bad is the version
// that the user can go back to, because this one ended too early the last
// time; updated says that this is the first start after an update.
func (s Store) Begin(running string) (updated bool, back string) {
	st := s.Load()
	exe, err := s.program()
	if err != nil {
		return false, ""
	}
	if st.To != running || st.To == "" {
		if st.To == "" || st.From == running { // nothing open, or went back
			clean(exe)
		}
		return false, ""
	}
	switch _, err := os.Stat(exe + ".old"); {
	case st.Good:
		clean(exe)
	case st.Started && err == nil:
		return false, st.From
	case !st.Started:
		_ = s.Change(func(st *State) { st.Started = true })
		return true, ""
	}
	return false, ""
}

// Keep is called when this version has run for a while, or ended as the user
// wanted.
func (s Store) Keep(running string) {
	if st := s.Load(); st.To == running && !st.Good {
		_ = s.Change(func(st *State) { st.Good = true })
	}
}

// Back puts the version from before the last update in place again.
func (s Store) Back() error {
	exe, err := s.program()
	if err != nil {
		return err
	}
	if err := swap(exe, exe+".old", exe+".bad"); err != nil {
		return err
	}
	return s.Change(func(st *State) { st.Skip, st.To, st.From = st.To, "", "" })
}

// clean removes programs that nobody needs any more. One that still runs in
// another window stays until the next time.
func clean(exe string) {
	for _, end := range []string{".old", ".old-*", ".bad", ".bad-*"} {
		all, _ := filepath.Glob(escape(exe) + end)
		for _, p := range all {
			_ = os.Remove(p)
		}
	}
}

// escape keeps Glob from reading a folder's name as a pattern.
func escape(s string) string {
	var out []rune
	for _, r := range s {
		if r == '[' || r == '*' || r == '?' {
			out = append(out, '[', r, ']')
			continue
		}
		out = append(out, r)
	}
	return string(out)
}
