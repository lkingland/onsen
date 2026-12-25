// Package layers composes one machine's tree from the fork's layers.
//
// A machine's result is the base (the fork's tree as it is), then its
// platform's layer, then each feature its host switches on, in the host's
// order, then the host's own layer:
//
//	onsen/platforms/<platform>/{packages,services,drift-ignore,tree/}
//	onsen/features/<name>/{about,packages,services,drift-ignore,tree/}
//	onsen/hosts/<name>/{host,packages,services,drift-ignore,tree/}
//
// Every part is optional except a feature's about (one line: what the
// feature is) and a host's host file. A layer's tree/ mirrors the repo root;
// a file there replaces the same path from an earlier layer, whole, except
// under onsen/, default/onsen/ and install/, which a tree may not hold. Its
// lists add to the base's (default/onsen/packages, services, drift-ignore),
// and any list may have a sibling named <list>.<platform>, read only on that
// platform.
//
// The host file is in the line format of default/onsen/services: "#"
// starts a comment, and each line is "lead" or "feature <name>". The order
// of the feature lines is the order the features apply.
package layers

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/lkingland/onsen/internal/packages"
)

// dir is the top-level directory the layers live in. Upstream never
// touches it, so a rebase never conflicts there.
const dir = "onsen"

// kinds are the directories under dir that hold layers. They are removed
// from a composed tree, so a machine's package carries no other machine's
// details.
var kinds = []string{"platforms", "features", "hosts"}

// baseList is where the base keeps the list name (packages, services,
// drift-ignore): default/onsen/<name>.
func baseList(name string) string { return filepath.Join("default/onsen", name) }

// A name is one path component: a host, a feature, or a platform.
var nameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

func checkName(kind, name string) error {
	if !nameRE.MatchString(name) {
		return fmt.Errorf("%s %q is not a name (letters, digits, - and _)", kind, name)
	}
	return nil
}

// Host is a host file, read.
type Host struct {
	Name     string
	Lead     bool     // the machine that rebases, pushes, and makes new hosts
	Features []string // in the order they apply
}

// Layer is one layer of a stack.
type Layer struct {
	Name string // "base", "platforms/x86", "features/dev", "hosts/aurora"
	Dir  string // the layer's directory; "" for the base
}

// Stack is one machine's layers over one tree: the fork's checkout, or a
// commit's archive unpacked.
type Stack struct {
	Root     string
	Host     Host
	Platform string
	Layers   []Layer // the base first
}

// Open reads host's host file under root and gives its stack on platform.
func Open(root, host, platform string) (*Stack, error) {
	if err := checkName("host", host); err != nil {
		return nil, err
	}
	if err := checkName("platform", platform); err != nil {
		return nil, err
	}
	h, err := readHost(root, host)
	if err != nil {
		return nil, err
	}
	s := &Stack{Root: root, Host: h, Platform: platform, Layers: []Layer{{Name: "base"}}}
	add := func(name string) {
		s.Layers = append(s.Layers, Layer{Name: name, Dir: filepath.Join(root, dir, name)})
	}
	// A platform with no directory is an empty layer.
	add("platforms/" + platform)
	for _, f := range h.Features {
		add("features/" + f)
	}
	add("hosts/" + host)
	if err := s.checkTrees(); err != nil {
		return nil, err
	}
	return s, nil
}

// baseOnly is what a layer's tree/ may not hold: the layers themselves
// (onsen/), the lists (default/onsen/), and Quattro's install lists
// (install/). The lists are read from the base alone, so a layer's copy
// would ship and never be read. The keys are disjoint by path component,
// so a path matches at most one.
var baseOnly = map[string]string{
	dir:             "where the layers live",
	"default/onsen": "the lists, read from the base alone",
	"install":       "Quattro's install lists, read from the base alone",
}

// checkTrees refuses a layer whose tree/ holds a baseOnly path, naming it.
func (s *Stack) checkTrees() error {
	return s.entries(func(l Layer, rel string, d fs.DirEntry) error {
		for b, what := range baseOnly {
			if rel == b || strings.HasPrefix(rel, b+string(filepath.Separator)) {
				return fmt.Errorf("%s: a layer's tree may not hold %s/ (%s)", s.rel(filepath.Join(l.tree(), b)), b, what)
			}
		}
		return nil
	})
}

// NoHostError is a host the fork has no directory for: a machine that is new
// to the edition, or a name mistyped.
type NoHostError struct {
	Name string
	Dir  string // the directory that is missing, relative to the root
}

