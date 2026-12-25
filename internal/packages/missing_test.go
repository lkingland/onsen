package packages

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/lkingland/onsen/internal/run"
)

// repos is a machine with sync databases: the packages in them, and what
// those provide under another name. yay builds nothing named in noBuild.
type repos struct {
	machine
	synced   []string
	provided map[string]bool
	noBuild  map[string]bool
	failList bool // pacman -Slq fails
	failTx   bool // the transaction fails for its own reasons
	onProbe  func() (string, error)
	onTx     func() // what the failing transaction does first
}

func (r *repos) runner() *run.Fake {
	query := r.machine.runner().Handle
	return &run.Fake{Handle: func(c run.Cmd) (string, error) {
		last := c.Args[len(c.Args)-1]
		switch {
		case c.Name == "pacman" && c.Args[0] == "-Slq":
			if r.failList {
				return "", errors.New("pacman: no database")
			}
			return strings.Join(r.synced, "\n") + "\n", nil
		case c.Name == "pacman" && c.Args[0] == "-Sddp":
			if !c.Said || !reflect.DeepEqual(c.Env, []string{"LC_ALL=C"}) {
				return "", errors.New("the reason cannot be read")
			}
			if r.onProbe != nil {
				return r.onProbe()
			}
			if !r.provided[last] {
				return "error: target not found: " + last + "\n", errors.New("exit status 1")
			}
			return last + "\n", nil
		case c.Name == "omarchy-update-pacman" && c.Args[0] == "-S" && r.failTx:
			if r.onTx != nil {
				r.onTx()
			}
			return "", errors.New("conflicting files")
		case c.Name == "yay" && len(r.noBuild) > 0:
			for _, p := range c.Args[3:] {
				if !r.noBuild[p] {
					r.installed[p] = true
				}
			}
			return "", errors.New("yay: exit status 1")
		}
		return query(c)
	}}
}

func where(name string) string { return "features/dev, onsen/features/dev/packages#" + name }

func install(r *repos, lines ...string) (*run.Fake, error) {
	s, err := FromLines(lines, "x86")
	if err != nil {
		return nil, err
	}
	f := r.runner()
	return f, Pacman{Run: f, Where: where}.Install(context.Background(), s)
}

// want is that err names each package with where it was declared, and none
// of not.
func wantNamed(t *testing.T, err error, named, not []string) {
	t.Helper()
	if err == nil {
		t.Fatal("no error")
	}
	for _, n := range named {
		if !strings.Contains(err.Error(), n+" ("+where(n)+")") {
			t.Errorf("%q lacks %s and where it is declared", err, n)
		}
	}
	for _, n := range not {
		if strings.Contains(err.Error(), n+" (") {
			t.Errorf("%q names %s", err, n)
		}
	}
}

func TestADeclaredPackageNoRepositoryHasIsNamed(t *testing.T) {
	r := &repos{machine: machine{installed: map[string]bool{"old": true}}, synced: []string{"neovim"}, provided: map[string]bool{"cargo": true}}
	f, err := install(r, "neovim", "cargo", "old", "x86-tool", "other-tool")
	wantNamed(t, err, []string{"x86-tool", "other-tool"}, []string{"neovim", "cargo", "old"})
	if got := f.Matching("omarchy-update-pacman -S"); got != nil {
		t.Errorf("started a transaction that cannot succeed: %q", got)
	}
}

func TestAProvidedNameIsInstalled(t *testing.T) {
	r := &repos{machine: machine{installed: map[string]bool{}}, synced: []string{"neovim"}, provided: map[string]bool{"cargo": true}}
	f, err := install(r, "neovim", "cargo")
	if err != nil {
		t.Fatal(err)
	}
	if f.Index("omarchy-update-pacman -S --needed --noconfirm cargo neovim") < 0 {
		t.Errorf("ran %q", f.Lines())
	}
}

// A question pacman could not answer is its own error, never "no
// repository has it", which would send someone to edit a layer's list.
func TestAQuestionPacmanCannotAnswerIsAnError(t *testing.T) {
	for name, tc := range map[string]struct {
		r    repos
		want string
	}{
		"the list fails":        {repos{failList: true}, "no database"},
		"nothing synced":        {repos{}, "sync databases are empty"},
		"a database is missing": {repos{synced: []string{"x"}, onProbe: func() (string, error) { return "error: could not find database\n", errors.New("exit status 1") }}, "could not find database"},
	} {
		tc.r.installed = map[string]bool{}
		f, err := install(&tc.r, "cargo")
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "no repository") {
			t.Errorf("%s: err %v, want %q", name, err, tc.want)
		}
		if got := f.Matching("omarchy-update-pacman -S"); got != nil {
			t.Errorf("%s: installed anyway: %q", name, got)
		}
	}
}

// Ctrl-C while pacman is asked stays a cancellation.
func TestACancelledQuestionIsACancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &repos{machine: machine{installed: map[string]bool{}}, synced: []string{"x"}}
	r.onProbe = func() (string, error) {
		cancel()
		return "error: target not found: cargo\n", ctx.Err()
	}
	s, err := FromLines([]string{"cargo"}, "x86")
	if err != nil {
		t.Fatal(err)
	}
	if err := (Pacman{Run: r.runner(), Where: where}).Install(ctx, s); !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "no repository") {
		t.Errorf("err %v, want the cancellation", err)
	}
}

func TestAFailedInstallNamesWhatIsStillMissing(t *testing.T) {
	r := &repos{machine: machine{installed: map[string]bool{}}, synced: []string{"neovim"}, failTx: true}
	_, err := install(r, "neovim")
	wantNamed(t, err, []string{"neovim"}, nil)
	if !strings.Contains(err.Error(), "conflicting files") {
		t.Errorf("%q lost the cause", err)
	}

	// A failure stays one when all of it got in, and when what got in
	// cannot be read.
	r = &repos{machine: machine{installed: map[string]bool{}}, synced: []string{"neovim"}, failTx: true}
	r.onTx = func() { r.installed["neovim"] = true }
	if _, err := install(r, "neovim"); err == nil || !strings.Contains(err.Error(), "conflicting files") {
		t.Errorf("all installed: err %v", err)
	}
	r = &repos{machine: machine{installed: map[string]bool{}}, synced: []string{"neovim"}, failTx: true}
	r.onTx = func() { r.fail = "-Qq" }
	if _, err := install(r, "neovim"); err == nil || !strings.Contains(err.Error(), "conflicting files") {
		t.Errorf("unreadable: err %v", err)
	}

	r = &repos{machine: machine{installed: map[string]bool{}}, noBuild: map[string]bool{"x86-bin": true}}
	_, err = install(r, "aur:x86-bin", "aur:bat-extras")
	wantNamed(t, err, []string{"x86-bin"}, []string{"bat-extras"})
}

func TestAMissingLocalPackageIsNamedWithItsLayer(t *testing.T) {
	_, err := install(&repos{machine: machine{installed: map[string]bool{}}}, "local:handmade")
	wantNamed(t, err, []string{"handmade"}, nil)
}
