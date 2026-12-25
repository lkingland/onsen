// Package packages keeps this machine's packages to the declared set in
// default/onsen/packages and the machine's layers' lists (package layers).
//
// The declared set is that list plus the edition's own two packages. A line
// is a repository package, "aur:<name>" for one built from the AUR with yay,
// "local:<name>" for one built and installed by hand from its own checkout
// (declared, so it is not drift; never installed from here, and named when
// it is missing), or "-<name>" for one the edition takes away. Quattro's
// install lists for the machine's platform (quattro) are what the installer
// chose from: allowed, never installed from here, because most of their
// driver lines are for other hardware.
//
// Quattro's lists are read from the fork's checkout and from the installed
// copy (/usr/share/omarchy/install): between a rebase and the update that
// installs it the two can differ, and a package either allows is not drift.
package packages

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/lkingland/onsen/internal/run"
)

// Ours are the edition's own packages, always declared.
var Ours = []string{"omarchy-dev", "omarchy-settings-dev"}

// Replaced are the stock packages ours conflict with. A fresh install has
// them; the run that installs ours removes them, so they are not drift.
var Replaced = []string{"omarchy", "omarchy-settings"}

// quattroLists is which of Quattro's install lists (file names without
// .packages) allow a package on platform, and which names it leaves out: the
// lists in without, and the names in drop. On x86 it is three lists whole:
// the base, what only x86_64 builds, and "other", the packages upstream's
// installer and hardware scripts pick from. On ARM it is what upstream's
// bin/omarchy-pkg-defaults prints for the platform, plus ARM's own "other"
// list. A platform it does not know is an error, never a guess.
func quattroLists(platform string) (lists, without, drop []string, err error) {
	switch platform {
	case "x86":
		return []string{"omarchy-base", "omarchy-x86_64-only", "omarchy-other"}, nil, nil, nil
	case "aarch64":
		lists = []string{"omarchy-base", "omarchy-aarch64"}
	case "aarch64-apple", "aarch64-qualcomm", "aarch64-n1x", "aarch64-gb10":
		lists = []string{"omarchy-base", "omarchy-aarch64", "omarchy-" + platform}
	default:
		return nil, nil, nil, fmt.Errorf("Quattro's install lists for platform %q are not known", platform)
	}
	if platform == "aarch64-apple" {
		drop = []string{"omarchy-boot-secure"} // Macs boot through m1n1
	}
	return append(lists, "omarchy-other-aarch64"), []string{"omarchy-x86_64-only"}, drop, nil
}

// quattro is every name Quattro's lists in dir allow on platform. A list
// that is not there adds nothing: a platform with nothing to add has none.
func quattro(platform, dir string) ([]string, error) {
	lists, without, drop, err := quattroLists(platform)
	if err != nil {
		return nil, err
	}
	names := func(lists []string) ([]string, error) {
		var out []string
		for _, l := range lists {
			data, err := os.ReadFile(filepath.Join(dir, l+".packages"))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out = append(out, Names(string(data))...)
		}
		return out, nil
	}
	all, err := names(lists)
	if err != nil {
		return nil, err
	}
	left, err := names(without)
	if err != nil {
		return nil, err
	}
	skip := map[string]bool{}
	for _, n := range append(left, drop...) {
		skip[n] = true
	}
	return filter(all, func(n string) bool { return !skip[n] }), nil
}

// Set is the declared set, read from the files.
type Set struct {
	Repo    []string // repository packages
	AUR     []string // aur: packages, without the prefix
	Local   []string // local: packages, without the prefix
	Remove  []string // "-" packages, without the prefix
	Quattro []string // allowed by Quattro's install lists
}

// Names is the first word of each line of a list file, with "#" comments
// and blank lines dropped.
func Names(data string) []string {
	var names []string
	for _, line := range strings.Split(data, "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		if fields := strings.Fields(line); len(fields) > 0 {
			names = append(names, fields[0])
		}
	}
	return names
}

// Read reads the declared list at list and Quattro's lists for platform
// from each of installDirs that has them.
func Read(list, platform string, installDirs ...string) (*Set, error) {
	data, err := os.ReadFile(list)
	if err != nil {
		return nil, err
	}
	return FromLines(Names(string(data)), platform, installDirs...)
}

