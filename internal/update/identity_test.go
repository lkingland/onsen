package update

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pub = "/ssh_host_ed25519_key.pub"

// identityBox is a machine with a live host key pair and node key. first
// makes the next run its first: no gold record.
func identityBox(t *testing.T, first bool) (m *machine, tailscale, ssh string) {
	m = newMachine(t)
	tailscale, ssh = m.cfg.Roots[0].Path, m.cfg.Roots[1].Path
	write(t, ssh+"/ssh_host_ed25519_key", "key\n")
	write(t, ssh+pub, "pub\n")
	if first {
		if err := os.Remove(m.cfg.gold()); err != nil {
			t.Fatal(err)
		}
	}
	return m, tailscale, ssh
}

func isFile(t *testing.T, path, want string) {
	t.Helper()
	if body, err := os.ReadFile(path); err != nil || string(body) != want {
		t.Errorf("%s is %q (%v), want %q", path, body, err, want)
	}
}

func (m *machine) mustUpdate(t *testing.T) *Updater {
	t.Helper()
	u, err := m.update(false)
	if err != nil {
		t.Fatalf("%v\n%s%s", err, out(u), errs(u))
	}
	return u
}

func TestAnUpdateMovesThisMachinesCopiesOnce(t *testing.T) {
	m, tailscale, ssh := identityBox(t, false)
	write(t, tailscale, "node\n")
	write(t, m.cfg.Identity+tailscale, "node\n")
	write(t, m.cfg.Identity+ssh+"/ssh_host_ed25519_key", "key\n")
	write(t, m.cfg.Identity+ssh+pub, "pub\n")

	u := m.mustUpdate(t)
	if !strings.Contains(out(u), "==> Moving this machine's identity copies (") || !strings.Contains(out(u), " into "+m.store()+".\n") {
		t.Errorf("the run does not say what it moved:\n%s", out(u))
	}
	if strings.Contains(out(u), "Capturing") {
		t.Errorf("copies that moved were captured again:\n%s", out(u))
	}
	for _, path := range []string{tailscale, ssh + "/ssh_host_ed25519_key", ssh + pub} {
		if m.exists(m.cfg.Identity + path) {
			t.Errorf("a copy of %s is still in the old layout", path)
		}
		if !m.exists(m.store() + path) {
			t.Errorf("no copy of %s under %s", path, m.store())
		}
	}
	if u := m.mustUpdate(t); strings.Contains(out(u), "Moving this") {
		t.Error("a second run moved something")
	}
}

// Another machine's copies in the old layout: a first run restores nothing
// from them, a later one captures its own beside them, and they stay.
func TestAnotherMachinesOldCopiesAreLeftAlone(t *testing.T) {
	for _, first := range []bool{true, false} {
		m, tailscale, ssh := identityBox(t, first)
		write(t, m.cfg.Identity+tailscale, "another's node\n")
		write(t, m.cfg.Identity+ssh+pub, "another's pub\n")
		u := m.mustUpdate(t)
		if m.exists(tailscale) {
			t.Errorf("first %v: another machine's node key was restored", first)
		}
		isFile(t, ssh+pub, "pub\n")
		isFile(t, m.cfg.Identity+tailscale, "another's node\n")
		isFile(t, m.cfg.Identity+ssh+pub, "another's pub\n")
		said := 0
		for _, line := range strings.Split(out(u), "\n") {
			if strings.Contains(line, "are not shown to be this machine's") && strings.Contains(line, "put their SSH host keys back in /etc/ssh first") {
				said++
			}
		}
		if said != 1 {
			t.Errorf("first %v: said %d times whose copies they are not:\n%s", first, said, out(u))
		}
		if m.exists(m.store()) == first {
			t.Errorf("first %v: the host's directory exists: %v", first, !first)
		}
	}
}

