package secrets

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var allowLines = flag.Bool("allow", false, "print the line that would allow each finding")

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The gate: the layers as they are in this checkout.
func TestTheRealLayersHoldNoSecret(t *testing.T) {
	const root = "../.."
	found, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		t.Errorf("%s", f)
		if *allowLines {
			t.Logf("its allow line: %s  # why", f.key())
		}
	}
	// An allow line whose finding is gone is dropped, not kept to rot.
	allowed, err := parseAllow(allowFile)
	if err != nil {
		t.Fatal(err)
	}
	all, err := scan(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range all {
		delete(allowed, f.key())
	}
	for k := range allowed {
		t.Errorf("internal/secrets/allow names a finding that is not there: %s", k)
	}
}

// specimens are made up here, in pieces, so this file holds none whole.
var specimens = []struct{ kind, line, value string }{
	{"private key", "%s", "-----BEGIN OPENSSH " + "PRIVATE KEY-----"},
	{"private key", "%s", "-----BEGIN PGP " + "PRIVATE KEY BLOCK-----"},
	{"private key", "id %s", "AGE-SECRET-" + "KEY-1QQPZRY9X8GF2TVDW0S3JN54KHCE6MUA7L"},
	{"Nostr private key", "nostr: %s", "nsec" + "1" + strings.Repeat("qpzry9x8gf2tvdw0s3jn54khce6mua", 2)[:58]},
	{"GitHub token", "x = %s", "gh" + "p_" + strings.Repeat("aB3dE6gH9", 4)},
	{"GitHub token", "x = %s", "github" + "_pat_11ABCDEFG0aBcDeFgHiJkL_mNoPqRs"},
	{"Slack token", "%s", "xox" + "b-1234567890-abcdefGHIJ"},
	{"AWS key", "id=%s", "AK" + "IAIOSFODNN7EXAMPLE"},
	{"Tailscale key", "up --authkey=%s", "tskey" + "-auth-kFGiAS2CNTRL-9wQ7"},
	{"API key", "export ANTHROPIC_API_KEY=%s", "sk-" + "ant-api03-Zx8Kq2LmP5vR9tW3yB6n"},
	{"API key", "OPENAI: %s", "sk-" + "proj-Zx8Kq2LmP5vR9tW3yB6n"},
	{"assigned secret", "password=%s", "Zx8Kq2LmP5vR9tW3yB6n"},
	{"assigned secret", `  "refresh_token": "%s",`, "Zx8Kq2LmP5/R9tW3yB6n+Hc4="},
	{"assigned secret", "machine example login me password %s", "Zx8Kq2LmP5vR9tW3yB6n"},
	{"assigned secret", "password: %s", "p@ss!Zx8Kq2%LmP5^vR9&tW3"},
	{"assigned secret", "token: Bearer %s", "Zx8Kq2LmP5vR9tW3yB6n"},
	{"assigned secret", "client_secret=%s", "Zx8~Kq2LmP5vR9tW3yB6nHc4J"},
	{"assigned secret", "api_key => %s", "Zx8Kq2LmP5vR9tW3yB6n"},
	{"assigned secret", "<token>%s</token>", "Zx8Kq2LmP5vR9tW3yB6n"},
	{"assigned secret", "secret %s", "3f2a9c1e-7b4d-4e8f-a6c0-d15e92b87f30"},
	{"assigned secret", "token=%s", "k3v9q1k7m3x9b1n6k5v3"},
	// Spread less than a mixed value must be, enough for hex.
	{"assigned secret", "token=%s", "9f86d0817749f86d5a17"},
	{"assigned secret", "WPA_SECRET = '%s'", "9f86d081884c7d659a2feaa0c55ad015"},
}

func TestScanNamesEachKindAndNeverTheValue(t *testing.T) {
	for _, s := range specimens {
		root := t.TempDir()
		rel := "onsen/hosts/x/tree/config/app/conf"
		write(t, filepath.Join(root, rel), "first\n"+strings.Replace(s.line, "%s", s.value, 1)+"\nlast\n")
		found, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(found) != 1 {
			t.Errorf("%s: found %v, want one finding", s.kind, found)
			continue
		}
		said := found[0].String()
		if !strings.HasPrefix(said, rel+":2: "+s.kind) {
			t.Errorf("said %q, want %s:2: %s", said, rel, s.kind)
		}
		if strings.Contains(said, s.value) || strings.Contains(said, found[0].Fingerprint) {
			t.Errorf("%s: the finding gives the value", s.kind)
		}
	}
}

