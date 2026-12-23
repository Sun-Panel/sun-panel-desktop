package config

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var versionLine = regexp.MustCompile(`^v?\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)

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

// ServerBinaryVersion reads the version from the bundled backend binary using
// `sun-panel -v` (documented in v2.0.3+), falling back to versions.json when the
// binary cannot report it. This reflects the actual server version even if the
// package metadata is stale.
func ServerBinaryVersion(serverDir string) string {
	name := "sun-panel"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(serverDir, name), "-v")
	cmd.Dir = os.TempDir()
	out, _ := cmd.CombinedOutput()
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "Version:"); ok {
			return strings.TrimSpace(v)
		}
		if versionLine.MatchString(line) {
			return strings.TrimPrefix(line, "v")
		}
	}
	return ServerVersion(serverDir)
}
