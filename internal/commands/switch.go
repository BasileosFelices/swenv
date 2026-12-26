package commands

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/BasileosFelices/swenv/internal/commands/common"
	"github.com/BasileosFelices/swenv/internal/envfile"
	"github.com/urfave/cli/v3"
)

// errSwitchCancelled signals a user-initiated cancellation (exit code 0).
var errSwitchCancelled = errors.New("switch cancelled")

// copyFile atomically copies src to dst via a temporary file in dst's directory,
// preserving src permissions (at least owner rw) and avoiding truncation when dst
// is a symlink or hardlink to src.
func copyFile(src string, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	if srcInfo.IsDir() {
		return fmt.Errorf("%s is a directory", src)
	}

	sourceRead, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceRead.Close()

	tmpFile, err := os.CreateTemp(filepath.Dir(dst), common.InternalPrefix+"tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmpFile, sourceRead); err != nil {
		return err
	}
	if err := sourceRead.Close(); err != nil {
		return err
	}

	mode := srcInfo.Mode().Perm() | 0o600
	if err := tmpFile.Chmod(mode); err != nil {
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}

	cleanup = false
	return nil
}

func handleDirtyBaseEnv(in io.Reader, out io.Writer, isTTY bool) error {
	if !isTTY {
		return cli.Exit(".env has unsaved changes; run interactively, run 'swenv save <env>', or pass --force to overwrite", 1)
	}

	_, _ = fmt.Fprintln(out, ".env has unsaved changes that do not match any environment file.")

	reader := bufio.NewReader(in)
	for {
		_, _ = fmt.Fprint(out, "[s]ave as .env.<name>  [d]iscard  [c]ancel: ")

		line, err := reader.ReadString('\n')
		if err != nil && len(line) == 0 {
			_, _ = fmt.Fprintln(out, "\nSwitch cancelled.")
			return errSwitchCancelled
		}

		switch strings.ToLower(strings.TrimSpace(line)) {
		case "s", "save":
			return promptAndSaveDirtyEnv(reader, out)
		case "d", "discard":
			return nil
		case "", "c", "cancel":
			_, _ = fmt.Fprintln(out, "Switch cancelled.")
			return errSwitchCancelled
		default:
			_, _ = fmt.Fprintln(out, "Please choose [s], [d], or [c].")
		}
	}
}

func promptAndSaveDirtyEnv(reader *bufio.Reader, out io.Writer) error {
	for {
		_, _ = fmt.Fprint(out, "Save as environment name: ")
		line, err := reader.ReadString('\n')
		if err != nil && len(line) == 0 {
			_, _ = fmt.Fprintln(out, "\nSwitch cancelled.")
			return errSwitchCancelled
		}
		name := strings.TrimSpace(line)
		if name == "" {
			_, _ = fmt.Fprintln(out, "Switch cancelled.")
			return errSwitchCancelled
		}
		if err := envfile.ValidateEnvName(name); err != nil {
			_, _ = fmt.Fprintf(out, "Invalid name: %v\n", err)
			continue
		}

		destFile := common.CustomEnvPrefix + name
		if info, err := os.Stat(destFile); err == nil {
			if info.IsDir() {
				_, _ = fmt.Fprintf(out, "%s is a directory; choose another name.\n", destFile)
				continue
			}
			equal, eqErr := envfile.FilesEqual(common.BaseEnvFile, destFile)
			if eqErr != nil || !equal {
				confirmed, err := confirmOverwrite(reader, out, destFile)
				if err != nil {
					return err
				}
				if !confirmed {
					continue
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
}

func confirmOverwrite(reader *bufio.Reader, out io.Writer, destFile string) (bool, error) {
	_, _ = fmt.Fprintf(out, "Overwrite existing %s? [y/N]: ", destFile)
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		_, _ = fmt.Fprintln(out, "\nSwitch cancelled.")
		return false, errSwitchCancelled
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes", nil
}

func SwitchEnvFile(_ context.Context, cmd *cli.Command) error {
	envName := strings.TrimSpace(cmd.StringArg("name"))
	extraArgs := cmd.Args().Len()
	if envName == "" && extraArgs > 0 {
		envName = strings.TrimSpace(cmd.Args().First())
		extraArgs--
	}
	if envName == "" {
		return cli.Exit("Please provide the name of the environment to switch to", 1)
	}
	if extraArgs > 0 {
		return cli.Exit("Too many arguments; expected a single environment name", 1)
	}
	if err := envfile.ValidateEnvName(envName); err != nil {
		return cli.Exit(fmt.Sprintf("Invalid environment name: %v", err), 1)
	}

	srcFile := common.CustomEnvPrefix + envName
	if info, err := os.Stat(srcFile); err != nil || info.IsDir() {
		if err == nil && info.IsDir() {
			return cli.Exit(fmt.Sprintf("Env file [%s] is a directory", srcFile), 1)
		}
		if os.IsNotExist(err) {
			return cli.Exit(fmt.Sprintf("Env file [%s] does not exist", srcFile), 1)
		}
		return cli.Exit(fmt.Sprintf("Failed to inspect env file [%s]: %v", srcFile, err), 1)
	}

	if info, err := os.Stat(common.BaseEnvFile); err == nil && info.IsDir() {
		return cli.Exit(fmt.Sprintf("Base env file [%s] is a directory", common.BaseEnvFile), 1)
	} else if err != nil && !os.IsNotExist(err) {
		return cli.Exit(fmt.Sprintf("Failed to inspect [%s]: %v", common.BaseEnvFile, err), 1)
	}

	ws, err := envfile.Discover(".")
	if err != nil {
		return cli.Exit("Failed to read current directory", 1)
	}
	active, err := envfile.DetectActive(".", ws)
	if err != nil {
		return cli.Exit(fmt.Sprintf("Failed to inspect active .env: %v", err), 1)
	}

	out := cmdWriter(cmd)
	in := cmdReader(cmd)

	if active.MatchesEnv(envName) {
		_, _ = fmt.Fprintf(out, "Already on env file: [%s]\n", envName)
		return nil
	}

	if !cmd.Bool("force") && active.Status == envfile.StatusDirty {
		if err := handleDirtyBaseEnv(in, out, isTerminalFunc(in)); err != nil {
			if errors.Is(err, errSwitchCancelled) {
				return nil
			}
			return err
		}
	}

	// Backup current .env if it exists.
	if _, err := os.Stat(common.BaseEnvFile); err == nil {
		if err := copyFile(common.BaseEnvFile, common.BackupEnvFile); err != nil {
			return cli.Exit(fmt.Sprintf("Failed to backup current .env file: %v", err), 1)
		}
		_, _ = fmt.Fprintln(out, "Backed up current .env to "+common.BackupEnvFile)
	}

	_, _ = fmt.Fprintf(out, "Switching to env file: [%s]\n", envName)

	if err := copyFile(srcFile, common.BaseEnvFile); err != nil {
		if os.IsNotExist(err) {
			return cli.Exit(fmt.Sprintf("Env file [%s] does not exist", srcFile), 1)
		}
		return cli.Exit(fmt.Sprintf("Failed to switch to env file [%s]: %v", envName, err), 1)
	}

	return nil
}
