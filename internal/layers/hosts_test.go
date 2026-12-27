package layers_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lkingland/onsen/internal/layers"
	"github.com/lkingland/onsen/internal/packages"
	"github.com/lkingland/onsen/internal/services"
	"github.com/lkingland/onsen/internal/skel"
)

// repo is the fork's own tree, which this test runs inside.
const repo = "../.."

// standingPlatforms are the platforms every real host is composed for:
// aurora's, and the Mac's that nimbus is.
var standingPlatforms = []string{"x86", "aarch64-apple"}

// Every host the fork carries composes on every standing platform: its
// stack opens (the trees hold nothing only the base is read for), its
// packages merge with no contradiction, its services and drift-ignore
// lists read, and its overrides list builds. It keeps a later edit to any
// layer honest.
func TestEveryRealHostComposes(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(repo, "onsen/hosts"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no hosts under onsen/hosts")
	}
	for _, e := range entries {
		for _, platform := range standingPlatforms {
			t.Run(e.Name()+"/"+platform, func(t *testing.T) {
				s, err := layers.Open(repo, e.Name(), platform)
				if err != nil {
					t.Fatal(err)
				}
				pkgs, err := s.Packages()
				if err != nil {
					t.Fatal(err)
				}
				if len(pkgs) == 0 {
					t.Error("no packages")
				}
				if _, err := services.Read(s.Files("services")...); err != nil {
					t.Error(err)
				}
				if _, err := skel.ReadIgnore(s.Files("drift-ignore")...); err != nil {
					t.Error(err)
				}
				if _, err := s.Overrides(); err != nil {
					t.Error(err)
				}
			})
		}
	}
}

// Nimbus, over the fork's real lists and layers, composes no list line that
// only a layer it does not take carries. Their files are
// TestTheBaseHoldsNoFileOfALayerNimbusLeavesOut's to check. A layer may have
// files alone, as ssh-in does, but together they carry lines, so the check is
// never empty.
func TestNimbusGetsNoListLineOfALayerItLeavesOut(t *testing.T) {
	for _, platform := range standingPlatforms {
		t.Run(platform, func(t *testing.T) {
			s, err := layers.Open(repo, "nimbus", platform)
			if err != nil {
				t.Fatal(err)
			}
			got := composition(t, s)
			// What nimbus's own layers carry is its own, even where a layer
			// it leaves out carries the same, as a host replacing a
			// feature's file does. The base is not: another layer's line
			// left in the base still reaches nimbus.
			own := map[string]bool{}
			for _, l := range s.Layers[1:] {
				for _, item := range carries(t, l.Dir) {
					own[item] = true
				}
			}
			checked := 0
			for _, l := range notTaken(t) {
				for _, item := range carries(t, filepath.Join(repo, "onsen", l)) {
					checked++
					if got[item] && !own[item] {
						t.Errorf("nimbus gets %s from %s", item, l)
					}
				}
			}
			if checked == 0 {
				t.Error("the layers nimbus leaves out carry no list line, so nothing is checked")
			}
		})
	}
}

// A file reaches every machine from the base, so the base holds no file of a
// layer nimbus does not take. A base copy that differs from the layer's is
// the one the layer replaces whole (monitors.lua, chromium-flags.conf) and is
// right; a migration has no such pair, so one in both is always a fault.
func TestTheBaseHoldsNoFileOfALayerNimbusLeavesOut(t *testing.T) {
	checked := 0
	for _, l := range notTaken(t) {
		tree := filepath.Join(repo, "onsen", l, "tree")
		for _, rel := range files(t, tree) {
			checked++
			base := filepath.Join(repo, rel)
			if _, err := os.Lstat(base); errors.Is(err, fs.ErrNotExist) {
				continue
			} else if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(rel, "migrations/") {
				t.Errorf("the base holds %s, a migration of %s", rel, l)
			} else if content(t, base) == content(t, filepath.Join(tree, rel)) {
				t.Errorf("the base holds %s as %s carries it, so every machine gets it", rel, l)
			}
		}
	}
	if checked == 0 {
		t.Error("the layers nimbus leaves out carry no file, so nothing is checked")
	}
}

// Upstream's migration 1798327487 writes what the Quake console starts on any
// machine that has no such file, whatever its layers. So every machine ships
// the file, as the migration writes it: `onsen update` stops on one it does
// not ship.
func TestEveryMachineShipsWhatTheQuakeConsoleStarts(t *testing.T) {
	const file = ".config/omarchy/defaults/qconsole"
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for name, m := range map[string]machine{
		"aurora":               compose(t),
		"nimbus":               composeHost(t, "nimbus", "aarch64-apple", ""),
		"a host with no layer": composeHost(t, "bare", "x86", "# none\n"),
	} {
		ships, err := os.ReadFile(filepath.Join(m.home, file))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if err := os.Remove(filepath.Join(m.home, file)); err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(m.bin, "omarchy-default-qconsole"), read(filepath.Join(repo, "bin/omarchy-default-qconsole")))
		m.run(t, "bash", "-c", read(filepath.Join(repo, "migrations/1798327487.sh")))
		if wrote := read(filepath.Join(m.home, file)); string(ships) != wrote {
			t.Errorf("%s ships %q, and the migration writes %q", name, ships, wrote)
		}
	}
}

// content is what the file or link at path holds: a link's is its target.
func content(t *testing.T, path string) string {
	t.Helper()
	if target, err := os.Readlink(path); err == nil {
		return "link to " + target
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return "file " + string(data)
}

// composition is every list line a stack composes, each as carries names it:
// "package <line>", "service <unit>", "ignore <glob>".
func composition(t *testing.T, s *layers.Stack) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	pkgs, err := s.Packages()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkgs {
		out["package "+p] = true
	}
	svcs, err := services.Read(s.Files("services")...)
	if err != nil {
		t.Fatal(err)
	}
	for _, sv := range svcs {
		out["service "+sv.Unit] = true
	}
	ignore, err := skel.ReadIgnore(s.Files("drift-ignore")...)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range ignore {
		out["ignore "+g] = true
	}
	return out
}

// carries is the list lines the layer directory dir adds, on every platform:
// each list and every platform sibling.
func carries(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	lists, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range lists {
		base := filepath.Base(f)
		list, _, _ := strings.Cut(base, ".")
		switch list {
		case "packages":
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range packages.Names(string(data)) {
				out = append(out, "package "+n)
			}
		case "services":
			svcs, err := services.Read(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, sv := range svcs {
				out = append(out, "service "+sv.Unit)
			}
		case "drift-ignore":
			globs, err := skel.ReadIgnore(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, g := range globs {
				out = append(out, "ignore "+g)
			}
		}
	}
	return out
}

// files is every file and link under tree, as paths relative to it; none if
// there is no tree.
func files(t *testing.T, tree string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(tree, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path == tree {
			return fs.SkipDir
		}
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(tree, path)
		out = append(out, rel)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
