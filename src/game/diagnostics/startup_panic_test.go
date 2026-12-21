package diagnostics

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestStartupFailureDetail(t *testing.T) {
	cause := errors.New("simulated startup error")
	if got := GuardStartup(func() error { return cause }); got != cause {
		t.Fatal(got)
	}
	err := GuardStartup(func() error { panic("simulated failure") })
	var p *startupPanic
	if !errors.As(err, &p) || !bytes.Contains(p.stack, []byte("TestStartupFailureDetail")) || !strings.Contains(err.Error(), "simulated failure") || strings.Contains(err.Error(), "goroutine") {
		t.Fatal(err)
	}
}