// Every part of a layer is read: its lists, its tree, a link's text, for a
// host, a feature and a platform alike.
func TestScanReadsEveryPartOfTheLayers(t *testing.T) {
	root := t.TempDir()
	token := specimens[4].value
	want := []string{
		"onsen/features/f/tree/bin/tool", "onsen/hosts/x/host", "onsen/hosts/x/tree/.hidden/deep/f",
		"onsen/hosts/x/tree/link", "onsen/platforms/x86/packages",
	}
	for _, rel := range want {
		if filepath.Base(rel) == "link" {
			if err := os.Symlink("/x/"+token, filepath.Join(root, rel)); err != nil {
				t.Fatal(err)
			}
			continue
		}
		write(t, filepath.Join(root, rel), token)
	}
	write(t, filepath.Join(root, "README.md"), token) // outside the layers
	found, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range found {
		got = append(got, f.File)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("found in\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// What config files hold beside the words password, token and key.
func TestScanPassesWhatIsNotASecret(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "onsen/hosts/x/tree/conf"), strings.Join([]string{
		"password = $(bw get password some-item-name)",
		"key = /home/someone/.ssh/id_ed25519_sk.pub",
		"signingkey = 7DB461E762F282F9",
		"keyboard: apple-internal-keyboard-trackpad",
		"token_file=${XDG_RUNTIME_DIR}/token",
		"key 00000000000000000000000000000000",
		"keybinding = super-shift-f12-toggle-window",
		"secret_file = ~/.config/app/credentials-2026",
		"-----BEGIN PUBLIC KEY-----",
		"token_format = release-2026-12-25-a", // letters and digits, but written
	}, "\n"))
	found, err := Scan(root)
	if err != nil || len(found) != 0 {
		t.Errorf("found %v, %v; want nothing", found, err)
	}
}

func TestScanOfARootWithNoLayersFails(t *testing.T) {
	if _, err := Scan(t.TempDir()); err == nil {
		t.Error("a root with no onsen/ read as clean")
	}
}

// An allow line silences one value of one kind in one file.
func TestAllow(t *testing.T) {
	f := Finding{File: "onsen/hosts/x/host", Line: 3, Kind: "API key", Fingerprint: "abc123"}
	allowed, err := parseAllow("# a comment\n\nonsen/hosts/x/host API-key abc123  # a sample from the manual\n")
	if err != nil {
		t.Fatal(err)
	}
	if !allowed[f.key()] {
		t.Error("the finding is not silenced")
	}
	for _, other := range []Finding{
		{File: "onsen/hosts/y/host", Kind: f.Kind, Fingerprint: f.Fingerprint},
		{File: f.File, Kind: "AWS key", Fingerprint: f.Fingerprint},
		{File: f.File, Kind: f.Kind, Fingerprint: "def456"},
	} {
		if allowed[other.key()] {
			t.Errorf("%s is silenced too", other)
		}
	}
	for _, bad := range []string{"onsen/hosts/x/host API-key abc123", "onsen/hosts/x/host API-key abc123 #", "onsen/hosts/x/host # why"} {
		if _, err := parseAllow(bad); err == nil || !strings.Contains(err.Error(), "allow:1") {
			t.Errorf("%q: %v, want an error naming the line", bad, err)
		}
	}
}

// The allow file reaches the scan, and an allowed key does not carry a
// second one with it, though keys of one kind begin alike.
func TestScanAllowsOneKeyAndNotTheNext(t *testing.T) {
	root := t.TempDir()
	rel := "onsen/hosts/x/tree/sample"
	key := func(tail string) string {
		begin := "-----BEGIN OPENSSH " + "PRIVATE KEY-----"
		return begin + "\nthe same second line\n" + tail + "\n-----END OPENSSH " + "PRIVATE KEY-----\n"
	}
	write(t, filepath.Join(root, rel), key("one"))
	found, err := scanAllowing(root, "")
	if err != nil || len(found) != 1 {
		t.Fatalf("found %v, %v", found, err)
	}
	allow := found[0].key() + "  # a sample\n"
	if found, err = scanAllowing(root, allow); err != nil || len(found) != 0 {
		t.Errorf("allowed, but found %v, %v", found, err)
	}
	write(t, filepath.Join(root, rel), key("one")+key("two"))
	if found, err = scanAllowing(root, allow); err != nil || len(found) != 1 || found[0].Line != 5 {
		t.Errorf("a second key: found %v, %v; want it alone, at line 5", found, err)
	}
}
