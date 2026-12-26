package commands_test

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/BasileosFelices/swenv/internal/commands"
	"github.com/BasileosFelices/swenv/internal/commands/common"
)

func TestListEnvFiles_ActiveStatesAndInternalFilesExcluded(t *testing.T) {
	t.Run("empty workspace", func(t *testing.T) {
		withTempDir(t)

		out, err := runCLI(t)
		if err != nil {
			t.Fatalf("list failed: %v", err)
		}
		if !strings.Contains(out, "Active .env: none") {
			t.Fatalf("expected Active .env: none, got %q", out)
		}
		if strings.Count(out, "  (none)") != 2 {
			t.Fatalf("expected (none) for envs and examples, got %q", out)
		}
	})

	t.Run("exact match and excludes internal files", func(t *testing.T) {
		withTempDir(t)
		writeFile(t, common.BaseEnvFile, "A=1\n")
		writeFile(t, ".env.dev", "A=1\n")
		writeFile(t, ".env.prod", "A=2\n")
		writeFile(t, ".env.swenv.lastenvbackup", "OLD=1\n")
		writeFile(t, ".env.swenv.tmp-1234", "TMP=1\n")
		writeFile(t, ".env.example", "A=\n")
		writeFile(t, ".env.prod.example", "A=\n")

		out, err := runCLI(t)
		if err != nil {
			t.Fatalf("list failed: %v", err)
		}
		if !strings.Contains(out, "Active .env: dev (.env.dev)") {
			t.Fatalf("missing active dev line: %q", out)
		}
		if !strings.Contains(out, "  * dev (.env.dev)") {
			t.Fatalf("missing star marker on dev: %q", out)
		}
		if !strings.Contains(out, "  - (base) (.env.example)") || !strings.Contains(out, "  - prod (.env.prod.example)") {
			t.Fatalf("missing expected examples: %q", out)
		}
		if strings.Contains(out, ".env.swenv.") || strings.Contains(out, "swenv.") {
			t.Fatalf("internal file leaked into list output: %q", out)
		}
	})

	t.Run("multiple identical matches", func(t *testing.T) {
		withTempDir(t)
		writeFile(t, common.BaseEnvFile, "A=1\n")
		writeFile(t, ".env.dev", "A=1\n")
		writeFile(t, ".env.local", "A=1\n")

		out, err := runCLI(t, "ls")
		if err != nil {
			t.Fatalf("ls failed: %v", err)
		}
		if !strings.Contains(out, "dev, local (identical)") {
			t.Fatalf("unexpected output: %q", out)
		}
	})

	t.Run("dirty subset of prod never guesses prod target", func(t *testing.T) {
		withTempDir(t)
		prodContent := "APP_NAME=myapp\nDEBUG=false\nDB_URL=postgres://prod\nSTRIPE_KEY=sk_live_123\n"
		writeFile(t, ".env.dev", "APP_NAME=myapp\nDEBUG=true\n")
		writeFile(t, ".env.prod", prodContent)
		writeFile(t, common.BaseEnvFile, "APP_NAME=myapp\nDEBUG=false\n")

		out, err := runCLI(t, "list")
		if err != nil {
			t.Fatalf("list failed: %v", err)
		}
		if !strings.Contains(out, "Active .env: modified (unsaved — run 'swenv save <env>' to keep edits)") {
			t.Fatalf("unexpected output: %q", out)
		}
		if strings.Contains(out, "closest to") {
			t.Fatalf("list must not guess closest target: %q", out)
		}

		// Calling save without an explicit target must fail and leave .env.prod untouched.
		if _, err := runCLI(t, "save"); err == nil {
			t.Fatalf("expected save without target to fail")
		}
		if got := readFile(t, ".env.prod"); got != prodContent {
			t.Fatalf(".env.prod was altered: %q", got)
		}
	})

	t.Run("rejects extra arguments", func(t *testing.T) {
		withTempDir(t)
		_, err := runCLI(t, "list", "extra")
		if err == nil || !strings.Contains(err.Error(), "Too many arguments") {
			t.Fatalf("expected too many arguments error, got %v", err)
		}
	})
}

