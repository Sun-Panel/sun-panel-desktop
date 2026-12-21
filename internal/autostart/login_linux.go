package autostart

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func entry() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "autostart", "com.sunpanel.desktop.desktop"), nil
}

func Enabled() bool {
	path, err := entry()
	if err != nil {
		return false
	}
	content, err := os.ReadFile(path)
	return err == nil && !strings.Contains(string(content), "Hidden=true") &&
		!strings.Contains(string(content), "X-GNOME-Autostart-enabled=false")
}

func Set(enabled bool) error {
	path, err := entry()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(path); !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if appImage := os.Getenv("APPIMAGE"); filepath.IsAbs(appImage) {
		exe = appImage
	}
	if strings.ContainsAny(exe, "\n\r") {
		return errors.New("application path contains a line break")
	}
	// Desktop Entry escaping precedes parsing the quoted Exec argument.
	exe = strings.NewReplacer("\\", "\\\\\\\\", "\"", "\\\\\"", "$", "\\\\$", "`", "\\\\`", "%", "%%").Replace(exe)
	content := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=Sun-Panel Desktop\nExec=\"%s\" --background\nTerminal=false\n", exe)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".sun-panel-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(content)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
