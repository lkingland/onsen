package identity

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Flat is copies in the layout before there was a directory per host:
// directly under Dir, at their live paths.
type Flat struct {
	Dir string // ~/state/identity
	// Entries is the top-level names the copies are under (etc, home, var),
	// in the order Adopt moves them. Empty means there are none.
	Entries []string
	// Ours is whether the copies are shown to be this machine's.
	Ours bool
}

// Flat looks for copies in the old layout beside the store. They are this
// machine's when they include SSH host public keys and each is the live one,
// byte for byte. Of all that is kept, only those public halves are read.
func (s Store) Flat() (Flat, error) {
	f := Flat{Dir: filepath.Dir(s.Dir)}
	last := map[string]bool{} // entry -> holds the host keys
	for _, r := range s.Roots {
		if _, err := os.Lstat(filepath.Join(f.Dir, r.Path)); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return Flat{}, err
		}
		entry, _, _ := strings.Cut(strings.TrimPrefix(r.Path, "/"), "/")
		last[entry] = last[entry] || r.Match == hostKeys
	}
	for entry := range last {
		f.Entries = append(f.Entries, entry)
	}
	// The host keys go last: they are the proof, so what a move that died
	// left behind still carries it.
	sort.Slice(f.Entries, func(i, j int) bool {
		a, b := f.Entries[i], f.Entries[j]
		if last[a] != last[b] {
			return last[b]
		}
		return a < b
	})
	var err error
	f.Ours, err = s.holdsLiveHostKeys(f.Dir)
	return f, err
}

// holdsLiveHostKeys reports whether the copies under dir include SSH host
// public keys and each equals the live one.
func (s Store) holdsLiveHostKeys(dir string) (bool, error) {
	found := false
	for _, r := range s.Roots {
		if r.Match != hostKeys {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(dir, r.Path))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		for _, e := range entries {
			if ok, _ := filepath.Match(hostKeys+".pub", e.Name()); !ok {
				continue
			}
			kept, err := os.ReadFile(filepath.Join(dir, r.Path, e.Name()))
			if err != nil {
				return false, err
			}
			live, err := os.ReadFile(filepath.Join(r.Path, e.Name()))
			if errors.Is(err, fs.ErrNotExist) {
				return false, nil
			}
			if err != nil {
				return false, err
			}
			if !bytes.Equal(kept, live) {
				return false, nil
			}
			found = true
		}
	}
	return found, nil
}

// Blocked is why Adopt would not move f, or nil: the copies are not shown to
// be this machine's, or a place they would move to is taken.
func (s Store) Blocked(f Flat) error {
	if !f.Ours {
		return fmt.Errorf("the copies directly under %s are not shown to be this machine's", f.Dir)
	}
	for _, entry := range f.Entries {
		from, to := filepath.Join(f.Dir, entry), filepath.Join(s.Dir, entry)
		if from == s.Dir {
			return fmt.Errorf("a host named %s cannot take in the old copies: %s is one of them", entry, from)
		}
		if _, err := os.Lstat(to); err == nil {
			return fmt.Errorf("%s and %s both hold this machine's copies. Nothing was moved. Compare the dates of the files in them, move the out-of-date one somewhere outside %s (never delete it: it may hold the only copy of a key), and run again", from, to, f.Dir)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Adopt moves f's entries into the store, unless it is Blocked. Each is one
// rename, never a copy and a delete: ~/state syncs while it happens. One that
// fails stops it, and the next Flat finds what is left.
func (s Store) Adopt(f Flat) error {
	if err := s.Blocked(f); err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	for _, entry := range f.Entries {
		if err := os.Rename(filepath.Join(f.Dir, entry), filepath.Join(s.Dir, entry)); err != nil {
			return err
		}
	}
	return nil
}
