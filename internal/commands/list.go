package commands

import (
	"context"
	"fmt"
	"strings"

	"github.com/BasileosFelices/swenv/internal/envfile"
	"github.com/urfave/cli/v3"
)

// PrettyPrintWorkspace formats discovered environments, active state, and examples.
func PrettyPrintWorkspace(ws *envfile.Workspace, active *envfile.ActiveMatch) string {
	var b strings.Builder

	b.WriteString("Active .env: ")
	switch {
	case active == nil || active.Status == envfile.StatusNone:
		b.WriteString("none\n")
	case active.Status == envfile.StatusClean && len(active.ExactMatches) == 1:
		name := active.ExactMatches[0]
		fmt.Fprintf(&b, "%s (.env.%s)\n", name, name)
	case active.Status == envfile.StatusClean:
		fmt.Fprintf(&b, "%s (identical)\n", strings.Join(active.ExactMatches, ", "))
	default:
		b.WriteString("modified (unsaved — run 'swenv save <env>' to keep edits)\n")
	}

	activeSet := make(map[string]bool)
	if active != nil && active.Status == envfile.StatusClean {
		for _, name := range active.ExactMatches {
			activeSet[name] = true
		}
	}

	b.WriteString("\nEnvironments:\n")
	if ws == nil || len(ws.Envs) == 0 {
		b.WriteString("  (none)\n")
	} else {
		for _, env := range ws.Envs {
			marker := "-"
			if activeSet[env.Name] {
				marker = "*"
			}
			fmt.Fprintf(&b, "  %s %s (%s)\n", marker, env.Name, env.Filename)
		}
	}

	b.WriteString("\nExamples:\n")
	if ws == nil || len(ws.Examples) == 0 {
		b.WriteString("  (none)\n")
	} else {
		for _, ex := range ws.Examples {
			label := ex.ExampleTarget
			if label == "" {
				label = "(base)"
			}
			fmt.Fprintf(&b, "  - %s (%s)\n", label, ex.Filename)
		}
	}

	return b.String()
}

func ListEnvFiles(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() > 0 {
		return cli.Exit("Too many arguments; 'list' does not accept arguments", 1)
	}

	ws, err := envfile.Discover(".")
	if err != nil {
		return cli.Exit("Failed to read current directory", 1)
	}

	active, err := envfile.DetectActive(".", ws)
	if err != nil {
		return cli.Exit(fmt.Sprintf("Failed to inspect active .env: %v", err), 1)
	}

	_, _ = fmt.Fprint(cmdWriter(cmd), PrettyPrintWorkspace(ws, active))
	return nil
}
