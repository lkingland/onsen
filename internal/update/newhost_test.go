package update

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lkingland/onsen/internal/layers"
	"github.com/lkingland/onsen/internal/run"
)

// hostRig is a fork's checkout on the lead, box, with the features apps,
// dev and ssh-in.
type hostRig struct {
	u   *Updater
	f   *run.Fake
	out bytes.Buffer
}

func newHostRig(t *testing.T) *hostRig {
	root := t.TempDir()
	r := &hostRig{}
	cfg := Defaults(filepath.Join(root, "home"), "drekar")
	cfg.Fork = filepath.Join(root, "fork")
	cfg.HostnameFile = filepath.Join(root, "etc/hostname")
	write(t, cfg.HostnameFile, "box\n")
	forkTree(t, cfg.Fork, "")
	write(t, filepath.Join(cfg.Fork, "onsen/features/apps/about"), "Desktop apps.\n")
	write(t, filepath.Join(cfg.Fork, "onsen/features/ssh-in/about"), "SSH in.\n")
	r.f = &run.Fake{Handle: func(c run.Cmd) (string, error) {
		if c.String() == "omarchy-hw-platform" {
			return "x86\n", nil
		}
		return "", errors.New("unexpected: " + c.String())
	}}
	r.u = &Updater{Config: cfg, Run: r.f, Out: &r.out, Err: &r.out}
	return r
}

func (r *hostRig) newHost(o NewHostOptions) error {
	if o.In == nil {
		o.In = strings.NewReader("")
	}
	return r.u.NewHost(context.Background(), o)
}

func (r *hostRig) hosts(t *testing.T) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(r.u.Fork, "onsen/hosts"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

const lapFile = `# lap

# Features, in the order they apply.
feature ssh-in
feature dev
`

func TestNewHostNoCommitWritesTheFileAndRunsNoJJ(t *testing.T) {
	r := newHostRig(t)
	if err := r.newHost(NewHostOptions{Name: "lap", Features: []string{"ssh-in", "dev"}, Platform: "aarch64", NoCommit: true}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(r.u.Fork, "onsen/hosts/lap/host"))
	if err != nil || string(got) != lapFile {
		t.Errorf("wrote %q, %v; want %q", got, err, lapFile)
	}
	stack, err := layers.Open(r.u.Fork, "lap", "aarch64")
	if err != nil {
		t.Fatal(err)
	}
	if fs := strings.Join(stack.Host.Features, " "); fs != "ssh-in dev" || stack.Host.Lead {
		t.Errorf("reads back as features %q, lead %v", fs, stack.Host.Lead)
	}
	for _, want := range []string{"host lap\nplatform aarch64\n", "layer features/ssh-in\nlayer features/dev\n", "package arm-rustup\n"} {
		if !strings.Contains(r.out.String(), want) {
			t.Errorf("the composition lacks %q:\n%s", want, r.out.String())
		}
	}
	if lines := r.f.Lines(); len(lines) != 0 {
		t.Errorf("ran %q", lines)
	}
}

func TestNewHostRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		o     NewHostOptions
		setup func(r *hostRig)
		want  string
	}{
		"a follower": {o: NewHostOptions{Name: "lap"}, setup: func(r *hostRig) {
			write(t, filepath.Join(r.u.Fork, "onsen/hosts/desk/host"), "feature dev\n")
			write(t, r.u.HostnameFile, "desk\n")
		}, want: "desk is not the lead; run onsen host new lap on box"},
		"a machine with no host file": {o: NewHostOptions{Name: "lap"}, setup: func(r *hostRig) {
			write(t, r.u.HostnameFile, "lap\n")
		}, want: "lap is not the lead; run onsen host new lap on box"},
		"a taken name":       {o: NewHostOptions{Name: "box"}, want: `host "box" is taken`},
		"not a name":         {o: NewHostOptions{Name: "../lap"}, want: "is not a name"},
		"an unknown feature": {o: NewHostOptions{Name: "lap", Features: []string{"dev", "nope"}}, want: `no feature "nope" (there are: apps, dev, ssh-in)`},
		"a feature twice":    {o: NewHostOptions{Name: "lap", Features: []string{"dev", "dev"}}, want: "named twice"},
		"not a platform":     {o: NewHostOptions{Name: "lap", Platform: "a/b"}, want: "is not a name"},
		"no such number":     {o: NewHostOptions{Name: "lap", In: strings.NewReader("4\n")}, want: "no feature number 4"},
		"an unknown answer":  {o: NewHostOptions{Name: "lap", In: strings.NewReader("dev nope\n")}, want: `no feature "nope"`},
		"no answer":          {o: NewHostOptions{Name: "lap", In: strings.NewReader("")}, want: "no features chosen"},
		"a host that clashes": {o: NewHostOptions{Name: "lap", Features: []string{"clash"}}, setup: func(r *hostRig) {
			write(t, filepath.Join(r.u.Fork, "onsen/features/clash/about"), "Clashes with itself.\n")
			write(t, filepath.Join(r.u.Fork, "onsen/features/clash/packages"), "x\n-x\n")
		}, want: "features/clash/packages"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newHostRig(t)
			if c.setup != nil {
				c.setup(r)
			}
			before := r.hosts(t)
			c.o.NoCommit = true
			if err := r.newHost(c.o); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("refused with %v, want %q", err, c.want)
			}
			if after := r.hosts(t); after != before {
				t.Errorf("hosts were %q, now %q", before, after)
			}
			if jj := r.f.Matching("jj"); len(jj) != 0 {
				t.Errorf("ran %q", jj)
			}
		})
	}
}

