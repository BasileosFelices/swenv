package commands

import (
	"os"
	"strings"
	"testing"
)

func TestDefaultIsTerminal_NonTerminalReaders(t *testing.T) {
	if defaultIsTerminal(strings.NewReader("y\n")) {
		t.Fatalf("strings.Reader should not be detected as terminal")
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer r.Close()
	defer w.Close()
	if defaultIsTerminal(r) {
		t.Fatalf("os.Pipe should not be detected as terminal")
	}

	devNull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer devNull.Close()
	if defaultIsTerminal(devNull) {
		t.Fatalf("%s should not be detected as terminal", os.DevNull)
	}
}
