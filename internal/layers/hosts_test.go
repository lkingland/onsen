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

// What a laptop like nimbus would get: a host with apps and inference
// alone, over the fork's real base and layers, composes nothing that only
// the layers it does not switch on, or aurora's host layer, carry. Each of those
// layers carries something, so the check is never empty.
func TestALaptopGetsNoneOfAurorasLayers(t *testing.T) {
	unwanted := []string{"features/hamr", "features/ssh-in", "features/gaming", "hosts/aurora"}
	for _, platform := range standingPlatforms {
		t.Run(platform, func(t *testing.T) {
			root := t.TempDir()
			for _, d := range []string{"default/onsen", "onsen/features", "onsen/platforms"} {
				if err := os.CopyFS(filepath.Join(root, d), os.DirFS(filepath.Join(repo, d))); err != nil {
					t.Fatal(err)
				}
			}
			host := filepath.Join(root, "onsen/hosts/laptop/host")
			if err := os.MkdirAll(filepath.Dir(host), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(host, []byte("feature apps\nfeature inference\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			s, err := layers.Open(root, "laptop", platform)
			if err != nil {
				t.Fatal(err)
			}
			got := composition(t, s)
			// What the laptop's own layers carry is its own, even where an
			// unwanted layer carries the same, as a host replacing a
			// feature's file does. The base is not: an unwanted layer's
			// line left in the base still reaches the laptop.
			own := map[string]bool{}
			for _, l := range s.Layers[1:] {
				for _, item := range carries(t, l.Dir) {
					own[item] = true
				}
			}
			for _, l := range unwanted {
				carried := carries(t, filepath.Join(repo, "onsen", l))
				if len(carried) == 0 {
					t.Errorf("%s carries nothing, so nothing of it is checked", l)
				}
				for _, item := range carried {
					if got[item] && !own[item] {
						t.Errorf("the laptop gets %s from %s", item, l)
					}
				}
			}
		})
	}
}

// composition is everything a stack composes, each item as carries names
// it: "package <line>", "service <unit>", "ignore <glob>", "path <rel>".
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
	paths, err := s.Tree()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		out["path "+p] = true
	}
	return out
}

// carries is what the layer directory dir adds, on every platform: its
// list lines (each list and every platform sibling) and its tree's files,
// migrations among them.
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
	tree := filepath.Join(dir, "tree")
	err = filepath.WalkDir(tree, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path == tree {
			return fs.SkipDir
		}
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(tree, path)
		out = append(out, "path "+rel)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
