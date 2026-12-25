package fork

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/lkingland/onsen/internal/run"
)

// FetchOrigin fetches the published bookmark, that one alone: a plain fetch
// would bring every branch, move or delete the local bookmarks that track
// them, and bring tags, which jj resolves before a bookmark of the same
// name. The local bookmark moves too, and is put back: moving it is the
// caller's to do. A run that dies in between leaves it on origin's commit,
// so the caller looks first (Peek) and fetches only what it would take.
func (f Fork) FetchOrigin(ctx context.Context) error {
	was, err := f.Commit(ctx)
	if err != nil {
		return err
	}
	if err := f.Run.Run(ctx, f.jj("--config", "git.abandon-unreachable-commits=false", "git", "fetch", "--remote", f.Origin, "--branch", f.Bookmark)); err != nil {
		return err
	}
	still := f.jjStill("log", "-r", f.Bookmark, "-n", "1", "--no-graph", "-T", "commit_id")
	still.Quiet = true // a bookmark both sides moved is conflicted, and an error here
	if now, err := f.Run.Output(ctx, still); err == nil && strings.TrimSpace(now) == was {
		return nil
	}
	return f.set(ctx, was)
}

func (f Fork) set(ctx context.Context, commit string) error {
	c := f.jjStill("bookmark", "set", "--allow-backwards", f.Bookmark, "-r", "commit_id("+commit+")")
	c.Quiet = true
	_, err := f.Run.Output(ctx, c)
	return err
}

// OriginCommit is the published bookmark's commit as last fetched, or ""
// when there is none.
func (f Fork) OriginCommit(ctx context.Context) string {
	c := f.jjStill("log", "-r", f.Bookmark+"@"+f.Origin, "-n", "1", "--no-graph", "-T", "commit_id")
	c.Quiet = true
	out, err := f.Run.Output(ctx, c)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Beyond is each commit reachable from commit and from none of the others,
// newest first. An empty other is skipped.
func (f Fork) Beyond(ctx context.Context, commit string, others ...string) ([]string, error) {
	args := []string{"rev-list", commit}
	for _, o := range others {
		if o != "" {
			args = append(args, "^"+o)
		}
	}
	out, err := f.Run.Output(ctx, f.git(args...))
	if err != nil {
		return nil, err
	}
	return run.Lines(out), nil
}

// Parting is where a and b part: their newest common commit.
func (f Fork) Parting(ctx context.Context, a, b string) (string, error) {
	out, err := f.Run.Output(ctx, f.git("merge-base", a, b))
	return strings.TrimSpace(out), err
}

// Operation is the repository's current jj operation, for Op.
func (f Fork) Operation(ctx context.Context) (string, error) {
	out, err := f.Run.Output(ctx, f.jjStill("op", "log", "-n", "1", "--no-graph", "-T", "id"))
	return strings.TrimSpace(out), err
}

// Settled is an error when the bookmark is conflicted: moved here and on
// origin both, which a fetch by hand leaves.
func (f Fork) Settled(ctx context.Context) error {
	out, err := f.Run.Output(ctx, f.jjStill("log", "-r", `bookmarks(exact:"`+f.Bookmark+`")`, "--no-graph",
		"-T", `commit_id.short() ++ " " ++ author.name() ++ ": " ++ description.first_line() ++ "\n"`))
	if err != nil {
		return err
	}
	if at := run.Lines(out); len(at) > 1 {
		return fmt.Errorf("%s is conflicted: it moved both here and on %s. It is one of\n    %s\nSet it to this checkout's own with jj -R %s bookmark set --allow-backwards %s -r <commit>, then run again",
			f.Bookmark, f.Origin, plain(strings.Join(at, "\n    ")), f.Dir, f.Bookmark)
	}
	return nil
}

// Unnamed is each commit the working copy sits on, above the bookmark, that
// the bookmark does not hold: jj commit moves no bookmark. The others are
// left out.
func (f Fork) Unnamed(ctx context.Context, was string, others ...string) ([]string, error) {
	out, err := f.Run.Output(ctx, f.jjStill("log", "-r", "parents(@ & "+f.Bookmark+"::)", "--no-graph", "-T", `commit_id ++ "\n"`))
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var unnamed []string
	for _, parent := range run.Lines(out) {
		above, err := f.Beyond(ctx, parent, append(others, was)...)
		if err != nil {
			return nil, err
		}
		for _, id := range above {
			if !seen[id] {
				seen[id] = true
				unnamed = append(unnamed, id)
			}
		}
	}
	return unnamed, nil
}

// Strangers is each commit under the published bookmark's commit that this
// repository's own bookmark neither holds nor ever held. known is what of
// origin's is accounted for already: upstream's, and what it held before. After a rebase
// origin holds the old version of each of our commits until the push; those
// are known by jj's record of what each commit was rewritten from. What is
// left was pushed from somewhere else.
func (f Fork) Strangers(ctx context.Context, origin string, known ...string) ([]string, error) {
	if origin == "" {
		return nil, nil
	}
	mine, err := f.Commit(ctx)
	if err != nil {
		return nil, err
	}
	beyond, err := f.Beyond(ctx, origin, append(known, mine)...)
	if err != nil || len(beyond) == 0 {
		return nil, err
	}
	range_ := "::" + mine
	for _, k := range known {
		if k != "" {
			range_ += " ~ ::present(" + k + ")"
		}
	}
	out, err := f.Run.Output(ctx, f.jjStill("evolog", "-r", range_, "--no-graph", "-T", `commit.commit_id() ++ "\n"`))
	if err != nil {
		return nil, err
	}
	held := map[string]bool{}
	for _, id := range run.Lines(out) {
		held[id] = true
	}
	var strangers []string
	for _, id := range beyond {
		if !held[id] {
			strangers = append(strangers, id)
		}
	}
	return strangers, nil
}

// Names describes commits for a person: id, author, date and subject.
func (f Fork) Names(ctx context.Context, commits []string) ([]string, error) {
	if len(commits) == 0 {
		return nil, nil
	}
	out, err := f.Run.Output(ctx, f.git(append([]string{"log", "--no-walk=unsorted", "--no-color", "--format=%h %an, %as: %s"}, commits...)...))
	return run.Lines(plain(out)), err
}

// plain is s without control characters but the line's end: a commit's author
// and subject may be anyone's, and reach a terminal.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return -1
		}
		return r
	}, s)
}

