package update

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/lkingland/onsen/internal/run"
)

const wasAtOrigin = "0ld0000000000000000000000000000000000000"

// publishes is the machine with something to push.
func publishes(t *testing.T) *machine {
	m := newMachine(t)
	m.originAt = wasAtOrigin
	return m
}

// pushes is each push m ran.
func (m *machine) pushes() []string {
	return m.f.Matching("jj -R " + m.cfg.Fork + " --ignore-working-copy --at-op op1 git push")
}

func TestTheLeadPushesLast(t *testing.T) {
	m := publishes(t)
	m.behind = 1
	u, err := m.update(false)
	if err != nil {
		t.Fatalf("%v\n%s%s", err, out(u), errs(u))
	}
	jj := "jj -R " + m.cfg.Fork
	before(t, m.f,
		"git -C "+m.cfg.Fork+" ls-remote origin refs/heads/master",
		"git -C "+m.cfg.Fork+" rev-list "+wasAtOrigin, // the comparison
		jj+" git fetch --remote upstream",
		jj+" --ignore-immutable rebase",
		"omarchy-update -y",
		"systemctl",
		"tar -x -f", // the scan's
		jj+" --ignore-working-copy --at-op op1 git push --remote origin -b master",
		"omarchy-update-restart --reboot-only",
	)
	if !strings.Contains(out(u), "Pushed master: origin's was 0ld000000000 and is now c0ffee012345") {
		t.Errorf("did not say what moved:\n%s", out(u))
	}
	// Nothing new: nothing is pushed, and that is said.
	m.f.Calls = nil
	if u, err = m.update(false); err != nil {
		t.Fatal(err)
	}
	if len(m.pushes()) > 0 || !strings.Contains(out(u), "nothing to push") {
		t.Errorf("pushed again: %v\n%s", m.pushes(), out(u))
	}
}

// Whatever stops the lead's run, or goes wrong in it, nothing is pushed.
func TestTheLeadPushesOnlyAfterACleanRun(t *testing.T) {
	for name, c := range map[string]struct {
		set   func(m *machine)
		check bool
		want  string // in what it said
		ran   bool   // the machine was updated all the same
	}{
		"origin holds a stranger": {set: func(m *machine) { m.strangers = []string{"5tranger"} }, want: "holds 1 commit that this checkout does not know"},
		"a conflict":              {set: func(m *machine) { m.behind, m.conflict = 1, true }, want: "That is the review"},
		"a problem": {set: func(m *machine) {
			m.pkgs["bat-extras"] = false
			delete(m.pkgs, "bat-extras")
			m.noBuild = map[string]bool{"nnn": true}
			delete(m.pkgs, "nnn")
		}, want: "Nothing was pushed to origin", ran: true},
		"--check":            {set: func(*machine) {}, check: true, want: "No drift"},
		"a secret":           {set: func(m *machine) { m.secret = "password=" + "Zx8Kq2LmP5vR9tW3yB6n" }, want: "c0ffee012345 onsen/hosts/box/host:2: assigned secret", ran: true},
		"an unsigned commit": {set: func(m *machine) { m.unsigned = true }, want: "1 commit under master without a good signature"},
	} {
		t.Run(name, func(t *testing.T) {
			m := publishes(t)
			c.set(m)
			u, err := m.update(c.check)
			said := out(u) + errs(u)
			if err != nil {
				said += err.Error()
			}
			if (err == nil) != c.check || !strings.Contains(said, c.want) {
				t.Errorf("err %v, said\n%s\nwant %q", err, said, c.want)
			}
			if len(m.pushes()) > 0 {
				t.Error("pushed")
			}
			if ran := m.f.Index("omarchy-update -y") >= 0; ran != c.ran {
				t.Errorf("updated the machine: %v, want %v", ran, c.ran)
			}
			if strings.Contains(said, "Zx8Kq2") {
				t.Error("gave the secret")
			}
		})
	}
}

func TestAStrangerStopsTheLeadBeforeTheRebase(t *testing.T) {
	m := publishes(t)
	m.behind = 1
	m.strangers = []string{"5tranger"}
	if _, err := m.update(false); err == nil {
		t.Fatal("ran on")
	}
	if got := append(m.f.Matching("jj -R "+m.cfg.Fork+" git fetch --remote upstream"), m.f.Matching("jj -R "+m.cfg.Fork+" --ignore-immutable rebase")...); len(got) != 0 {
		t.Errorf("went on to %q", got)
	}
}

func TestARefusedPushIsReportedAndNotRepeated(t *testing.T) {
	m := publishes(t)
	m.refused = true
	u, err := m.update(false)
	var code ExitCode
	if !errors.As(err, &code) || code == 0 {
		t.Errorf("ended with %v", err)
	}
	if n := len(m.pushes()); n != 1 {
		t.Errorf("pushed %d times", n)
	}
	if !strings.Contains(out(u), "this machine is updated, but master was not pushed") {
		t.Errorf("said\n%s", out(u))
	}
	if m.f.Index("omarchy-update-restart --reboot-only") < 0 {
		t.Error("the reboot was not offered")
	}
}

func TestTheLeadRefusesLocal(t *testing.T) {
	m := newMachine(t)
	u := m.unread()
	u.Local = true
	if err := u.Update(context.Background(), false); err == nil || !strings.Contains(err.Error(), "--local is for a machine that follows") {
		t.Errorf("ended with %v", err)
	}
}

