package layers

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Feature is one feature the fork offers.
type Feature struct {
	Name  string
	About string // its about line: what it is
}

// Features is every feature under root, by name.
func Features(root string) ([]Feature, error) {
	entries, err := os.ReadDir(filepath.Join(root, dir, "features"))
	if err != nil {
		return nil, err
	}
	var out []Feature
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		about, err := os.ReadFile(filepath.Join(root, dir, "features", e.Name(), "about"))
		if err != nil {
			return nil, err
		}
		out = append(out, Feature{Name: e.Name(), About: strings.TrimSpace(string(about))})
	}
	return out, nil
}

// Leads is each host under root whose host file says lead. It answers where
// a command should run instead, so a host that does not read is passed over.
func Leads(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, dir, "hosts"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if h, err := readHost(root, e.Name()); err == nil && h.Lead {
			out = append(out, h.Name)
		}
	}
	return out, nil
}

// HostFile is a host's host file, relative to the root.
func HostFile(name string) string { return filepath.Join(dir, "hosts", name, "host") }

// CheckNewHost refuses a name that is not one, or that a host already has.
func CheckNewHost(root, name string) error {
	if err := checkName("host", name); err != nil {
		return err
	}
	hdir := filepath.Dir(HostFile(name))
	if _, err := os.Lstat(filepath.Join(root, hdir)); err == nil {
		return fmt.Errorf("host %q is taken: %s exists", name, hdir)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// CheckFeatures refuses a feature the fork does not have, or one named
// twice.
func CheckFeatures(have []Feature, want []string) error {
	known := map[string]bool{}
	var names []string
	for _, f := range have {
		known[f.Name] = true
		names = append(names, f.Name)
	}
	seen := map[string]bool{}
	for _, f := range want {
		if !known[f] {
			return fmt.Errorf("no feature %q (there are: %s)", f, strings.Join(names, ", "))
		}
		if seen[f] {
			return fmt.Errorf("feature %s is named twice", f)
		}
		seen[f] = true
	}
	return nil
}

// WriteHost writes a new host's host file, switching on features in that
// order. It writes nothing when the name or a feature is refused.
func WriteHost(root, name string, features []string) error {
	if err := CheckNewHost(root, name); err != nil {
		return err
	}
	have, err := Features(root)
	if err != nil {
		return err
	}
	if err := CheckFeatures(have, features); err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", name)
	if len(features) > 0 {
		b.WriteString("\n# Features, in the order they apply.\n")
	}
	for _, f := range features {
		fmt.Fprintf(&b, "feature %s\n", f)
	}
	path := filepath.Join(root, HostFile(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}
