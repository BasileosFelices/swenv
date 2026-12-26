package envfile_test

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/BasileosFelices/swenv/internal/commands/common"
	"github.com/BasileosFelices/swenv/internal/envfile"
)

func writeTempFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestDiscover_ExcludesInternalDirsAndInvalidNames(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, common.BaseEnvFile, "A=1\n")
	writeTempFile(t, dir, ".env.prod", "A=2\n")
	writeTempFile(t, dir, ".env.dev", "A=1\n")
	writeTempFile(t, dir, ".env.swenv.lastenvbackup", "OLD=1\n")
	writeTempFile(t, dir, ".env.swenv.future", "X=1\n")
	writeTempFile(t, dir, ".env.swenv.tmp-1234", "TMP=1\n")
	writeTempFile(t, dir, ".env..", "BAD=1\n")
	writeTempFile(t, dir, ".env..example", "BAD=1\n")
	writeTempFile(t, dir, ".env.example", "A=\n")
	writeTempFile(t, dir, ".env.prod.example", "A=\n")
	if err := os.Mkdir(filepath.Join(dir, ".env.dir"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(dir, ".env.dir"), filepath.Join(dir, ".env.dirlink")); err != nil {
			t.Fatalf("symlink dir: %v", err)
		}
		if err := os.Symlink(filepath.Join(dir, "nonexistent"), filepath.Join(dir, ".env.broken")); err != nil {
			t.Fatalf("symlink broken: %v", err)
		}
	}

	ws, err := envfile.Discover(dir)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if !ws.HasBaseEnv {
		t.Fatalf("expected HasBaseEnv=true")
	}
	if got := ws.EnvNames(); !reflect.DeepEqual(got, []string{"dev", "prod"}) {
		t.Fatalf("EnvNames = %v, want [dev prod]", got)
	}
	if len(ws.Examples) != 2 {
		t.Fatalf("Examples len = %d, want 2 (%+v)", len(ws.Examples), ws.Examples)
	}
	if ws.Examples[0].Filename != ".env.example" || ws.Examples[0].ExampleTarget != "" {
		t.Fatalf("unexpected first example: %+v", ws.Examples[0])
	}
	if ws.Examples[1].Filename != ".env.prod.example" || ws.Examples[1].ExampleTarget != "prod" {
		t.Fatalf("unexpected second example: %+v", ws.Examples[1])
	}
}

func TestDiscover_EmptyAndMissingDir(t *testing.T) {
	ws, err := envfile.Discover(t.TempDir())
	if err != nil {
		t.Fatalf("Discover empty dir: %v", err)
	}
	if ws.HasBaseEnv || len(ws.Envs) != 0 || len(ws.Examples) != 0 {
		t.Fatalf("expected empty workspace, got %+v", ws)
	}

	if _, err := envfile.Discover(filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
		t.Fatalf("expected error for missing directory")
	}
}

func TestValidateEnvName(t *testing.T) {
	valid := []string{"dev", "prod", "staging-1", "local.us"}
	for _, name := range valid {
		if err := envfile.ValidateEnvName(name); err != nil {
			t.Errorf("expected %q valid, got %v", name, err)
		}
	}

	invalid := []string{
		"", "   ", " dev", "dev ",
		"-dev", "--help",
		"dev\nprod", "dev\x00prod",
		"swenv.backup", "example", "dev.example",
		".", "..", "a/b", `a\b`, "a..b",
	}
	for _, name := range invalid {
		if err := envfile.ValidateEnvName(name); err == nil {
			t.Errorf("expected %q invalid, got nil", name)
		}
	}
}

