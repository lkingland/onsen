package layers

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fork is a fork's tree with the base lists, the two features "dev" and
// "apps", and the host "box" switching both on.
func fork(t *testing.T) string {
	root := t.TempDir()
	write(t, filepath.Join(root, "default/onsen/packages"), "neovim\naur:bat-extras\n-omarchy-nvim\n")
	write(t, filepath.Join(root, "default/onsen/services"), "system pcscd.socket\n")
	write(t, filepath.Join(root, "default/onsen/drift-ignore"), ".config/tmux/session-order\n")
	write(t, filepath.Join(root, "onsen/features/dev/about"), "Compilers and the rest.\n")
	write(t, filepath.Join(root, "onsen/features/apps/about"), "Desktop apps.\n")
	write(t, filepath.Join(root, "onsen/hosts/box/host"), "# the test box\nlead\n\nfeature dev\nfeature apps  # after dev\n")
	return root
}

func open(t *testing.T, root string) *Stack {
	t.Helper()
	s, err := Open(root, "box", "x86")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStackOrder(t *testing.T) {
	s := open(t, fork(t))
	want := []string{"base", "platforms/x86", "features/dev", "features/apps", "hosts/box"}
	if got := s.Names(); !reflect.DeepEqual(got, want) {
		t.Fatalf("layers %q, want %q", got, want)
	}
	if !s.Host.Lead || !reflect.DeepEqual(s.Host.Features, []string{"dev", "apps"}) {
		t.Fatalf("host %+v", s.Host)
	}
}

func TestHostFileErrors(t *testing.T) {
	for _, tc := range []struct {
		name, host, want string
	}{
		{"unknown word", "lead\nfeatures dev\n", "onsen/hosts/box/host:2: "},
		{"feature with no directory", "feature dev\nfeature nope\n", "onsen/hosts/box/host:2: "},
		{"feature named twice", "feature dev\n\nfeature dev\n", "onsen/hosts/box/host:3: "},
		{"second lead", "lead\nfeature dev\nlead\n", "onsen/hosts/box/host:3: "},
		{"lead with a word", "lead yes\n", "onsen/hosts/box/host:1: "},
		{"feature with no name", "feature\n", "onsen/hosts/box/host:1: "},
		{"feature name as a path", "feature ../dev\n", "onsen/hosts/box/host:1: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fork(t)
			write(t, filepath.Join(root, "onsen/hosts/box/host"), tc.host)
			_, err := Open(root, "box", "x86")
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
				t.Fatalf("error %v, want one starting %q", err, tc.want)
			}
		})
	}
}

func TestFeatureNeedsAbout(t *testing.T) {
	root := fork(t)
	if err := os.Remove(filepath.Join(root, "onsen/features/dev/about")); err != nil {
		t.Fatal(err)
	}
	_, err := Open(root, "box", "x86")
	if err == nil || !strings.Contains(err.Error(), "onsen/features/dev/about") {
		t.Fatalf("error %v, want it to name the missing about", err)
	}
}

