package identity

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// flatStore is store for the host "box", with the copies still in the old
// layout. Two more roots, with no live file, give the copies three top-level
// entries, one sorting after the host keys' (the temporary directory's).
func flatStore(t *testing.T) (s Store, machine, flat string) {
	s, machine = store(t)
	flat = s.Dir
	s.Dir = filepath.Join(flat, "box")
	s.Roots = append(s.Roots, Root{Path: "/a-onsen-test/one"}, Root{Path: "/zz-onsen-test/two"})
	write(t, machine+"/etc/ssh/ssh_host_ed25519_key", "key\n", 0o600)
	write(t, machine+"/etc/ssh/ssh_host_ed25519_key.pub", "pub\n", 0o644)
	write(t, machine+"/etc/ssh/ssh_host_rsa_key.pub", "rsa pub\n", 0o644)
	write(t, machine+"/var/lib/tailscale/tailscaled.state", "node\n", 0o600)
	for _, rel := range []string{"/etc/ssh/ssh_host_ed25519_key", "/etc/ssh/ssh_host_ed25519_key.pub", "/etc/ssh/ssh_host_rsa_key.pub", "/var/lib/tailscale/tailscaled.state"} {
		body, err := os.ReadFile(machine + rel)
		if err != nil {
			t.Fatal(err)
		}
		write(t, flat+machine+rel, string(body), 0o600)
	}
	write(t, flat+"/a-onsen-test/one", "one\n", 0o600)
	write(t, flat+"/zz-onsen-test/two", "two\n", 0o640)
	return s, machine, flat
}

func top(path string) string {
	entry, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	return entry
}

