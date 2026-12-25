package channel

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repo is the fork's own tree, which these tests run inside.
const repo = "../.."

// Templates is upstream's omarchy_pacman_templates. That function is run
// here, not copied: sourcing its file only defines functions.
func TestTemplatesMatchUpstreamsHelper(t *testing.T) {
	helper, err := filepath.Abs(filepath.Join(repo, "install/helpers/pacman.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, platform := range []string{"x86", "aarch64", "aarch64-apple", "aarch64-qualcomm", "aarch64-n1x", "aarch64-gb10", "riscv64", ""} {
		cmd := exec.Command("bash", "-c", `source "$1" && omarchy_pacman_templates "$2"`, "bash", helper, platform)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "OMARCHY_PATH=/fork"}
		out, scriptErr := cmd.Output()
		if _, ran := scriptErr.(*exec.ExitError); scriptErr != nil && !ran {
			t.Fatal(scriptErr)
		}
		got, err := Templates(platform)
		if (err != nil) != (scriptErr != nil) {
			t.Errorf("%q: err %v, upstream's %v", platform, err, scriptErr)
			continue
		}
		if err != nil {
			if !strings.Contains(err.Error(), `"`+platform+`"`) {
				t.Errorf("%q: the error does not name it: %v", platform, err)
			}
			continue
		}
		if want := strings.TrimSpace(string(out)); "/fork/"+got != want {
			t.Errorf("%q: %s, upstream has %s", platform, got, want)
		}
		for _, name := range []string{"pacman-edge.conf", "mirrorlist-edge"} {
			if _, err := os.Stat(filepath.Join(repo, got, name)); err != nil {
				t.Errorf("%q: %v", platform, err)
			}
		}
	}
}

const edgeBlock = `# Onsen edition: this machine's own build of omarchy-dev and
# omarchy-settings-dev, published by onsen update. It comes first, so these
# two packages come from here and everything else from [omarchy] below.
[onsen]
SigLevel = Required DatabaseRequired
Server = file:///var/lib/omarchy-onsen

`

// Upstream's tools copy a template whole over pacman.conf, so each edge
// template has to carry [onsen] itself, first, once, and otherwise be
// upstream's file. Upstream's is read at the commit this tree is based on,
// so a fetch that has not been rebased onto yet is not a difference.
func TestEdgeTemplatesAreUpstreamsPlusOnsen(t *testing.T) {
	git := func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).Output()
		return string(out), err
	}
	base, baseErr := git("merge-base", "HEAD", "refs/remotes/upstream/quattro")
	// What the edition put in each file: x86's has a blank line before the
	// block too, since upstream's comment sits right above [omarchy].
	for dir, added := range map[string]string{
		"default/pacman":               "\n" + edgeBlock,
		"default/pacman/aarch64":       edgeBlock,
		"default/pacman/aarch64-apple": edgeBlock,
	} {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			path := dir + "/pacman-edge.conf"
			ours := read(t, filepath.Join(repo, path))
			if n := strings.Count(ours, "[onsen]"); n != 1 || strings.Count(ours, edgeBlock) != 1 {
				t.Fatalf("[onsen] is there %d times, or its block differs:\n%s", n, ours)
			}
			if Reorder(ours, "onsen") != ours {
				t.Error("[onsen] is not the first repository")
			}
			if baseErr != nil {
				t.Skipf("no upstream/quattro to compare with: %v", baseErr)
			}
			upstream, err := git("show", strings.TrimSpace(base)+":"+path)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Replace(ours, added, "", 1); got != upstream {
				t.Errorf("without [onsen] it is not upstream's file:\n%s", got)
			}
		})
	}
}
