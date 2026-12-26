package layers_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lkingland/onsen/internal/layers"
)

// The load points: each of hyprland.lua, tmux.conf and bash/rc loads every
// file in its own layers/ directory, so a layer ships a file there and the
// base names no layer. These tests run the real config files, composed, with
// the program that reads them, in a scratch home.

// machine is a composed tree and a home that holds its config/.
type machine struct {
	tree, home string
	bin        string // stand-ins for the commands the configs start
}

// compose builds a machine from the fork's own files. features nil is aurora;
// otherwise it is a host with those features and no files of its own.
func compose(t *testing.T, features ...string) machine {
	t.Helper()
	if features == nil {
		return composeHost(t, "aurora", "x86", "")
	}
	return composeHost(t, "laptop", "x86", "feature "+strings.Join(features, "\nfeature ")+"\n")
}

// composeHost builds host on platform from the fork's own files. hostFile, if
// not empty, is the host file to give it.
func composeHost(t *testing.T, host, platform, hostFile string) machine {
	t.Helper()
	m := machine{tree: t.TempDir(), home: t.TempDir(), bin: t.TempDir()}
	for _, d := range []string{"config", "default", "onsen"} {
		if err := os.CopyFS(filepath.Join(m.tree, d), os.DirFS(filepath.Join(repo, d))); err != nil {
			t.Fatal(err)
		}
	}
	if hostFile != "" {
		put(t, filepath.Join(m.tree, "onsen/hosts", host, "host"), hostFile)
	}
	s, err := layers.Open(m.tree, host, platform)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Materialize(); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(m.home, ".config"), os.DirFS(filepath.Join(m.tree, "config"))); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hamr-notify", "hamr-status", "atuin"} {
		put(t, filepath.Join(m.bin, name), "#!/bin/bash\n")
	}
	put(t, filepath.Join(m.home, ".config/tmux/plugins/tpm/tpm"), "#!/bin/bash\n") // cloned by a migration
	return m
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// layer writes files into the machine's ~/.config/<app>/layers, from pairs of
// name and body, in place of what its layers shipped there. No pairs leaves
// the directory empty.
func (m machine) layer(t *testing.T, app string, pairs ...string) {
	t.Helper()
	m.noLayers(t, app)
	dir := filepath.Join(m.home, ".config", app, "layers")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(pairs); i += 2 {
		put(t, filepath.Join(dir, pairs[i]), pairs[i+1])
	}
}

func (m machine) noLayers(t *testing.T, app string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(m.home, ".config", app, "layers")); err != nil {
		t.Fatal(err)
	}
}

// run runs a program as the machine's user, with nothing of this session in
// its environment, and returns its output, stderr included.
func (m machine) run(t *testing.T, name string, args ...string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s is not installed", name)
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = m.home
	cmd.Env = []string{
		"HOME=" + m.home, "PATH=" + m.bin + ":/usr/bin", "LANG=C.UTF-8", "TERM=xterm-256color",
		"OMARCHY_PATH=" + m.tree, "XDG_RUNTIME_DIR=" + m.home, "TMUX_TMPDIR=" + m.home,
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", name, err, out)
	}
	return string(out)
}

// hyprland is every call the machine's hyprland.lua makes.
func (m machine) hyprland(t *testing.T) string {
	t.Helper()
	standIn, err := filepath.Abs("testdata/hl.lua")
	if err != nil {
		t.Fatal(err)
	}
	return m.run(t, "lua", standIn, filepath.Join(m.home, ".config/hypr/hyprland.lua"))
}

// tmux is what a private server holds after it loads the machine's tmux.conf,
// and any error loading it printed.
func (m machine) tmux(t *testing.T) string {
	t.Helper()
	conf := filepath.Join(m.home, ".config/tmux/tmux.conf")
	socket := filepath.Join(m.home, "tmux.sock")
	t.Cleanup(func() { exec.Command("tmux", "-S", socket, "kill-server").Run() }) // if a failure left it up
	return m.run(t, "tmux", "-S", socket, "-f", "/dev/null", "new-session", "-d", "cat", ";",
		"source-file", conf, ";", "show-options", "-g", ";", "show-options", "-gw", ";",
		"list-keys", ";", "kill-server")
}

// bash is what script prints in an interactive shell of the machine.
func (m machine) bash(t *testing.T, script string) string {
	t.Helper()
	return m.run(t, "bash", "--noprofile", "--rcfile", filepath.Join(m.home, ".config/bash/rc"), "-ic", script)
}

func has(t *testing.T, what, out string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Errorf("%s does not have %q", what, want)
		}
	}
}

func hasNot(t *testing.T, what, out string, bad ...string) {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		for _, b := range bad {
			if strings.Contains(line, b) {
				t.Errorf("%s has %q: %s", what, b, line)
			}
		}
	}
}

const sdk = "/Android/Sdk"

func TestAuroraLoadsItsLayers(t *testing.T) {
	m := compose(t)
	has(t, "hyprland", m.hyprland(t), "Thunderbird", "jetkvm-usb-emulation-device")
	has(t, "tmux", m.tmux(t), "#(hamr-notify status)", "@hugr_state", "hamr-notify jump blocked", "hamr-status --save-order")
	has(t, "bash", m.bash(t, `declare -p ANDROID_HOME PATH`), `ANDROID_HOME="`+m.home+sdk, sdk+"/platform-tools")
}

