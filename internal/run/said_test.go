package run

import (
	"context"
	"testing"
)

func TestSaidReturnsStderrWithTheFailure(t *testing.T) {
	c := C("sh", "-c", "echo out; echo why >&2; exit 3")
	c.Said, c.Quiet = true, true
	out, err := quiet().Output(context.Background(), c)
	if out != "out\nwhy\n" || ExitCode(err) != 3 {
		t.Errorf("%q, %v", out, err)
	}
}