// FromLines is the declared set of the package lines given (the first
// word of each, as Names gives them; the composition gives a machine's)
// and Quattro's lists for platform from each of installDirs that has them.
func FromLines(lines []string, platform string, installDirs ...string) (*Set, error) {
	s := &Set{}
	for _, name := range lines {
		switch {
		case strings.HasPrefix(name, "-"):
			s.Remove = append(s.Remove, strings.TrimPrefix(name, "-"))
		case strings.HasPrefix(name, "aur:"):
			s.AUR = append(s.AUR, strings.TrimPrefix(name, "aur:"))
		case strings.HasPrefix(name, "local:"):
			s.Local = append(s.Local, strings.TrimPrefix(name, "local:"))
		default:
			s.Repo = append(s.Repo, name)
		}
	}
	for _, dir := range installDirs {
		names, err := quattro(platform, dir)
		if err != nil {
			return nil, err
		}
		s.Quattro = append(s.Quattro, names...)
	}
	s.Repo, s.AUR, s.Local, s.Remove, s.Quattro = uniq(s.Repo), uniq(s.AUR), uniq(s.Local), uniq(s.Remove), uniq(s.Quattro)
	return s, nil
}

// Declared is every package the edition declares: Repo, AUR, Local, and Ours.
func (s *Set) Declared() []string {
	return uniq(append(append(append(append([]string{}, s.Repo...), s.AUR...), s.Local...), Ours...))
}

