package packages

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// repo is the fork's own tree, which these tests run inside.
const repo = "../.."

var armPlatforms = []string{"aarch64", "aarch64-apple", "aarch64-qualcomm", "aarch64-n1x", "aarch64-gb10"}

func quattroNames(t *testing.T, platform, dir string) []string {
	t.Helper()
	s, err := FromLines(nil, platform, dir)
	if err != nil {
		t.Fatal(err)
	}
	return s.Quattro
}

func listNames(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, "install", name+".packages"))
	if err != nil {
		t.Fatal(err)
	}
	return Names(string(data))
}

// On ARM, what Quattro's lists allow is what upstream's own script prints
// for the platform, plus the installer's list for ARM. The script is run,
// not copied, so a change of its rule in a rebase is red here. It only reads
// the lists: named a platform, it asks nothing of the machine.
func TestARMListsMatchUpstreamsScript(t *testing.T) {
	root, err := filepath.Abs(repo)
	if err != nil {
		t.Fatal(err)
	}
	x86Only := map[string]bool{}
	for _, n := range listNames(t, "omarchy-x86_64-only") {
		x86Only[n] = true
	}
	for _, platform := range armPlatforms {
		t.Run(platform, func(t *testing.T) {
			cmd := exec.Command("bash", filepath.Join(root, "bin/omarchy-pkg-defaults"), platform)
			cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "OMARCHY_PATH=" + root}
			out, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Fields(string(out))
			if len(want) == 0 {
				t.Fatal("the script printed nothing")
			}
			for _, n := range listNames(t, "omarchy-other-aarch64") {
				if !x86Only[n] && !(platform == "aarch64-apple" && n == "omarchy-boot-secure") {
					want = append(want, n)
				}
			}
			if got := quattroNames(t, platform, filepath.Join(root, "install")); !reflect.DeepEqual(got, uniq(want)) {
				t.Errorf("allowed %q\nwant %q", got, uniq(want))
			}
		})
	}
}

// On x86 the allowed names are the three lists whole, as they were before
// onsen knew another platform.
func TestX86ListsAreTheThreeWhole(t *testing.T) {
	var want []string
	for _, l := range []string{"omarchy-base", "omarchy-x86_64-only", "omarchy-other"} {
		want = append(want, listNames(t, l)...)
	}
	if got := quattroNames(t, "x86", filepath.Join(repo, "install")); !reflect.DeepEqual(got, uniq(want)) {
		t.Errorf("allowed %q\nwant %q", got, uniq(want))
	}
}

// The names left out are left out of every list, the installer's included,
// and a list the platform does not read adds nothing.
func TestARMLeavesOutX86Names(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"omarchy-base":          "hyprland\nspotify\nomarchy-boot-secure\n",
		"omarchy-x86_64-only":   "spotify\nintel-ucode\n",
		"omarchy-other":         "linux-omarchy\n",
		"omarchy-aarch64":       "arm-tool\n",
		"omarchy-aarch64-apple": "asahi-tool\n",
		"omarchy-other-aarch64": "linux-aarch64\nintel-ucode\n",
	} {
		write(t, filepath.Join(dir, name+".packages"), body)
	}
	for platform, want := range map[string][]string{
		"aarch64":       {"arm-tool", "hyprland", "linux-aarch64", "omarchy-boot-secure"},
		"aarch64-apple": {"arm-tool", "asahi-tool", "hyprland", "linux-aarch64"},
		"aarch64-gb10":  {"arm-tool", "hyprland", "linux-aarch64", "omarchy-boot-secure"},
	} {
		if got := quattroNames(t, platform, dir); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: allowed %q, want %q", platform, got, want)
		}
	}
}

func TestAnUnknownPlatformHasNoLists(t *testing.T) {
	for _, platform := range []string{"", "riscv64", "apple-silicon"} {
		if _, err := FromLines(nil, platform, filepath.Join(repo, "install")); err == nil || !strings.Contains(err.Error(), `"`+platform+`"`) {
			t.Errorf("%q: err %v, want the platform named", platform, err)
		}
	}
}
