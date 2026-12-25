// Package bootstrap tests bootstrap.sh, at the root of the fork, on a
// machine made of stand-ins: PATH holds only the programs below, so nothing
// it runs is real, and HOME is a scratch directory.
package bootstrap

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const key = "636BA636F68745C4BAAEC94BBD4AFF90A059D17A"

// standIn is every program bootstrap.sh runs, by the name it is run as. It
// keeps the machine's state as files under $STATE and appends each command
// that changes something to $STATE/did.
const standIn = `#!/bin/bash
name=${0##*/}
did() { echo "$name $*" >>"$STATE/did"; echo "ran: $name $*"; }
case "$name $*" in
  "id -u") if [[ -e $STATE/root ]]; then echo 0; else echo 1000; fi ;;
  "gpg --card-status") [[ ! -e $STATE/no-card ]] ;;
  "gpg --batch --list-keys "*) [[ -e $STATE/key-$3 ]] ;;
  "gpg --batch --import") did "$@"; : >"$STATE/key-$(cat)" ;;
  "curl -fsSL https://github.com/lkingland.gpg") cat "$STATE/published-key" ;;
  "pacman -Qq "*) [[ -e $STATE/pkg-$2 ]] ;;
  "sudo pacman -S --needed --noconfirm "*) did "$@"; for p in "${@:5}"; do : >"$STATE/pkg-$p"; done ;;
  "sudo systemctl enable --now "*) did "$@"; : >"$STATE/unit-$4" ;;
  "systemctl is-enabled --quiet "*) [[ -e $STATE/unit-$3 ]] ;;
  "systemctl is-active --quiet "*) [[ -e $STATE/unit-$3 && ! -e $STATE/stopped-$3 ]] ;;
  "systemctl --user is-enabled --quiet "*) [[ -e $STATE/unit-$4 ]] ;;
  "systemctl --user is-active --quiet "*) [[ -e $STATE/unit-$4 && ! -e $STATE/stopped-$4 ]] ;;
  "git clone "*) did "$@"; "$REAL_MKDIR" -p "$3" ;;
  "git -C "*" rev-parse --verify --quiet HEAD^{commit}") [[ ! -e $STATE/half-${2##*/} ]] && echo c0ffee ;;
  "git -C "*" rev-parse --verify --quiet refs/heads/master^{commit}") echo "$(<"$STATE/master")" ;;
  "git -C "*" verify-commit --raw c0ffee") cat "$STATE/signature-${2##*/}" >&2; [[ ! -e $STATE/git-says-no ]] ;;
  "git -C "*" verify-commit --raw "*) exit 1 ;;
  "git -C "*" status --porcelain") [[ ! -e $STATE/dirty-${2##*/} ]] || echo " M x" ;;
  "git -C "*" remote get-url upstream") [[ -e $STATE/upstream ]] ;;
  "jj git clone --colocate "*) did "$@"; "$REAL_MKDIR" -p "$5" ;;
  "jj -R "*" git remote add upstream "*) did "$@"; : >"$STATE/upstream" ;;
  "make -C "*" install enable")
    did "$@"
    "$REAL_MKDIR" -p "$HOME/.local/bin"
    for b in smartsocket pinentry-smart; do "$REAL_CP" "$0" "$HOME/.local/bin/$b"; done
    : >"$STATE/unit-smartsocket-gpg.socket"
    : >"$STATE/unit-smartsocket-ssh.socket"
    ;;
  "go -C "*" install ./cmd/onsen") did "$@"; "$REAL_MKDIR" -p "$GOBIN"; "$REAL_CP" "$0" "$GOBIN/onsen" ;;
  "omarchy-hw-platform ") cat "$STATE/platform" ;;
  "onsen "*) did "$@" ;;
  *) echo "unexpected: $name $*" | tee -a "$STATE/unexpected" >&2; exit 97 ;;
esac
`

type machine struct {
	t                *testing.T
	home, state, bin string
}

