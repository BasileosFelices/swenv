package commands

import (
	"io"
	"os"

	"github.com/urfave/cli/v3"
)

var isTerminalFunc = defaultIsTerminal

func defaultIsTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	if (fi.Mode() & os.ModeCharDevice) == 0 {
		return false
	}
	if devNull, err := os.Stat(os.DevNull); err == nil && os.SameFile(fi, devNull) {
		return false
	}
	return true
}

func cmdWriter(cmd *cli.Command) io.Writer {
	if cmd != nil && cmd.Root() != nil && cmd.Root().Writer != nil {
		return cmd.Root().Writer
	}
	return os.Stdout
}

func cmdReader(cmd *cli.Command) io.Reader {
	if cmd != nil && cmd.Root() != nil && cmd.Root().Reader != nil {
		return cmd.Root().Reader
	}
	return os.Stdin
}