// bootstrap.sh and onsen name the same key.
func TestTheSignerIsBootstrapsKey(t *testing.T) {
	data, err := os.ReadFile("../../bootstrap.sh")
	if err != nil {
		t.Fatal(err)
	}
	if want := "\nKEY=" + Defaults("/h", "u").Signer + "\n"; !strings.Contains(string(data), want) {
		t.Errorf("bootstrap.sh does not hold %q", want)
	}
}

// pair is the rehearsal: a lead (box) and a follower (fol), each a machine
// whose jj and git are real, over a bare origin and an upstream made here.
// Commits are signed by a key made here; pacman and the rest stay fake.
type pair struct {
	t          *testing.T
	origin, up string
	lead, fol  *machine
	// What happens while the lead's omarchy update, and its scan, run.
	during, scanning func()
	fetching         func() // and before it fetches origin
}

func sh(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func newPair(t *testing.T) *pair {
	for _, p := range []string{"jj", "git", "gpg", "gpgconf"} {
		if _, err := exec.LookPath(p); err != nil {
			t.Skip("no " + p)
		}
	}
	dir := t.TempDir()
	// A short path: gpg-agent's socket sits in it. The agent is this
	// directory's own, and has no scdaemon, so no card is ever asked.
	gnupg, err := os.MkdirTemp("/tmp", "g")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(gnupg, "gpg-agent.conf"), "disable-scdaemon\n")
	t.Cleanup(func() {
		_ = exec.Command("gpgconf", "--homedir", gnupg, "--kill", "all").Run()
		_ = exec.Command("gpgconf", "--homedir", gnupg, "--remove-socketdir").Run()
		os.RemoveAll(gnupg)
	})
	conf := filepath.Join(dir, "jj.toml")
	for k, v := range map[string]string{
		"HOME": dir, "XDG_CONFIG_HOME": filepath.Join(dir, "config"), "GNUPGHOME": gnupg, "JJ_CONFIG": conf,
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_SYSTEM": "/dev/null",
		"GIT_AUTHOR_NAME": "Else", "GIT_AUTHOR_EMAIL": "e@example.invalid", "GIT_COMMITTER_NAME": "Else", "GIT_COMMITTER_EMAIL": "e@example.invalid",
	} {
		t.Setenv(k, v)
	}
	sh(t, dir, "gpg", "--batch", "--passphrase", "", "--quick-gen-key", "T <t@example.invalid>", "ed25519", "sign", "never")
	key := regexp.MustCompile(`(?m)^fpr:+([0-9A-F]{40}):`).FindStringSubmatch(sh(t, dir, "gpg", "--batch", "--with-colons", "--list-keys"))[1]
	write(t, conf, "[user]\nname = \"T\"\nemail = \"t@example.invalid\"\n[signing]\nbehavior = \"own\"\nbackend = \"gpg\"\nkey = \""+key+"\"\n[ui]\npaginate = \"never\"\ncolor = \"never\"\n")

	p := &pair{t: t, origin: filepath.Join(dir, "origin.git"), up: filepath.Join(dir, "up")}
	sh(t, dir, "git", "init", "-q", "--bare", "-b", "master", p.origin)
	sh(t, dir, "git", "init", "-q", "-b", "quattro", p.up)
	p.upstream("u1")

	p.lead = newMachine(t)
	p.real(p.lead, key)
	fork := p.lead.cfg.Fork
	if err := os.RemoveAll(filepath.Join(fork, ".jj")); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "jj", "git", "init", "--colocate", fork)
	p.jj(p.lead, "git", "remote", "add", "upstream", p.up)
	p.jj(p.lead, "git", "remote", "add", "origin", p.origin)
	p.jj(p.lead, "git", "fetch", "--remote", "upstream")
	p.jj(p.lead, "bookmark", "track", "quattro@upstream")
	write(t, filepath.Join(fork, "onsen/hosts/fol/host"), "# fol\n")
	p.jj(p.lead, "commit", "-m", "the edition")
	p.jj(p.lead, "rebase", "-s", "@-", "-d", "quattro@upstream")
	p.jj(p.lead, "bookmark", "create", "master", "-r", "@-")
	p.jj(p.lead, "git", "push", "--remote", "origin", "-b", "master")

	p.fol = newMachine(t)
	p.real(p.fol, key)
	write(t, p.fol.cfg.HostnameFile, "fol\n")
	write(t, p.fol.cfg.record(), "tree+pkgtree+fol@x86 c0ffee012345 "+version+"\n")
	if err := os.RemoveAll(p.fol.cfg.Fork); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "jj", "git", "clone", "--colocate", p.origin, p.fol.cfg.Fork)
	return p
}

// real gives m the real jj and git on its fork, and tar. The tree id stays
// the fake's, so that the packages read as built already.
func (p *pair) real(m *machine, key string) {
	m.cfg.Signer = key
	fake := m.f.Handle
	m.f.Handle = func(c run.Cmd) (string, error) {
		line := c.String()
		if line == "omarchy-update -y" && m == p.lead && p.during != nil {
			p.during()
		}
		if strings.Contains(line, " git fetch --remote origin ") && m == p.lead && p.fetching != nil {
			p.fetching()
		}
		if c.Name == "tar" && m == p.lead && p.scanning != nil {
			p.scanning()
		}
		onFork := c.Name == "jj" || c.Name == "tar" || strings.HasPrefix(line, "git -C "+m.cfg.Fork+" ")
		if onFork && strings.HasSuffix(line, "^{tree}") {
			return "tree\n", nil
		}
		if !onFork {
			return fake(c)
		}
		cmd := exec.Command(c.Name, c.Args...)
		cmd.Env = append(os.Environ(), c.Env...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			err = errors.New(line + ": " + err.Error() + ": " + stderr.String())
		}
		return string(out), err
	}
}