func TestUnknownHostNamesTheMissingDirectory(t *testing.T) {
	_, err := Open(fork(t), "nimbus", "x86")
	if err == nil || !strings.Contains(err.Error(), "onsen/hosts/nimbus") {
		t.Fatalf("error %v, want it to name onsen/hosts/nimbus", err)
	}
	root := fork(t)
	if err := os.MkdirAll(filepath.Join(root, "onsen/hosts/bare"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, "bare", "x86"); err == nil || !strings.Contains(err.Error(), "onsen/hosts/bare/host") {
		t.Fatalf("error %v, want it to name the missing host file", err)
	}
}

func TestNamesThatAreNotPaths(t *testing.T) {
	root := fork(t)
	for _, host := range []string{"", "..", "../box", "a/b", ".box"} {
		if _, err := Open(root, host, "x86"); err == nil {
			t.Errorf("host %q opened", host)
		}
	}
	for _, platform := range []string{"", "..", "x/86"} {
		if _, err := Open(root, "box", platform); err == nil {
			t.Errorf("platform %q opened", platform)
		}
	}
}

func TestListsAddUp(t *testing.T) {
	root := fork(t)
	write(t, filepath.Join(root, "onsen/platforms/x86/services"), "system x86.service\n")
	write(t, filepath.Join(root, "onsen/features/dev/services"), "user dev.service\n")
	write(t, filepath.Join(root, "onsen/features/dev/services.x86"), "user dev-x86.service\n")
	write(t, filepath.Join(root, "onsen/features/dev/services.aarch64"), "user dev-arm.service\n")
	write(t, filepath.Join(root, "onsen/hosts/box/drift-ignore"), ".config/box/*\n")
	s := open(t, root)
	want := []string{
		filepath.Join(root, "default/onsen/services"),
		filepath.Join(root, "onsen/platforms/x86/services"),
		filepath.Join(root, "onsen/features/dev/services"),
		filepath.Join(root, "onsen/features/dev/services.x86"),
	}
	if got := s.Files("services"); !reflect.DeepEqual(got, want) {
		t.Fatalf("services files\n%q\nwant\n%q", got, want)
	}
	want = []string{filepath.Join(root, "default/onsen/drift-ignore"), filepath.Join(root, "onsen/hosts/box/drift-ignore")}
	if got := s.Files("drift-ignore"); !reflect.DeepEqual(got, want) {
		t.Fatalf("drift-ignore files %q, want %q", got, want)
	}
	// The base file is named even when it is missing: what a missing base
	// list means is its reader's to say.
	if err := os.Remove(filepath.Join(root, "default/onsen/drift-ignore")); err != nil {
		t.Fatal(err)
	}
	if got := s.Files("drift-ignore")[0]; got != filepath.Join(root, "default/onsen/drift-ignore") {
		t.Fatalf("first drift-ignore file %q", got)
	}
}

func TestPackagesLaterLayerWins(t *testing.T) {
	root := fork(t)
	// dev removes what the base declares and declares what the base
	// removes; the host takes back one of dev's.
	write(t, filepath.Join(root, "onsen/features/dev/packages"), "-neovim\nomarchy-nvim # back\nrustup\naur:paru\n")
	write(t, filepath.Join(root, "onsen/features/apps/packages.x86"), "local:spotify-patched\n")
	write(t, filepath.Join(root, "onsen/features/apps/packages.aarch64"), "arm-only\n")
	write(t, filepath.Join(root, "onsen/hosts/box/packages"), "-rustup\n-bat-extras\n")
	got, err := open(t, root).Packages()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-bat-extras", "-neovim", "-rustup", "aur:paru", "local:spotify-patched", "omarchy-nvim"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("packages\n%q\nwant\n%q", got, want)
	}
}

func TestPackagesBaseAlone(t *testing.T) {
	root := fork(t)
	got, err := open(t, root).Packages()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-omarchy-nvim", "aur:bat-extras", "neovim"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("packages %q, want %q", got, want)
	}
	if err := os.Remove(filepath.Join(root, "default/onsen/packages")); err != nil {
		t.Fatal(err)
	}
	if _, err := open(t, root).Packages(); err == nil {
		t.Fatal("a missing base package list read as empty")
	}
}

func TestPackagesSameLayerContradiction(t *testing.T) {
	for _, tc := range []struct{ name, file, other, want string }{
		{"one file", "packages", "rustup\n-aur:none\n-rustup\n", "onsen/features/dev/packages:3: "},
		{"with its platform sibling", "packages.x86", "-rustup\n", "onsen/features/dev/packages.x86:1: "},
		{"across a prefix", "packages", "aur:rustup\n-rustup\n", "onsen/features/dev/packages:2: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fork(t)
			if tc.file == "packages" {
				write(t, filepath.Join(root, "onsen/features/dev/packages"), tc.other)
			} else {
				write(t, filepath.Join(root, "onsen/features/dev/packages"), "rustup\n")
				write(t, filepath.Join(root, "onsen/features/dev", tc.file), tc.other)
			}
			_, err := open(t, root).Packages()
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
				t.Fatalf("error %v, want one starting %q", err, tc.want)
			}
		})
	}
}

func TestPath(t *testing.T) {
	root := fork(t)
	write(t, filepath.Join(root, "config/hypr/monitors.lua"), "base\n")
	write(t, filepath.Join(root, "onsen/features/dev/tree/config/hypr/monitors.lua"), "dev\n")
	write(t, filepath.Join(root, "onsen/hosts/box/tree/config/hypr/monitors.lua"), "box\n")
	write(t, filepath.Join(root, "onsen/features/apps/tree/config/nvim/lua/apps.lua"), "apps\n")
	s := open(t, root)
	for rel, want := range map[string]string{
		"config/hypr/monitors.lua": filepath.Join(root, "onsen/hosts/box/tree/config/hypr/monitors.lua"),
		"config/nvim/lua/apps.lua": filepath.Join(root, "onsen/features/apps/tree/config/nvim/lua/apps.lua"),
		// A directory only a layer has answers too.
		"config/nvim/lua":    filepath.Join(root, "onsen/features/apps/tree/config/nvim/lua"),
		"config/tmux/x.conf": filepath.Join(root, "config/tmux/x.conf"),
	} {
		if got := s.Path(rel); got != want {
			t.Errorf("Path(%s) = %s, want %s", rel, got, want)
		}
	}
}