func newMachine(t *testing.T) *machine {
	root := t.TempDir()
	m := &machine{t: t, home: filepath.Join(root, "home"), state: filepath.Join(root, "state"), bin: filepath.Join(root, "bin")}
	for _, d := range []string{m.home, m.state, m.bin} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"id", "gpg", "curl", "pacman", "sudo", "systemctl", "git", "jj", "make", "go", "omarchy-hw-platform"} {
		if err := os.WriteFile(filepath.Join(m.bin, p), []byte(standIn), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"bash", "cat", "grep", "tee"} {
		if err := os.Symlink(m.real(p), filepath.Join(m.bin, p)); err != nil {
			t.Fatal(err)
		}
	}
	m.set("published-key", key)
	m.set("master", "c0ffee")
	m.set("signature-smartsocket", signature("GOODSIG", key))
	m.set("signature-onsen", signature("GOODSIG", key))
	return m
}

func (m *machine) real(name string) string {
	m.t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		m.t.Skip(err)
	}
	return p
}

// signature is what git verify-commit --raw says of one by the key primary.
func signature(kind, primary string) string {
	return "[GNUPG:] NEWSIG\n[GNUPG:] " + kind + " 7DB461E762F282F9 Someone <s@example.invalid>\n" +
		"[GNUPG:] VALIDSIG 137C814AE1D73ECC9616428F7DB461E762F282F9 2026-12-25 1798198897 0 4 0 22 10 00 " + primary + "\n"
}

func (m *machine) set(name, body string) {
	m.t.Helper()
	if err := os.WriteFile(filepath.Join(m.state, name), []byte(body), 0o644); err != nil {
		m.t.Fatal(err)
	}
}

// boot runs bootstrap.sh and gives what it said, its exit status, and the
// commands that changed something, with the scratch home as ~.
func (m *machine) boot(args ...string) (said string, code int, did []string) {
	m.t.Helper()
	os.Remove(filepath.Join(m.state, "did"))
	cmd := exec.Command(m.real("bash"), append([]string{"../../bootstrap.sh"}, args...)...)
	cmd.Env = []string{"PATH=" + m.bin, "HOME=" + m.home, "STATE=" + m.state,
		"REAL_MKDIR=" + m.real("mkdir"), "REAL_CP=" + m.real("cp")}
	out, err := cmd.CombinedOutput()
	if err != nil && cmd.ProcessState == nil {
		m.t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(m.state, "unexpected")); err == nil {
		m.t.Fatalf("ran what no stand-in answers:\n%s", b)
	}
	b, _ := os.ReadFile(filepath.Join(m.state, "did"))
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line != "" {
			did = append(did, strings.ReplaceAll(line, m.home, "~"))
		}
	}
	return string(out), cmd.ProcessState.ExitCode(), did
}

var allSteps = []string{
	"sudo pacman -S --needed --noconfirm pcsclite ccid jujutsu go",
	"sudo systemctl enable --now pcscd.socket",
	"gpg --batch --import",
	"git clone https://github.com/lkingland/smartsocket ~/src/github.com/lkingland/smartsocket",
	"make -C ~/src/github.com/lkingland/smartsocket install enable",
	"jj git clone --colocate https://github.com/lkingland/onsen ~/src/kingland.io/onsen",
	"jj -R ~/src/kingland.io/onsen git remote add upstream https://github.com/omacom/omarchy",
	"git clone https://github.com/omacom-io/omarchy-pkgs ~/src/kingland.io/omarchy-pkgs",
	"go -C ~/src/kingland.io/onsen install ./cmd/onsen",
	"onsen update",
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\n%s\nwant\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The script asks for no platform itself, so both get the same steps; the
// loop is here for the day it does.
func TestAStockInstallGetsEveryStepInOrder(t *testing.T) {
	for _, platform := range []string{"x86", "aarch64-apple"} {
		t.Run(platform, func(t *testing.T) { stockInstall(t, platform) })
	}
}

func stockInstall(t *testing.T, platform string) {
	m := newMachine(t)
	m.set("platform", platform)
	said, code, did := m.boot()
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, said)
	}
	same(t, "it did", did, allSteps)
	// What runs as root is shown first.
	for _, line := range allSteps[:2] {
		shown, ran := strings.Index(said, "    "+line+"\n"), strings.Index(said, "ran: "+line+"\n")
		if shown < 0 || ran < shown {
			t.Errorf("did not show %q before running it:\n%s", line, said)
		}
	}
	if note := strings.Index(said, "must have it copied back"); note < 0 || note > strings.Index(said, "ran: onsen update") {
		t.Errorf("did not say, before the update, what a rebuilt machine restores first:\n%s", said)
	}
	// Again: only the update, which decides for itself.
	said, code, did = m.boot()
	if code != 0 {
		t.Fatalf("again: exit %d:\n%s", code, said)
	}
	same(t, "again it did", did, []string{"onsen update"})
}