func (p *pair) jj(m *machine, args ...string) string {
	p.t.Helper()
	return sh(p.t, m.cfg.Fork, "jj", args...)
}

// read is a file's content, or "" while it is not there.
func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

func (p *pair) at(m *machine, rev string) string {
	p.t.Helper()
	return p.jj(m, "--ignore-working-copy", "log", "-r", rev, "--no-graph", "-T", "commit_id")
}

func (p *pair) published() string { return sh(p.t, p.origin, "git", "rev-parse", "master") }

func (p *pair) upstream(name string) {
	p.t.Helper()
	write(p.t, filepath.Join(p.up, name), name+"\n")
	sh(p.t, p.up, "git", "add", ".")
	sh(p.t, p.up, "git", "commit", "-q", "-m", name)
}

// ours commits one file on m's master.
func (p *pair) ours(m *machine, rel, body string) {
	p.t.Helper()
	write(p.t, filepath.Join(m.cfg.Fork, rel), body)
	p.jj(m, "commit", "-m", "add "+rel)
	p.jj(m, "bookmark", "set", "master", "-r", "@-")
}

// elsewhere pushes a commit to origin from a clone of its own, unsigned.
func (p *pair) elsewhere() {
	p.t.Helper()
	dir := filepath.Join(p.t.TempDir(), "clone")
	sh(p.t, "/", "git", "clone", "-q", p.origin, dir)
	write(p.t, filepath.Join(dir, "else"), "x\n")
	sh(p.t, dir, "git", "add", ".")
	sh(p.t, dir, "git", "commit", "-q", "-m", "from elsewhere")
	sh(p.t, dir, "git", "push", "-q", "origin", "master")
}

func (p *pair) run(m *machine) *Updater {
	p.t.Helper()
	u, err := m.update(false)
	if err != nil {
		p.t.Fatalf("%v\n%s%s", err, out(u), errs(u))
	}
	return u
}

// stops runs m, which must fail saying want.
func (p *pair) stops(m *machine, want string) {
	p.t.Helper()
	u, err := m.update(false)
	if err == nil || !strings.Contains(err.Error()+out(u)+errs(u), want) {
		p.t.Errorf("ended with %v, want %q\n%s%s", err, want, out(u), errs(u))
	}
}

// The whole path: the lead rebases and publishes, and the follower lands on
// exactly that commit, though it is no descendant of the one it was on.
func TestRehearsalTheFollowerLandsOnWhatTheLeadPushed(t *testing.T) {
	p := newPair(t)
	first := p.published()
	for _, name := range []string{"u2", "u3"} { // twice: the record must hold
		p.upstream(name)
		p.run(p.lead)
		if at := p.at(p.lead, "master"); p.published() != at || at == first {
			t.Fatalf("origin is at %s, the lead at %s, both were at %s", p.published(), at, first)
		}
		p.fol.f.Calls = nil
		p.run(p.fol)
		if at := p.at(p.fol, "master"); at != p.published() || p.at(p.fol, "@-") != at {
			t.Fatalf("the follower's master is %s on @- %s, want %s", at, p.at(p.fol, "@-"), p.published())
		}
		if _, err := os.Stat(filepath.Join(p.fol.cfg.Fork, name)); err != nil {
			t.Error(err)
		}
		for _, line := range p.fol.f.Lines() {
			if strings.Contains(line, "upstream") || strings.Contains(line, "rebase") || strings.Contains(line, "push") {
				t.Errorf("the follower ran %q", line)
			}
		}
	}
	// Origin's old versions do not pile up in the follower's log.
	if got := p.jj(p.fol, "--ignore-working-copy", "log", "-r", "divergent()", "--no-graph", "-T", `commit_id ++ "\n"`); got != "" {
		t.Errorf("left behind:\n%s", got)
	}
}

// A run that rebased but did not push leaves origin on the old version of
// our own commits. Those are no stranger's.
func TestRehearsalARunAfterAnUnpushedRebaseGoesOn(t *testing.T) {
	p := newPair(t)
	p.upstream("u2")
	p.lead.noBuild = map[string]bool{"nnn": true}
	delete(p.lead.pkgs, "nnn")
	before := p.published()
	p.stops(p.lead, "Nothing was pushed")
	if p.published() != before {
		t.Fatal("pushed after a problem")
	}
	p.lead.noBuild = nil
	p.run(p.lead)
	if p.published() != p.at(p.lead, "master") {
		t.Error("the next run did not push")
	}
}

func TestRehearsalOriginMovedBehindTheLeadsBack(t *testing.T) {
	p := newPair(t)
	p.upstream("u2")
	p.elsewhere()
	was, theirs := p.at(p.lead, "master"), p.published()
	for range 2 { // the second run, with nothing new to fetch, stops too
		p.stops(p.lead, "from elsewhere")
		if p.at(p.lead, "master") != was || p.published() != theirs || p.at(p.lead, "master@origin") != was {
			t.Fatalf("master went from %s to %s, origin's from %s to %s", was, p.at(p.lead, "master"), theirs, p.published())
		}
		if got := p.at(p.lead, "@-"); got != was {
			t.Fatalf("the working copy moved to %s", got)
		}
	}
	u := p.lead.unread()
	if err := u.Update(context.Background(), true); err == nil || !strings.Contains(err.Error(), "a run would stop") {
		t.Errorf("the check ended with %v", err)
	}
}