func TestOverrides(t *testing.T) {
	root := fork(t)
	write(t, filepath.Join(root, "config/hypr/monitors.lua"), "base\n")
	write(t, filepath.Join(root, "onsen/features/dev/tree/config/hypr/monitors.lua"), "dev\n")
	write(t, filepath.Join(root, "onsen/hosts/box/tree/config/hypr/monitors.lua"), "box\n")
	write(t, filepath.Join(root, "onsen/features/apps/tree/config/apps.conf"), "apps only\n")
	write(t, filepath.Join(root, "onsen/features/apps/tree/config/x.conf"), "apps\n")
	write(t, filepath.Join(root, "onsen/hosts/box/tree/config/x.conf"), "box\n")
	got, err := open(t, root).Overrides()
	if err != nil {
		t.Fatal(err)
	}
	want := []Override{
		{Path: "config/hypr/monitors.lua", Layers: []string{"base", "features/dev", "hosts/box"}},
		{Path: "config/x.conf", Layers: []string{"features/apps", "hosts/box"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("overrides\n%+v\nwant\n%+v", got, want)
	}
}

func TestMaterialize(t *testing.T) {
	root := fork(t)
	write(t, filepath.Join(root, "config/hypr/monitors.lua"), "base\n")
	write(t, filepath.Join(root, "config/keep.conf"), "base\n")
	// The base has a link where the host has a file: the link is replaced,
	// never written through.
	write(t, filepath.Join(root, "target.conf"), "the link's target\n")
	if err := os.Symlink("../target.conf", filepath.Join(root, "config/linked.conf")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "onsen/features/dev/tree/config/hypr/monitors.lua"), "dev\n")
	write(t, filepath.Join(root, "onsen/hosts/box/tree/config/hypr/monitors.lua"), "box\n")
	write(t, filepath.Join(root, "onsen/hosts/box/tree/config/linked.conf"), "box\n")
	write(t, filepath.Join(root, "onsen/features/dev/tree/bin/onsen-dev"), "#!/bin/bash\n")
	if err := os.Chmod(filepath.Join(root, "onsen/features/dev/tree/bin/onsen-dev"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "onsen/features/apps/tree/config/hypr"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("monitors.lua", filepath.Join(root, "onsen/features/apps/tree/config/hypr/screens.lua")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "onsen/hosts/box/tree/migrations/1799000000.sh"), "echo box\n")
	write(t, filepath.Join(root, "onsen/README.md"), "kept: only the three layer directories go\n")

	// A umask that would cut the mode: Materialize keeps it anyway.
	defer syscall.Umask(syscall.Umask(0o077))
	s := open(t, root)
	if err := s.Materialize(); err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := read("config/hypr/monitors.lua"); got != "box\n" {
		t.Errorf("monitors.lua %q, want the host's", got)
	}
	if got := read("config/keep.conf"); got != "base\n" {
		t.Errorf("keep.conf %q", got)
	}
	if got := read("migrations/1799000000.sh"); got != "echo box\n" {
		t.Errorf("migration %q", got)
	}
	if got := read("target.conf"); got != "the link's target\n" {
		t.Errorf("the link's target was written through: %q", got)
	}
	if info, err := os.Lstat(filepath.Join(root, "config/linked.conf")); err != nil || !info.Mode().IsRegular() {
		t.Errorf("linked.conf is not the host's regular file: %v %v", info, err)
	}
	if info, err := os.Stat(filepath.Join(root, "bin/onsen-dev")); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("onsen-dev lost its mode: %v %v", info, err)
	}
	if target, err := os.Readlink(filepath.Join(root, "config/hypr/screens.lua")); err != nil || target != "monitors.lua" {
		t.Errorf("screens.lua is not the link: %q %v", target, err)
	}
	for _, dir := range []string{"onsen/platforms", "onsen/features", "onsen/hosts"} {
		if _, err := os.Lstat(filepath.Join(root, dir)); !os.IsNotExist(err) {
			t.Errorf("%s is in the result: %v", dir, err)
		}
	}
	if got := read("onsen/README.md"); !strings.HasPrefix(got, "kept") {
		t.Errorf("onsen/README.md %q", got)
	}
}

func TestMaterializeLeavesNoEmptyOnsenDirectory(t *testing.T) {
	root := fork(t)
	if err := open(t, root).Materialize(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, "onsen")); !os.IsNotExist(err) {
		t.Fatalf("onsen/ is still there: %v", err)
	}
}

