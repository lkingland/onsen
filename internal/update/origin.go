package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lkingland/onsen/internal/fork"
	"github.com/lkingland/onsen/internal/layers"
	"github.com/lkingland/onsen/internal/run"
	"github.com/lkingland/onsen/internal/secrets"
)

// The machines share one fork through origin. The lead rebases it onto
// upstream, installs the result, and publishes what it installed. Every
// other machine follows: it installs what the lead published, and publishes
// nothing.

// atOrigin is where a machine keeps the last commit of origin's that it has
// taken account of: the lead's, that it found no stranger on or pushed; a
// follower's, that its checkout was on. Origin's history is rewritten at
// every rebase, so what it held before is not under what it holds now; this
// tells the commits it held then from commits made somewhere else.
func (c Config) atOrigin() string { return filepath.Join(c.State, "onsen-origin") }

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func short(commit string) string { return commit[:min(12, len(commit))] }

// peekOrigin is origin's commit now, or "" while it has no such branch. It
// moves nothing.
func (u *Updater) peekOrigin(ctx context.Context) (string, error) {
	f := u.fork()
	id, err := f.Peek(ctx, u.Origin, u.Bookmark)
	if errors.Is(err, fork.ErrNoBranch) {
		return "", nil
	}
	return id, err
}

// compareOrigin is the lead's look at origin before it changes anything: a
// commit there that this checkout never had was pushed from somewhere else,
// and the rebase and the push would discard it. Only then is it fetched.
func (u *Updater) compareOrigin(ctx context.Context) error {
	f := u.fork()
	u.say("Comparing with %s.", u.Origin)
	if err := f.Settled(ctx); err != nil {
		return err
	}
	origin, err := u.peekOrigin(ctx)
	if err != nil || origin == "" {
		return err
	}
	if err := u.noStrangers(ctx, f, origin, f.UpstreamCommit(ctx)); err != nil {
		return err
	}
	if origin != f.OriginCommit(ctx) {
		if err := f.FetchOrigin(ctx); err != nil {
			return err
		}
	}
	return u.recordOrigin(origin)
}

func (u *Updater) noStrangers(ctx context.Context, f fork.Fork, origin string, upstream ...string) error {
	recorded, err := u.recorded(ctx, f)
	if err != nil {
		return err
	}
	strangers, err := f.Strangers(ctx, origin, append(upstream, recorded)...)
	if err != nil || len(strangers) == 0 {
		return err
	}
	if err := u.name(ctx, f, strangers); err != nil {
		return err
	}
	return fmt.Errorf("%s's %s holds %s that this checkout does not know, and a push would discard them. Rebase them onto %s; or, if they are to go, write %s to %s; then run again",
		u.Origin, u.Bookmark, plural(len(strangers), "commit"), u.Bookmark, origin, u.atOrigin())
}

// allOurs is an error unless each of our commits is signed by the edition's
// key. It comes before the rebase, which signs every commit it rewrites: a
// commit that got under the bookmark some other way, by a fetch, would come
// out of it as the edition's.
func (u *Updater) allOurs(ctx context.Context, f fork.Fork, commit string, upstream ...string) error {
	unsigned, err := f.Unsigned(ctx, u.Signer, commit, upstream...)
	if err != nil || len(unsigned) == 0 {
		return err
	}
	if err := u.name(ctx, f, unsigned); err != nil {
		return err
	}
	return fmt.Errorf("%s under %s without a good signature by the edition's key, %s. A commit that belongs there is signed with jj -R %s sign --ignore-immutable -r <commit>; any other was not made here",
		plural(len(unsigned), "commit"), u.Bookmark, u.Signer, u.Fork)
}

func (u *Updater) name(ctx context.Context, f fork.Fork, commits []string) error {
	const most = 20
	names, err := f.Names(ctx, commits[:min(most, len(commits))])
	if err != nil {
		return err
	}
	if more := len(commits) - most; more > 0 {
		names = append(names, fmt.Sprintf("and %d more", more))
	}
	list(u.Err, names)
	return nil
}

// push is the lead's last step: commit, which this run installed without a
// problem, becomes origin's. Whatever stops it is a problem of the run's
// and never undoes the update. Nothing is tried twice or forced.
func (u *Updater) push(ctx context.Context, commit string) {
	if err := u.tryPush(ctx, commit); err != nil {
		u.problem(fmt.Errorf("this machine is updated, but %s was not pushed: %w", u.Bookmark, err))
	}
}

