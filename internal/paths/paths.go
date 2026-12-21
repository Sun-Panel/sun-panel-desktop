package paths

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

func Data() (string, error) {
	switch runtime.GOOS {
	case "windows":
		if root := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(root) {
			return filepath.Join(root, "Sun-Panel"), nil
		}
		return "", errors.New("LOCALAPPDATA is unavailable")
	case "linux":
		if root := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(root) {
			return filepath.Join(root, "sun-panel"), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "Sun-Panel"), nil
	}
	return filepath.Join(home, ".local", "share", "sun-panel"), nil
}

func BundledServer(executable string) string {
	root := filepath.Dir(executable)
	if runtime.GOOS == "darwin" && filepath.Base(root) == "MacOS" {
		root = filepath.Join(filepath.Dir(root), "Resources")
	}
	return filepath.Join(root, "server")
}
