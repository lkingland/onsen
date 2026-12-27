package layers_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lkingland/onsen/internal/skel"
)

// Omarchy's own commands keep settings in new files beside the edition's, per
// machine. The update check must not take one for a file he added
// (Hamr#1233-14). The text size is set by the real command; the rest are
// written where theirs write them.
func TestNimbus_ASettingACommandWritesIsNotNew(t *testing.T) {
	m, s := nimbus(t)
	ignore, err := skel.ReadIgnore(s.Files("drift-ignore")...)
	if err != nil {
		t.Fatal(err)
	}
	shipped := t.TempDir()
	if err := os.CopyFS(filepath.Join(shipped, ".config"), os.DirFS(filepath.Join(m.tree, "config"))); err != nil {
		t.Fatal(err)
	}
	trees := skel.Trees{Skel: shipped, Home: m.home, Gold: filepath.Join(t.TempDir(), "gold"), Dirs: []string{".config"}, Ignore: ignore}
	added := func() []string {
		t.Helper()
		got, err := skel.Check(trees)
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(got, func(l string) bool { return !strings.HasPrefix(l, "new ") })
	}
	if got := added(); len(got) != 0 {
		t.Fatalf("a fresh home already has new files: %q", got)
	}

	for _, n := range []string{"gsettings", "pkill", "pgrep", "omarchy-cmd-present", "omarchy-notification-send"} {
		put(t, filepath.Join(m.bin, n), "#!/bin/bash\nexit 1\n")
	}
	size, err := filepath.Abs(filepath.Join(repo, "bin/omarchy-display-text-size"))
	if err != nil {
		t.Fatal(err)
	}
	m.run(t, "bash", size, "14")
	omarchy := filepath.Join(m.home, ".config/omarchy")
	if _, err := os.Stat(filepath.Join(omarchy, "shell.toml")); err != nil {
		t.Fatalf("the command wrote no shell.toml, so this proves nothing: %v", err)
	}
	for _, f := range []string{
		"language", "camera.conf", "voice.json", "icons/mine/icon.svg", "screensavers/mine/Screensaver.qml",
		"ssh/tailscale-bridges.conf", "git/tailscale-bridges.conf",
	} {
		put(t, filepath.Join(omarchy, f), "x\n")
	}
	if got := added(); len(got) != 0 {
		t.Errorf("the check names settings as new files: %q", got)
	}

	// A file nobody's command writes is still his to be told about.
	put(t, filepath.Join(omarchy, "notes.toml"), "x\n")
	if got := added(); !slices.Equal(got, []string{"new ~/.config/omarchy/notes.toml"}) {
		t.Errorf("a stray file beside them: %q", got)
	}
}