func uniq(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// Pacman queries and changes the installed packages.
type Pacman struct {
	Run run.Runner
	// Where says where a declared package is declared, for a message about
	// it; nil adds nothing.
	Where func(name string) string
}

// named is names for a message, each with where it is declared.
func (p Pacman) named(names []string) string {
	out := append([]string{}, names...)
	if p.Where != nil {
		for i, n := range out {
			out[i] = n + " (" + p.Where(n) + ")"
		}
	}
	return strings.Join(out, ", ")
}

// unbuilt is each of names that no repository has, as pacman's sync
// databases stand: neither a package there nor a name one provides. Only
// pacman's own "target not found" says so; a question it could not answer is
// an error, never that verdict.
func (p Pacman) unbuilt(ctx context.Context, names []string) ([]string, error) {
	// Not Quiet: pacman's reason belongs on the terminal.
	out, err := p.Run.Output(ctx, run.C("pacman", "-Slq"))
	if err != nil {
		return nil, fmt.Errorf("reading the repositories' packages: %w", err)
	}
	have := map[string]bool{}
	for _, line := range run.Lines(out) {
		have[strings.TrimSpace(line)] = true
	}
	if len(have) == 0 {
		return nil, errors.New("pacman's sync databases are empty; pacman -Sy fills them")
	}
	var unbuilt []string
	for _, n := range names {
		if have[n] {
			continue
		}
		said, err := p.Run.Output(ctx, run.Cmd{
			Name: "pacman", Args: []string{"-Sddp", "--noconfirm", n},
			Env: []string{"LC_ALL=C"}, Said: true,
		})
		switch {
		case err == nil:
		case ctx.Err() != nil:
			return nil, err
		case strings.Contains(said, "target not found: "+n):
			unbuilt = append(unbuilt, n)
		default:
			return nil, fmt.Errorf("asking the repositories for %s: %w: %s", n, err, strings.TrimSpace(said))
		}
	}
	return unbuilt, nil
}

// stillMissing is err from installing names, naming those that did not get
// in and where each is declared.
func (p Pacman) stillMissing(ctx context.Context, names []string, err error) error {
	installed, qerr := p.Installed(ctx)
	if qerr != nil {
		return err
	}
	left := filter(names, func(n string) bool { return !installed[n] })
	if len(left) == 0 {
		return err
	}
	return fmt.Errorf("not installed: %s: %w", p.named(left), err)
}

func (p Pacman) query(ctx context.Context, flags string) (map[string]bool, error) {
	out, err := p.Run.Output(ctx, run.Cmd{Name: "pacman", Args: []string{flags}, Quiet: true})
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, line := range run.Lines(out) {
		set[strings.TrimSpace(line)] = true
	}
	return set, nil
}

// Installed is every installed package.
func (p Pacman) Installed(ctx context.Context) (map[string]bool, error) {
	return p.query(ctx, "-Qq")
}

// Explicit is every explicitly installed package.
func (p Pacman) Explicit(ctx context.Context) (map[string]bool, error) {
	return p.query(ctx, "-Qqe")
}

// Undeclared is each explicitly installed package that neither the declared
// set nor Quattro's lists allow. A package the edition removes, or one ours
// replace, is not drift: the same run removes it.
func (p Pacman) Undeclared(ctx context.Context, s *Set) ([]string, error) {
	explicit, err := p.Explicit(ctx)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, list := range [][]string{s.Quattro, s.Declared(), s.Remove, Replaced} {
		for _, n := range list {
			allowed[n] = true
		}
	}
	var out []string
	for n := range explicit {
		if !allowed[n] {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out, nil
}

func filter(names []string, keep func(string) bool) []string {
	var out []string
	for _, n := range names {
		if keep(n) {
			out = append(out, n)
		}
	}
	return out
}

// Remove uninstalls each "-" package that is installed. It runs before our
// packages go in, because one of these may own a path ours ships.
func (p Pacman) Remove(ctx context.Context, s *Set) error {
	installed, err := p.Installed(ctx)
	if err != nil {
		return err
	}
	gone := filter(s.Remove, func(n string) bool { return installed[n] })
	if len(gone) == 0 {
		return nil
	}
	return p.Run.Run(ctx, run.PacmanTx(append([]string{"-R", "--noconfirm"}, gone...)...))
}

// Mark marks the declared packages that are installed only as dependencies
// explicit, so the update's orphan sweep keeps them (neovim, once
// omarchy-nvim is gone).
func (p Pacman) Mark(ctx context.Context, s *Set) error {
	installed, err := p.Installed(ctx)
	if err != nil {
		return err
	}
	explicit, err := p.Explicit(ctx)
	if err != nil {
		return err
	}
	deps := filter(append(append(append([]string{}, s.Repo...), s.AUR...), s.Local...), func(n string) bool {
		return installed[n] && !explicit[n]
	})
	if len(deps) == 0 {
		return nil
	}
	sort.Strings(deps)
	_, err = p.Run.Output(ctx, run.PacmanTx(append([]string{"-D", "--asexplicit"}, deps...)...))
	return err
}

// Install installs each declared package that is missing, repository
// packages with pacman and aur: packages with yay, then marks as Mark does.
// A repository package no repository has stops it before anything is
// installed, and any failure names each package it is about and where that
// is declared: on a new platform, some of the list may have no build. A
// local: package it cannot install; one that is missing is named, after the
// rest are in.
func (p Pacman) Install(ctx context.Context, s *Set) error {
	installed, err := p.Installed(ctx)
	if err != nil {
		return err
	}
	missing := func(n string) bool { return !installed[n] }
	if need := filter(s.Repo, missing); len(need) > 0 {
		unbuilt, err := p.unbuilt(ctx, need)
		if err != nil {
			return err
		}
		if len(unbuilt) > 0 {
			return fmt.Errorf("no repository of this machine has: %s", p.named(unbuilt))
		}
		if err := p.Run.Run(ctx, run.PacmanTx(append([]string{"-S", "--needed", "--noconfirm"}, need...)...)); err != nil {
			return p.stillMissing(ctx, need, err)
		}
	}
	if need := filter(s.AUR, missing); len(need) > 0 {
		if err := p.Run.Run(ctx, run.C("yay", append([]string{"-S", "--needed", "--noconfirm"}, need...)...)); err != nil {
			return p.stillMissing(ctx, need, err)
		}
	}
	if err := p.Mark(ctx, s); err != nil {
		return err
	}
	if absent := filter(s.Local, missing); len(absent) > 0 {
		return fmt.Errorf("local packages not installed, built by hand from their own checkouts: %s", p.named(absent))
	}
	return nil
}
