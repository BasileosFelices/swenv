package commands

import (
	"io"
	"testing"
)

// SetIsTerminalForTest overrides TTY detection for the duration of a test.
func SetIsTerminalForTest(t *testing.T, isTTY bool) {
	t.Helper()
	prev := isTerminalFunc
	isTerminalFunc = func(io.Reader) bool { return isTTY }
	t.Cleanup(func() { isTerminalFunc = prev })
}