func TestNewHostAsksWithEachFeaturesAboutLine(t *testing.T) {
	r := newHostRig(t)
	if err := r.newHost(NewHostOptions{Name: "lap", NoCommit: true, In: strings.NewReader("3, dev\n")}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"  1  apps       Desktop apps.\n", "  3  ssh-in     SSH in.\n"} {
		if !strings.Contains(r.out.String(), want) {
			t.Errorf("did not list %q:\n%s", want, r.out.String())
		}
	}
	if got, _ := os.ReadFile(filepath.Join(r.u.Fork, "onsen/hosts/lap/host")); string(got) != lapFile {
		t.Errorf("wrote %q, want %q", got, lapFile)
	}
	if err := r.newHost(NewHostOptions{Name: "bare", NoCommit: true, In: strings.NewReader("\n")}); err != nil {
		t.Errorf("no features: %v", err)
	}
}

// jjRig makes the rig's fork a real jj repository, its files one commit on
// master and an empty working copy on it. jj reads a config of its own and
// signs with an SSH key made here, so no test reaches the card.
func jjRig(t *testing.T) (*hostRig, func(args ...string) string) {
	for _, p := range []string{"jj", "git", "ssh-keygen"} {
		if _, err := exec.LookPath(p); err != nil {
			t.Skip("no " + p)
		}
	}
	r := newHostRig(t)
	dir := t.TempDir()
	key, conf := filepath.Join(dir, "key"), filepath.Join(dir, "jj.toml")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "test", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	write(t, conf, "[user]\nname = \"T\"\nemail = \"t@example.invalid\"\n[signing]\nbehavior = \"own\"\nbackend = \"ssh\"\nkey = \""+key+"\"\n[ui]\npaginate = \"never\"\ncolor = \"never\"\n")
	for k, v := range map[string]string{
		"HOME": dir, "XDG_CONFIG_HOME": filepath.Join(dir, "config"), "GNUPGHOME": filepath.Join(dir, "gnupg"),
		"JJ_CONFIG": conf, "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_SYSTEM": "/dev/null",
	} {
		t.Setenv(k, v)
	}
	run1 := func(c run.Cmd) (string, error) {
		var stderr bytes.Buffer
		cmd := exec.Command(c.Name, c.Args...)
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			err = errors.New(c.String() + ": " + err.Error() + "\n" + stderr.String())
		}
		return string(out), err
	}
	platform := r.f.Handle
	r.f.Handle = func(c run.Cmd) (string, error) {
		if c.Name == "jj" {
			return run1(c)
		}
		return platform(c)
	}
	jj := func(args ...string) string {
		t.Helper()
		out, err := run1(run.C("jj", append([]string{"-R", r.u.Fork}, args...)...))
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	if out, err := exec.Command("jj", "git", "init", "--colocate", r.u.Fork).CombinedOutput(); err != nil {
		t.Fatalf("jj git init: %v\n%s", err, out)
	}
	jj("describe", "-m", "the fork")
	jj("bookmark", "create", "master", "-r", "@")
	jj("new", "master")
	return r, jj
}

const paths = `diff.files().map(|f| f.path()).join(" ")`

