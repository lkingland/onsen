package update

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lkingland/onsen/internal/layers"
)

// NewHostOptions is what onsen host new makes.
type NewHostOptions struct {
	Name string
	// Features are the features to switch on, in order; nil asks on In.
	Features []string
	// Platform is the new machine's, for the composition shown; "" is this
	// one's.
	Platform string
	// NoCommit writes the file and stops.
	NoCommit bool
	In       io.Reader
}

// missingHost adds what to do to an error that says the fork has no host by
// this machine's name.
func missingHost(err error) error {
	var none *layers.NoHostError
	if !errors.As(err, &none) {
		return err
	}
	return fmt.Errorf("%w\n    Run onsen host new %s on the lead, then onsen update here", err, none.Name)
}

// NewHost writes a new machine's host file and commits that one file. Only
// the lead makes one: it is the machine whose commits reach the others, so
// a file made anywhere else has no way into the fork.
//
// Everything that can be refused is refused before the file is written.
func (u *Updater) NewHost(ctx context.Context, o NewHostOptions) error {
	self, err := u.hostName()
	if err != nil {
		return err
	}
	platform := o.Platform
	if platform == "" {
		if platform, err = Platform(ctx, u.Run); err != nil {
			return err
		}
	}
	// This machine's stack on the new machine's platform: it says whether
	// this is the lead, and checks the platform's name.
	stack, err := layers.Open(u.Fork, self, platform)
	var none *layers.NoHostError
	if err != nil && !errors.As(err, &none) {
		return fmt.Errorf("%s: %w", u.Fork, err)
	}
	if err != nil || !stack.Host.Lead {
		leads, err := layers.Leads(u.Fork)
		if err != nil {
			return fmt.Errorf("%s: %w", u.Fork, err)
		}
		return fmt.Errorf("%s is not the lead; run onsen host new %s on %s", self, o.Name, strings.Join(leads, " or "))
	}
	if err := layers.CheckNewHost(u.Fork, o.Name); err != nil {
		return err
	}
	have, err := layers.Features(u.Fork)
	if err != nil {
		return err
	}
	unlock, err := u.lock()
	if err != nil {
		return err
	}
	defer unlock()
	f := u.fork()
	onMaster := false
	if !o.NoCommit {
		var published bool
		if onMaster, published, err = f.Position(ctx); err != nil {
			return err
		}
		if published {
			return fmt.Errorf("the working copy is %s itself, or under it, and a commit there would rewrite it; run jj -R %s new %s first", u.Bookmark, u.Fork, u.Bookmark)
		}
	}
	features := o.Features
	if features == nil {
		if features, err = u.askFeatures(ctx, o.Name, have, o.In); err != nil {
			return err
		}
	}
	if err := layers.CheckFeatures(have, features); err != nil {
		return err
	}
	if !o.NoCommit {
		// The new machine reads the bookmark, not this working copy.
		for _, name := range features {
			published, err := f.Published(ctx, filepath.Join("onsen/features", name, "about"))
			if err != nil {
				return err
			}
			if !published {
				return fmt.Errorf("feature %s is not on %s yet, so %s could not use it; commit it there first", name, u.Bookmark, o.Name)
			}
		}
	}

	if err := layers.WriteHost(u.Fork, o.Name, features); err != nil {
		return err
	}
	rel := layers.HostFile(o.Name)
	stack, err = layers.Open(u.Fork, o.Name, platform)
	if err == nil {
		u.say("Wrote %s. On %s, %s will be:", rel, platform, o.Name)
		err = u.printComposition(stack)
	}
	if err != nil {
		// The file is this run's own; a host that does not compose is not left.
		return errors.Join(err, os.RemoveAll(filepath.Dir(filepath.Join(u.Fork, rel))))
	}
	if o.NoCommit {
		u.say("Not committed.")
		return nil
	}
	if err := f.CommitFile(ctx, rel, "onsen: "+o.Name+", a new host"); err != nil {
		// A touch missed, say. With the file gone it can simply be run again.
		return errors.Join(fmt.Errorf("%s was not committed, and is removed again: %w", rel, err),
			os.RemoveAll(filepath.Dir(filepath.Join(u.Fork, rel))))
	}
	c, err := f.Made(ctx, rel)
	if err != nil {
		return fmt.Errorf("%s did not move: %w", u.Bookmark, err)
	}
	if !onMaster {
		u.say("Committed as %s, but not on %s: the working copy is not directly on it. When it is ready:", c.Short(), u.Bookmark)
		fmt.Fprintf(u.Out, "    jj -R %s rebase -r %s -d %s\n", u.Fork, c.Change, u.Bookmark)
		fmt.Fprintf(u.Out, "    jj -R %s bookmark set %s -r %s\n", u.Fork, u.Bookmark, c.Change)
		return nil
	}
	if err := f.Advance(ctx, c); err != nil {
		return fmt.Errorf("%s is committed as %s, but %s did not move to it: %w", rel, c.Short(), u.Bookmark, err)
	}
	u.say("Committed as %s; %s is there now. The next onsen update here pushes it, and then %s can run its first.", c.Short(), u.Bookmark, o.Name)
	return nil
}

// askFeatures lists the features and reads one line: those to switch on.
// Ctrl-C ends the wait; onsen's own handler only cancels ctx.
func (u *Updater) askFeatures(ctx context.Context, name string, have []layers.Feature, in io.Reader) ([]string, error) {
	for i, f := range have {
		fmt.Fprintf(u.Out, "%3d  %-10s %s\n", i+1, f.Name, f.About)
	}
	fmt.Fprintf(u.Out, "Features for %s, by number or name, in the order they apply (Enter for none): ", name)
	var line string
	var err error
	read := make(chan struct{})
	go func() {
		line, err = bufio.NewReader(in).ReadString('\n')
		close(read)
	}()
	select {
	case <-read:
	case <-ctx.Done():
		fmt.Fprintln(u.Out)
		return nil, fmt.Errorf("no features chosen: %w", ctx.Err())
	}
	if err != nil && (!errors.Is(err, io.EOF) || line == "") {
		return nil, fmt.Errorf("no features chosen: %w", err)
	}
	out := []string{}
	for _, w := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r' }) {
		if n, err := strconv.Atoi(w); err == nil {
			if n < 1 || n > len(have) {
				return nil, fmt.Errorf("no feature number %d", n)
			}
			w = have[n-1].Name
		}
		out = append(out, w)
	}
	return out, nil
}
