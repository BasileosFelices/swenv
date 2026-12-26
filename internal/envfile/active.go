package envfile

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"sort"

	"github.com/BasileosFelices/swenv/internal/commands/common"
)

// ActiveStatus represents whether .env exists and matches an environment file.
type ActiveStatus int

const (
	StatusNone ActiveStatus = iota
	StatusClean
	StatusDirty
)

// ActiveMatch summarizes the exact byte-level relationship between .env and .env.* files.
type ActiveMatch struct {
	Status       ActiveStatus
	ExactMatches []string
}

// MatchesEnv reports whether .env is clean and matches the given environment name.
func (m *ActiveMatch) MatchesEnv(name string) bool {
	if m == nil || m.Status != StatusClean {
		return false
	}
	for _, match := range m.ExactMatches {
		if match == name {
			return true
		}
	}
	return false
}

// DetectActive determines whether .env is missing, byte-identical to one or more
// environment files, or has unsaved local edits (dirty).
func DetectActive(dir string, ws *Workspace) (*ActiveMatch, error) {
	if !ws.HasBaseEnv {
		return &ActiveMatch{Status: StatusNone}, nil
	}

	basePath := filepath.Join(dir, common.BaseEnvFile)
	baseBytes, err := os.ReadFile(basePath)
	if err != nil {
		if os.IsNotExist(err) {
			return &ActiveMatch{Status: StatusNone}, nil
		}
		return nil, err
	}
	baseHash := sha256.Sum256(baseBytes)

	var exact []string
	for _, env := range ws.Envs {
		envBytes, err := os.ReadFile(filepath.Join(dir, env.Filename))
		if err != nil {
			continue
		}
		if sha256.Sum256(envBytes) == baseHash {
			exact = append(exact, env.Name)
		}
	}

	if len(exact) > 0 {
		sort.Strings(exact)
		return &ActiveMatch{
			Status:       StatusClean,
			ExactMatches: exact,
		}, nil
	}

	return &ActiveMatch{Status: StatusDirty}, nil
}

// FilesEqual reports whether pathA and pathB point to the same file or have identical contents.
func FilesEqual(pathA, pathB string) (bool, error) {
	infoA, err := os.Stat(pathA)
	if err != nil {
		return false, err
	}
	infoB, err := os.Stat(pathB)
	if err != nil {
		return false, err
	}
	if os.SameFile(infoA, infoB) {
		return true, nil
	}
	if infoA.Size() != infoB.Size() {
		return false, nil
	}

	bytesA, err := os.ReadFile(pathA)
	if err != nil {
		return false, err
	}
	bytesB, err := os.ReadFile(pathB)
	if err != nil {
		return false, err
	}
	return sha256.Sum256(bytesA) == sha256.Sum256(bytesB), nil
}