func (e *NoHostError) Error() string { return fmt.Sprintf("no host %q: %s is missing", e.Name, e.Dir) }

// CheckHosts is an error if any host's file under root cannot be read.
func CheckHosts(root string) error {
	entries, err := os.ReadDir(filepath.Join(root, dir, "hosts"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var bad []error
	for _, e := range entries {
		if e.IsDir() {
			_, err := readHost(root, e.Name())
			bad = append(bad, err)
		}
	}
	return errors.Join(bad...)
}

// SaysLead reports whether a host's file has a lead line, whatever else in
// it cannot be read.
func SaysLead(root, name string) bool {
	data, err := os.ReadFile(filepath.Join(root, dir, "hosts", name, "host"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		if strings.TrimSpace(line) == "lead" {
			return true
		}
	}
	return false
}

// readHost reads onsen/hosts/<name>/host. Every error names the file and
// the line.
func readHost(root, name string) (Host, error) {
	hdir := filepath.Join(dir, "hosts", name)
	if info, err := os.Stat(filepath.Join(root, hdir)); err != nil || !info.IsDir() {
		return Host{}, &NoHostError{Name: name, Dir: hdir}
	}
	rel := filepath.Join(hdir, "host")
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Host{}, fmt.Errorf("host %q has no host file: %s is missing", name, rel)
		}
		return Host{}, err
	}
	h := Host{Name: name}
	seen := map[string]int{}
	lead := 0
	for i, line := range strings.Split(string(data), "\n") {
		n := i + 1
		bad := func(format string, args ...any) error {
			return fmt.Errorf("%s:%d: %s", rel, n, fmt.Sprintf(format, args...))
		}
		if c := strings.IndexByte(line, '#'); c >= 0 {
			line = line[:c]
		}
		fields := strings.Fields(line)
		switch {
		case len(fields) == 0:
		case fields[0] == "lead" && len(fields) == 1:
			if lead > 0 {
				return Host{}, bad("a second lead (the first is on line %d)", lead)
			}
			lead = n
			h.Lead = true
		case fields[0] == "feature" && len(fields) == 2:
			f := fields[1]
			if err := checkName("feature", f); err != nil {
				return Host{}, bad("%v", err)
			}
			if first, ok := seen[f]; ok {
				return Host{}, bad("feature %s is named twice (first on line %d)", f, first)
			}
			fdir := filepath.Join(dir, "features", f)
			if info, err := os.Stat(filepath.Join(root, fdir)); err != nil || !info.IsDir() {
				return Host{}, bad("feature %s has no directory %s", f, fdir)
			}
			if _, err := os.Stat(filepath.Join(root, fdir, "about")); err != nil {
				return Host{}, bad("feature %s has no about: %s is missing", f, filepath.Join(fdir, "about"))
			}
			seen[f] = n
			h.Features = append(h.Features, f)
		default:
			return Host{}, bad("%q is not \"lead\" or \"feature <name>\"", strings.TrimSpace(line))
		}
	}
	return h, nil
}

// Names is the stack's layers by name, the base first.
func (s *Stack) Names() []string {
	out := make([]string, len(s.Layers))
	for i, l := range s.Layers {
		out[i] = l.Name
	}
	return out
}

// files is the list name as each layer carries it, in stack order: the base
// file, always, then each layer's file and its platform sibling that
// exist. by[i] is the files of s.Layers[i].
func (s *Stack) files(name string) (by [][]string) {
	by = make([][]string, len(s.Layers))
	by[0] = []string{filepath.Join(s.Root, baseList(name))}
	for i, l := range s.Layers[1:] {
		for _, f := range []string{name, name + "." + s.Platform} {
			p := filepath.Join(l.Dir, f)
			if _, err := os.Stat(p); err == nil {
				by[i+1] = append(by[i+1], p)
			}
		}
	}
	return by
}

// Files is the list name's files in stack order. The base file is named
// even when it is missing: what a missing base list means is its reader's
// to say. Lines add up across them.
func (s *Stack) Files(name string) []string {
	var out []string
	for _, fs := range s.files(name) {
		out = append(out, fs...)
	}
	return out
}

// bare is a package line's name without its "-", "aur:" or "local:".
func bare(line string) string {
	line = strings.TrimPrefix(line, "-")
	for _, p := range []string{"aur:", "local:"} {
		line = strings.TrimPrefix(line, p)
	}
	return line
}

// Source is where a package line is declared.
type Source struct {
	Layer string // the layer's name, as in Layer.Name
	File  string // the list file, relative to the stack's root
}

func (s Source) String() string { return s.Layer + ", " + s.File }

// declared is a package name's line as composed, and each file that
// declares that same line.
type declared struct {
	line string
	by   []Source
}

// Packages is the declared package lines composed, sorted: each a
// package, "aur:<name>", "local:<name>", or "-<name>" for one taken away.
// A later layer wins over an earlier one: a "-name" cancels an earlier
// declaration of name, and a declaration cancels an earlier "-name". The
// same name declared and removed in one layer (its file and its platform
// sibling together) is an error.
func (s *Stack) Packages() ([]string, error) {
	final, err := s.declarations()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(final))
	for _, d := range final {
		out = append(out, d.line)
	}
	sort.Strings(out)
	return out, nil
}

