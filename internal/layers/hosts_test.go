package layers_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lkingland/onsen/internal/layers"
	"github.com/lkingland/onsen/internal/services"
	"github.com/lkingland/onsen/internal/skel"
)

// repo is the fork's own tree, which this test runs inside.
const repo = "../.."

// standingPlatforms are the platforms every real host is composed for:
// aurora's, and the Mac's that nimbus is.
var standingPlatforms = []string{"x86", "aarch64-apple"}

// Every host the fork carries composes on every standing platform: its
// stack opens (the trees hold nothing only the base is read for), its
// packages merge with no contradiction, its services and drift-ignore
// lists read, and its overrides list builds. It keeps a later edit to any
// layer honest.
func TestEveryRealHostComposes(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(repo, "onsen/hosts"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no hosts under onsen/hosts")
	}
	for _, e := range entries {
		for _, platform := range standingPlatforms {
			t.Run(e.Name()+"/"+platform, func(t *testing.T) {
				s, err := layers.Open(repo, e.Name(), platform)
				if err != nil {
					t.Fatal(err)
				}
				pkgs, err := s.Packages()
				if err != nil {
					t.Fatal(err)
				}
				if len(pkgs) == 0 {
					t.Error("no packages")
				}
				if _, err := services.Read(s.Files("services")...); err != nil {
					t.Error(err)
				}
				if _, err := skel.ReadIgnore(s.Files("drift-ignore")...); err != nil {
					t.Error(err)
				}
				if _, err := s.Overrides(); err != nil {
					t.Error(err)
				}
			})
		}
	}
}