// The commit is the one file, signed, with master on it; an unrelated
// change in the working copy keeps its description, bookmark and files.
func TestNewHostCommitsOneFileOnMaster(t *testing.T) {
	r, jj := jjRig(t)
	was := jj("log", "-r", "master", "--no-graph", "-T", "commit_id")
	write(t, filepath.Join(r.u.Fork, "config/other"), "unrelated\n")
	jj("describe", "-m", "my own work")
	jj("bookmark", "create", "wip", "-r", "@")
	mine := jj("log", "-r", "@", "--no-graph", "-T", "change_id")

	if err := r.newHost(NewHostOptions{Name: "lap", Features: []string{"ssh-in", "dev"}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ rev, template, want string }{
		{"master", paths, "onsen/hosts/lap/host"},
		{"master", "description.first_line()", "onsen: lap, a new host"},
		{"master", `if(signature, "signed")`, "signed"},
		{"master-", "commit_id", was},
		{"@-", "bookmarks", "master"},
		{"@", "change_id", mine},
		{"@", "description.first_line()", "my own work"},
		{"@", "bookmarks", "wip"},
		{"@", paths, "config/other"},
	} {
		if got := jj("log", "-r", c.rev, "--no-graph", "-T", c.template); got != c.want {
			t.Errorf("%s of %s = %q, want %q", c.template, c.rev, got, c.want)
		}
	}
	if got := jj("file", "show", "-r", "master", "root:onsen/hosts/lap/host"); got+"\n" != lapFile {
		t.Errorf("committed %q, want %q", got, lapFile)
	}
}

// Off master the commit is left where it is, and the two commands shown
// put it on master.
func TestNewHostOffMasterLeavesTheCommitAndSaysHow(t *testing.T) {
	r, jj := jjRig(t)
	was := jj("log", "-r", "master", "--no-graph", "-T", "commit_id")
	write(t, filepath.Join(r.u.Fork, "config/other"), "unrelated\n")
	jj("describe", "-m", "my own work")
	jj("new")
	if err := r.newHost(NewHostOptions{Name: "lap", Features: []string{"dev"}}); err != nil {
		t.Fatal(err)
	}
	if got := jj("log", "-r", "master", "--no-graph", "-T", "commit_id"); got != was {
		t.Errorf("master moved from %s to %s", was, got)
	}
	if got := jj("log", "-r", "@-", "--no-graph", "-T", paths); got != "onsen/hosts/lap/host" {
		t.Errorf("the commit holds %q", got)
	}
	ran := 0
	for _, line := range strings.Split(r.out.String(), "\n") {
		if cmd, ok := strings.CutPrefix(line, "    jj -R "+r.u.Fork+" "); ok {
			jj(strings.Fields(cmd)...)
			ran++
		}
	}
	if got := jj("log", "-r", "master", "--no-graph", "-T", paths); ran != 2 || got != "onsen/hosts/lap/host" {
		t.Errorf("after the %d commands shown, master holds %q\n%s", ran, got, r.out.String())
	}
	if got := jj("log", "-r", "master-", "--no-graph", "-T", "commit_id"); got != was {
		t.Errorf("master's parent is %s, want %s", got, was)
	}
}

// With master itself checked out, a commit from the working copy would
// rewrite it.
func TestNewHostRefusesToRewriteMaster(t *testing.T) {
	r, jj := jjRig(t)
	jj("edit", "master", "--ignore-immutable")
	was := jj("log", "-r", "master", "--no-graph", "-T", "commit_id")
	err := r.newHost(NewHostOptions{Name: "lap", Features: []string{"dev"}})
	if err == nil || !strings.Contains(err.Error(), "new master first") {
		t.Errorf("refused with %v", err)
	}
	if got := jj("log", "-r", "master", "--no-graph", "-T", "commit_id"); got != was {
		t.Errorf("master was rewritten: %s to %s", was, got)
	}
	if h := r.hosts(t); h != "box" {
		t.Errorf("hosts are %q", h)
	}
}

// A machine the fork has no host for is told where to make one.
func TestAMissingHostNamesHostNew(t *testing.T) {
	const want = "Run onsen host new lap on the lead, then onsen update here"
	r := newHostRig(t)
	write(t, r.u.HostnameFile, "lap\n")
	write(t, filepath.Join(r.u.Fork, ".jj/keep"), "")
	write(t, filepath.Join(r.u.PKGBUILDs, "pkgbuilds/omarchy-dev/PKGBUILD"), "")
	r.u.Getenv = func(string) string { return "" }
	ctx := context.Background()
	_, diffErr := r.u.Diff(ctx)
	for name, err := range map[string]error{
		"update --check": r.u.Update(ctx, true), "diff": diffErr, "compose": r.u.Compose(ctx, ComposeOptions{}),
	} {
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "onsen/hosts/lap is missing") {
			t.Errorf("%s: %v", name, err)
		}
	}
	c := newComposeRig(t)
	c.u.Host = "lap"
	if err := c.compose(ComposeOptions{Commit: "T"}); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("compose --commit: %v", err)
	}
}

