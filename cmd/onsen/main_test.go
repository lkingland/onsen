package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// /dev/null is a character device but not a terminal: pinentry must not be
// pointed at it (an agent's shell has stdin on /dev/null).
func TestGPGTTYNeedsATerminal(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	t.Setenv("GPG_TTY", "")
	gpgTTY(null.Fd())
	if got := os.Getenv("GPG_TTY"); got != "" {
		t.Errorf("GPG_TTY=%q for /dev/null", got)
	}
}

func TestStatusPlaceholder(t *testing.T) {
	var out, errs bytes.Buffer
	if code := execute(context.Background(), nil, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if !strings.Contains(out.String(), "onsen update --check") {
		t.Errorf("output %q", out.String())
	}
	if code := execute(context.Background(), []string{"bogus"}, &out, &errs); code == 0 {
		t.Error("an unknown command succeeded")
	}
}

func TestSentence(t *testing.T) {
	if got := sentence("fork working copy is dirty"); got != "Fork working copy is dirty." {
		t.Errorf("got %q", got)
	}
}

// onsen identity passes on --host, --fork and --capture. sudo is a stand-in
// that always fails, so the machine reads as having no identity files, and
// the home is empty.
func TestIdentityFlags(t *testing.T) {
	root := t.TempDir()
	for path, body := range map[string]string{
		"bin/sudo":                      "#!/bin/sh\nexit 1\n",
		"bin/omarchy-hw-platform":       "#!/bin/sh\necho x86\n",
		"fork/onsen/hosts/no-such/host": "# a host this machine is not\n",
	} {
		p := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("PATH", filepath.Join(root, "bin")+":"+os.Getenv("PATH"))
	args := []string{"identity", "--host", "no-such", "--fork", filepath.Join(root, "fork")}
	var out, errs bytes.Buffer
	if code := execute(context.Background(), args, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if want := "0 of 0 the same as in " + filepath.Join(root, "home/state/identity/no-such"); !strings.Contains(out.String(), want) {
		t.Errorf("output %q, want %q", out.String(), want)
	}
	if code := execute(context.Background(), append(args, "--capture"), &out, &errs); code == 0 || !strings.Contains(errs.String(), "not no-such") {
		t.Errorf("--capture for another host: exit %d, %q", code, errs.String())
	}
	if _, err := os.Stat(filepath.Join(root, "home/state")); err == nil {
		t.Error("something was written")
	}
}
