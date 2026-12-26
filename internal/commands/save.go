package commands

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/BasileosFelices/swenv/internal/commands/common"
	"github.com/BasileosFelices/swenv/internal/envfile"
	"github.com/urfave/cli/v3"
)

func SaveEnvFile(_ context.Context, cmd *cli.Command) error {
	targetEnv := strings.TrimSpace(cmd.StringArg("name"))
	extraArgs := cmd.Args().Len()
	if targetEnv == "" && extraArgs > 0 {
		targetEnv = strings.TrimSpace(cmd.Args().First())
		extraArgs--
	}
	if targetEnv == "" {
		return cli.Exit("Please provide the target environment name (e.g. 'swenv save dev')", 1)
	}
	if extraArgs > 0 {
		return cli.Exit("Too many arguments; expected a single environment name", 1)
	}
	if err := envfile.ValidateEnvName(targetEnv); err != nil {
		return cli.Exit(fmt.Sprintf("Invalid environment name: %v", err), 1)
	}

	baseInfo, err := os.Stat(common.BaseEnvFile)
	if err != nil {
		if os.IsNotExist(err) {
			return cli.Exit("No active .env file found to save", 1)
		}
		return cli.Exit(fmt.Sprintf("Failed to inspect .env: %v", err), 1)
	}
	if baseInfo.IsDir() {
		return cli.Exit(fmt.Sprintf("Base env file [%s] is a directory", common.BaseEnvFile), 1)
	}

	out := cmdWriter(cmd)
	destFile := common.CustomEnvPrefix + targetEnv

	if destInfo, err := os.Stat(destFile); err == nil {
		if destInfo.IsDir() {
			return cli.Exit(fmt.Sprintf("Env file [%s] is a directory", destFile), 1)
		}
		equal, err := envfile.FilesEqual(common.BaseEnvFile, destFile)
		if err != nil {
			return cli.Exit(fmt.Sprintf("Failed to compare .env with %s: %v", destFile, err), 1)
		}
		if equal {
			_, _ = fmt.Fprintf(out, "%s is already up to date with .env\n", destFile)
			return nil
		}

		if !cmd.Bool("force") {
			in := cmdReader(cmd)
			if !isTerminalFunc(in) {
				return cli.Exit(fmt.Sprintf("%s already exists and differs from .env; run interactively or pass --force to overwrite", destFile), 1)
			}
			confirmed, err := confirmOverwrite(bufio.NewReader(in), out, destFile)
			if errors.Is(err, errPromptEOF) {
				_, _ = fmt.Fprintln(out, "\nSave cancelled.")
				return nil
			}
			if err != nil {
				return cli.Exit(fmt.Sprintf("Failed to read confirmation: %v", err), 1)
			}
			if !confirmed {
				_, _ = fmt.Fprintln(out, "Save cancelled.")
				return nil
			}
		}
	} else if !os.IsNotExist(err) {
		return cli.Exit(fmt.Sprintf("Failed to inspect %s: %v", destFile, err), 1)
	}

	if err := copyFile(common.BaseEnvFile, destFile); err != nil {
		return cli.Exit(fmt.Sprintf("Failed to save .env to %s: %v", destFile, err), 1)
	}

	_, _ = fmt.Fprintf(out, "Saved .env to %s\n", destFile)
	return nil
}
