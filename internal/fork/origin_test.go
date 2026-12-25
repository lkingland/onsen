package fork

import "testing"

func TestGood(t *testing.T) {
	for line, want := range map[string]bool{
		"G K": true, "U K": true, // ours, trusted or just imported
		"B K": false, "X K": false, "Y K": false, "R K": false, "E K": false, "N ": false, // bad, expired twice, revoked, unknown, none
		"G L": false, "U K extra": false, "": false,
	} {
		if good(line, "K") != want {
			t.Errorf("%q: good is %v", line, !want)
		}
	}
	if good("G ", "") || good("N ", "") {
		t.Error("no key named, and a signature passed")
	}
}