func TestRehearsalOriginMovesDuringTheRun(t *testing.T) {
	p := newPair(t)
	p.upstream("u2")
	p.during = p.elsewhere
	p.stops(p.lead, "not pushed: origin's master holds 1 commit that this checkout does not know")
	if sh(t, p.origin, "git", "log", "-1", "--format=%s", "master") != "from elsewhere" {
		t.Error("the push went over the other's commit")
	}
}

// And after the last look, where only jj's own check is left.
func TestRehearsalOriginMovesDuringTheScan(t *testing.T) {
	p := newPair(t)
	p.upstream("u2")
	p.scanning = func() { p.scanning = nil; p.elsewhere() }
	p.stops(p.lead, "refs/heads/master (reason: stale info)")
	if sh(t, p.origin, "git", "log", "-1", "--format=%s", "master") != "from elsewhere" {
		t.Error("the push went over the other's commit")
	}
}

// And between that look and the fetch: what came with it was not looked at.
func TestRehearsalOriginMovesBeforeTheFetch(t *testing.T) {
	p := newPair(t)
	p.ours(p.lead, "more", "x\n")
	p.run(p.lead)
	known := p.published()
	// Origin on an older master of ours is one to fetch, and no stranger.
	sh(t, p.origin, "git", "update-ref", "refs/heads/master", known+"~1")
	p.upstream("u2")
	p.fetching = func() { p.fetching = nil; p.elsewhere() }
	p.stops(p.lead, "while this looked")
	if sh(t, p.origin, "git", "log", "-1", "--format=%s", "master") != "from elsewhere" {
		t.Error("the push went over the other's commit")
	}
}

func TestRehearsalMasterMovesDuringTheRun(t *testing.T) {
	p := newPair(t)
	p.upstream("u2")
	before := p.published()
	p.during = func() { p.ours(p.lead, "late", "x\n") }
	p.stops(p.lead, "that was not installed here")
	if p.published() != before {
		t.Error("pushed what was not installed")
	}
}

// A key added in one commit and taken out in the next would still be
// published.
func TestRehearsalASecretInAnEarlierCommitStopsThePush(t *testing.T) {
	p := newPair(t)
	before := p.published()
	p.ours(p.lead, "onsen/hosts/box/note", "password="+"Zx8Kq2LmP5vR9tW3yB6n\n")
	p.ours(p.lead, "onsen/hosts/box/note", "password in the store\n")
	p.stops(p.lead, "onsen/hosts/box/note:1: assigned secret")
	if p.published() != before {
		t.Error("pushed")
	}
}

func TestRehearsalAFollowerStopsOnItsOwnCommits(t *testing.T) {
	p := newPair(t)
	p.ours(p.fol, "mine", "x\n")
	mine := p.at(p.fol, "master")
	p.upstream("u2")
	p.run(p.lead)
	for range 2 {
		p.stops(p.fol, "add mine")
		if p.at(p.fol, "master") != mine {
			t.Fatal("master moved")
		}
	}
	if n := p.fol.f.Matching("omarchy-update"); len(n) != 0 {
		t.Errorf("updated: %q", n)
	}
	u := p.fol.unread()
	u.Local = true
	if err := u.Update(context.Background(), false); err != nil {
		t.Fatalf("--local: %v\n%s%s", err, out(u), errs(u))
	}
	if p.at(p.fol, "master") != mine || !strings.Contains(out(u), "not what origin has: it holds 1 commit of its own") {
		t.Errorf("--local built something else:\n%s", out(u))
	}
}

func TestRehearsalAFollowerBuildsOnlyASignedCommit(t *testing.T) {
	p := newPair(t)
	p.elsewhere()
	was := p.at(p.fol, "master")
	for range 2 {
		p.stops(p.fol, "no good signature by the edition's key")
		if p.at(p.fol, "master") != was || p.at(p.fol, "@-") != was || p.at(p.fol, "master@origin") != was {
			t.Fatal("the checkout moved, or fetched what it refused")
		}
	}
	for _, name := range []string{"makepkg", "go", "omarchy-update"} {
		if got := p.fol.f.Matching(name); len(got) != 0 {
			t.Errorf("ran %q", got)
		}
	}
	// Once origin holds the edition's again, the follower goes there.
	sh(t, p.origin, "git", "update-ref", "refs/heads/master", was)
	p.lead.originAt = ""
	p.upstream("u2")
	p.run(p.lead)
	p.run(p.fol)
	if p.at(p.fol, "master") != p.published() {
		t.Error("the follower did not recover")
	}
	// A good signature by another key is refused too.
	p.fol.cfg.Signer = strings.Repeat("0", 40)
	p.stops(p.fol, "no good signature")
}

func TestRehearsalAFollowerDoesNotGoBack(t *testing.T) {
	p := newPair(t)
	old := p.published()
	p.ours(p.lead, "more", "x\n")
	p.run(p.lead)
	p.run(p.fol)
	now := p.at(p.fol, "master")
	sh(t, p.origin, "git", "update-ref", "refs/heads/master", old)
	for range 2 {
		p.stops(p.fol, "has gone back")
		if p.at(p.fol, "master") != now {
			t.Fatal("master went back")
		}
	}
}

// A machine cloned before the lead made its host file gets it by running
// the update.
func TestRehearsalANewMachinesHostFileArrives(t *testing.T) {
	p := newPair(t)
	write(t, p.fol.cfg.HostnameFile, "lap\n")
	write(t, p.fol.cfg.record(), "tree+pkgtree+lap@x86 c0ffee012345 "+version+"\n")
	p.stops(p.fol, "Run onsen host new lap on the lead")
	p.ours(p.lead, "onsen/hosts/lap/host", "# lap\n")
	p.run(p.lead)
	if u := p.run(p.fol); !strings.Contains(out(u), "This is lap on x86") {
		t.Errorf("said\n%s", out(u))
	}
}

