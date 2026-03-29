package config

import (
	"fmt"
	"os"
	"path/filepath"
)

const ConfigFileName = "zpe.toml"

func Find(startDir string) (string, error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", err
	}
	origDir := dir

	for {
		candidate := filepath.Join(dir, ConfigFileName)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s found (searched from %s to /)", ConfigFileName, origDir)
		}
		dir = parent
	}
}
