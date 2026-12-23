package config

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"gopkg.in/ini.v1"
)

//go:embed server.ini
var defaults []byte

type Key struct{ Section, Name string }

func LoadServer(data string) (*ini.File, error) {
	content, err := os.ReadFile(filepath.Join(data, "conf", "conf.ini"))
	if errors.Is(err, os.ErrNotExist) {
		return DefaultServer()
	}
	if err != nil {
		return nil, err
	}
	return ini.Load(content)
}

func DefaultServer() (*ini.File, error) {
	return ini.Load(defaults)
}

func SaveServer(data string, file *ini.File) error {
	return writeAtomic(filepath.Join(data, "conf", "conf.ini"), func(out *os.File) error {
		_, err := file.WriteTo(out)
		return err
	})
}

func Port(value string) (string, error) {
	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("invalid port %q (1–65535)", value)
	}
	return strconv.Itoa(port), nil
}

func Language(data string) string {
	value, _ := os.ReadFile(filepath.Join(data, "language"))
	if string(value) == "en" {
		return "en"
	}
	return "zh"
}

func SaveLanguage(data, value string) error {
	return writeAtomic(filepath.Join(data, "language"), func(out *os.File) error {
		_, err := out.WriteString(value)
		return err
	})
}

// NeedsAdminSetup reports whether the desktop shell should prompt for the
// initial Sun-Panel administrator account before starting the backend.
// Existing installations (with a database or an external MySQL server) are
// treated as already initialized so their accounts are left untouched.
func NeedsAdminSetup(data string) (bool, error) {
	if _, err := os.Stat(filepath.Join(data, "admin-setup-done")); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	file, err := LoadServer(data)
	if err != nil {
		return false, err
	}
	if drive := file.Section("base").Key("database_drive").String(); drive != "" && drive != "sqlite" {
		return false, MarkAdminSetupDone(data)
	}
	path := file.Section("sqlite").Key("file_path").MustString("./database/database.db")
	if !filepath.IsAbs(path) {
		path = filepath.Join(data, path)
	}
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		return false, MarkAdminSetupDone(data)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return true, nil
}

func MarkAdminSetupDone(data string) error {
	return writeAtomic(filepath.Join(data, "admin-setup-done"), func(out *os.File) error {
		_, err := out.WriteString("1\n")
		return err
	})
}

func writeAtomic(path string, write func(*os.File) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	out, err := os.CreateTemp(dir, ".sun-panel-")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	if err := errors.Join(write(out), out.Close()); err != nil {
		return err
	}
	return os.Rename(out.Name(), path)
}