// nimbus's first run: aurora's directory is there, its own is not. It
// restores and captures nothing; the next run captures its own.
func TestAFirstRunNeverReadsAnotherHostsDirectory(t *testing.T) {
	m, tailscale, ssh := identityBox(t, true)
	aurora := filepath.Join(m.cfg.Identity, "aurora")
	write(t, aurora+tailscale, "aurora's node\n")
	write(t, aurora+ssh+pub, "aurora's pub\n")
	write(t, aurora+ssh+"/ssh_host_rsa_key", "aurora's rsa\n")

	u := m.mustUpdate(t)
	if m.exists(tailscale) || m.exists(ssh+"/ssh_host_rsa_key") {
		t.Error("a file of aurora's was restored")
	}
	if m.exists(m.store()) {
		t.Error("a first run captured something")
	}
	for _, word := range []string{"Restoring", "Capturing", "identity copies"} {
		if strings.Contains(out(u), word) {
			t.Errorf("said %q:\n%s", word, out(u))
		}
	}
	for _, line := range m.f.Lines() {
		if strings.Contains(line, aurora) {
			t.Errorf("ran %q", line)
		}
	}

	m.mustUpdate(t)
	isFile(t, m.store()+ssh+pub, "pub\n")
	isFile(t, aurora+ssh+pub, "aurora's pub\n")
	if m.exists(tailscale) {
		t.Error("the second run restored aurora's node key")
	}
}

// Copies in both places are not settled by guessing: the run stops before
// it captures or enables anything.
func TestCopiesInBothPlacesStopTheRun(t *testing.T) {
	m, tailscale, ssh := identityBox(t, false)
	write(t, tailscale, "node v2\n")
	write(t, m.cfg.Identity+ssh+pub, "pub\n")
	write(t, m.store()+tailscale, "node v1\n")
	u, err := m.update(false)
	if err == nil || !strings.Contains(err.Error(), "both hold this machine's copies") {
		t.Fatalf("err %v", err)
	}
	isFile(t, m.store()+tailscale, "node v1\n")
	if strings.Contains(out(u), "Enabling the declared services.") {
		t.Error("the run went on")
	}
}