// A feature that is only in the working copy is not there for the machine
// that reads master.
func TestNewHostRefusesAFeatureNotOnMaster(t *testing.T) {
	r, jj := jjRig(t)
	write(t, filepath.Join(r.u.Fork, "onsen/features/newf/about"), "Not committed.\n")
	was := jj("log", "-r", "@-", "--no-graph", "-T", "commit_id")
	err := r.newHost(NewHostOptions{Name: "lap", Features: []string{"dev", "newf"}})
	if err == nil || !strings.Contains(err.Error(), "feature newf is not on master yet") {
		t.Errorf("refused with %v", err)
	}
	if h, now := r.hosts(t), jj("log", "-r", "@-", "--no-graph", "-T", "commit_id"); h != "box" || now != was {
		t.Errorf("hosts are %q, @- was %s, now %s", h, was, now)
	}
}

// failOn makes the rig's jj fail when it is asked for sub.
func (r *hostRig) failOn(sub string) {
	next := r.f.Handle
	r.f.Handle = func(c run.Cmd) (string, error) {
		if c.Name == "jj" && strings.Contains(c.String(), sub) {
			return "", errors.New("no touch")
		}
		return next(c)
	}
}

// After a commit that failed, the same command can simply be run again.
func TestNewHostCanBeRunAgainAfterAFailedCommit(t *testing.T) {
	r, jj := jjRig(t)
	ok := r.f.Handle
	r.failOn(" split ")
	o := NewHostOptions{Name: "lap", Features: []string{"dev"}}
	if err := r.newHost(o); err == nil || !strings.Contains(err.Error(), "no touch") {
		t.Fatalf("failed with %v", err)
	}
	if h := r.hosts(t); h != "box" {
		t.Errorf("hosts are %q", h)
	}
	r.f.Handle = ok
	if err := r.newHost(o); err != nil {
		t.Fatal(err)
	}
	if got := jj("log", "-r", "master", "--no-graph", "-T", paths); got != "onsen/hosts/lap/host" {
		t.Errorf("master holds %q", got)
	}
}

func TestNewHostSaysWhenMasterDidNotMove(t *testing.T) {
	r, _ := jjRig(t)
	r.failOn(" bookmark set ")
	err := r.newHost(NewHostOptions{Name: "lap", Features: []string{"dev"}})
	if err == nil || !strings.Contains(err.Error(), "master did not move") {
		t.Errorf("said %v", err)
	}
}

// jj leaves an ignored file out of the commit; master stays off the empty
// one it makes.
func TestNewHostDoesNotPublishACommitWithoutTheFile(t *testing.T) {
	r, jj := jjRig(t)
	was := jj("log", "-r", "master", "--no-graph", "-T", "commit_id")
	write(t, filepath.Join(r.u.Fork, ".git/info/exclude"), "/onsen/hosts/lap\n")
	if err := r.newHost(NewHostOptions{Name: "lap", Features: []string{"dev"}}); err == nil {
		t.Error("succeeded")
	}
	if got := jj("log", "-r", "master", "--no-graph", "-T", "commit_id"); got != was {
		t.Errorf("master moved from %s to %s", was, got)
	}
}

// Ctrl-C only cancels the context, so the question must watch it.
func TestNewHostStopsAtTheQuestionOnCtrlC(t *testing.T) {
	r := newHostRig(t)
	in, keep := io.Pipe()
	defer keep.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := r.u.NewHost(ctx, NewHostOptions{Name: "lap", NoCommit: true, In: in}); !errors.Is(err, context.Canceled) {
		t.Errorf("ended with %v", err)
	}
	if h := r.hosts(t); h != "box" {
		t.Errorf("hosts are %q", h)
	}
}

func TestNewHostWaitsForNoRunningUpdate(t *testing.T) {
	r := newHostRig(t)
	unlock, err := r.u.lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if err := r.newHost(NewHostOptions{Name: "lap", Features: []string{"dev"}, NoCommit: true}); err == nil || !strings.Contains(err.Error(), "is running") {
		t.Errorf("ended with %v", err)
	}
}

// Another host's broken file, or a stray one beside the hosts, is no reason
// to refuse a new host.
func TestNewHostPassesOverAnotherHostsBrokenFile(t *testing.T) {
	r := newHostRig(t)
	write(t, filepath.Join(r.u.Fork, "onsen/hosts/README.md"), "x")
	write(t, filepath.Join(r.u.Fork, "onsen/hosts/desk/host"), "nonsense here\n")
	if err := r.newHost(NewHostOptions{Name: "lap", Features: []string{"dev"}, NoCommit: true}); err != nil {
		t.Error(err)
	}
}