// A base link is never written through, whatever it points at: one that
// dangles is replaced by the layer's file, and one to a directory where a
// layer has a directory is refused. Nothing lands outside the root.
func TestMaterializeNeverWritesThroughALink(t *testing.T) {
	outside := t.TempDir()
	root := fork(t)
	write(t, filepath.Join(root, "config/keep.conf"), "base\n")
	if err := os.Symlink(filepath.Join(outside, "dangling.conf"), filepath.Join(root, "config/dangling.conf")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "onsen/hosts/box/tree/config/dangling.conf"), "box\n")
	if err := open(t, root).Materialize(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(filepath.Join(root, "config/dangling.conf")); err != nil || !info.Mode().IsRegular() {
		t.Errorf("dangling.conf is not the host's file: %v %v", info, err)
	}

	root = fork(t)
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "onsen/hosts/box/tree/linked/x.conf"), "box\n")
	err := open(t, root).Materialize()
	if err == nil || !strings.Contains(err.Error(), "link") {
		t.Errorf("a directory over a link: %v", err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("written outside the root: %v", entries)
	}
}

func TestMaterializeRefusesACheckout(t *testing.T) {
	root := fork(t)
	write(t, filepath.Join(root, ".jj/repo"), "")
	if err := open(t, root).Materialize(); err == nil {
		t.Fatal("composed a checkout in place")
	}
	if _, err := os.Lstat(filepath.Join(root, "onsen/hosts/box/host")); err != nil {
		t.Errorf("the checkout's layers were touched: %v", err)
	}
}

// The lists (default/onsen/) and Quattro's install lists (install/) are
// read from the base alone, so a layer's copy would ship and never be
// read: Open and Materialize refuse a tree that holds either, naming the
// path. So is onsen/, where the layers themselves live.
func TestATreeMayNotHoldWhatOnlyTheBaseIsReadFor(t *testing.T) {
	for _, tc := range []struct {
		rel, named string
		kind       string // "file", "dir" or "link"
	}{
		{"default/onsen/packages", "default/onsen", "file"},
		{"default/onsen", "default/onsen", "dir"},
		{"default/onsen", "default/onsen", "file"},
		{"install/omarchy-base.packages", "install", "file"},
		{"install", "install", "dir"},
		{"install", "install", "link"},
		{"onsen/hosts/other/host", "onsen", "file"},
	} {
		rel := tc.rel
		t.Run(tc.kind+" "+rel, func(t *testing.T) {
			root := fork(t)
			p := filepath.Join(root, "onsen/features/dev/tree", rel)
			switch tc.kind {
			case "file":
				write(t, p, "x\n")
			case "dir":
				if err := os.MkdirAll(p, 0o755); err != nil {
					t.Fatal(err)
				}
			case "link":
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(t.TempDir(), p); err != nil {
					t.Fatal(err)
				}
			}
			// An earlier layer with a file of its own: a refusal must
			// come before it is placed.
			write(t, filepath.Join(root, "onsen/platforms/x86/tree/bin/early"), "x\n")
			want := filepath.Join("onsen/features/dev/tree", tc.named)
			_, err := Open(root, "box", "x86")
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Open: %v, want an error naming %s", err, want)
			}
			s := &Stack{Root: root, Platform: "x86", Layers: []Layer{
				{Name: "base"},
				{Name: "platforms/x86", Dir: filepath.Join(root, "onsen/platforms/x86")},
				{Name: "features/dev", Dir: filepath.Join(root, "onsen/features/dev")},
			}}
			err = s.Materialize()
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Materialize: %v, want an error naming %s", err, want)
			}
			if _, err := os.Lstat(filepath.Join(root, "onsen/hosts/box/host")); err != nil {
				t.Errorf("a refused Materialize stripped the layers: %v", err)
			}
			if _, err := os.Lstat(filepath.Join(root, "bin/early")); err == nil {
				t.Error("a refused Materialize placed an earlier layer's file first")
			}
		})
	}
}

// Paths that only begin like a refused one are a layer's to carry.
func TestATreeMayHoldNeighboursOfTheBaseOnlyPaths(t *testing.T) {
	root := fork(t)
	for _, rel := range []string{"default/onsen-extra/x", "default/other/x", "installer/x", "config/install/x"} {
		write(t, filepath.Join(root, "onsen/features/dev/tree", rel), "x\n")
	}
	if err := open(t, root).Materialize(); err != nil {
		t.Fatal(err)
	}
}
