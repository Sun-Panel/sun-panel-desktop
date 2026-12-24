package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxIcons(t *testing.T) {
	stage := t.TempDir()
	if err := installLinuxIcons(stage, filepath.Join("../..", logo)); err != nil {
		t.Fatal(err)
	}
	for path, size := range map[string]int{
		"usr/share/icons/hicolor/48x48/apps/sun-panel-desktop.png":   48,
		"usr/share/icons/hicolor/256x256/apps/sun-panel-desktop.png": 256,
		"usr/share/pixmaps/sun-panel-desktop.png":                    256,
	} {
		f, err := os.Open(filepath.Join(stage, path))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil || cfg.Width != size || cfg.Height != size {
			t.Errorf("%s: %+v %v", path, cfg, err)
		}
	}
}