// Has reports whether the repository holds commit.
func (f Fork) Has(ctx context.Context, commit string) bool {
	c := f.git("cat-file", "-e", commit+"^{commit}")
	c.Quiet = true
	_, err := f.Run.Output(ctx, c)
	return err == nil
}

// Signed is an error unless commit carries a good signature by the key
// whose primary fingerprint is key. A good signature by any other key in
// the keyring is not enough.
func (f Fork) Signed(ctx context.Context, commit, key string) error {
	out, err := f.Run.Output(ctx, f.git("log", "-1", "--no-color", "--format=%G? %GP", commit))
	if err != nil {
		return err
	}
	if !good(strings.TrimSpace(out), key) {
		return fmt.Errorf("commit %s has no good signature by the edition's key, %s", short(commit), key)
	}
	return nil
}

// Unsigned is each commit reachable from commit and from none of the others
// that has no good signature by key, newest first.
func (f Fork) Unsigned(ctx context.Context, key, commit string, others ...string) ([]string, error) {
	args := []string{"log", "--no-color", "--format=%H %G? %GP", commit}
	for _, o := range others {
		if o != "" {
			args = append(args, "^"+o)
		}
	}
	return f.unsigned(ctx, key, args)
}

// UnsignedOf is each of commits that has no good signature by key.
func (f Fork) UnsignedOf(ctx context.Context, key string, commits []string) ([]string, error) {
	if len(commits) == 0 {
		return nil, nil
	}
	return f.unsigned(ctx, key, append([]string{"log", "--no-walk=unsorted", "--no-color", "--format=%H %G? %GP"}, commits...))
}

func (f Fork) unsigned(ctx context.Context, key string, args []string) ([]string, error) {
	out, err := f.Run.Output(ctx, f.git(args...))
	if err != nil {
		return nil, err
	}
	var unsigned []string
	for _, line := range run.Lines(out) {
		if id, signature, _ := strings.Cut(line, " "); !good(signature, key) {
			unsigned = append(unsigned, id)
		}
	}
	return unsigned, nil
}