func TestALaptopLoadsOnlyItsOwnLayers(t *testing.T) {
	m := compose(t, "inference")
	hasNot(t, "hyprland", m.hyprland(t), "Thunderbird", "jetkvm", "error ")
	hasNot(t, "tmux", m.tmux(t), "hamr-notify", "hamr-status", "@hugr_state")
	hasNot(t, "bash", m.bash(t, `declare -p`), "ANDROID_", sdk)
	apps := compose(t, "apps").hyprland(t)
	has(t, "hyprland with apps", apps, "Thunderbird")
	hasNot(t, "hyprland with apps", apps, "jetkvm")
}

func TestAMissingOrEmptyLayersDirectoryIsSilent(t *testing.T) {
	m := compose(t)
	for _, app := range []string{"hypr", "tmux", "bash"} {
		m.noLayers(t, app)
	}
	hypr, tmux, bash := m.hyprland(t), m.tmux(t), m.bash(t, `declare -p PATH; alias`)
	hasNot(t, "hyprland", hypr, "error ", "Thunderbird")
	has(t, "hyprland", hypr, "workspace_swipe_forever")
	hasNot(t, "tmux", tmux, "No such file", "hamr-notify")
	has(t, "tmux", tmux, "@vim-tmux-navigator-no-wrap")
	hasNot(t, "bash", bash, "No such file", "layers", sdk)
	has(t, "bash", bash, "alias ga=")

	for _, app := range []string{"hypr", "tmux", "bash"} {
		m.layer(t, app)
	}
	if got := m.hyprland(t); sorted(got) != sorted(hypr) { // default/hypr/gum.lua's order is random
		t.Error("hyprland: an empty layers/ differs from a missing one")
	}
	hasNot(t, "tmux with an empty layers/", m.tmux(t), "No such file", "hamr-notify")
	if got := m.bash(t, `declare -p PATH; alias`); got != bash {
		t.Errorf("bash: an empty layers/ differs from a missing one:\n%s", got)
	}
}

// Files load in name order, and one that does not parse is named and stops
// neither the files after it nor the rest of the config.
func TestABrokenLayerFileIsNamedAndTheRestLoads(t *testing.T) {
	m := compose(t)

	m.layer(t, "hypr", "a.lua", `hl.env("LAYER", "a")`, "b.lua", `hl.env("LAYER", "b"`, "c.lua", `hl.env("LAYER", "c")`)
	hypr := m.hyprland(t)
	inOrder(t, "hyprland", hypr, `hl.env("LAYER", "a")`, "layers/b.lua", `hl.env("LAYER", "c")`)

	m.layer(t, "tmux", "a.conf", "set -g @layer a\nset -g @a 1\n", "b.conf", "set -g @b 1\nbind {\n", "c.conf", "set -g @layer c\n")
	tmux := m.tmux(t)
	has(t, "tmux", tmux, "layers/b.conf:", "@layer c", "@a 1", "@vim-tmux-navigator-no-wrap")

	m.layer(t, "bash", "a", "LAYER=a\n", "b", "if (\n", "c", "LAYER=${LAYER}c\n")
	has(t, "bash", m.bash(t, `echo "layer=$LAYER"; alias`), "layers/b: line", "layer=ac", "alias ga=")
}

// What the stand-in assumes of Hyprland's require, asked of Hyprland itself:
// --verify-config reads a config and starts no compositor. Given the
// whole config it crashes on hypr/looknfeel.lua, layers or none, so it reads
// the load point alone.
func TestHyprlandNamesABrokenLayerFile(t *testing.T) {
	m := compose(t)
	m.layer(t, "hypr", "a.lua", `hl.env("LAYER", "b"`, "b.lua", `hl.config({ no_such_section = { b = 1 } })`)
	conf := filepath.Join(m.home, ".config/hypr/hyprland.lua")
	data, err := os.ReadFile(conf)
	if err != nil {
		t.Fatal(err)
	}
	alone, body := filepath.Join(m.home, "alone.lua"), ""
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "dofile(") || strings.Contains(line, "hypr.layers") {
			body += line + "\n"
		}
	}
	put(t, alone, body)
	path, err := exec.LookPath("Hyprland")
	if err != nil {
		t.Skip("Hyprland is not installed")
	}
	cmd := exec.Command(path, "--verify-config", "-c", alone)
	cmd.Env = []string{"HOME=" + m.home, "PATH=/usr/bin", "OMARCHY_PATH=" + m.tree, "XDG_RUNTIME_DIR=" + m.home}
	out, _ := cmd.CombinedOutput() // it exits 1 on a config error
	_, result, ok := strings.Cut(string(out), "Config parsing result:")
	if !ok {
		t.Fatalf("no parsing result:\n%s", out)
	}
	has(t, "Hyprland's result", result, "hypr/layers/a.lua", "no_such_section")
}

func sorted(out string) string {
	lines := strings.Split(out, "\n")
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

func inOrder(t *testing.T, what, out string, wants ...string) {
	t.Helper()
	at := []int{}
	for _, w := range wants {
		i := strings.Index(out, w)
		if i < 0 {
			t.Errorf("%s does not have %q", what, w)
			return
		}
		at = append(at, i)
	}
	if !slices.IsSorted(at) {
		t.Errorf("%s: %q are out of order", what, wants)
	}
}
