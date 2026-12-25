package update

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lkingland/onsen/internal/run"
)

// composeRig is a fork's checkout and one commit of it, whose tree is a
// directory of its own: what git archive writes for that commit.
type composeRig struct {
	t      *testing.T
	u      *Updater
	f      *run.Fake
	commit string // the commit's tree
	out    bytes.Buffer
}

// forkTree writes a fork's tree at root: the base lists, a feature dev,
// and the host box with dev switched on and a layer of its own.
func forkTree(t *testing.T, root, extra string) {
	write(t, filepath.Join(root, "default/onsen/packages"), "neovim  # the editor\naur:bat-extras\n-omarchy-nvim\n")
	write(t, filepath.Join(root, "default/onsen/services"), "system pcscd.socket\nuser  syncthing.service\n")
	write(t, filepath.Join(root, "default/onsen/drift-ignore"), "# apps rewrite these\n.config/tmux/session-order\n")
	write(t, filepath.Join(root, "config/hypr/monitors.lua"), "base\n")
	write(t, filepath.Join(root, "onsen/features/dev/about"), "Compilers.\n")
	write(t, filepath.Join(root, "onsen/features/dev/packages"), "rustup\n-neovim\n")
	write(t, filepath.Join(root, "onsen/features/dev/packages.aarch64"), "arm-rustup\n")
	write(t, filepath.Join(root, "onsen/hosts/box/host"), "lead\nfeature dev\n")
	write(t, filepath.Join(root, "onsen/hosts/box/services"), "user box.service\n")
	write(t, filepath.Join(root, "onsen/hosts/box/drift-ignore"), ".config/box/*\n")
	write(t, filepath.Join(root, "onsen/hosts/box/tree/config/hypr/monitors.lua"), "box\n")
	write(t, filepath.Join(root, "onsen/hosts/box/packages"), extra)
}

func newComposeRig(t *testing.T) *composeRig {
	root := t.TempDir()
	r := &composeRig{t: t, commit: filepath.Join(root, "commit")}
	cfg := Defaults(filepath.Join(root, "home"), "drekar")
	cfg.Fork = filepath.Join(root, "fork")
	cfg.HostnameFile = filepath.Join(root, "etc/hostname")
	write(t, cfg.HostnameFile, "box\n")
	// The working copy has a package the commit does not.
	forkTree(t, cfg.Fork, "copied\n")
	forkTree(t, r.commit, "committed\n")
	r.f = &run.Fake{Handle: r.handle}
	r.u = &Updater{Config: cfg, Run: r.f, Out: &r.out, Err: &r.out}
	return r
}

func (r *composeRig) handle(c run.Cmd) (string, error) {
	line := c.String()
	switch {
	case line == "omarchy-hw-platform":
		return "x86\n", nil
	case strings.HasPrefix(line, "jj -R "+r.u.Fork+" --ignore-working-copy log -r exactly(") && strings.Contains(line, "commit_id"):
		rev := strings.TrimSuffix(strings.TrimPrefix(c.Args[5], "exactly("), ", 1)")
		if rev == "nope" {
			return "", errors.New("Error: Revision `nope` doesn't exist")
		}
		return "c0ffee" + rev + "\n", nil
	case c.Name == "git" && len(c.Args) > 4 && c.Args[2] == "archive":
		if c.Args[5] != "c0ffeeT" && c.Args[5] != "c0ffeemaster" {
			return "", errors.New("archive of " + c.Args[5])
		}
		return "", exec.Command("tar", "-c", "-f", c.Args[4], "-C", r.commit, ".").Run()
	case c.Name == "tar":
		return "", exec.Command(c.Name, c.Args...).Run()
	}
	return "", errors.New("unexpected: " + line)
}

func (r *composeRig) compose(o ComposeOptions) error {
	return r.u.Compose(context.Background(), o)
}

const composedBox = `host box
platform x86
layer base
layer platforms/x86
layer features/dev
layer hosts/box
package aur:bat-extras
package %s
package rustup
remove neovim
remove omarchy-nvim
service system pcscd.socket
service user box.service
service user syncthing.service
ignore .config/box/*
ignore .config/tmux/session-order
override config/hypr/monitors.lua base hosts/box
`

func TestComposePrintsTheWorkingCopy(t *testing.T) {
	r := newComposeRig(t)
	if err := r.compose(ComposeOptions{}); err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(composedBox, "%s", "copied", 1); r.out.String() != want {
		t.Errorf("composed\n%s\nwant\n%s", r.out.String(), want)
	}
}

// Given a commit, everything comes from its archive, the host file
// included, never from the working copy.
func TestComposePrintsACommit(t *testing.T) {
	r := newComposeRig(t)
	write(t, filepath.Join(r.u.Fork, "onsen/hosts/box/host"), "lead\n")
	if err := r.compose(ComposeOptions{Commit: "T"}); err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(composedBox, "%s", "committed", 1); r.out.String() != want {
		t.Errorf("composed\n%s\nwant\n%s", r.out.String(), want)
	}
	if err := r.compose(ComposeOptions{Commit: "nope"}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("a missing commit: %v", err)
	}
}

func TestComposeOtherPlatform(t *testing.T) {
	r := newComposeRig(t)
	if err := r.compose(ComposeOptions{Platform: "aarch64"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.out.String(), "platform aarch64\n") || !strings.Contains(r.out.String(), "package arm-rustup\n") {
		t.Errorf("composed\n%s", r.out.String())
	}
	if r.f.Index("omarchy-hw-platform") >= 0 {
		t.Error("asked omarchy-hw-platform with --platform given")
	}
}

func TestComposeOut(t *testing.T) {
	r := newComposeRig(t)
	out := filepath.Join(t.TempDir(), "x")
	if err := r.compose(ComposeOptions{Out: out}); err != nil {
		t.Fatal(err)
	}
	// The bookmark's tree, composed for the host.
	if r.f.Index("git -C "+r.u.Fork+" archive -o ") < 0 || !strings.HasSuffix(r.f.Matching("git -C " + r.u.Fork + " archive")[0], " c0ffeemaster") {
		t.Errorf("archived %q", r.f.Matching("git"))
	}
	data, err := os.ReadFile(filepath.Join(out, "config/hypr/monitors.lua"))
	if err != nil || string(data) != "box\n" {
		t.Errorf("monitors.lua %q %v", data, err)
	}
	if _, err := os.Lstat(filepath.Join(out, "onsen")); !os.IsNotExist(err) {
		t.Errorf("onsen/ in the result: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(out, "default/onsen/packages")); !strings.HasPrefix(string(data), "neovim") {
		t.Errorf("the base list is not the commit's: %q", data)
	}

	// A directory with something in it is never written into.
	full := t.TempDir()
	write(t, filepath.Join(full, "keep"), "mine\n")
	if err := r.compose(ComposeOptions{Out: full}); err == nil {
		t.Fatal("composed into a full directory")
	}
	if entries, _ := os.ReadDir(full); len(entries) != 1 {
		t.Errorf("the full directory was written: %v", entries)
	}
	// An empty one is fine.
	if err := r.compose(ComposeOptions{Out: t.TempDir(), Commit: "T"}); err != nil {
		t.Fatal(err)
	}
}

func TestComposeUnknownHost(t *testing.T) {
	r := newComposeRig(t)
	r.u.Host = "nimbus"
	if err := r.compose(ComposeOptions{}); err == nil || !strings.Contains(err.Error(), "onsen/hosts/nimbus") {
		t.Fatalf("error %v", err)
	}
}
