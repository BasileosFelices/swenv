package commands_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/BasileosFelices/swenv/internal/commands"
	"github.com/BasileosFelices/swenv/internal/commands/common"
	"github.com/urfave/cli/v3"
)

func withTempDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	t.Cleanup(func() {
		_ = os.Chdir(cwd)
	})

	return dir
}

func writeFile(t *testing.T, name string, content string) {
	t.Helper()

	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func readFile(t *testing.T, name string) string {
	t.Helper()

	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

func assertNoTempFilesLeft(t *testing.T) {
	t.Helper()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), common.InternalPrefix+"tmp-") {
			t.Fatalf("leftover temp file found: %s", entry.Name())
		}
	}
}

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()

	return runCLIWithIO(t, nil, args...)
}

func runCLIWithIO(t *testing.T, stdin io.Reader, args ...string) (string, error) {
	t.Helper()

	cmd := commands.NewRootCommand()
	var runErr error
	var outBuf bytes.Buffer
	cmd.Writer = &outBuf
	cmd.ErrWriter = io.Discard
	if stdin != nil {
		cmd.Reader = stdin
	}
	cmd.ExitErrHandler = func(ctx context.Context, cmd *cli.Command, err error) {
		runErr = err
	}

	if err := cmd.Run(context.Background(), append([]string{"swenv"}, args...)); err != nil && runErr == nil {
		runErr = err
	}
	return outBuf.String(), runErr
}

func TestSwitchEnvFile_OnlyBaseAndBackupChanged(t *testing.T) {
	withTempDir(t)

	writeFile(t, common.BaseEnvFile, "BASE=1\n")
	writeFile(t, ".env.dev", "DEV=1\n")
	writeFile(t, ".env.prod", "PROD=1\n")
	writeFile(t, ".env.stuff", "STUFF=1\n")
	writeFile(t, ".env.dev.example", "EXAMPLE=1\n")

	before := map[string]string{
		common.BaseEnvFile: readFile(t, common.BaseEnvFile),
		".env.dev":         readFile(t, ".env.dev"),
		".env.prod":        readFile(t, ".env.prod"),
		".env.stuff":       readFile(t, ".env.stuff"),
		".env.dev.example": readFile(t, ".env.dev.example"),
	}

	if _, err := runCLI(t, "switch", "--force", "dev"); err != nil {
		t.Fatalf("switch failed: %v", err)
	}

	if got := readFile(t, common.BaseEnvFile); got != "DEV=1\n" {
		t.Fatalf(".env content mismatch: %q", got)
	}

	if got := readFile(t, common.BackupEnvFile); got != "BASE=1\n" {
		t.Fatalf("backup content mismatch: %q", got)
	}

	for name, content := range before {
		if name == common.BaseEnvFile || name == common.BackupEnvFile {
			continue
		}
		if got := readFile(t, name); got != content {
			t.Fatalf("%s changed unexpectedly: %q", name, got)
		}
	}
	assertNoTempFilesLeft(t)
}

func TestSwitchEnvFile_FirstTimeSwitchWithoutExistingBaseEnv(t *testing.T) {
	withTempDir(t)

	writeFile(t, ".env.dev", "DEV=1\n")

	out, err := runCLI(t, "sw", "dev")
	if err != nil {
		t.Fatalf("sw dev failed: %v", err)
	}
	if strings.Contains(out, "Backed up") {
		t.Fatalf("unexpected backup message when .env did not exist: %q", out)
	}
	if got := readFile(t, common.BaseEnvFile); got != "DEV=1\n" {
		t.Fatalf(".env = %q, want DEV=1\\n", got)
	}
	if _, err := os.Stat(common.BackupEnvFile); !os.IsNotExist(err) {
		t.Fatalf("backup file should not be created when .env did not exist")
	}
	assertNoTempFilesLeft(t)
}