func (u *Updater) tryPush(ctx context.Context, commit string) error {
	f := u.fork()
	// What is checked here is what is pushed: everything from now on reads
	// the repository as it is at this moment, the push included.
	op, err := f.Operation(ctx)
	if err != nil {
		return err
	}
	f.Op = op
	now, err := f.Commit(ctx)
	if err != nil {
		return err
	}
	if now != commit {
		return fmt.Errorf("it moved from %s to %s during the run, and that was not installed here. Run onsen update again", short(commit), short(now))
	}
	origin, upstream := f.OriginCommit(ctx), f.UpstreamCommit(ctx)
	if origin == commit {
		u.say("%s already has this %s; nothing to push.", u.Origin, u.Bookmark)
		return u.recordOrigin(commit)
	}
	// Someone may have fetched since the run compared.
	if err := u.noStrangers(ctx, f, origin, upstream); err != nil {
		return err
	}
	// Every follower would refuse it.
	if err := f.Signed(ctx, commit, u.Signer); err != nil {
		return err
	}
	if err := u.publishable(ctx, f, commit, origin, upstream); err != nil {
		return err
	}
	ours, err := f.Beyond(ctx, commit, origin, upstream)
	if err != nil {
		return err
	}
	u.say("Pushing %s to %s.", u.Bookmark, u.Origin)
	if err := f.Push(ctx); err != nil {
		return err
	}
	from := "nothing"
	if origin != "" {
		from = short(origin)
	}
	if err := u.recordOrigin(commit); err != nil {
		return err
	}
	u.say("Pushed %s: %s's was %s and is now %s, with %s of ours it did not have.", u.Bookmark, u.Origin, from, short(commit), plural(len(ours), "commit"))
	return nil
}

