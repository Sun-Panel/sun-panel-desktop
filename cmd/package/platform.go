package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/image/draw"
)

func (o options) windows(shell, bundle, work, output string) error {
	stage := filepath.Join(work, "stage")
	if err := o.stage(shell, bundle, stage, stage); err != nil {
		return err
	}
	define := "-D"
	if runtime.GOOS == "windows" {
		define = "/D"
	}
	return run(nil, "makensis", define+"STAGE="+stage, define+"OUTPUT="+output+".exe",
		define+"VERSION="+o.desktopVersion, "packaging/windows/installer.nsi")
}

func (o options) darwin(shell, bundle, work, output string) error {
	image := filepath.Join(work, "dmg")
	app := filepath.Join(image, title+".app")
	contents := filepath.Join(app, "Contents")
	resources := filepath.Join(contents, "Resources")
	if err := o.stage(shell, bundle, filepath.Join(contents, "MacOS"), resources); err != nil {
		return err
	}
	plist, err := os.ReadFile("packaging/darwin/Info.plist")
	if err != nil {
		return err
	}
	version, _, _ := strings.Cut(o.desktopVersion[1:], "-")
	values := fmt.Sprintf("\t<key>CFBundleShortVersionString</key><string>%s</string>\n\t<key>CFBundleVersion</key><string>%s</string>\n", version, version)
	plist = bytes.Replace(plist, []byte("</dict>"), []byte(values+"</dict>"), 1)
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), plist, 0644); err != nil {
		return err
	}
	if err := createIcon(work, filepath.Join(resources, "logo.icns")); err != nil {
		return err
	}
	// Apply local ad-hoc signatures to the backend and app bundle.
	if err := run(nil, "codesign", "--sign", "-", "--force", filepath.Join(resources, "server", "sun-panel")); err != nil {
		return err
	}
	if err := run(nil, "codesign", "--sign", "-", "--force", app); err != nil {
		return err
	}
	if err := run(nil, "codesign", "--verify", "--deep", "--strict", app); err != nil {
		return err
	}
	if err := run(nil, "ditto", "-c", "-k", "--keepParent", app, output+".app.zip"); err != nil {
		return err
	}
	if err := os.Symlink("/Applications", filepath.Join(image, "Applications")); err != nil {
		return err
	}
	return run(nil, "hdiutil", "create", "-volname", title, "-format", "UDZO", "-srcfolder", image, output+".dmg")
}

func createIcon(work, destination string) error {
	iconset := filepath.Join(work, "AppIcon.iconset")
	if err := os.Mkdir(iconset, 0755); err != nil {
		return err
	}
	for _, size := range []int{16, 32, 128, 256, 512} {
		for _, scale := range []int{1, 2} {
			suffix := ""
			if scale == 2 {
				suffix = "@2x"
			}
			name := fmt.Sprintf("icon_%dx%d%s.png", size, size, suffix)
			pixels := fmt.Sprint(size * scale)
			if err := run(nil, "sips", "-z", pixels, pixels, logo, "--out", filepath.Join(iconset, name)); err != nil {
				return err
			}
		}
	}
	return run(nil, "iconutil", "-c", "icns", "-o", destination, iconset)
}

func (o options) linux(shell, bundle, work, output string) error {
	stage := filepath.Join(work, "AppDir")
	installed := filepath.Join(stage, "opt", appName)
	if err := o.stage(shell, bundle, installed, installed); err != nil {
		return err
	}
	if o.linuxFormat != "appimage" {
		if err := o.deb(stage, output+".deb"); err != nil {
			return err
		}
	}
	if o.linuxFormat == "deb" {
		return nil
	}
	return o.appImage(stage, output+".AppImage")
}

const desktopFile = "packaging/linux/sun-panel-desktop.desktop"

func installLinuxIcons(stage, source string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	for _, size := range []int{16, 22, 24, 32, 48, 64, 96, 128, 256, 512} {
		dst := image.NewRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, dst); err != nil {
			return err
		}
		if err := writeFile(&buf, linuxIconPath(stage, size), 0644); err != nil {
			return err
		}
	}
	return copyFile(linuxIconPath(stage, 256), filepath.Join(stage, "usr/share/pixmaps", appName+".png"), 0644)
}

func linuxIconPath(stage string, size int) string {
	return filepath.Join(stage, "usr/share/icons/hicolor", fmt.Sprintf("%dx%d", size, size), "apps", appName+".png")
}

func (o options) deb(stage, output string) error {
	bin := filepath.Join(stage, "usr", "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		return err
	}
	if err := os.Symlink("/opt/"+appName+"/"+appName, filepath.Join(bin, appName)); err != nil {
		return err
	}
	if err := copyFile(desktopFile, filepath.Join(stage, "usr/share/applications", appName+".desktop"), 0644); err != nil {
		return err
	}
	if err := installLinuxIcons(stage, logo); err != nil {
		return err
	}
	control := filepath.Join(stage, "DEBIAN")
	if err := copyFile("packaging/linux/prerm", filepath.Join(control, "prerm"), 0755); err != nil {
		return err
	}
	desktop := strings.Replace(o.desktopVersion[1:], "-", "~", 1)
	server := strings.Replace(o.serverVersion[1:], "-", "~", 1)
	content := fmt.Sprintf("Package: %s\nVersion: %s+server%s\nArchitecture: %s\n"+
		"Maintainer: Sun-Panel\nSection: utils\nPriority: optional\n"+
		"Depends: libgtk-4-1 (>= 4.14)\nDescription: Sun-Panel desktop launcher and local server\n", appName, desktop, server, o.arch)
	if err := os.WriteFile(filepath.Join(control, "control"), []byte(content), 0644); err != nil {
		return err
	}
	if err := run(nil, "dpkg-deb", "--root-owner-group", "--build", stage, output); err != nil {
		return err
	}
	if err := os.RemoveAll(control); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(stage, "usr"))
}

func (o options) appImage(stage, output string) error {
	if err := copyFile(desktopFile, filepath.Join(stage, filepath.Base(desktopFile)), 0644); err != nil {
		return err
	}
	if err := installLinuxIcons(stage, logo); err != nil {
		return err
	}
	if err := copyFile(linuxIconPath(stage, 256), filepath.Join(stage, appName+".png"), 0644); err != nil {
		return err
	}
	if err := os.Symlink(appName+".png", filepath.Join(stage, ".DirIcon")); err != nil {
		return err
	}
	if err := copyFile("packaging/linux/AppRun", filepath.Join(stage, "AppRun"), 0755); err != nil {
		return err
	}
	arch := "x86_64"
	if o.arch == "arm64" {
		arch = "aarch64"
	}
	env := append(os.Environ(), "ARCH="+arch, "APPIMAGE_EXTRACT_AND_RUN=1")
	if err := run(env, o.appImageTool, "--runtime-file", o.appImageRuntime, stage, output); err != nil {
		return err
	}
	return verifyBinary(output, "linux", o.arch)
}