func TestNoUpdateStopsBeforeTheFirstUpdate(t *testing.T) {
	m := newMachine(t)
	said, code, did := m.boot("--no-update")
	if code != 0 || !strings.Contains(said, "~/go/bin/onsen update --check") {
		t.Errorf("exit %d, said\n%s", code, said)
	}
	same(t, "it did", did, allSteps[:len(allSteps)-1])
	if _, _, did = m.boot("--no-update"); len(did) != 0 {
		t.Errorf("again it did %q", did)
	}
}

// Only what is missing is installed.
func TestAPackageAlreadyThereIsNotInstalled(t *testing.T) {
	m := newMachine(t)
	m.set("pkg-go", "")
	m.set("pkg-ccid", "")
	_, _, did := m.boot("--no-update")
	if len(did) == 0 || did[0] != "sudo pacman -S --needed --noconfirm pcsclite jujutsu" {
		t.Errorf("it did %q", did)
	}
}

// A step that did not finish is done again: something enabled but not
// running, or a socket missing.
func TestAHalfDoneStepIsDoneAgain(t *testing.T) {
	const pcscd, smartsocket = 1, 4 // in allSteps
	for name, c := range map[string]struct {
		file string
		gone bool
		step int
	}{
		"pcscd.socket is not running":       {file: "stopped-pcscd.socket", step: pcscd},
		"the gpg socket is not running":     {file: "stopped-smartsocket-gpg.socket", step: smartsocket},
		"the ssh socket is not running":     {file: "stopped-smartsocket-ssh.socket", step: smartsocket},
		"the gpg socket is not enabled":     {file: "unit-smartsocket-gpg.socket", gone: true, step: smartsocket},
		"the ssh socket is not enabled":     {file: "unit-smartsocket-ssh.socket", gone: true, step: smartsocket},
		"smartsocket's pinentry is missing": {file: "../home/.local/bin/pinentry-smart", gone: true, step: smartsocket},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t)
			m.boot("--no-update")
			if c.gone {
				if err := os.Remove(filepath.Join(m.state, c.file)); err != nil {
					t.Fatal(err)
				}
			} else {
				m.set(c.file, "")
			}
			_, _, did := m.boot("--no-update")
			same(t, "it did", did, allSteps[c.step:c.step+1])
		})
	}
}

// With onsen already built, its checkout is checked all the same: the
// update builds from it again.
func TestARerunChecksTheCheckoutAgain(t *testing.T) {
	for name, file := range map[string]string{"unsigned": "signature-onsen", "changed": "dirty-onsen"} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t)
			m.boot("--no-update")
			m.set(file, "")
			if said, code, did := m.boot(); code != 1 || len(did) != 0 {
				t.Errorf("exit %d, did %q, said\n%s", code, did, said)
			}
		})
	}
}

// A machine whose identity is here is told nothing about it.
func TestARestoredIdentityIsNotAskedFor(t *testing.T) {
	host, err := os.ReadFile("/etc/hostname")
	if err != nil {
		t.Skip(err)
	}
	m := newMachine(t)
	if err := os.MkdirAll(filepath.Join(m.home, "state/identity", strings.TrimSpace(string(host))), 0o755); err != nil {
		t.Fatal(err)
	}
	if said, code, _ := m.boot(); code != 0 || strings.Contains(said, "must have it copied back") {
		t.Errorf("exit %d, said\n%s", code, said)
	}
}

