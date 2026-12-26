package envfile

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BasileosFelices/swenv/internal/commands/common"
)

// EnvFile describes a discovered .env.* or .env*.example file in a directory.
type EnvFile struct {
	Name          string
	Filename      string
	IsExample     bool
	ExampleTarget string
}

// Workspace captures the discovered .env files in a single directory.
type Workspace struct {
	HasBaseEnv bool
	Envs       []EnvFile
	Examples   []EnvFile
}

// EnvNames returns the discovered environment names in sorted order.
func (w *Workspace) EnvNames() []string {
	names := make([]string, len(w.Envs))
	for i, env := range w.Envs {
		names[i] = env.Name
	}
	return names
}

// Discover scans dir (non-recursively) for .env, .env.<name>, .env.example,
// and .env.<name>.example files while ignoring internal .env.swenv.* files,
// directories, and broken/directory symlinks.
func Discover(dir string) (*Workspace, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	ws := &Workspace{}

	for _, entry := range entries {
		if shouldSkipEntry(dir, entry) {
			continue
		}

		name := entry.Name()
		switch {
		case name == common.BaseEnvFile:
			ws.HasBaseEnv = true
		case strings.HasPrefix(name, common.InternalPrefix):
			continue
		case name == common.BaseExampleFile:
			ws.Examples = append(ws.Examples, EnvFile{
				Filename:  name,
				IsExample: true,
			})
		case strings.HasPrefix(name, common.CustomEnvPrefix) && strings.HasSuffix(name, common.ExampleSuffix):
			target := strings.TrimSuffix(name, common.ExampleSuffix)
			target = strings.TrimPrefix(target, common.CustomEnvPrefix)
			if err := ValidateEnvName(target); err != nil {
				continue
			}
			ws.Examples = append(ws.Examples, EnvFile{
				Name:          target,
				Filename:      name,
				IsExample:     true,
				ExampleTarget: target,
			})
		case strings.HasPrefix(name, common.CustomEnvPrefix):
			envName := strings.TrimPrefix(name, common.CustomEnvPrefix)
			if err := ValidateEnvName(envName); err != nil {
				continue
			}
			ws.Envs = append(ws.Envs, EnvFile{
				Name:     envName,
				Filename: name,
			})
		}
	}

	sort.Slice(ws.Envs, func(i, j int) bool {
		return ws.Envs[i].Filename < ws.Envs[j].Filename
	})
	sort.Slice(ws.Examples, func(i, j int) bool {
		return ws.Examples[i].Filename < ws.Examples[j].Filename
	})

	return ws, nil
}

func shouldSkipEntry(dir string, entry os.DirEntry) bool {
	if entry.IsDir() {
		return true
	}
	if entry.Type()&os.ModeSymlink != 0 {
		info, err := os.Stat(filepath.Join(dir, entry.Name()))
		if err != nil || info.IsDir() {
			return true
		}
	}
	return false
}

// ValidateEnvName checks that name is a safe, valid environment suffix for .env.<name>.
func ValidateEnvName(name string) error {
	if name == "" || strings.TrimSpace(name) == "" {
		return fmt.Errorf("environment name cannot be empty")
	}
	if strings.TrimSpace(name) != name {
		return fmt.Errorf("environment name [%s] cannot have leading or trailing whitespace", name)
	}
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("environment name [%s] cannot start with '-'", name)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("environment name [%q] cannot contain control characters", name)
		}
	}
	if strings.HasPrefix(name, "swenv.") {
		return fmt.Errorf("environment name [%s] is reserved for internal swenv files", name)
	}
	if name == "example" || strings.HasSuffix(name, common.ExampleSuffix) {
		return fmt.Errorf("environment name [%s] cannot be an example file name", name)
	}
	if name == "." || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return fmt.Errorf("environment name [%s] cannot contain path separators or '.'/'..'", name)
	}
	return nil
}