func TestCompareIdentityChangesNothing(t *testing.T) {
	m, tailscale, ssh := identityBox(t, false)
	write(t, tailscale, "node\n")
	write(t, m.cfg.Identity+tailscale, "node\n")
	write(t, m.cfg.Identity+ssh+pub, "pub\n")
	u := m.unread()
	if err := u.CompareIdentity(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	entry := strings.Split(tailscale, "/")[1]
	for _, want := range []string{
		"    " + filepath.Join(m.cfg.Identity, entry) + " -> " + filepath.Join(m.store(), entry) + "\n",
		"live only  " + ssh + "/ssh_host_ed25519_key\n",
		"2 of 3 the same as in " + m.cfg.Identity + "\n",
	} {
		if !strings.Contains(out(u), want) {
			t.Errorf("does not say %q:\n%s", want, out(u))
		}
	}
	if m.exists(m.store()) || !m.exists(m.cfg.Identity+tailscale) {
		t.Error("something moved")
	}

	// --capture moves first, so it never captures beside the old copies.
	u = m.unread()
	if err := u.CompareIdentity(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	isFile(t, m.store()+ssh+"/ssh_host_ed25519_key", "key\n")
	isFile(t, m.store()+tailscale, "node\n")
	if m.exists(filepath.Join(m.cfg.Identity, entry)) {
		t.Error("the old layout is still there")
	}
}

// addHost gives the fork another host's file.
func (m *machine) addHost(t *testing.T, name string) {
	write(t, filepath.Join(m.cfg.Fork, "onsen/hosts", name, "host"), "# "+name+"\n")
}

// --host with another machine's name never moves, captures or restores: that
// would write one machine's keys over another's, or bring it up as the other.
func TestHostNamingAnotherMachineTouchesNoKeys(t *testing.T) {
	for _, first := range []bool{true, false} {
		m, tailscale, ssh := identityBox(t, first)
		m.addHost(t, "aurora")
		m.cfg.Host = "aurora"
		aurora := filepath.Join(m.cfg.Identity, "aurora")
		write(t, aurora+tailscale, "aurora's node\n")
		write(t, aurora+ssh+pub, "aurora's pub\n")
		m.f.Calls = nil

		u, err := m.update(false)
		if err == nil || !strings.Contains(err.Error(), "this machine is box, not aurora") {
			t.Fatalf("first %v: update: err %v", first, err)
		}
		if got := m.f.Lines(); len(got) != 1 || got[0] != "omarchy-hw-platform" {
			t.Errorf("first %v: an update ran %q before it refused", first, got)
		}
		if err := u.identity(context.Background()); err == nil {
			t.Errorf("first %v: the identity step ran", first)
		}
		u = m.unread()
		if err := u.CompareIdentity(context.Background(), true); err == nil || !strings.Contains(err.Error(), "this machine is box, not aurora") {
			t.Errorf("first %v: --capture: err %v", first, err)
		}
		if m.exists(tailscale) {
			t.Error("aurora's node key was restored")
		}
		isFile(t, aurora+tailscale, "aurora's node\n")
		isFile(t, aurora+ssh+pub, "aurora's pub\n")

		// Looking is fine.
		u = m.unread()
		if err := u.CompareIdentity(context.Background(), false); err != nil {
			t.Error(err)
		}
		if !strings.Contains(out(u), "differ     "+ssh+pub+"\n") {
			t.Errorf("does not compare with aurora's:\n%s", out(u))
		}
	}
	// Its own name is no other machine's.
	m, _, _ := identityBox(t, false)
	m.cfg.Host = "box"
	m.mustUpdate(t)
}

// A rebuilt machine whose only copies are in the old layout: its fresh host
// keys prove nothing. Doing what the run says loses no key.
func TestARebuiltMachineFollowingTheMessageKeepsItsKeys(t *testing.T) {
	m, tailscale, ssh := identityBox(t, true)
	write(t, ssh+"/ssh_host_ed25519_key", "fresh key\n")
	write(t, ssh+pub, "fresh pub\n")
	write(t, m.cfg.Identity+ssh+"/ssh_host_ed25519_key", "key\n")
	write(t, m.cfg.Identity+ssh+pub, "pub\n")
	write(t, m.cfg.Identity+tailscale, "node\n")
	m.mustUpdate(t)
	isFile(t, m.cfg.Identity+ssh+"/ssh_host_ed25519_key", "key\n")

	write(t, ssh+"/ssh_host_ed25519_key", "key\n")
	write(t, ssh+pub, "pub\n")
	m.mustUpdate(t)
	isFile(t, m.store()+ssh+"/ssh_host_ed25519_key", "key\n")
	isFile(t, m.store()+tailscale, "node\n")
}

// What onsen identity says when the old copies are not simply waiting.
func TestCompareIdentitySaysWhatAnUpdateWouldDo(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(t *testing.T, m *machine, tailscale, ssh string)
		want   []string
		not    string
	}{
		"not ours": {func(t *testing.T, m *machine, tailscale, ssh string) {
			write(t, m.cfg.Identity+ssh+pub, "another's\n")
		}, []string{"are not shown to be this machine's", "live only  "}, "The next update"},
		"both places": {func(t *testing.T, m *machine, tailscale, ssh string) {
			write(t, m.store()+tailscale, "node\n")
		}, []string{"The next update will stop", "both hold this machine's copies"}, "The next update moves"},
		"half done": {func(t *testing.T, m *machine, tailscale, ssh string) {
			if err := os.MkdirAll(m.store(), 0o700); err != nil {
				t.Fatal(err)
			}
		}, []string{"The next update moves", "They are not compared below"}, "will stop"},
	} {
		t.Run(name, func(t *testing.T) {
			m, tailscale, ssh := identityBox(t, false)
			write(t, m.cfg.Identity+tailscale, "node\n")
			write(t, m.cfg.Identity+ssh+pub, "pub\n")
			tc.change(t, m, tailscale, ssh)
			u := m.unread()
			if err := u.CompareIdentity(context.Background(), false); err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(out(u), want) {
					t.Errorf("does not say %q:\n%s", want, out(u))
				}
			}
			if strings.Contains(out(u), tc.not) {
				t.Errorf("says %q:\n%s", tc.not, out(u))
			}
			isFile(t, m.cfg.Identity+tailscale, "node\n")
		})
	}
}