func TestSwitchEnvFile_CleanSwitchAndIdenticalEnvs(t *testing.T) {
	withTempDir(t)

	writeFile(t, common.BaseEnvFile, "KEY=shared\n")
	writeFile(t, ".env.dev", "KEY=shared\n")
	writeFile(t, ".env.local", "KEY=shared\n")
	writeFile(t, ".env.prod", "KEY=prod\n")
	writeFile(t, common.BackupEnvFile, "PREV=keep\n")

	// Switching to another identical env is a no-op and preserves backup.
	out, err := runCLI(t, "local")
	if err != nil {
		t.Fatalf("switch local failed: %v", err)
	}
	if !strings.Contains(out, "Already on env file: [local]") {
		t.Fatalf("unexpected output: %q", out)
	}
	if got := readFile(t, common.BackupEnvFile); got != "PREV=keep\n" {
		t.Fatalf("backup was clobbered: %q", got)
	}

	// Switching to a different env succeeds cleanly without --force.
	if _, err := runCLI(t, "prod"); err != nil {
		t.Fatalf("expected clean root switch to succeed, got %v", err)
	}
	if got := readFile(t, common.BaseEnvFile); got != "KEY=prod\n" {
		t.Fatalf(".env = %q, want KEY=prod\\n", got)
	}
	if got := readFile(t, common.BackupEnvFile); got != "KEY=shared\n" {
		t.Fatalf("backup = %q, want KEY=shared\\n", got)
	}
}

func TestSwitchEnvFile_PreservesExactBytesIncludingCRLFAndBOM(t *testing.T) {
	withTempDir(t)

	rawContent := "\xef\xbb\xbf# Comment with weird syntax\r\nNOT_EVEN_KV_LINE\r\nKEY=\"multi\r\nline\" # no trailing newline"
	writeFile(t, ".env.win", rawContent)

	if _, err := runCLI(t, "win"); err != nil {
		t.Fatalf("switch win failed: %v", err)
	}
	if got := readFile(t, common.BaseEnvFile); got != rawContent {
		t.Fatalf(".env bytes altered: got %q, want %q", got, rawContent)
	}
	assertNoTempFilesLeft(t)
}