func TestItStops(t *testing.T) {
	const makeStep, goStep = 4, 8 // in allSteps
	for name, c := range map[string]struct {
		setup func(m *machine)
		args  []string
		want  string
		did   []string
	}{
		"as root":        {setup: func(m *machine) { m.set("root", "") }, want: "not as root"},
		"with no card":   {setup: func(m *machine) { m.set("no-card", "") }, want: "No YubiKey answers"},
		"on a bad flag":  {setup: func(*machine) {}, args: []string{"--force"}, want: "Usage"},
		"with no git":    {setup: func(m *machine) { os.Remove(filepath.Join(m.bin, "git")) }, want: "git is not installed"},
		"on another key": {setup: func(m *machine) { m.set("published-key", "OTHER") }, want: "does not hold the edition's key", did: allSteps[:3]},
		"on an unsigned smartsocket": {setup: func(m *machine) { m.set("signature-smartsocket", "") },
			want: "Commit c0ffee in ~/src/github.com/lkingland/smartsocket", did: allSteps[:makeStep]},
		"on a changed smartsocket": {setup: func(m *machine) { m.set("dirty-smartsocket", "") },
			want: "changes that are in no signed commit", did: allSteps[:makeStep]},
		"on half a clone": {setup: func(m *machine) { m.set("half-smartsocket", "") },
			want: "remove the directory and run this again", did: allSteps[:makeStep]},
		"when git refuses the signature": {setup: func(m *machine) { m.set("git-says-no", "") },
			want: "has no good signature", did: allSteps[:makeStep]},
		"on an unsigned master": {setup: func(m *machine) { m.set("master", "bad") },
			want: "Commit bad in ~/src/kingland.io/onsen", did: allSteps[:goStep]},
		"on an unsigned commit with no omarchy-hw-platform": {setup: func(m *machine) {
			m.set("signature-onsen", "")
			os.Remove(filepath.Join(m.bin, "omarchy-hw-platform"))
		}, want: "has no good signature", did: allSteps[:goStep]},
		"on an unsigned commit": {setup: func(m *machine) { m.set("signature-onsen", "") },
			want: "Commit c0ffee in ~/src/kingland.io/onsen has no good signature", did: allSteps[:goStep]},
		"on a bad signature": {setup: func(m *machine) { m.set("signature-onsen", "[GNUPG:] BADSIG 7DB461E762F282F9 Someone\n") },
			want: "has no good signature", did: allSteps[:goStep]},
		"on an expired key's signature": {setup: func(m *machine) { m.set("signature-onsen", signature("EXPKEYSIG", key)) },
			want: "has no good signature", did: allSteps[:goStep]},
		"on another key's good signature": {setup: func(m *machine) {
			m.set("signature-onsen", signature("GOODSIG", "0000000000000000000000000000000000000000"))
		}, want: "has no good signature", did: allSteps[:goStep]},
		"on a changed checkout": {setup: func(m *machine) { m.set("dirty-onsen", "") },
			want: "changes that are in no signed commit", did: allSteps[:goStep]},
		"with no omarchy-hw-platform": {setup: func(m *machine) { os.Remove(filepath.Join(m.bin, "omarchy-hw-platform")) },
			want: "bin/omarchy-hw-platform ~/.local/bin/omarchy-hw-platform", did: allSteps[:goStep]},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t)
			c.setup(m)
			said, code, did := m.boot(c.args...)
			if code != 1 || !strings.Contains(strings.ReplaceAll(said, m.home, "~"), c.want) {
				t.Errorf("exit %d, said\n%s\nwant %q", code, said, c.want)
			}
			same(t, "it did", did, c.did)
		})
	}
}

func TestShellcheck(t *testing.T) {
	path, err := exec.LookPath("shellcheck")
	if err != nil {
		t.Skip(err)
	}
	if out, err := exec.Command(path, "../../bootstrap.sh").CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