// kept is every file under dir by relative path.
func kept(t *testing.T, dir string) map[string]fs.FileInfo {
	t.Helper()
	out := map[string]fs.FileInfo{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		rel, _ := filepath.Rel(dir, p)
		out[rel] = info
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustFlat(t *testing.T, s Store) Flat {
	t.Helper()
	f, err := s.Flat()
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// scanStates is Scan's answer by live path.
func scanStates(t *testing.T, s Store) map[string]string {
	t.Helper()
	files, err := s.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range files {
		out[f.Path] = state(f)
	}
	return out
}

func TestAdoptRenamesThisMachinesCopies(t *testing.T) {
	s, m, flat := flatStore(t)
	before := kept(t, flat)
	old := s
	old.Dir = flat
	statesBefore := scanStates(t, old)

	f := mustFlat(t, s)
	if want := []string{"a-onsen-test", "zz-onsen-test", top(m)}; !f.Ours || !reflect.DeepEqual(f.Entries, want) {
		t.Fatalf("found %+v, want ours with entries %q (the host keys last)", f, want)
	}
	if err := s.Adopt(f); err != nil {
		t.Fatal(err)
	}

	after := kept(t, s.Dir)
	if len(after) != len(before) {
		t.Errorf("%d files moved, want %d", len(after), len(before))
	}
	for rel, was := range before {
		now, ok := after[rel]
		if !ok {
			t.Errorf("%s did not move", rel)
			continue
		}
		// The same inode: a rename, not a copy.
		if !os.SameFile(was, now) || was.Mode() != now.Mode() || was.Size() != now.Size() {
			t.Errorf("%s is not the file it was", rel)
		}
	}
	entries, err := os.ReadDir(flat)
	if err != nil || len(entries) != 1 || entries[0].Name() != "box" {
		t.Errorf("%s holds %v (%v), want box alone", flat, entries, err)
	}
	if got := scanStates(t, s); !reflect.DeepEqual(got, statesBefore) || got[m+"/etc/ssh/ssh_host_ed25519_key"] != "same" {
		t.Errorf("Scan after %v\nbefore %v", got, statesBefore)
	}
	if info, err := os.Stat(s.Dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("%s: %v, %v", s.Dir, info, err)
	}
	if f := mustFlat(t, s); len(f.Entries) != 0 {
		t.Errorf("a second look finds %q", f.Entries)
	}
}

// What is not shown to be this machine's stays where it is.
func TestCopiesNotShownToBeOursStay(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, m, flat string){
		"one host key differs": func(t *testing.T, m, flat string) {
			write(t, flat+m+"/etc/ssh/ssh_host_rsa_key.pub", "another's\n", 0o600)
		},
		"a host key this machine lacks": func(t *testing.T, m, flat string) {
			write(t, flat+m+"/etc/ssh/ssh_host_ecdsa_key.pub", "another's\n", 0o600)
		},
		"no live host keys": func(t *testing.T, m, flat string) {
			if err := os.RemoveAll(m + "/etc/ssh"); err != nil {
				t.Fatal(err)
			}
		},
		"no host keys among the copies": func(t *testing.T, m, flat string) {
			if err := os.RemoveAll(flat + m + "/etc/ssh"); err != nil {
				t.Fatal(err)
			}
		},
		// This machine's own directory says nothing about what lies beside it.
		"no host keys among them, though the host's directory has its own": func(t *testing.T, m, flat string) {
			if err := os.RemoveAll(flat + m + "/etc/ssh"); err != nil {
				t.Fatal(err)
			}
			write(t, flat+"/box"+m+"/etc/ssh/ssh_host_ed25519_key.pub", "pub\n", 0o600)
		},
		"only the private half matches": func(t *testing.T, m, flat string) {
			for _, n := range []string{"ed25519", "rsa"} {
				if err := os.Remove(flat + m + "/etc/ssh/ssh_host_" + n + "_key.pub"); err != nil {
					t.Fatal(err)
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, m, flat := flatStore(t)
			change(t, m, flat)
			before := kept(t, flat)
			f := mustFlat(t, s)
			if f.Ours || len(f.Entries) == 0 {
				t.Fatalf("found %+v, want copies that are not ours", f)
			}
			if err := s.Adopt(f); err == nil {
				t.Error("Adopt took them")
			}
			after := kept(t, flat)
			if len(after) != len(before) {
				t.Errorf("%d files, had %d", len(after), len(before))
			}
			for rel := range before {
				if after[rel] == nil {
					t.Errorf("%s moved", rel)
				}
			}
		})
	}
}

func TestAHalfDoneMoveFinishes(t *testing.T) {
	s, m, flat := flatStore(t)
	before := kept(t, flat)
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(flat+"/a-onsen-test", s.Dir+"/a-onsen-test"); err != nil {
		t.Fatal(err)
	}
	f := mustFlat(t, s)
	if want := []string{"zz-onsen-test", top(m)}; !f.Ours || !reflect.DeepEqual(f.Entries, want) {
		t.Fatalf("found %+v, want ours with %q left", f, want)
	}
	if err := s.Adopt(f); err != nil {
		t.Fatal(err)
	}
	if after := kept(t, s.Dir); len(after) != len(before) {
		t.Errorf("%d files under %s, want %d", len(after), s.Dir, len(before))
	}
}

// Nothing is ever moved over what the host's directory already holds.
func TestAdoptMovesOverNothing(t *testing.T) {
	s, _, flat := flatStore(t)
	write(t, s.Dir+"/zz-onsen-test/two", "newer\n", 0o600)
	err := s.Adopt(mustFlat(t, s))
	if err == nil || !strings.Contains(err.Error(), flat+"/zz-onsen-test") || !strings.Contains(err.Error(), s.Dir+"/zz-onsen-test") {
		t.Fatalf("err %v, want both places named", err)
	}
	// Refused before the first rename, not on reaching the taken place.
	for path, want := range map[string]string{flat + "/a-onsen-test/one": "one\n", flat + "/zz-onsen-test/two": "two\n", s.Dir + "/zz-onsen-test/two": "newer\n"} {
		if body, _ := os.ReadFile(path); string(body) != want {
			t.Errorf("%s is %q, want %q", path, body, want)
		}
	}
}

func TestAHostNamedAsAnOldEntryIsRefused(t *testing.T) {
	s, _, flat := flatStore(t)
	s.Dir = flat + "/a-onsen-test"
	if err := s.Adopt(mustFlat(t, s)); err == nil || !strings.Contains(err.Error(), "a host named a-onsen-test") {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(flat + "/a-onsen-test/one"); err != nil {
		t.Error(err)
	}
}

// Another host's directory is not the old layout.
func TestAnotherHostsDirectoryIsNotFlat(t *testing.T) {
	s, m, flat := flatStore(t)
	other := t.TempDir()
	if err := os.Rename(flat, other+"/aurora"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(other, flat); err != nil {
		t.Fatal(err)
	}
	if f := mustFlat(t, s); len(f.Entries) != 0 || f.Ours {
		t.Errorf("found %+v", f)
	}
	for path, got := range scanStates(t, s) {
		if got != "live" {
			t.Errorf("%s: %s, want live only", strings.TrimPrefix(path, m), got)
		}
	}
}

// Syncthing marks a shared folder with .stfolder and may keep a .stignore
// there. Neither is a copy, in the host's directory or beside it.
func TestSyncthingsOwnFilesAreNotCopies(t *testing.T) {
	s, _ := store(t)
	flat := s.Dir
	s.Dir = filepath.Join(flat, "box")
	for _, dir := range []string{flat, s.Dir} {
		write(t, dir+"/.stfolder/syncthing-folder-1.txt", "marker\n", 0o600)
		write(t, dir+"/.stignore", "x\n", 0o600)
	}
	if f := mustFlat(t, s); len(f.Entries) != 0 {
		t.Errorf("found %q", f.Entries)
	}
	if got := scanStates(t, s); len(got) != 0 {
		t.Errorf("scanned %v", got)
	}
}
