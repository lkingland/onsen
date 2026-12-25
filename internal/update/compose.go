package update

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"

	"github.com/lkingland/onsen/internal/build"
	"github.com/lkingland/onsen/internal/layers"
	"github.com/lkingland/onsen/internal/services"
	"github.com/lkingland/onsen/internal/skel"
)

// ComposeOptions is what onsen compose looks at.
type ComposeOptions struct {
	// Platform composes for another machine's platform; "" is this one's.
	Platform string
	// Commit reads everything from that commit's archive, the host file
	// included, never from the working copy; "" reads the working copy,
	// or with Out the bookmark.
	Commit string
	// Out writes the composed tree there (absent or empty) instead of
	// printing the composition.
	Out string
}

// Compose prints a machine's composition of the fork, or with Out writes
// its composed tree. It changes nothing else, and needs neither sudo nor
// the card: the archive is git's, and jj never snapshots.
func (u *Updater) Compose(ctx context.Context, o ComposeOptions) error {
	host, err := u.hostName()
	if err != nil {
		return err
	}
	platform := o.Platform
	if platform == "" {
		if platform, err = Platform(ctx, u.Run); err != nil {
			return err
		}
	}
	if o.Commit == "" && o.Out == "" {
		stack, err := layers.Open(u.Fork, host, platform)
		if err != nil {
			return fmt.Errorf("%s: %w", u.Fork, missingHost(err))
		}
		return u.printComposition(stack)
	}

	rev := o.Commit
	if rev == "" {
		rev = u.Bookmark
	}
	f := u.fork()
	commit, err := f.Resolve(ctx, rev)
	if err != nil {
		return err
	}
	dir := o.Out
	if dir == "" {
		if dir, err = os.MkdirTemp("", "onsen-compose."); err != nil {
			return err
		}
		defer os.RemoveAll(dir)
	} else if err := emptyDir(dir); err != nil {
		return err
	}
	stack, err := build.Unpack(ctx, u.Run, f, commit, host, platform, dir)
	if err != nil {
		return fmt.Errorf("%s: %w", rev, missingHost(err))
	}
	if o.Out == "" {
		return u.printComposition(stack)
	}
	if err := stack.Materialize(); err != nil {
		return err
	}
	fmt.Fprintf(u.Out, "Composed %s (%s) for %s on %s into %s.\n", rev, commit[:min(12, len(commit))], host, platform, dir)
	return nil
}

// hostName is the host this machine composes: Host, else /etc/hostname.
func (u *Updater) hostName() (string, error) {
	if u.Host != "" {
		return u.Host, nil
	}
	data, err := os.ReadFile(u.HostnameFile)
	if err != nil {
		return "", fmt.Errorf("which host this is: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

// emptyDir makes dir, or checks that it is an empty directory.
func emptyDir(dir string) error {
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return os.MkdirAll(dir, 0o755)
	case err != nil:
		return err
	case len(entries) > 0:
		return fmt.Errorf("%s is not empty", dir)
	}
	return nil
}

// printComposition writes the stack as onsen compose shows it: one fact
// per line, each section sorted, so two runs diff cleanly.
func (u *Updater) printComposition(s *layers.Stack) error {
	pkgs, err := s.Packages()
	if err != nil {
		return err
	}
	svcs, err := services.Read(s.Files("services")...)
	if err != nil {
		return err
	}
	ignore, err := skel.ReadIgnore(s.Files("drift-ignore")...)
	if err != nil {
		return err
	}
	overrides, err := s.Overrides()
	if err != nil {
		return err
	}
	var lines []string
	add := func(kind string, items []string) {
		items = sortedUnique(items)
		for _, it := range items {
			lines = append(lines, kind+" "+it)
		}
	}
	lines = append(lines, "host "+s.Host.Name, "platform "+s.Platform)
	for _, l := range s.Names() {
		lines = append(lines, "layer "+l)
	}
	var declared, removed []string
	for _, p := range pkgs {
		if name, ok := strings.CutPrefix(p, "-"); ok {
			removed = append(removed, name)
		} else {
			declared = append(declared, p)
		}
	}
	add("package", declared)
	add("remove", removed)
	var units []string
	for _, sv := range svcs {
		kind := "system"
		if sv.User {
			kind = "user"
		}
		units = append(units, kind+" "+sv.Unit)
	}
	add("service", units)
	add("ignore", ignore)
	for _, o := range overrides {
		lines = append(lines, "override "+o.Path+" "+strings.Join(o.Layers, " "))
	}
	for _, l := range lines {
		fmt.Fprintln(u.Out, l)
	}
	return nil
}

func sortedUnique(items []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, it := range items {
		if !seen[it] {
			seen[it] = true
			out = append(out, it)
		}
	}
	sort.Strings(out)
	return out
}