// publishable is an error if a commit about to be published holds a secret
// in the layers, or the last of them a host file that cannot be read. Each
// commit is scanned, not only the last: a key added in one and removed in
// the next is published all the same.
func (u *Updater) publishable(ctx context.Context, f fork.Fork, commit, origin, upstream string) error {
	commits, err := f.Touching(ctx, "onsen", commit, origin, upstream)
	if err != nil {
		return err
	}
	if len(commits) == 0 || commits[0] != commit {
		commits = append([]string{commit}, commits...)
	}
	work, err := os.MkdirTemp("", "onsen-scan.")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	seen := map[string]bool{}
	var found []string
	var hosts error
	for _, c := range commits {
		dir, tarFile := filepath.Join(work, c), filepath.Join(work, c+".tar")
		if err := os.Mkdir(dir, 0o755); err != nil {
			return err
		}
		if err := f.Archive(ctx, c, tarFile, "onsen"); err != nil {
			return err
		}
		if err := u.Run.Run(ctx, run.C("tar", "-x", "-f", tarFile, "-C", dir)); err != nil {
			return err
		}
		findings, err := secrets.Scan(dir)
		if err != nil {
			return err
		}
		for _, s := range findings {
			if line := s.String(); !seen[line] {
				seen[line] = true
				found = append(found, short(c)+" "+line)
			}
		}
		if c == commit {
			hosts = layers.CheckHosts(dir)
		}
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	if len(found) > 0 {
		list(u.Err, found)
		return errors.New("the layers hold what looks like a secret, and the repository is public. Take it out of each commit named, or allow it in internal/secrets/allow")
	}
	// After the scan: its message quotes the line it cannot read.
	if hosts != nil {
		return fmt.Errorf("a machine would stop on its host file: %w", hosts)
	}
	return nil
}

// standing is where a follower's checkout is against origin's commit.
type standing struct {
	target  string   // origin's commit
	local   []string // commits made here, which origin does not have
	unnamed []string // of those made here, the ones the bookmark does not hold
	behind  []string // commits origin has and the checkout does not
}

// back reports that origin is on an earlier commit than the checkout, which
// no lead's run does.
func (s standing) back(was string) bool {
	return s.target != was && len(s.local) == 0 && len(s.behind) == 0
}

// lastFollowed is what of origin's the checkout, now at was, is known to
// have been on: where it left seen, origin's commit before this run
// fetches, and the commit the last run recorded, if there is one.
func (u *Updater) lastFollowed(ctx context.Context, f fork.Fork, was, seen string) ([]string, error) {
	var last []string
	if seen != "" {
		base, err := f.Parting(ctx, was, seen)
		if err != nil {
			return nil, err
		}
		last = append(last, base)
	}
	recorded, err := u.recorded(ctx, f)
	if err != nil {
		return nil, err
	}
	if recorded != "" {
		last = append(last, recorded)
	}
	return last, nil
}

func (u *Updater) stand(ctx context.Context, f fork.Fork, was string, last []string, target string) (standing, error) {
	s := standing{target: target}
	var err error
	if s.local, err = f.Beyond(ctx, was, append(last, target)...); err != nil {
		return s, err
	}
	if s.unnamed, err = f.Unnamed(ctx, was, append(last, target)...); err != nil {
		return s, err
	}
	s.behind, err = f.Beyond(ctx, target, was)
	return s, err
}

// refuse is why a follower would not build from s, or nil.
func (u *Updater) refuse(ctx context.Context, f fork.Fork, was string, s standing) error {
	switch {
	case len(s.unnamed) > 0:
		if err := u.name(ctx, f, s.unnamed); err != nil {
			return err
		}
		return fmt.Errorf("the working copy sits on %s that %s does not hold. Put them on it with jj -R %s bookmark set %s -r %s, then run again",
			plural(len(s.unnamed), "commit"), u.Bookmark, u.Fork, u.Bookmark, short(s.unnamed[0]))
	case len(s.local) > 0 && !u.Local:
		if err := u.name(ctx, f, s.local); err != nil {
			return err
		}
		return fmt.Errorf("this checkout's %[1]s holds %[2]s that %[3]s does not have. Build them on this machine alone with onsen update --local, or take them to the lead. Once it has pushed them, they are there under new ids: put this checkout on them with jj -R %[4]s git fetch --remote %[3]s --branch %[1]s, jj -R %[4]s bookmark set --allow-backwards %[1]s -r %[1]s@%[3]s, and jj -R %[4]s new %[1]s",
			u.Bookmark, plural(len(s.local), "commit"), u.Origin, u.Fork)
	case s.back(was):
		return fmt.Errorf("%s's %s has gone back, from %s to the earlier %s. If that was meant, run jj -R %s bookmark set --allow-backwards %s -r %s and jj new %s, then run again",
			u.Origin, u.Bookmark, short(was), short(s.target), u.Fork, u.Bookmark, short(s.target), u.Bookmark)
	}
	return f.Signed(ctx, u.builds(was, s), u.Signer)
}

// builds is the commit a follower builds: origin's, or with --local the
// checkout's own when it has commits of its own.
func (u *Updater) builds(was string, s standing) string {
	if len(s.local) > 0 {
		return was
	}
	return s.target
}

// follow is a follower's step 2: the checkout moves to origin's commit,
// once that is known to be the edition's. It returns the commit to build.
func (u *Updater) follow(ctx context.Context) (string, error) {
	f := u.fork()
	if err := f.Settled(ctx); err != nil {
		return "", err
	}
	was, err := f.Commit(ctx)
	if err != nil {
		return "", err
	}
	last, err := u.lastFollowed(ctx, f, was, f.OriginCommit(ctx))
	if err != nil {
		return "", err
	}
	if len(last) > 0 {
		if err := u.recordOrigin(last[len(last)-1]); err != nil {
			return "", err
		}
	}
	// Look first: what this refuses is never fetched into the checkout.
	u.say("Comparing with %s.", u.Origin)
	target, err := f.Peek(ctx, u.Origin, u.Bookmark)
	if err != nil {
		return "", err
	}
	s, err := u.stand(ctx, f, was, last, target)
	if err != nil {
		return "", err
	}
	if err := u.refuse(ctx, f, was, s); err != nil {
		return "", err
	}
	if len(s.local) > 0 {
		u.say("Building this checkout's own %s, %s, not what %s has: it holds %s of its own and lacks %d of %s's.",
			u.Bookmark, short(was), u.Origin, plural(len(s.local), "commit"), len(s.behind), u.Origin)
		return was, nil
	}
	if f.OriginCommit(ctx) != target {
		if err := f.FetchOrigin(ctx); err != nil {
			return "", err
		}
		if now := f.OriginCommit(ctx); now != target {
			return "", fmt.Errorf("%s's %s moved from %s to %s while this looked. Run again", u.Origin, u.Bookmark, short(target), short(now))
		}
	}
	if target == was {
		u.say("Already on %s's %s, %s.", u.Origin, u.Bookmark, short(target))
	} else {
		u.say("Moving to %s's %s, %s.", u.Origin, u.Bookmark, short(target))
		if err := f.Follow(ctx, target); err != nil {
			return "", err
		}
	}
	return target, u.recordOrigin(target)
}

func (u *Updater) recorded(ctx context.Context, f fork.Fork) (string, error) {
	data, err := os.ReadFile(u.atOrigin())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if id := strings.TrimSpace(string(data)); id != "" && f.Has(ctx, id) {
		return id, nil
	}
	return "", nil
}

func (u *Updater) recordOrigin(commit string) error {
	if err := os.MkdirAll(u.State, 0o755); err != nil {
		return err
	}
	return os.WriteFile(u.atOrigin(), []byte(commit+"\n"), 0o644)
}

// wouldDo says what kind of machine this is and what a run would do about
// the remotes, moving nothing. It returns why a run would stop there, or
// nil. A remote that cannot be asked is said, and stops nothing.
func (u *Updater) wouldDo(ctx context.Context) (stop error, err error) {
	f := u.fork()
	if err := f.Settled(ctx); err != nil {
		return err, nil
	}
	was, err := f.Commit(ctx)
	if err != nil {
		return nil, err
	}
	origin, err := u.peekOrigin(ctx)
	if err != nil {
		u.say("Could not ask %s: %v", u.Origin, err)
		return nil, nil
	}
	if !u.layers.Host.Lead {
		return u.wouldFollow(ctx, f, was, origin)
	}

	u.say("This machine leads: a run rebases %s onto %s and, when it ends with no problem, pushes it to %s.", u.Bookmark, u.Upstream, u.Origin)
	known := f.UpstreamCommit(ctx)
	if stop := u.noStrangers(ctx, f, origin, known); stop != nil {
		return stop, nil
	}
	branch, _, _ := strings.Cut(u.Upstream, "@")
	upstream, err := f.Peek(ctx, u.Remote, branch)
	if err != nil {
		u.say("Could not ask %s: %v", u.Remote, err)
		return nil, nil
	}
	behind, err := f.Beyond(ctx, upstream, was)
	if err != nil {
		return nil, err
	}
	if stop := u.allOurs(ctx, f, was, known, upstream); stop != nil {
		return stop, nil
	}
	ours, err := f.Beyond(ctx, was, origin, known, upstream)
	if err != nil {
		return nil, err
	}
	switch {
	case len(behind) > 0:
		u.say("%s behind %s: a run would rebase, and push all of ours again on top. %s has not seen %s of ours yet.", plural(len(behind), "commit"), u.Upstream, u.Origin, plural(len(ours), "commit"))
	case origin == was:
		u.say("Already on %s, and %s has this %s: a run would push nothing.", u.Upstream, u.Origin, u.Bookmark)
	default:
		u.say("Already on %s. A run would push %s to %s, with %s of ours it does not have.", u.Upstream, short(was), u.Origin, plural(len(ours), "commit"))
	}
	return nil, nil
}

func (u *Updater) wouldFollow(ctx context.Context, f fork.Fork, was, target string) (stop error, err error) {
	u.say("This machine follows: a run installs exactly what %s's %s holds.", u.Origin, u.Bookmark)
	if target == "" {
		return fmt.Errorf("%s has no %s", u.Origin, u.Bookmark), nil
	}
	last, err := u.lastFollowed(ctx, f, was, f.OriginCommit(ctx))
	if err != nil {
		return nil, err
	}
	s, err := u.stand(ctx, f, was, last, target)
	if err != nil {
		return nil, err
	}
	if stop := u.refuse(ctx, f, was, s); stop != nil {
		return stop, nil
	}
	if target == was {
		u.say("Already on it, %s.", short(target))
	} else {
		u.say("%s behind it. A run would build %s.", plural(len(s.behind), "commit"), short(u.builds(was, s)))
	}
	return nil, nil
}
