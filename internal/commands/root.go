package commands

import (
	"context"

	"github.com/urfave/cli/v3"
)

func switchFlags(local bool) []cli.Flag {
	return []cli.Flag{
		&cli.BoolFlag{
			Name:    "force",
			Aliases: []string{"f"},
			Usage:   "Overwrite .env without prompting even if it has unsaved changes",
			Local:   local,
		},
	}
}

func saveFlags() []cli.Flag {
	return []cli.Flag{
		&cli.BoolFlag{
			Name:    "force",
			Aliases: []string{"f"},
			Usage:   "Overwrite an existing .env.<name> without prompting",
		},
	}
}

// NewRootCommand builds the CLI root command for swenv.
func NewRootCommand() *cli.Command {
	return &cli.Command{
		Name:  "swenv",
		Usage: "Quickly switch between .env files in a project",
		Flags: switchFlags(true),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			// If arguments are provided, default to the switch command.
			if cmd.Args().Len() > 0 {
				return SwitchEnvFile(ctx, cmd)
			}
			return ListEnvFiles(ctx, cmd)
		},
		Commands: []*cli.Command{
			{
				Name:    "switch",
				Aliases: []string{"sw"},
				Usage:   "Switch to a specified .env file",
				Flags:   switchFlags(false),
				Arguments: []cli.Argument{
					&cli.StringArg{
						Name:      "name",
						UsageText: "Name of the desired environment",
						Config:    cli.StringConfig{TrimSpace: true},
					},
				},
				Action: SwitchEnvFile,
			},
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List all available .env files and the active environment",
				Action:  ListEnvFiles,
			},
			{
				Name:  "save",
				Usage: "Save the active .env file to .env.<name>",
				Flags: saveFlags(),
				Arguments: []cli.Argument{
					&cli.StringArg{
						Name:      "name",
						UsageText: "Target environment name",
						Config:    cli.StringConfig{TrimSpace: true},
					},
				},
				Action: SaveEnvFile,
			},
		},
	}
}
