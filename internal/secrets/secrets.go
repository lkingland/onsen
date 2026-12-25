// Package secrets looks for credentials in the fork's layers.
//
// The repository is public, and onsen/ is where a machine's own details go,
// so it is where a key or a token would slip in. Scan reads every file
// there, the trees included, and names each finding by file and line. It
// never gives the value: what it prints lands in terminals and reviews.
package secrets

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Finding is one credential found.
type Finding struct {
	File string // relative to the scan's root
	Line int
	Kind string // "private key", "GitHub token", ...
	// Fingerprint identifies the value, for the allow file: the start of its
	// SHA-256. It would confirm a guess at a weak password, so nothing prints
	// it unasked.
	Fingerprint string
}

func (f Finding) String() string {
	return fmt.Sprintf("%s:%d: %s", f.File, f.Line, f.Kind)
}

func (f Finding) key() string {
	return strings.Join([]string{f.File, strings.ReplaceAll(f.Kind, " ", "-"), f.Fingerprint}, " ")
}

// dir is what the scan walks: the layers.
const dir = "onsen"

//go:embed allow
var allowFile string

// Scan reads everything under root's onsen/ and gives what looks like a
// credential, less what the allow file beside this one lets pass. A root
// with no onsen/ is an error, so a wrong root never reads as clean.
func Scan(root string) ([]Finding, error) {
	return scanAllowing(root, allowFile)
}

func scanAllowing(root, allow string) ([]Finding, error) {
	allowed, err := parseAllow(allow)
	if err != nil {
		return nil, err
	}
	all, err := scan(root)
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, f := range all {
		if !allowed[f.key()] {
			out = append(out, f)
		}
	}
	return out, nil
}

// parseAllow reads the allow file: a finding's key a line, and the reason.
func parseAllow(text string) (map[string]bool, error) {
	out := map[string]bool{}
	for i, line := range strings.Split(text, "\n") {
		entry, reason, _ := strings.Cut(line, "#")
		fields := strings.Fields(entry)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 3 || strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("internal/secrets/allow:%d: want \"<file> <kind> <fingerprint>  # <reason>\"", i+1)
		}
		out[strings.Join(fields, " ")] = true
	}
	return out, nil
}

func scan(root string) ([]Finding, error) {
	var out []Finding
	err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		var data []byte
		switch {
		case d.IsDir():
			return nil
		case d.Type()&fs.ModeSymlink != 0:
			// The link's text is what the repository publishes.
			to, err := os.Readlink(path)
			if err != nil {
				return err
			}
			data = []byte(to)
		default:
			if data, err = os.ReadFile(path); err != nil {
				return err
			}
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		out = append(out, scanText(rel, string(data))...)
		return nil
	})
	return out, err
}

// tokens are the credentials known by their shape.
var tokens = []struct {
	kind string
	re   *regexp.Regexp
}{
	{"private key", regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY( BLOCK)?-----|AGE-SECRET-KEY-1[A-Z0-9]+`)},
	{"Nostr private key", regexp.MustCompile(`\bnsec1[02-9ac-hj-np-z]{58}\b`)},
	{"GitHub token", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}|\bgithub_pat_[A-Za-z0-9_]{22,}`)},
	{"Slack token", regexp.MustCompile(`\bxox[a-z]-[A-Za-z0-9-]{10,}|\bxapp-[A-Za-z0-9-]{10,}`)},
	{"AWS key", regexp.MustCompile(`\b(AKIA|ASIA)[A-Z0-9]{16}\b`)},
	{"Tailscale key", regexp.MustCompile(`\btskey-[a-z]+-[A-Za-z0-9-]{10,}`)},
	// Anthropic's sk-ant- and OpenAI's sk- and sk-proj-.
	{"API key", regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}`)},
}

// assigned is a value of 20 characters or more given to a name that says
// it is a secret: name=value, "name": "value", name => value, name value,
// <name>value</name>, and an Authorization header's Bearer. A name with key
// in it is one that ends there, or goes on after a - or _: api_key, KEY_2,
// not keybinding.
var assigned = regexp.MustCompile(`(?i)(?:(?:password|passwd|passphrase|token|secret)[a-z0-9_-]*|key(?:[0-9_-][a-z0-9_-]*)?)` +
	`["']?\s*(?:=>|:=|=|:|>|\s)\s*["']?(?:(?:bearer|basic)\s+)?([^\s"'<]{20,})`)

func scanText(rel, text string) []Finding {
	var out []Finding
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		var spans [][2]int
		add := func(kind, value string, at [2]int) {
			spans = append(spans, at)
			sum := sha256.Sum256([]byte(value))
			out = append(out, Finding{File: rel, Line: i + 1, Kind: kind, Fingerprint: fmt.Sprintf("%x", sum[:6])})
		}
		for _, t := range tokens {
			for _, m := range t.re.FindAllStringIndex(line, -1) {
				value := line[m[0]:m[1]]
				if strings.HasPrefix(value, "-----BEGIN") {
					// Keys of one kind begin alike for a line or more, so the
					// fingerprint is of the block, through its last line.
					value = block(line[m[0]:], lines[i+1:])
				}
				add(t.kind, value, [2]int{m[0], m[1]})
			}
		}
	assignments:
		for _, m := range assigned.FindAllStringSubmatchIndex(line, -1) {
			for _, s := range spans {
				if m[2] < s[1] && s[0] < m[3] {
					continue assignments // already named by its shape
				}
			}
			if value := line[m[2]:m[3]]; random(value) {
				add("assigned secret", value, [2]int{m[2], m[3]})
			}
		}
	}
	return out
}

// block is a key's text from its first line through its END line, or to the
// end of the file.
func block(first string, rest []string) string {
	b := first
	for _, line := range rest {
		if strings.Contains(b, "-----END ") {
			break
		}
		b += "\n" + line
	}
	return b
}

var (
	letter = regexp.MustCompile(`[A-Za-z]`)
	// pathLike is a path from the root, the home directory or here. One
	// slash in front is not enough: base64 can start with one.
	pathLike = regexp.MustCompile(`^(~|\.\.?|\$[A-Z_]+)/|^/.*/.*/`)
)

// random reports whether value reads as generated, not written: it mixes
// letters and digits, and its characters are spread as evenly as a random
// string's. Hex has 16 characters to draw on, so it is held to less. A path
// or a shell expansion says where a secret is kept; it is not one.
func random(value string) bool {
	const digits, hex = "0123456789", "0123456789abcdefABCDEF"
	if !strings.ContainsAny(value, digits) || !letter.MatchString(value) {
		return false
	}
	if strings.Contains(value, "$(") || strings.Contains(value, "${") || pathLike.MatchString(value) {
		return false
	}
	floor := 3.4
	if strings.Trim(value, hex+"-") == "" { // a UUID too
		floor = 3.0
	}
	count := map[rune]float64{}
	n := 0.0
	for _, r := range value {
		count[r]++
		n++
	}
	entropy := 0.0
	for _, c := range count {
		entropy -= c / n * math.Log2(c/n)
	}
	return entropy >= floor
}
