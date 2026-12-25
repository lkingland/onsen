package fork

import (
	"context"
	"fmt"
	"strings"

	"github.com/lkingland/onsen/internal/run"
)

// Committed is a commit made by CommitFile.
type Committed struct{ Change, Commit string }

// Short is the commit id as a person reads it.
func (c Committed) Short() string { return c.Commit[:min(12, len(c.Commit))] }

// Position is where the working copy sits. on: directly on the bookmark,
// its one parent. published: the bookmark's own commit or an ancestor of
// it, where a commit made from the working copy would rewrite the bookmark.
func (f Fork) Position(ctx context.Context) (on, published bool, err error) {
	has := func(revset string) (bool, error) {
		out, err := f.Run.Output(ctx, f.jjStill("log", "-r", revset, "--no-graph", "-T", `commit_id ++ "\n"`))
		return len(run.Lines(out)) > 0, err
	}
	if published, err = has("@ & ::" + f.Bookmark); err != nil || published {
		return false, published, err
	}
	other, err := has("(@- ~ " + f.Bookmark + ") | (" + f.Bookmark + " ~ @-)")
	return !other, false, err
}

// CommitFile commits one file of the working copy, and nothing else in it,
// as a commit between the working copy and its parent. The working copy's
// own change keeps its id, its description, its bookmarks and every other
// path. The card signs both. Made reads the commit back.
func (f Fork) CommitFile(ctx context.Context, path, message string) error {
	return f.Run.Run(ctx, f.jj("split", "-r", "@", "--insert-before", "@", "-m", message, `root-file:"`+path+`"`))
}

// Made is the commit CommitFile just made of path. A commit without path in
// it is an error: jj leaves out a file an ignore rule covers.
func (f Fork) Made(ctx context.Context, path string) (Committed, error) {
	out, err := f.Run.Output(ctx, f.jjStill("log", "-r", "@-", "--no-graph", "-T",
		`change_id.short() ++ " " ++ commit_id ++ " " ++ diff.files().map(|f| f.path()).join(" ") ++ "\n"`))
	if err != nil {
		return Committed{}, err
	}
	fields := strings.Fields(out)
	if len(fields) != 3 || fields[2] != path {
		return Committed{}, fmt.Errorf("the commit below the working copy is not %s alone (does an ignore rule cover it?): %q", path, strings.TrimSpace(out))
	}
	return Committed{Change: fields[0], Commit: fields[1]}, nil
}

// Published reports whether the bookmark's commit holds path.
func (f Fork) Published(ctx context.Context, path string) (bool, error) {
	out, err := f.Run.Output(ctx, f.jjStill("file", "list", "-r", f.Bookmark, `root-file:"`+path+`"`))
	return strings.TrimSpace(out) != "", err
}

// Advance moves the bookmark forward to c.
func (f Fork) Advance(ctx context.Context, c Committed) error {
	return f.Run.Run(ctx, f.jj("bookmark", "set", f.Bookmark, "-r", c.Commit))
}