// Carried is each commit that a rebase of the bookmark would rewrite beside
// the bookmark's own and sign, by jj's setting to sign what the user
// authored: the user's, as far as its author line says, on top of ours.
func (f Fork) Carried(ctx context.Context) ([]string, error) {
	out, err := f.Run.Output(ctx, f.jjStill("log", "-r",
		"(roots("+f.Upstream+".."+f.Bookmark+"):: ~ ::"+f.Bookmark+") & mine()", "--no-graph", "-T", `commit_id ++ "\n"`))
	return run.Lines(out), err
}

// Committed is when commit was made or last rewritten, in seconds. The time
// is inside what a signature signs.
func (f Fork) Committed(ctx context.Context, commit string) (int64, error) {
	out, err := f.Run.Output(ctx, f.git("log", "-1", "--no-color", "--format=%ct", commit))
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(out), 10, 64)
}

// good reads "%G? %GP". %G? is G for a good signature, U for one by a key
// gpg has no trust setting for, which is any key freshly imported; every
// other letter is bad, expired, revoked or none. %GP is the signer's primary
// key.
func good(signature, key string) bool {
	return key != "" && (signature == "G "+key || signature == "U "+key)
}

// Follow puts the bookmark and the working copy on target, a commit of
// origin's, and drops the commits that leaves behind: origin's own earlier
// versions, which would otherwise stay in the log beside the new ones. A
// commit that something else sits on, a head or a bookmark or another
// workspace, stays.
func (f Fork) Follow(ctx context.Context, target string) error {
	was, err := f.Commit(ctx)
	if err != nil {
		return err
	}
	if err := f.set(ctx, target); err != nil {
		return err
	}
	if err := f.Run.Run(ctx, f.jj("new", "commit_id("+target+")")); err != nil {
		return err
	}
	return f.Drop(ctx, was)
}

// Drop abandons the commits under was, an earlier commit of the bookmark's,
// that nothing else holds: no other head, bookmark or workspace.
func (f Fork) Drop(ctx context.Context, was string) error {
	left := f.jjStill("abandon", "::"+was+" ~ ::((visible_heads() ~ "+was+") | bookmarks() | remote_bookmarks() | tags() | working_copies())")
	left.Quiet = true
	_, err := f.Run.Output(ctx, left)
	return err
}

// Push publishes the bookmark, as it is at Op when that is set. jj checks
// origin against what it last fetched and refuses when that has moved.
func (f Fork) Push(ctx context.Context) error {
	return f.Run.Run(ctx, f.jjStill("git", "push", "--remote", f.Origin, "-b", f.Bookmark))
}

// Touching is each commit of commits that changes something under path.
func (f Fork) Touching(ctx context.Context, path, commit string, others ...string) ([]string, error) {
	args := []string{"rev-list", "--full-history", commit}
	for _, o := range others {
		if o != "" {
			args = append(args, "^"+o)
		}
	}
	out, err := f.Run.Output(ctx, f.git(append(args, "--", path)...))
	return run.Lines(out), err
}

// ErrNoBranch is a remote that has no such branch.
var ErrNoBranch = errors.New("no such branch")

// Peek is a remote branch's commit now. It writes no ref and moves
// nothing: at most the commits themselves are added to the repository's
// store, so that they can be counted and named.
func (f Fork) Peek(ctx context.Context, remote, branch string) (string, error) {
	quiet := func(args ...string) run.Cmd {
		c := f.git(args...)
		c.Env = []string{"GIT_TERMINAL_PROMPT=0"}
		return c
	}
	ref := "refs/heads/" + branch
	out, err := f.Run.Output(ctx, quiet("ls-remote", remote, ref))
	if err != nil {
		return "", err
	}
	// ls-remote matches by a name's tail: a/refs/heads/master is listed too.
	id := ""
	for _, line := range run.Lines(out) {
		if at, name, _ := strings.Cut(line, "\t"); name == ref {
			id = at
		}
	}
	if id == "" {
		return "", fmt.Errorf("%s has no %s: %w", remote, branch, ErrNoBranch)
	}
	if f.Has(ctx, id) {
		return id, nil
	}
	_, err = f.Run.Output(ctx, quiet("fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--no-auto-maintenance", "--refmap=", remote, ref))
	return id, err
}

func short(commit string) string { return commit[:min(12, len(commit))] }
