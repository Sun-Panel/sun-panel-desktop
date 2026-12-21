package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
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
	var records bytes.Buffer
	for _, entry := range []struct {
		size int
		code string
	}{{32, "icp5"}, {128, "ic07"}, {256, "ic08"}, {512, "ic09"}, {1024, "ic10"}} {
		size := strconv.Itoa(entry.size)
		png := filepath.Join(work, "icon-"+size+".png")
		if err := run(nil, "sips", "-z", size, size, logo, "--out", png); err != nil {
			return err
		}
		data, err := os.ReadFile(png)
		if err != nil {
			return err
		}
		appendIconRecord(&records, entry.code, data)
	}
	var icon bytes.Buffer
	appendIconRecord(&icon, "icns", records.Bytes())
	return os.WriteFile(destination, icon.Bytes(), 0644)
}

func appendIconRecord(buffer *bytes.Buffer, code string, data []byte) {
	buffer.WriteString(code)
	buffer.Write(binary.BigEndian.AppendUint32(nil, uint32(len(data)+8)))
	buffer.Write(data)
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
	if err := copyFile(logo, filepath.Join(stage, "usr/share/icons/hicolor/1024x1024/apps", appName+".png"), 0644); err != nil {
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
	if err := copyFile(logo, filepath.Join(stage, appName+".png"), 0644); err != nil {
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