// What settles a follower's drift is a commit made on the lead, so the
// drift check reads the checkout after it has moved.
func TestRehearsalAFollowersDriftIsSettledFromTheLead(t *testing.T) {
	p := newPair(t)
	p.fol.pkgs["extra-tool"] = true
	p.stops(p.fol, "extra-tool")
	p.ours(p.lead, "onsen/hosts/fol/packages", "extra-tool\n")
	p.run(p.lead)
	p.run(p.fol)
}

// --check says what each kind would do, and moves nothing.
func TestRehearsalCheck(t *testing.T) {
	p := newPair(t)
	p.ours(p.lead, "more", "x\n")
	p.upstream("u2")
	refs := func(m *machine) string {
		return sh(t, m.cfg.Fork, "git", "for-each-ref") + p.at(m, "@") + p.jj(m, "--ignore-working-copy", "op", "log", "--no-graph", "-n", "1", "-T", "id")
	}
	check := func(m *machine, wants ...string) {
		t.Helper()
		was, record := refs(m), read(t, m.cfg.atOrigin())
		u, err := m.update(true)
		if err != nil {
			t.Fatalf("%v\n%s%s", err, out(u), errs(u))
		}
		for _, want := range wants {
			if !strings.Contains(out(u), want) {
				t.Errorf("did not say %q:\n%s", want, out(u))
			}
		}
		if now := refs(m); now != was {
			t.Errorf("a check moved something:\n%s\nnow\n%s", was, now)
		}
		if read(t, m.cfg.atOrigin()) != record {
			t.Error("a check wrote the record")
		}
	}
	check(p.lead, "This machine leads", "1 commit behind quattro@upstream", "has not seen 1 commit of ours")
	check(p.fol, "This machine follows", "Already on it")
	p.run(p.lead)
	check(p.lead, "a run would push nothing")
	check(p.fol, "3 commits behind it. A run would build "+p.published()[:12])
	p.ours(p.lead, "again", "x\n")
	check(p.lead, "A run would push "+p.at(p.lead, "master")[:12]+" to origin, with 1 commit of ours")
}

// A lead that died between the fetch and putting master back is on the
// other's commit, as after a fetch by hand. The rebase would sign it as the
// edition's own, whoever its author claims to be.
func TestRehearsalAFetchByHandDoesNotPassAStrangerOff(t *testing.T) {
	for _, upstreamMoved := range []bool{false, true} {
		p := newPair(t)
		t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
		t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
		p.elsewhere()
		theirs := p.published()
		p.jj(p.lead, "git", "fetch", "--remote", "origin")
		p.jj(p.lead, "new", "master")
		if upstreamMoved {
			p.upstream("u2")
		}
		p.stops(p.lead, "1 commit under master without a good signature")
		if u, err := p.lead.update(true); err == nil || !strings.Contains(err.Error()+errs(u), "from elsewhere") {
			t.Errorf("the check ended with %v", err)
		}
		if p.published() != theirs || p.at(p.lead, "master") != theirs || len(p.lead.f.Matching("omarchy-update")) != 0 {
			t.Errorf("upstream moved %v: went on", upstreamMoved)
		}
		// The way out it gives, for a commit that belongs there.
		p.jj(p.lead, "--ignore-immutable", "sign", "-r", theirs)
		p.run(p.lead)
		p.run(p.fol)
	}
}

func TestRehearsalAConflictedMasterSaysTheWayOut(t *testing.T) {
	p := newPair(t)
	p.ours(p.lead, "more", "x\n")
	p.ours(p.fol, "mine", "x\n")
	p.elsewhere()
	for _, m := range []*machine{p.lead, p.fol} {
		mine := p.at(m, "master")
		p.jj(m, "git", "fetch", "--remote", "origin")
		p.stops(m, "master is conflicted")
		u, err := m.update(true)
		if err == nil || !strings.Contains(err.Error(), "master is conflicted") || !strings.Contains(err.Error(), mine[:12]) {
			t.Errorf("the check ended with %v\n%s", err, out(u))
		}
	}
}

// What is pushed is what was checked, though someone commits meanwhile.
func TestRehearsalMasterMovesDuringTheScan(t *testing.T) {
	p := newPair(t)
	p.upstream("u2")
	p.scanning = func() { p.scanning = nil; p.ours(p.lead, "late", "x\n") }
	p.run(p.lead)
	late := p.at(p.lead, "master")
	if got := p.published(); got == late || got != p.at(p.lead, "master-") {
		t.Errorf("published %s; master is %s", got, late)
	}
}

// A commit of ours, published and then dropped here, is no stranger's.
func TestRehearsalTheLeadDropsACommit(t *testing.T) {
	p := newPair(t)
	p.ours(p.lead, "more", "x\n")
	p.run(p.lead)
	p.jj(p.lead, "--ignore-immutable", "abandon", "--retain-bookmarks", "master")
	p.jj(p.lead, "new", "master")
	p.upstream("u2")
	p.run(p.lead)
	p.run(p.fol)
	if _, err := os.Stat(filepath.Join(p.fol.cfg.Fork, "more")); err == nil || p.published() != p.at(p.fol, "master") {
		t.Error("the dropped commit is still there")
	}
	// One pushed on top is.
	p.elsewhere()
	p.stops(p.lead, "holds 1 commit that this checkout does not know")
	// And the way out, when it is to go.
	write(t, p.lead.cfg.atOrigin(), p.published()+"\n")
	p.run(p.lead)
	if p.published() != p.at(p.lead, "master") {
		t.Error("the way out did not lead to a push")
	}
}