func TestSaveEnvFile(t *testing.T) {
	t.Run("requires explicit target env", func(t *testing.T) {
		withTempDir(t)
		writeFile(t, ".env.dev", "A=1\n")
		writeFile(t, common.BaseEnvFile, "A=1\nNEW=2\n")

		_, err := runCLI(t, "save")
		if err == nil || !strings.Contains(err.Error(), "swenv save dev") {
			t.Fatalf("expected explicit env error, got %v", err)
		}
	})

	t.Run("creates new target env without prompting or internal files", func(t *testing.T) {
		withTempDir(t)
		writeFile(t, common.BaseEnvFile, "A=1\r\nB=2\r\n")

		out, err := runCLI(t, "save", "staging")
		if err != nil {
			t.Fatalf("save staging failed: %v", err)
		}
		if !strings.Contains(out, "Saved .env to .env.staging") {
			t.Fatalf("unexpected output: %q", out)
		}
		if got := readFile(t, ".env.staging"); got != "A=1\r\nB=2\r\n" {
			t.Fatalf(".env.staging = %q", got)
		}
		assertNoInternalFiles(t)
	})

	t.Run("overwriting existing target fails safely in non-interactive mode", func(t *testing.T) {
		withTempDir(t)
		writeFile(t, ".env.dev", "A=old-dev\n")
		writeFile(t, common.BaseEnvFile, "A=new-dev\n")

		_, err := runCLI(t, "save", "dev")
		if err == nil {
			t.Fatalf("expected non-interactive overwrite to fail")
		}
		if !strings.Contains(err.Error(), "--force") {
			t.Fatalf("expected error to mention --force, got %v", err)
		}
		if got := readFile(t, ".env.dev"); got != "A=old-dev\n" {
			t.Fatalf(".env.dev should not have been overwritten: %q", got)
		}
		assertNoInternalFiles(t)
	})

	t.Run("overwriting existing target succeeds with force flag variants", func(t *testing.T) {
		cases := [][]string{
			{"save", "-f", "dev"},
			{"save", "--force", "dev"},
			{"save", "dev", "-f"},
			{"save", "dev", "--force"},
		}

		for _, args := range cases {
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				withTempDir(t)
				writeFile(t, ".env.dev", "A=old-dev\n")
				writeFile(t, common.BaseEnvFile, "A=new-dev\n")

				out, err := runCLI(t, args...)
				if err != nil {
					t.Fatalf("expected %v to succeed, got %v", args, err)
				}
				if strings.Contains(out, "Backed up") {
					t.Fatalf("unexpected backup message: %q", out)
				}
				if !strings.Contains(out, "Saved .env to .env.dev") {
					t.Fatalf("unexpected output: %q", out)
				}
				if got := readFile(t, ".env.dev"); got != "A=new-dev\n" {
					t.Fatalf(".env.dev = %q", got)
				}
				assertNoInternalFiles(t)
			})
		}
	})

	t.Run("overwriting existing target prompts interactively", func(t *testing.T) {
		t.Run("confirm y overwrites", func(t *testing.T) {
			withTempDir(t)
			commands.SetIsTerminalForTest(t, true)
			writeFile(t, ".env.dev", "A=old-dev\n")
			writeFile(t, common.BaseEnvFile, "A=new-dev\n")

			out, err := runCLIWithIO(t, strings.NewReader("y\n"), "save", "dev")
			if err != nil {
				t.Fatalf("save dev failed: %v", err)
			}
			if !strings.Contains(out, "Overwrite existing .env.dev? [y/N]:") {
				t.Fatalf("expected overwrite prompt, got %q", out)
			}
			if !strings.Contains(out, "Saved .env to .env.dev") {
				t.Fatalf("expected saved message, got %q", out)
			}
			if got := readFile(t, ".env.dev"); got != "A=new-dev\n" {
				t.Fatalf(".env.dev = %q", got)
			}
			assertNoInternalFiles(t)
		})

		for name, input := range map[string]string{
			"decline n":     "n\n",
			"empty default": "\n",
			"EOF":           "",
		} {
			t.Run(name+" cancels safely", func(t *testing.T) {
				withTempDir(t)
				commands.SetIsTerminalForTest(t, true)
				writeFile(t, ".env.dev", "A=old-dev\n")
				writeFile(t, common.BaseEnvFile, "A=new-dev\n")

				out, err := runCLIWithIO(t, strings.NewReader(input), "save", "dev")
				if err != nil {
					t.Fatalf("expected clean cancel, got %v", err)
				}
				if !strings.Contains(out, "Save cancelled.") {
					t.Fatalf("expected cancellation message, got %q", out)
				}
				if got := readFile(t, ".env.dev"); got != "A=old-dev\n" {
					t.Fatalf(".env.dev should be untouched: %q", got)
				}
				assertNoInternalFiles(t)
			})
		}
	})

	t.Run("already identical is no-op without prompting", func(t *testing.T) {
		withTempDir(t)
		writeFile(t, ".env.dev", "A=1\n")
		writeFile(t, common.BaseEnvFile, "A=1\n")

		out, err := runCLI(t, "save", "dev")
		if err != nil {
			t.Fatalf("save failed: %v", err)
		}
		if !strings.Contains(out, "already up to date") {
			t.Fatalf("unexpected output: %q", out)
		}
		assertNoInternalFiles(t)
	})

	t.Run("preserves 0600 permissions and handles symlinks safely", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("unix permissions and symlinks test")
		}

		withTempDir(t)
		if err := os.WriteFile(".env.prod", []byte("OLD=prod\n"), 0o600); err != nil {
			t.Fatalf("write .env.prod: %v", err)
		}
		if err := os.WriteFile(common.BaseEnvFile, []byte("NEW=prod\n"), 0o600); err != nil {
			t.Fatalf("write .env: %v", err)
		}

		if _, err := runCLI(t, "save", "--force", "prod"); err != nil {
			t.Fatalf("save prod failed: %v", err)
		}
		info, err := os.Stat(".env.prod")
		if err != nil {
			t.Fatalf("stat .env.prod: %v", err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf(".env.prod perm = %o, want 0600", got)
		}

		// Symlinked target .env.alias -> .env.prod must be replaced atomically without modifying .env.prod.
		if err := os.Symlink(".env.prod", ".env.alias"); err != nil {
			t.Fatalf("symlink: %v", err)
		}
		writeFile(t, common.BaseEnvFile, "UPDATED=alias\n")
		if _, err := runCLI(t, "save", "--force", "alias"); err != nil {
			t.Fatalf("save alias failed: %v", err)
		}
		if got := readFile(t, ".env.prod"); got != "NEW=prod\n" {
			t.Fatalf(".env.prod was mutated through symlink: %q", got)
		}
		if got := readFile(t, ".env.alias"); got != "UPDATED=alias\n" {
			t.Fatalf(".env.alias = %q, want UPDATED=alias\\n", got)
		}

		// Symlinked .env -> .env.prod saved to prod is a no-op and does not truncate .env.prod.
		_ = os.Remove(common.BaseEnvFile)
		if err := os.Symlink(".env.prod", common.BaseEnvFile); err != nil {
			t.Fatalf("symlink .env: %v", err)
		}
		if _, err := runCLI(t, "save", "prod"); err != nil {
			t.Fatalf("save prod via symlink failed: %v", err)
		}
		if got := readFile(t, ".env.prod"); got != "NEW=prod\n" {
			t.Fatalf(".env.prod truncated via symlink: %q", got)
		}
		assertNoInternalFiles(t)
	})

	t.Run("missing .env or directory paths return errors", func(t *testing.T) {
		withTempDir(t)

		_, err := runCLI(t, "save", "dev")
		if err == nil || !strings.Contains(err.Error(), "No active .env file found") {
			t.Fatalf("expected missing .env error, got %v", err)
		}

		if err := os.Mkdir(common.BaseEnvFile, 0o755); err != nil {
			t.Fatalf("mkdir .env: %v", err)
		}
		_, err = runCLI(t, "save", "dev")
		if err == nil || !strings.Contains(err.Error(), "is a directory") {
			t.Fatalf("expected directory error for .env, got %v", err)
		}

		_ = os.Remove(common.BaseEnvFile)
		writeFile(t, common.BaseEnvFile, "A=1\n")
		if err := os.Mkdir(".env.dev", 0o755); err != nil {
			t.Fatalf("mkdir .env.dev: %v", err)
		}
		_, err = runCLI(t, "save", "dev")
		if err == nil || !strings.Contains(err.Error(), "is a directory") {
			t.Fatalf("expected directory error for .env.dev, got %v", err)
		}
	})

	t.Run("rejects extra arguments and invalid names", func(t *testing.T) {
		withTempDir(t)
		writeFile(t, common.BaseEnvFile, "A=1\n")

		if _, err := runCLI(t, "save", "dev", "extra"); err == nil {
			t.Fatalf("expected error on extra args")
		}
		if _, err := runCLI(t, "save", "--", "-dev"); err == nil {
			t.Fatalf("expected ValidateEnvName error on -- -dev")
		}
		for _, bad := range []string{".", "..", "../escape", "-dev", "swenv.foo", "example", "dev.example"} {
			if _, err := runCLI(t, "save", bad); err == nil {
				t.Errorf("expected error on invalid env name %q", bad)
			}
		}
	})
}
