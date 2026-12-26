package main

import (
	"context"
	"fmt"
	"os"

	"github.com/BasileosFelices/swenv/internal/commands"
)

func main() {
	cmd := commands.NewRootCommand()
	if err := cmd.Run(context.TODO(), os.Args); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
