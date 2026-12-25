package layers

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestDeclaredByNamesTheLayerAndFile(t *testing.T) {
	root := fork(t)
	write(t, filepath.Join(root, "onsen/platforms/x86/packages"), "# x86\nmicrocode\n-nnn\n")
	write(t, filepath.Join(root, "onsen/features/dev/packages"), "rustup\naur:shared\nneovim\nnnn\n")
	write(t, filepath.Join(root, "onsen/features/dev/packages.x86"), "x86-tool\n")
	write(t, filepath.Join(root, "onsen/features/dev/packages.aarch64"), "arm-tool\n")
	write(t, filepath.Join(root, "onsen/features/apps/packages"), "shared\nlocal:handmade\nshared # again\n")
	write(t, filepath.Join(root, "onsen/hosts/box/packages"), "-rustup\n")
	s := open(t, root)
	base := Source{Layer: "base", File: "default/onsen/packages"}
	dev := Source{Layer: "features/dev", File: "onsen/features/dev/packages"}
	apps := Source{Layer: "features/apps", File: "onsen/features/apps/packages"}
	for name, want := range map[string][]Source{
		"bat-extras": {base},
		"neovim":     {base, dev}, // the same line twice: both files
		"nnn":        {dev},       // removed first, then declared
		"microcode":  {{Layer: "platforms/x86", File: "onsen/platforms/x86/packages"}},
		"x86-tool":   {{Layer: "features/dev", File: "onsen/features/dev/packages.x86"}},
		"shared":     {apps}, // the later line is another kind, and wins
		"handmade":   {apps},
		"rustup":     nil, // a later layer takes it away
		"arm-tool":   nil, // not this platform's
		"steam":      nil, // nobody's
	} {
		got, err := s.DeclaredBy(name)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: declared by %v, want %v", name, got, want)
		}
	}
}
