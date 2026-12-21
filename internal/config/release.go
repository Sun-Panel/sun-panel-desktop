package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func VersionLabel(desktop, serverDir string) string {
	label := "桌面版 " + desktop
	data, err := os.ReadFile(filepath.Join(filepath.Dir(serverDir), "versions.json"))
	if err != nil {
		return label
	}
	var release struct {
		ServerVersion string `json:"server_version"`
	}
	if err := json.Unmarshal(data, &release); err == nil && release.ServerVersion != "" {
		label += " · 服务端 " + release.ServerVersion
	}
	return label
}