// A host file no build can read stops the push, and if one gets to a
// machine all the same, the lead's fix still reaches it.
func TestRehearsalABadHostFile(t *testing.T) {
	p := newPair(t)
	before := p.published()
	p.ours(p.lead, "onsen/hosts/fol/host", "feature nothing\n")
	p.stops(p.lead, "hosts/fol/host:1: feature nothing has no directory")
	if p.published() != before {
		t.Fatal("pushed a host file that stops a machine")
	}
	p.jj(p.lead, "git", "push", "--remote", "origin", "-b", "master")
	p.stops(p.fol, "feature nothing has no directory")
	p.ours(p.lead, "onsen/hosts/fol/host", "# fol\n")
	p.run(p.lead)
	p.run(p.fol)
	// The lead itself does not go looking on origin for what it alone makes.
	p.ours(p.lead, "onsen/hosts/box/host", "lead\nfeature nothing\n")
	p.lead.f.Calls = nil
	p.stops(p.lead, "feature nothing has no directory")
	if got := p.lead.f.Matching("git"); len(got) != 0 {
		t.Errorf("the lead ran %q", got)
	}
}

// jj commit moves no bookmark, so a commit can sit under the working copy
// with master none the wiser.
func TestRehearsalAFollowerStopsOnACommitMasterDoesNotHold(t *testing.T) {
	p := newPair(t)
	write(t, filepath.Join(p.fol.cfg.Fork, "mine"), "x\n")
	p.jj(p.fol, "commit", "-m", "add mine")
	mine := p.at(p.fol, "@-")
	p.upstream("u2")
	p.run(p.lead)
	p.stops(p.fol, "add mine")
	if u, err := p.fol.update(true); err == nil || !strings.Contains(err.Error(), "bookmark set master -r "+mine[:12]) {
		t.Errorf("the check ended with %v\n%s", err, out(u))
	}
	if p.at(p.fol, "@-") != mine {
		t.Error("the commit was rewritten")
	}
	u := p.fol.unread()
	u.Local = true
	if err := u.Update(context.Background(), false); err == nil {
		t.Error("--local built without it")
	}
}

// A commit made here on another head keeps what it sits on.
func TestRehearsalFollowLeavesOtherWorkAlone(t *testing.T) {
	p := newPair(t)
	p.jj(p.fol, "new", "master", "-m", "a side idea")
	write(t, filepath.Join(p.fol.cfg.Fork, "side"), "x\n")
	p.jj(p.fol, "new", "master")
	side := p.at(p.fol, `description(substring:"a side idea")`)
	p.upstream("u2")
	p.run(p.lead)
	p.run(p.fol)
	if got := p.at(p.fol, `description(substring:"a side idea")`); got != side {
		t.Errorf("the other head was rewritten, from %s to %s", side, got)
	}
}

// The steps a stopped follower is given work.
func TestRehearsalTheWayBackForACommitTakenToTheLead(t *testing.T) {
	p := newPair(t)
	p.ours(p.fol, "mine", "x\n")
	p.ours(p.lead, "mine", "x\n") // taken to the lead
	p.upstream("u2")
	p.run(p.lead)
	u, err := p.fol.update(false)
	if err == nil {
		t.Fatalf("ran on:\n%s", out(u))
	}
	p.follow(p.fol, err)
	p.run(p.fol)
	if p.at(p.fol, "master") != p.published() {
		t.Error("not on origin's")
	}
}

func TestRehearsalLocalMustBeSignedToo(t *testing.T) {
	p := newPair(t)
	p.signing("drop")
	p.ours(p.fol, "unsigned", "x\n")
	p.signing("own")
	p.ours(p.fol, "signed", "x\n") // the tip is good, and so is origin's
	u := p.fol.unread()
	u.Local = true
	err := u.Update(context.Background(), false)
	if err == nil || !strings.Contains(err.Error(), "1 commit under master without a good signature") || !strings.Contains(errs(u), "add unsigned") {
		t.Errorf("ended with %v\n%s", err, errs(u))
	}
}

// signing sets when jj signs a commit: "own", as the operator's jj does, or
// "drop", never.
func (p *pair) signing(behavior string) {
	p.t.Helper()
	conf := os.Getenv("JJ_CONFIG")
	write(p.t, conf, regexp.MustCompile(`behavior = "\w+"`).ReplaceAllString(read(p.t, conf), `behavior = "`+behavior+`"`))
}

func TestRehearsalANewMachinesOwnEditsAreKept(t *testing.T) {
	p := newPair(t)
	write(t, p.fol.cfg.HostnameFile, "lap\n")
	write(t, filepath.Join(p.fol.cfg.Fork, "edit"), "x\n")
	p.stops(p.fol, "working copy is dirty")
}

