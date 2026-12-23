package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func ServerVersion(serverDir string) string {
	data, err := os.ReadFile(filepath.Join(filepath.Dir(serverDir), "versions.json"))
	if err != nil {
		return ""
	}
	var release struct {
		ServerVersion string `json:"server_version"`
	}
	if err := json.Unmarshal(data, &release); err == nil && release.ServerVersion != "" {
		return release.ServerVersion
	}
	return ""
}