func TestDetectActive(t *testing.T) {
	t.Run("missing base env", func(t *testing.T) {
		dir := t.TempDir()
		writeTempFile(t, dir, ".env.dev", "A=1\n")
		ws, _ := envfile.Discover(dir)
		m, err := envfile.DetectActive(dir, ws)
		if err != nil || m.Status != envfile.StatusNone {
			t.Fatalf("got (%+v, %v), want StatusNone", m, err)
		}
	})

	t.Run("directory named .env is ignored", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, common.BaseEnvFile), 0o755); err != nil {
			t.Fatalf("mkdir .env: %v", err)
		}
		ws, err := envfile.Discover(dir)
		if err != nil {
			t.Fatalf("Discover: %v", err)
		}
		m, err := envfile.DetectActive(dir, ws)
		if err != nil || m.Status != envfile.StatusNone {
			t.Fatalf("got (%+v, %v), want StatusNone", m, err)
		}
	})

	t.Run("single exact match", func(t *testing.T) {
		dir := t.TempDir()
		writeTempFile(t, dir, ".env", "A=1\nB=2\n")
		writeTempFile(t, dir, ".env.dev", "A=1\nB=2\n")
		writeTempFile(t, dir, ".env.prod", "A=9\nB=9\n")
		ws, _ := envfile.Discover(dir)
		m, err := envfile.DetectActive(dir, ws)
		if err != nil || m.Status != envfile.StatusClean || !reflect.DeepEqual(m.ExactMatches, []string{"dev"}) {
			t.Fatalf("got (%+v, %v), want clean [dev]", m, err)
		}
		if !m.MatchesEnv("dev") || m.MatchesEnv("prod") {
			t.Fatalf("unexpected MatchesEnv results for %+v", m)
		}
	})

	t.Run("multiple identical matches", func(t *testing.T) {
		dir := t.TempDir()
		writeTempFile(t, dir, ".env", "A=1\n")
		writeTempFile(t, dir, ".env.dev", "A=1\n")
		writeTempFile(t, dir, ".env.local", "A=1\n")
		ws, _ := envfile.Discover(dir)
		m, err := envfile.DetectActive(dir, ws)
		if err != nil || m.Status != envfile.StatusClean || !reflect.DeepEqual(m.ExactMatches, []string{"dev", "local"}) {
			t.Fatalf("got (%+v, %v), want clean [dev local]", m, err)
		}
	})

	t.Run("modified base env is dirty", func(t *testing.T) {
		dir := t.TempDir()
		writeTempFile(t, dir, ".env.dev", "A=1\n")
		writeTempFile(t, dir, ".env", "# comment\nA=1\n")
		ws, _ := envfile.Discover(dir)
		m, err := envfile.DetectActive(dir, ws)
		if err != nil || m.Status != envfile.StatusDirty {
			t.Fatalf("got (%+v, %v), want StatusDirty", m, err)
		}
	})

	t.Run("base env with no env files is dirty", func(t *testing.T) {
		dir := t.TempDir()
		writeTempFile(t, dir, ".env", "A=1\n")
		ws, _ := envfile.Discover(dir)
		m, err := envfile.DetectActive(dir, ws)
		if err != nil || m.Status != envfile.StatusDirty {
			t.Fatalf("got (%+v, %v), want StatusDirty", m, err)
		}
	})

	t.Run("empty files match only empty env", func(t *testing.T) {
		dir := t.TempDir()
		writeTempFile(t, dir, ".env", "")
		writeTempFile(t, dir, ".env.empty", "")
		writeTempFile(t, dir, ".env.dev", "A=1\n")
		ws, _ := envfile.Discover(dir)
		m, err := envfile.DetectActive(dir, ws)
		if err != nil || m.Status != envfile.StatusClean || !reflect.DeepEqual(m.ExactMatches, []string{"empty"}) {
			t.Fatalf("got (%+v, %v), want clean [empty]", m, err)
		}
	})

	t.Run("CRLF vs LF is treated as distinct byte content", func(t *testing.T) {
		dir := t.TempDir()
		writeTempFile(t, dir, ".env", "A=1\r\n")
		writeTempFile(t, dir, ".env.dev", "A=1\n")
		ws, _ := envfile.Discover(dir)
		m, err := envfile.DetectActive(dir, ws)
		if err != nil || m.Status != envfile.StatusDirty {
			t.Fatalf("got (%+v, %v), want StatusDirty for CRLF vs LF", m, err)
		}
	})
}

func TestFilesEqual(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "a", "SECRET=1\n")
	writeTempFile(t, dir, "b", "SECRET=1\n")
	writeTempFile(t, dir, "c", "SECRET=2\n")
	writeTempFile(t, dir, "d", "LONGER_CONTENT=1\n")

	eq, err := envfile.FilesEqual(filepath.Join(dir, "a"), filepath.Join(dir, "b"))
	if err != nil || !eq {
		t.Fatalf("expected a == b, got (%v, %v)", eq, err)
	}
	eq, err = envfile.FilesEqual(filepath.Join(dir, "a"), filepath.Join(dir, "c"))
	if err != nil || eq {
		t.Fatalf("expected same-size different-content a != c, got (%v, %v)", eq, err)
	}
	eq, err = envfile.FilesEqual(filepath.Join(dir, "a"), filepath.Join(dir, "d"))
	if err != nil || eq {
		t.Fatalf("expected different-size a != d, got (%v, %v)", eq, err)
	}
	if _, err := envfile.FilesEqual(filepath.Join(dir, "a"), filepath.Join(dir, "missing")); err == nil {
		t.Fatalf("expected error for missing file")
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(dir, "a_link")
		if err := os.Symlink(filepath.Join(dir, "a"), link); err != nil {
			t.Fatalf("symlink: %v", err)
		}
		eq, err := envfile.FilesEqual(filepath.Join(dir, "a"), link)
		if err != nil || !eq {
			t.Fatalf("expected symlink to same file to be equal, got (%v, %v)", eq, err)
		}
	}
}