// Only master is fetched: what else origin holds is not this run's.
func TestRehearsalTheFetchTakesMasterAlone(t *testing.T) {
	p := newPair(t)
	p.jj(p.lead, "bookmark", "create", "side", "-r", "master")
	p.jj(p.lead, "git", "push", "--remote", "origin", "-b", "side")
	side := p.at(p.lead, "side")
	p.ours(p.lead, "more", "x\n")
	p.jj(p.lead, "git", "push", "--remote", "origin", "-b", "master")
	moved := p.published()
	sh(t, p.origin, "git", "update-ref", "refs/heads/side", moved)
	sh(t, p.origin, "git", "tag", "master", side)
	u := p.fol.unread()
	if err := u.fork().FetchOrigin(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := p.jj(p.fol, "--ignore-working-copy", "tag", "list") + p.jj(p.fol, "--ignore-working-copy", "bookmark", "list", "-a", "side"); got != "" {
		t.Errorf("the fetch brought %s", got)
	}
	if u.fork().OriginCommit(context.Background()) != moved {
		t.Error("the fetch did not bring master")
	}
}

func TestRehearsalCheckNamesAStrangerWithUpstreamAway(t *testing.T) {
	p := newPair(t)
	t.Setenv("GIT_AUTHOR_NAME", "E\x1b[31mvil")
	p.elsewhere()
	if err := os.Rename(p.up, p.up+".away"); err != nil {
		t.Fatal(err)
	}
	u, err := p.lead.update(true)
	if err == nil || !strings.Contains(err.Error(), "a run would stop") {
		t.Errorf("ended with %v", err)
	}
	if strings.Contains(errs(u), "\x1b") || !strings.Contains(errs(u), "E[31mvil") {
		t.Errorf("said %q", errs(u))
	}
}

// Someone fetches while the run is on, and puts master back: jj would now
// push over what it fetched.
func TestRehearsalAFetchDuringTheRunHidesNoStranger(t *testing.T) {
	p := newPair(t)
	p.upstream("u2")
	p.during = func() {
		was := p.at(p.lead, "master")
		p.elsewhere()
		p.jj(p.lead, "git", "fetch", "--remote", "origin")
		p.jj(p.lead, "bookmark", "set", "--allow-backwards", "master", "-r", was)
	}
	p.stops(p.lead, "holds 1 commit that this checkout does not know")
	if sh(t, p.origin, "git", "log", "-1", "--format=%s", "master") != "from elsewhere" {
		t.Error("the push went over the other's commit")
	}
}

// A rebase that did not sign, as with the card's setting lost, is not
// published: every follower would refuse it.
func TestRehearsalAnUnsignedRebaseIsNotPushed(t *testing.T) {
	p := newPair(t)
	p.signing("drop")
	before := p.published()
	p.upstream("u2")
	p.stops(p.lead, "was not pushed: 1 commit under master without a good signature")
	if p.published() != before {
		t.Error("pushed it")
	}
}

// What a run saw on origin is known to the next, though that run had a
// problem and the commit has been dropped here since.
func TestRehearsalARunWithAProblemStillKnowsWhatItSaw(t *testing.T) {
	p := newPair(t)
	p.ours(p.lead, "more", "x\n")
	p.jj(p.lead, "git", "push", "--remote", "origin", "-b", "master")
	p.lead.noBuild = map[string]bool{"nnn": true}
	delete(p.lead.pkgs, "nnn")
	p.stops(p.lead, "Nothing was pushed")
	p.lead.noBuild = nil
	p.jj(p.lead, "--ignore-immutable", "abandon", "--retain-bookmarks", "master")
	p.jj(p.lead, "new", "master")
	p.run(p.lead)
}

// After a fetch by hand origin's new commits are the ones jj knows. The old
// ones under this checkout are still origin's, not made here.
func TestRehearsalAFollowerKnowsOriginsOldCommits(t *testing.T) {
	for _, ranBefore := range []bool{true, false} {
		p := newPair(t)
		if ranBefore {
			p.upstream("u2")
			p.run(p.lead)
			p.run(p.fol)
		}
		p.ours(p.fol, "mine", "x\n")
		mine := p.at(p.fol, "master")
		if !ranBefore {
			p.stops(p.fol, "holds 1 commit that origin does not have")
		}
		p.upstream("u3")
		p.run(p.lead)
		p.jj(p.fol, "git", "fetch", "--remote", "origin")
		p.jj(p.fol, "bookmark", "set", "--allow-backwards", "master", "-r", mine)
		p.jj(p.fol, "new", "master")
		p.stops(p.fol, "holds 1 commit that origin does not have")
	}
}

// Every master the lead published stays signed. Once a rebase lies between,
// an old one is no ancestor of the one a follower is on.
func TestRehearsalAFollowerRefusesAnOlderMaster(t *testing.T) {
	p := newPair(t)
	old := p.published()
	time.Sleep(1100 * time.Millisecond) // a commit's time is in seconds
	p.upstream("u2")
	p.run(p.lead)
	p.run(p.fol)
	now := p.at(p.fol, "master")
	sh(t, p.origin, "git", "update-ref", "refs/heads/master", old)
	p.fol.f.Calls = nil
	p.stops(p.fol, "origin's master has gone back")
	if p.at(p.fol, "master") != now || p.at(p.fol, "master@origin") != now || p.at(p.fol, "@-") != now {
		t.Error("the checkout moved")
	}
	if got := p.fol.f.Matching("omarchy-update"); len(got) != 0 {
		t.Errorf("ran %q", got)
	}
	u, err := p.fol.update(true)
	if err == nil {
		t.Fatalf("the check passed it:\n%s", out(u))
	}
	// The way out, when it was meant.
	p.follow(p.fol, err)
	p.run(p.fol)
	if p.at(p.fol, "master") != old {
		t.Error("the way out did not lead there")
	}
}

// git ls-remote matches a name's tail, and lists the decoys first.
func TestRehearsalADecoyIsNotMaster(t *testing.T) {
	p := newPair(t)
	good := p.published()
	p.elsewhere()
	theirs := p.published()
	for _, decoy := range []string{"refs/a/refs/heads/master", "refs/heads/a/refs/heads/master"} {
		sh(t, p.origin, "git", "update-ref", decoy, good)
	}
	for _, m := range []*machine{p.lead, p.fol} {
		if got, err := m.unread().peekOrigin(context.Background()); err != nil || got != theirs {
			t.Errorf("read %s (%v), want %s", got, err, theirs)
		}
	}
	p.stops(p.lead, "holds 1 commit that this checkout does not know")
	p.stops(p.fol, "no good signature")
	// Nothing but decoys is no master at all.
	sh(t, p.origin, "git", "update-ref", "-d", "refs/heads/master")
	p.stops(p.fol, "no such branch")
}

// jj signs what its user authored. A contributor's commit, signed here by
// hand, comes out of the next rebase unsigned, under a signed tip.
func TestRehearsalAnUnsignedCommitUnderASignedTipStopsThePush(t *testing.T) {
	p := newPair(t)
	write(t, filepath.Join(p.lead.cfg.Fork, "contrib"), "x\n")
	p.jj(p.lead, "commit", "-m", "a contribution")
	p.jj(p.lead, "metaedit", "-r", "@-", "--author", "Other <o@example.invalid>")
	p.jj(p.lead, "sign", "-r", "@-")
	p.jj(p.lead, "bookmark", "set", "master", "-r", "@-")
	p.ours(p.lead, "on-top", "x\n")
	p.run(p.lead)
	was := p.published()
	p.upstream("u2")
	p.stops(p.lead, "was not pushed: 1 commit under master without a good signature")
	if p.published() != was {
		t.Fatal("pushed it")
	}
	contrib := p.at(p.lead, "master-")
	p.jj(p.lead, "--ignore-immutable", "sign", "-r", contrib)
	p.run(p.lead) // the way out it gives
	p.run(p.fol)
}

// A stranger's commit whose author line says it is ours sits on our own, so
// a rebase could carry it along and sign it.
func TestRehearsalADiscardedStrangerIsNeverSigned(t *testing.T) {
	for _, how := range []string{"", "fetched by hand", "no rebase in that run"} {
		fetchedByHand := how == "fetched by hand"
		p := newPair(t)
		t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
		p.elsewhere()
		theirs, mine := p.published(), p.at(p.lead, "master")
		p.stops(p.lead, "does not know")
		if fetchedByHand {
			p.jj(p.lead, "git", "fetch", "--remote", "origin")
			p.jj(p.lead, "bookmark", "set", "--allow-backwards", "master", "-r", mine)
			p.jj(p.lead, "new", "master")
		}
		write(t, p.lead.cfg.atOrigin(), theirs+"\n") // it is to go
		if how != "no rebase in that run" {
			p.upstream("u2")
		}
		if fetchedByHand {
			p.stops(p.lead, "1 commit on top of ours without a good signature")
			p.jj(p.lead, "abandon", "--ignore-immutable", theirs)
		}
		p.run(p.lead)
		p.upstream("u3")
		p.run(p.lead)
		if p.published() != p.at(p.lead, "master") {
			t.Error("the discard did not lead to a push")
		}
		all := sh(t, p.lead.cfg.Fork, "git", "cat-file", "--batch-check=%(objecttype) %(objectname)", "--batch-all-objects")
		seen := 0
		for _, line := range strings.Split(all, "\n") {
			id, ok := strings.CutPrefix(line, "commit ")
			if !ok || sh(t, p.lead.cfg.Fork, "git", "log", "-1", "--format=%s", id) != "from elsewhere" {
				continue
			}
			seen++
			if got := sh(t, p.lead.cfg.Fork, "git", "log", "-1", "--format=%G?", id); got != "N" {
				t.Errorf("%q: the stranger's %s is signed (%s)", how, id, got)
			}
		}
		if seen == 0 {
			t.Error("the stranger's commit is not there to look at")
		}
	}
}

// What else sits on the commit the follower leaves keeps it: another
// bookmark, or another workspace working on that very commit.
func TestRehearsalFollowKeepsWhatIsHeld(t *testing.T) {
	for name, hold := range map[string]func(p *pair){
		"a bookmark": func(p *pair) { p.jj(p.fol, "bookmark", "create", "keep", "-r", "master") },
		"a workspace": func(p *pair) {
			dir := filepath.Join(p.t.TempDir(), "second")
			p.jj(p.fol, "workspace", "add", "--name", "second", dir)
			sh(p.t, dir, "jj", "--ignore-immutable", "edit", "master")
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPair(t)
			old := p.at(p.fol, "master")
			hold(p)
			p.upstream("u2")
			p.run(p.lead)
			p.run(p.fol)
			// Naming a hidden commit shows it, so look for it among them all.
			if got := p.jj(p.fol, "--ignore-working-copy", "log", "-r", "all()", "--no-graph", "-T", `commit_id ++ "\n"`); !strings.Contains(got, old) {
				t.Errorf("the commit %s holds is gone", name)
			}
		})
	}
}

// follow does the jj steps an error gives.
func (p *pair) follow(m *machine, err error) {
	p.t.Helper()
	steps := regexp.MustCompile(`jj -R (\S+) (git fetch [^,]+|bookmark set [^,]+|new [^\s,]+)`).FindAllStringSubmatch(err.Error(), -1)
	if len(steps) != 3 {
		p.t.Fatalf("gave %q in %v", steps, err)
	}
	for _, s := range steps {
		p.jj(m, strings.Fields(s[2])...)
	}
}
