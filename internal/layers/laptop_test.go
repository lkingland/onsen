package layers_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lkingland/onsen/internal/layers"
)

// nimbus is the fork's own nimbus, composed for its platform, and its stack.
func nimbus(t *testing.T) (machine, *layers.Stack) {
	t.Helper()
	s, err := layers.Open(repo, "nimbus", "aarch64-apple")
	if err != nil {
		t.Fatal(err)
	}
	return composeHost(t, "nimbus", "aarch64-apple", ""), s
}

// notTaken is every feature nimbus's host file does not name and every other
// host, as directories under onsen/. A feature switched on there, or added to
// the fork, needs no change here. The three it could never want are checked.
func notTaken(t *testing.T) []string {
	t.Helper()
	_, s := nimbus(t)
	taken := s.Names()
	var out []string
	for _, kind := range []string{"features", "hosts"} {
		entries, err := os.ReadDir(filepath.Join(repo, "onsen", kind))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if l := kind + "/" + e.Name(); !slices.Contains(taken, l) {
				out = append(out, l)
			}
		}
	}
	for _, l := range []string{"features/hamr", "features/ssh-in", "hosts/aurora"} {
		if !slices.Contains(out, l) {
			t.Fatalf("%s is not among the layers nimbus leaves out: %q", l, out)
		}
	}
	return out
}

// Nimbus is not x86, so no .x86 list adds to it: not those of the features it
// takes, nor of the rest. What a Mac's own list names too (limine boots both)
// is the Mac's.
func TestNimbusDeclaresNothingOfAnX86List(t *testing.T) {
	_, s := nimbus(t)
	got := composition(t, s)
	lists, err := filepath.Glob(filepath.Join(repo, "onsen/*/*/*.x86"))
	if err != nil {
		t.Fatal(err)
	}
	macs := carries(t, filepath.Join(repo, "onsen/platforms/aarch64-apple"))
	checked := 0
	for _, l := range append(lists, filepath.Join(repo, "onsen/platforms/x86/packages")) {
		dir := t.TempDir()
		data, err := os.ReadFile(l)
		if err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(dir, filepath.Base(l)), string(data))
		for _, item := range carries(t, dir) {
			if slices.Contains(macs, item) {
				continue
			}
			checked++
			if got[item] {
				t.Errorf("nimbus gets %s from %s", item, l)
			}
		}
	}
	if checked == 0 {
		t.Error("no x86 list line, so nothing is checked")
	}
}

// What the programs that read nimbus's config make of it.
func TestNimbusLoadsALaptopsConfigAndNotTheDesks(t *testing.T) {
	m, _ := nimbus(t)
	for rel, want := range map[string]bool{
		"config/hypr/layers/laptop.lua":                 true,
		"etc/systemd/sleep.conf.d/50-onsen-s2idle.conf": true,
		"config/tmux/layers/hamr.conf":                  false,
		"config/bash/layers/hamr":                       false,
		"config/systemd/user/hamr.service":              false,
		"config/systemd/user/llama-router.service":      false,
	} {
		if _, err := os.Lstat(filepath.Join(m.tree, rel)); (err == nil) != want {
			t.Errorf("%s: there %v, want %v", rel, err == nil, want)
		}
	}
	hypr := m.hyprland(t)
	has(t, "hyprland", hypr, "Thunderbird", `ctrl:swapcaps", name="apple-mtp-keyboard"})`)
	hasNot(t, "hyprland", hypr, "jetkvm", "error ")
	hasNot(t, "tmux", m.tmux(t), "hamr-notify", "hamr-status", "@hugr_state")
	hasNot(t, "bash", m.bash(t, `alias`), "hamr", "alias h=")
}

// The five aliases of the fleet's commands, on a machine with the feature.
// Omarchy's own h is there first, as ~/.bashrc has it.
func TestTheHamrAliasesAreTheFeatures(t *testing.T) {
	five := []string{"alias h='hamr'", "alias hd='hamr-dissolve'", "alias hp='hamr-projects'", "alias hs='hamr-spawn'", "alias ht='hamr-status'"}
	aliases := func(m machine) string {
		return m.run(t, "bash", "--noprofile", "--rcfile", withOmarchys(t, m), "-ic", "alias")
	}
	has(t, "aurora", aliases(compose(t)), five...)
	hasNot(t, "a laptop", aliases(compose(t, "apps")), append(five, "alias h=", "alias c=", "alias cx=")...)
}