// DeclaredBy is every file that declares the package name (without its
// "aur:" or "local:"), in stack order: none when no layer does, or when a
// later layer takes it away.
func (s *Stack) DeclaredBy(name string) ([]Source, error) {
	final, err := s.declarations()
	if err != nil {
		return nil, err
	}
	d, ok := final[name]
	if !ok || strings.HasPrefix(d.line, "-") {
		return nil, nil
	}
	return d.by, nil
}

// declarations composes the package lists, by bare name: the rule Packages
// states.
func (s *Stack) declarations() (map[string]declared, error) {
	final := map[string]declared{}
	for i, files := range s.files("packages") {
		layer := map[string]string{}
		for _, path := range files {
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			// Line numbers for the error: Names drops comments and
			// blanks, so the lines are read here one by one.
			for n, raw := range strings.Split(string(data), "\n") {
				names := packages.Names(raw)
				if len(names) == 0 {
					continue
				}
				line := names[0]
				b := bare(line)
				if prev, ok := layer[b]; ok && strings.HasPrefix(prev, "-") != strings.HasPrefix(line, "-") {
					return nil, fmt.Errorf("%s:%d: %s is both declared and removed in this layer", s.rel(path), n+1, b)
				}
				layer[b] = line
				d := final[b]
				if d.line != line {
					d = declared{line: line}
				}
				src := Source{Layer: s.Layers[i].Name, File: s.rel(path)}
				if len(d.by) == 0 || d.by[len(d.by)-1] != src {
					d.by = append(d.by, src)
				}
				final[b] = d
			}
		}
	}
	return final, nil
}

// rel is path relative to the stack's root, for messages.
func (s *Stack) rel(path string) string {
	if r, err := filepath.Rel(s.Root, path); err == nil {
		return r
	}
	return path
}

func (l Layer) tree() string { return filepath.Join(l.Dir, "tree") }

// Path is the file on disk that wins for the repo-relative path rel, a
// file or a directory: the last layer whose tree/ holds it, else the base's.
func (s *Stack) Path(rel string) string {
	for i := len(s.Layers) - 1; i > 0; i-- {
		p := filepath.Join(s.Layers[i].tree(), rel)
		if _, err := os.Lstat(p); err == nil {
			return p
		}
	}
	return filepath.Join(s.Root, rel)
}

// Override is a path that more than one layer holds; the last of Layers
// wins.
type Override struct {
	Path   string
	Layers []string // the layers that hold it, in stack order
}

