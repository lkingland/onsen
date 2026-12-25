package update

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The channel step installs the edge pair of the machine's own platform,
// from the directory upstream keeps it in.
func TestTheChannelStepInstallsThePlatformsTemplates(t *testing.T) {
	for platform, dir := range map[string]string{
		"x86":              "default/pacman",
		"aarch64":          "default/pacman/aarch64",
		"aarch64-apple":    "default/pacman/aarch64-apple",
		"aarch64-qualcomm": "default/pacman/aarch64",
	} {
		t.Run(platform, func(t *testing.T) {
			m := newMachine(t)
			m.platform = platform
			for _, d := range []string{"default/pacman", "default/pacman/aarch64", "default/pacman/aarch64-apple"} {
				write(t, filepath.Join(m.cfg.Fork, d, "pacman-edge.conf"), "# "+d+"\n"+stockConf)
				write(t, filepath.Join(m.cfg.Fork, d, "mirrorlist-edge"), "Server = "+d+"\n")
			}
			write(t, m.cfg.PacmanConf, "[options]\n\n[core]\nInclude = x\n")
			if err := m.updater().channelStep(context.Background()); err != nil {
				t.Fatal(err)
			}
			want := []string{
				"sudo install -m 0644 " + filepath.Join(m.cfg.Fork, dir, "pacman-edge.conf") + " " + m.cfg.PacmanConf,
				"sudo install -m 0644 " + filepath.Join(m.cfg.Fork, dir, "mirrorlist-edge") + " " + m.cfg.Mirrorlist,
			}
			var got []string
			for _, line := range m.f.Matching("sudo install -m 0644 ") {
				if strings.Contains(line, m.cfg.Fork) {
					got = append(got, line)
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("installed %q\nwant %q", got, want)
			}
		})
	}
}

// A platform onsen has no templates and lists for stops the run before
// anything changes: a first run, a check, and one picking up after a run
// that died, which starts further on.
func TestAnUnknownPlatformChangesNothing(t *testing.T) {
	for _, tc := range []struct {
		name           string
		check, pending bool
	}{{"run", false, false}, {"check", true, false}, {"resumed", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMachine(t)
			m.platform = "riscv64"
			if tc.pending {
				write(t, m.cfg.pending(), "")
			}
			_, err := m.update(tc.check)
			if err == nil || !strings.Contains(err.Error(), `"riscv64"`) {
				t.Fatalf("err %v, want the platform named", err)
			}
			for _, line := range m.f.Lines() {
				looks := tc.check && (strings.Contains(line, "--ignore-working-copy log ") ||
					strings.Contains(line, " ls-remote ") || strings.Contains(line, " cat-file -e ") || strings.Contains(line, " rev-list "))
				if line != "omarchy-hw-platform" && line != "sudo -n true" && !looks {
					t.Errorf("ran %q", line)
				}
			}
		})
	}
}

// A line two layers both declare is named with both files.
func TestDeclaredByNamesEveryFile(t *testing.T) {
	m := newMachine(t)
	write(t, filepath.Join(m.cfg.Fork, "onsen/hosts/box/packages"), "neovim\n")
	want := "base, default/onsen/packages; hosts/box, onsen/hosts/box/packages"
	if got := m.updater().declaredBy("neovim"); got != want {
		t.Errorf("declared by %q, want %q", got, want)
	}
}

// A package a feature declares that no repository of this platform has: the
// run names it with the feature and its file, does the rest, and exits
// non-zero.
func TestADeclaredPackageWithNoBuildNamesItsLayer(t *testing.T) {
	m := newMachine(t)
	m.noBuild = map[string]bool{"x86-tool": true}
	write(t, filepath.Join(m.cfg.Fork, "onsen/features/dev/about"), "Compilers.\n")
	write(t, filepath.Join(m.cfg.Fork, "onsen/features/dev/packages"), "x86-tool\n")
	write(t, filepath.Join(m.cfg.Fork, "onsen/hosts/box/host"), "lead\nfeature dev\n")
	u, err := m.update(false)
	if err != ExitCode(1) {
		t.Fatalf("err %v, want exit status 1", err)
	}
	if want := "x86-tool (features/dev, onsen/features/dev/packages)"; !strings.Contains(out(u), want) {
		t.Errorf("the run does not say %q:\n%s", want, out(u))
	}
	if m.f.Index("systemctl") < 0 {
		t.Error("the rest of the run did not happen")
	}
}