// Bash expands an alias where a function of its name is being defined: with
// Omarchy's o='omarchy' still there, `o() {` defines a function omarchy, and
// typing the command runs it. So each function the rc defines must be there
// under its own name.
func TestNoAliasOfOmarchysRenamesAFunction(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repo, "config/bash/rc"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range regexp.MustCompile(`(?m)^([\w-]+)\(\)`).FindAllStringSubmatch(string(data), -1) {
		names = append(names, f[1])
	}
	if !slices.Contains(names, "o") || !slices.Contains(names, "cx") {
		t.Fatalf("the functions read from the rc lack o or cx: %q", names)
	}
	m := compose(t)
	bash := func(script string) string {
		return m.run(t, "bash", "--noprofile", "--rcfile", withOmarchys(t, m), "-ic", script)
	}
	out := bash("for n in " + strings.Join(names, " ") + " omarchy; do echo \"$n is $(type -t $n)\"; done")
	for _, n := range names {
		has(t, "the rc", out, n+" is function\n")
	}
	hasNot(t, "the rc", out, "omarchy is function")

	out = bash("cd /usr; c /etc; echo at $PWD; o; echo back at $PWD")
	has(t, "c and o", out, "at /etc\n", "back at /usr\n")
}

// withOmarchys is an rc that reads Omarchy's aliases before the edition's rc.
func withOmarchys(t *testing.T, m machine) string {
	t.Helper()
	rc := filepath.Join(m.home, "bashrc")
	put(t, rc, "source "+m.tree+"/default/bash/aliases\nsource ~/.config/bash/rc\n")
	return rc
}

const laptopLua = ".config/hypr/layers/laptop.lua"

// withKeyboards gives the machine's laptop layer these built-in keyboards.
func (m machine) withKeyboards(t *testing.T, names ...string) {
	t.Helper()
	path := filepath.Join(m.home, laptopLua)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	before, rest, ok := strings.Cut(string(data), "local built_in = {\n")
	_, after, ok2 := strings.Cut(rest, "}\n")
	if !ok || !ok2 {
		t.Fatalf("%s has no list of keyboards", laptopLua)
	}
	put(t, path, before+"local built_in = {\n  \""+strings.Join(names, "\",\n  \"")+"\",\n}\n"+after)
}

func devices(hypr string) []string {
	var out []string
	for _, line := range strings.Split(hypr, "\n") {
		if strings.HasPrefix(line, "hl.device(") {
			out = append(out, line)
		}
	}
	return out
}

// Two laptops, one list: each keyboard in it gets a rule by its own name, with
// the swap added to what input.lua set, and input's own options stay as they
// were, so a keyboard on no list is as before.
func TestTheLaptopLayerSwapsEachBuiltInKeyboardAndNoOther(t *testing.T) {
	m := compose(t, "laptop")
	m.withKeyboards(t, "one-laptops-keyboard", "another's keyboard")
	hypr := m.hyprland(t)
	const options = `kb_options="compose:ralt,grp:alt_shift_toggle,ctrl:swapcaps"`
	want := []string{
		`hl.device({` + options + `, name="one-laptops-keyboard"})`,
		`hl.device({` + options + `, name="another's keyboard"})`,
	}
	if got := devices(hypr); !slices.Equal(got, want) {
		t.Errorf("device rules %q, want %q", got, want)
	}
	without := m
	without.home = t.TempDir()
	if err := os.CopyFS(without.home, os.DirFS(m.home)); err != nil {
		t.Fatal(err)
	}
	without.noLayers(t, "hypr")
	bare := strings.ReplaceAll(without.hyprland(t), without.home, m.home)
	rest := slices.DeleteFunc(strings.Split(hypr, "\n"), func(l string) bool { return strings.HasPrefix(l, "hl.device(") })
	if sorted(strings.Join(rest, "\n")) != sorted(bare) {
		t.Error("the laptop layer changes more than its devices")
	}

	// With no options set for every keyboard, the swap stands alone.
	put(t, filepath.Join(m.home, ".config/hypr/layers/a.lua"), `hl.config({ input = { kb_options = "" } })`)
	if got := devices(m.hyprland(t)); len(got) != 2 || !strings.Contains(got[0], `kb_options="ctrl:swapcaps"`) {
		t.Errorf("with no options of input's: %q", got)
	}
}

// Every laptop's keyboard is named, or the feature does nothing.
func TestTheLaptopLayerNamesAKeyboard(t *testing.T) {
	m, _ := nimbus(t)
	if len(devices(m.hyprland(t))) == 0 {
		t.Error("the list of built-in keyboards is empty")
	}
}