func TestSwitchEnvFile_PreservesPermissionsAndHandlesSymlinkSafely(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions and symlinks test")
	}

	t.Run("preserves 0600 permissions", func(t *testing.T) {
		withTempDir(t)

		if err := os.WriteFile(".env.prod", []byte("SECRET=1\n"), 0o600); err != nil {
			t.Fatalf("write .env.prod: %v", err)
		}
		if err := os.WriteFile(common.BaseEnvFile, []byte("SECRET=0\n"), 0o600); err != nil {
			t.Fatalf("write .env: %v", err)
		}
		writeFile(t, ".env.dev", "SECRET=0\n")

		if _, err := runCLI(t, "prod"); err != nil {
			t.Fatalf("switch failed: %v", err)
		}

		for _, file := range []string{common.BaseEnvFile, common.BackupEnvFile} {
			info, err := os.Stat(file)
			if err != nil {
				t.Fatalf("stat %s: %v", file, err)
			}
			if got := info.Mode().Perm(); got != 0o600 {
				t.Fatalf("%s perm = %o, want 0600", file, got)
			}
		}
		assertNoTempFilesLeft(t)
	})

	t.Run("read-only 0400 source creates writable 0600 .env", func(t *testing.T) {
		withTempDir(t)

		if err := os.WriteFile(".env.locked", []byte("SECRET=1\n"), 0o400); err != nil {
			t.Fatalf("write .env.locked: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(".env.locked", 0o600) })

		if _, err := runCLI(t, "locked"); err != nil {
			t.Fatalf("switch locked failed: %v", err)
		}
		info, err := os.Stat(common.BaseEnvFile)
		if err != nil {
			t.Fatalf("stat .env: %v", err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf(".env perm = %o, want 0600", got)
		}
	})

	t.Run("symlinked .env does not truncate target", func(t *testing.T) {
		withTempDir(t)

		writeFile(t, ".env.dev", "SECRET=keepme\n")
		writeFile(t, ".env.prod", "SECRET=prod\n")
		if err := os.Symlink(".env.dev", common.BaseEnvFile); err != nil {
			t.Fatalf("symlink: %v", err)
		}

		// Switching to dev is a no-op and must not truncate .env.dev.
		if _, err := runCLI(t, "dev"); err != nil {
			t.Fatalf("switch dev failed: %v", err)
		}
		if got := readFile(t, ".env.dev"); got != "SECRET=keepme\n" {
			t.Fatalf(".env.dev truncated or modified: %q", got)
		}

		// Switching to prod replaces the symlink atomically without altering .env.dev.
		if _, err := runCLI(t, "prod"); err != nil {
			t.Fatalf("switch prod failed: %v", err)
		}
		if got := readFile(t, ".env.dev"); got != "SECRET=keepme\n" {
			t.Fatalf(".env.dev modified after switching through symlink: %q", got)
		}
		if got := readFile(t, common.BaseEnvFile); got != "SECRET=prod\n" {
			t.Fatalf(".env = %q, want prod", got)
		}
		assertNoTempFilesLeft(t)
	})
}

func TestSwitchEnvFile_ValidationAndDirectoryErrors(t *testing.T) {
	t.Run("missing name", func(t *testing.T) {
		withTempDir(t)

		_, err := runCLI(t, "switch")
		if err == nil || !strings.Contains(err.Error(), "Please provide the name of the environment to switch to") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("too many args on switch", func(t *testing.T) {
		withTempDir(t)
		writeFile(t, ".env.dev", "A=1\n")

		_, err := runCLI(t, "switch", "dev", "extra")
		if err == nil || !strings.Contains(err.Error(), "Too many arguments") {
			t.Fatalf("expected too many arguments error, got %v", err)
		}
	})

	t.Run("too many args on root shorthand", func(t *testing.T) {
		withTempDir(t)
		writeFile(t, ".env.dev", "A=1\n")

		_, err := runCLI(t, "dev", "extra")
		if err == nil || !strings.Contains(err.Error(), "Too many arguments") {
			t.Fatalf("expected too many arguments error, got %v", err)
		}
	})

	t.Run("invalid env names rejected", func(t *testing.T) {
		withTempDir(t)

		for _, bad := range []string{".", "..", "../secret", "swenv.lastenvbackup", "example", "prod.example"} {
			if _, err := runCLI(t, "switch", bad); err == nil {
				t.Errorf("expected invalid env name %q to fail", bad)
			}
		}
	})

	t.Run("target env is a directory", func(t *testing.T) {
		withTempDir(t)
		if err := os.Mkdir(".env.dev", 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		_, err := runCLI(t, "switch", "dev")
		if err == nil || !strings.Contains(err.Error(), "is a directory") {
			t.Fatalf("expected directory error, got %v", err)
		}
	})

	t.Run("base .env is a directory", func(t *testing.T) {
		withTempDir(t)
		writeFile(t, ".env.dev", "A=1\n")
		if err := os.Mkdir(common.BaseEnvFile, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		_, err := runCLI(t, "switch", "dev")
		if err == nil || !strings.Contains(err.Error(), "is a directory") {
			t.Fatalf("expected directory error, got %v", err)
		}
	})
}

func TestSwitchEnvFile_MissingSourceDoesNotCreateOrOverwriteBackup(t *testing.T) {
	withTempDir(t)

	writeFile(t, common.BaseEnvFile, "BASE=1\n")
	writeFile(t, common.BackupEnvFile, "PREV=1\n")

	_, err := runCLI(t, "switch", "missing")
	if err == nil {
		t.Fatalf("expected error, got nil")
	}

	if !strings.Contains(err.Error(), "Env file [.env.missing] does not exist") {
		t.Fatalf("unexpected error message: %v", err)
	}

	if got := readFile(t, common.BackupEnvFile); got != "PREV=1\n" {
		t.Fatalf("backup file was overwritten: %q", got)
	}
}

func TestSwitchEnvFile_DoesNotAlterUnrelatedFiles(t *testing.T) {
	withTempDir(t)

	writeFile(t, common.BaseEnvFile, "OTHER=1\n")
	writeFile(t, ".env.dev", "DEV=1\n")
	writeFile(t, ".env.other", "OTHER=1\n")

	originalOther := readFile(t, ".env.other")

	if _, err := runCLI(t, "switch", "dev"); err != nil {
		t.Fatalf("switch failed: %v", err)
	}

	if got := readFile(t, ".env.other"); got != originalOther {
		t.Fatalf(".env.other changed unexpectedly: %q", got)
	}

	if _, err := os.Stat(filepath.Join(".", ".env.other")); err != nil {
		t.Fatalf(".env.other missing: %v", err)
	}
}

func TestSwitchEnvFile_DirtyNonInteractiveFailsSafely(t *testing.T) {
	withTempDir(t)

	writeFile(t, ".env.dev", "API_KEY=dev-secret\n")
	writeFile(t, ".env.prod", "API_KEY=prod-secret\n")
	writeFile(t, common.BaseEnvFile, "API_KEY=dev-secret\nNEW_VAR=edited-value\n")

	_, err := runCLI(t, "prod")
	if err == nil {
		t.Fatalf("expected dirty non-interactive switch to fail")
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Fatalf("expected error to mention --force, got %v", err)
	}
	if got := readFile(t, common.BaseEnvFile); !strings.Contains(got, "NEW_VAR=edited-value") {
		t.Fatalf(".env should not have been overwritten: %q", got)
	}
}

func TestSwitchEnvFile_DirtyForceFlagVariants(t *testing.T) {
	cases := [][]string{
		{"-f", "prod"},
		{"prod", "--force"},
		{"switch", "prod", "--force"},
	}

	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			withTempDir(t)

			writeFile(t, ".env.dev", "API_KEY=dev-secret\n")
			writeFile(t, ".env.prod", "API_KEY=prod-secret\n")
			writeFile(t, common.BaseEnvFile, "API_KEY=dirty\n")

			if _, err := runCLI(t, args...); err != nil {
				t.Fatalf("expected %v to succeed, got %v", args, err)
			}
			if got := readFile(t, common.BaseEnvFile); got != "API_KEY=prod-secret\n" {
				t.Fatalf(".env = %q, want prod", got)
			}
		})
	}
}

func TestSwitchEnvFile_DirtyInteractiveFlows(t *testing.T) {
	t.Run("save to new env", func(t *testing.T) {
		withTempDir(t)
		commands.SetIsTerminalForTest(t, true)

		writeFile(t, ".env.dev", "API_KEY=dev-secret\n")
		writeFile(t, ".env.prod", "API_KEY=prod-secret\n")
		writeFile(t, common.BaseEnvFile, "API_KEY=dev-secret\nNEW_KEY=super-secret-value\n")

		out, err := runCLIWithIO(t, strings.NewReader("s\nstaging\n"), "prod")
		if err != nil {
			t.Fatalf("switch failed: %v", err)
		}
		if strings.Contains(out, "super-secret-value") || strings.Contains(out, "dev-secret") {
			t.Fatalf("secret value leaked in output: %q", out)
		}
		if got := readFile(t, ".env.staging"); got != "API_KEY=dev-secret\nNEW_KEY=super-secret-value\n" {
			t.Fatalf(".env.staging = %q", got)
		}
		if got := readFile(t, ".env.dev"); got != "API_KEY=dev-secret\n" {
			t.Fatalf(".env.dev should be untouched: %q", got)
		}
		if got := readFile(t, common.BaseEnvFile); got != "API_KEY=prod-secret\n" {
			t.Fatalf(".env = %q, want prod", got)
		}
		assertNoTempFilesLeft(t)
	})

	t.Run("save to existing env requires overwrite confirmation", func(t *testing.T) {
		withTempDir(t)
		commands.SetIsTerminalForTest(t, true)

		writeFile(t, ".env.dev", "API_KEY=dev\n")
		writeFile(t, ".env.prod", "API_KEY=prod\n")
		writeFile(t, common.BaseEnvFile, "API_KEY=dev\nNEW=1\n")

		// Decline overwriting prod, then confirm overwriting dev.
		out, err := runCLIWithIO(t, strings.NewReader("s\nprod\nn\ndev\ny\n"), "prod")
		if err != nil {
			t.Fatalf("switch failed: %v", err)
		}
		if !strings.Contains(out, "Overwrite existing .env.prod? [y/N]:") {
			t.Fatalf("expected overwrite confirmation prompt, got %q", out)
		}
		if got := readFile(t, ".env.prod"); got != "API_KEY=prod\n" {
			t.Fatalf(".env.prod should not have been overwritten: %q", got)
		}
		if got := readFile(t, ".env.dev"); got != "API_KEY=dev\nNEW=1\n" {
			t.Fatalf(".env.dev = %q", got)
		}
		if got := readFile(t, common.BaseEnvFile); got != "API_KEY=prod\n" {
			t.Fatalf(".env = %q, want prod", got)
		}
	})

	t.Run("invalid choice, invalid name, and directory target re-prompt safely", func(t *testing.T) {
		withTempDir(t)
		commands.SetIsTerminalForTest(t, true)

		writeFile(t, ".env.prod", "API_KEY=prod\n")
		writeFile(t, common.BaseEnvFile, "API_KEY=dirty\n")
		if err := os.Mkdir(".env.adir", 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		// Invalid menu choice -> save -> invalid name -> directory name -> valid new name.
		input := "x\ns\n../bad\nadir\nstaging\n"
		out, err := runCLIWithIO(t, strings.NewReader(input), "prod")
		if err != nil {
			t.Fatalf("switch failed: %v", err)
		}
		if !strings.Contains(out, "Please choose [s], [d], or [c].") {
			t.Fatalf("expected re-prompt on invalid choice, got %q", out)
		}
		if !strings.Contains(out, "Invalid name:") {
			t.Fatalf("expected invalid name message, got %q", out)
		}
		if !strings.Contains(out, ".env.adir is a directory") {
			t.Fatalf("expected directory message, got %q", out)
		}
		if got := readFile(t, ".env.staging"); got != "API_KEY=dirty\n" {
			t.Fatalf(".env.staging = %q", got)
		}
		if got := readFile(t, common.BaseEnvFile); got != "API_KEY=prod\n" {
			t.Fatalf(".env = %q, want prod", got)
		}
	})

	t.Run("discard edits", func(t *testing.T) {
		withTempDir(t)
		commands.SetIsTerminalForTest(t, true)

		writeFile(t, ".env.dev", "API_KEY=dev\n")
		writeFile(t, ".env.prod", "API_KEY=prod\n")
		writeFile(t, common.BaseEnvFile, "API_KEY=dirty\n")

		if _, err := runCLIWithIO(t, strings.NewReader("d\n"), "prod"); err != nil {
			t.Fatalf("switch failed: %v", err)
		}
		if got := readFile(t, common.BaseEnvFile); got != "API_KEY=prod\n" {
			t.Fatalf(".env = %q, want prod", got)
		}
		if got := readFile(t, common.BackupEnvFile); got != "API_KEY=dirty\n" {
			t.Fatalf("backup = %q, want dirty content backed up", got)
		}
	})

	t.Run("cancel and EOF inputs leave everything untouched", func(t *testing.T) {
		inputs := map[string]string{
			"explicit cancel":       "c\n",
			"empty default cancel":  "\n",
			"EOF at main prompt":    "",
			"empty name cancels":    "s\n\n",
			"EOF at name prompt":    "s\n",
			"EOF at confirm prompt": "s\ndev\n",
		}

		for name, input := range inputs {
			t.Run(name, func(t *testing.T) {
				withTempDir(t)
				commands.SetIsTerminalForTest(t, true)

				writeFile(t, ".env.dev", "API_KEY=dev\n")
				writeFile(t, ".env.prod", "API_KEY=prod\n")
				writeFile(t, common.BaseEnvFile, "API_KEY=dirty\n")

				out, err := runCLIWithIO(t, strings.NewReader(input), "prod")
				if err != nil {
					t.Fatalf("expected clean cancel, got %v", err)
				}
				if !strings.Contains(out, "Switch cancelled.") {
					t.Fatalf("expected cancellation message, got %q", out)
				}
				if got := readFile(t, common.BaseEnvFile); got != "API_KEY=dirty\n" {
					t.Fatalf(".env should be untouched: %q", got)
				}
				if got := readFile(t, ".env.dev"); got != "API_KEY=dev\n" {
					t.Fatalf(".env.dev should be untouched: %q", got)
				}
				if _, err := os.Stat(common.BackupEnvFile); !os.IsNotExist(err) {
					t.Fatalf("backup should not be created on cancel")
				}
			})
		}
	})
}