// entries is every file and link in each layer's tree/, by layer, as
// repo-relative paths. A link to a directory is a link: it is not followed.
func (s *Stack) entries(each func(l Layer, rel string, d fs.DirEntry) error) error {
	for _, l := range s.Layers[1:] {
		root := l.tree()
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && path == root {
				return fs.SkipDir
			}
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil || rel == "." {
				return err
			}
			return each(l, rel, d)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Tree is every repo-relative path any layer's tree/ holds a file or link
// at, sorted: what a later layer adds or replaces.
func (s *Stack) Tree() ([]string, error) {
	seen := map[string]bool{}
	err := s.entries(func(_ Layer, rel string, d fs.DirEntry) error {
		if !d.IsDir() {
			seen[rel] = true
		}
		return nil
	})
	out := make([]string, 0, len(seen))
	for rel := range seen {
		out = append(out, rel)
	}
	sort.Strings(out)
	return out, err
}

// AllTrees is every repo-relative path that any layer under root carries,
// whichever machine it is for, sorted by path, with the layers that do.
func AllTrees(root string) ([]Override, error) {
	all := &Stack{Root: root, Layers: []Layer{{Name: "base"}}}
	for _, kind := range kinds {
		entries, err := os.ReadDir(filepath.Join(root, dir, kind))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() {
				all.Layers = append(all.Layers, Layer{Name: kind + "/" + e.Name(), Dir: filepath.Join(root, dir, kind, e.Name())})
			}
		}
	}
	holders := map[string][]string{}
	err := all.entries(func(l Layer, rel string, d fs.DirEntry) error {
		if !d.IsDir() {
			holders[rel] = append(holders[rel], l.Name)
		}
		return nil
	})
	out := make([]Override, 0, len(holders))
	for rel, names := range holders {
		out = append(out, Override{Path: rel, Layers: names})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}

// Overrides is every path where a later layer replaces an earlier one's
// file or the base's, sorted by path.
func (s *Stack) Overrides() ([]Override, error) {
	paths, err := s.Tree()
	if err != nil {
		return nil, err
	}
	var out []Override
	for _, rel := range paths {
		var holders []string
		if info, err := os.Lstat(filepath.Join(s.Root, rel)); err == nil && !info.IsDir() {
			holders = append(holders, "base")
		}
		for _, l := range s.Layers[1:] {
			if info, err := os.Lstat(filepath.Join(l.tree(), rel)); err == nil && !info.IsDir() {
				holders = append(holders, l.Name)
			}
		}
		if len(holders) > 1 {
			out = append(out, Override{Path: rel, Layers: holders})
		}
	}
	return out, nil
}

// Materialize composes the stack in place, over a tree that is a commit's
// archive unpacked: each layer's tree/ is copied onto the root in stack
// order (whole files; a link stays a link; modes kept), then
// onsen/platforms, onsen/features and onsen/hosts are removed, and onsen/
// itself if that leaves it empty. It is only for a scratch unpack: a root
// that is a checkout (it has .jj or .git) is refused, so the layers are
// never stripped from a working copy.
func (s *Stack) Materialize() error {
	for _, vcs := range []string{".jj", ".git"} {
		if _, err := os.Lstat(filepath.Join(s.Root, vcs)); err == nil {
			return fmt.Errorf("%s is a checkout, not an unpacked archive: it is never composed in place", s.Root)
		}
	}
	// Checked again, and before anything is written: the trees may have
	// changed since Open.
	if err := s.checkTrees(); err != nil {
		return err
	}
	err := s.entries(func(l Layer, rel string, d fs.DirEntry) error {
		return place(filepath.Join(l.tree(), rel), filepath.Join(s.Root, rel), d)
	})
	if err != nil {
		return err
	}
	for _, k := range kinds {
		if err := os.RemoveAll(filepath.Join(s.Root, dir, k)); err != nil {
			return err
		}
	}
	top := filepath.Join(s.Root, dir)
	if entries, err := os.ReadDir(top); err == nil && len(entries) == 0 {
		return os.Remove(top)
	}
	return nil
}

// place puts the layer's entry src at dest. dest is looked at with Lstat
// and removed first, never written through: a base link where a layer has
// a file (a dangling one included) is replaced by the file, not used to
// write the link's target, and a base link where a layer has a directory
// is refused, never descended into.
func place(src, dest string, d fs.DirEntry) error {
	info, err := os.Lstat(dest)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if d.IsDir() {
		if exists && info.IsDir() {
			return nil
		}
		if exists && info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s: a layer has a directory where the tree has a link", dest)
		}
		if exists {
			return fmt.Errorf("%s: a layer has a directory where the tree has a file", dest)
		}
		return os.Mkdir(dest, 0o755)
	}
	if exists && info.IsDir() {
		return fmt.Errorf("%s: a layer has a file where the tree has a directory", dest)
	}
	if exists {
		if err := os.Remove(dest); err != nil {
			return err
		}
	}
	srcInfo, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case srcInfo.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dest)
	case srcInfo.Mode().IsRegular():
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := os.WriteFile(dest, data, srcInfo.Mode().Perm()); err != nil {
			return err
		}
		// WriteFile's mode is cut by the umask.
		return os.Chmod(dest, srcInfo.Mode().Perm())
	default:
		return fmt.Errorf("%s is neither a file, a link, nor a directory", src)
	}
}
