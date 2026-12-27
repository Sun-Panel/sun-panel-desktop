package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
)

const (
	appName = "sun-panel-desktop"
	title   = "Sun-Panel Desktop"
	logo    = "assets/logo.png"
)

type options struct {
	desktopVersion, serverVersion string
	targetOS, arch                string
	assets, output                string
	linuxFormat, appImageTool     string
	appImageRuntime               string
}

func main() {
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: go run ./cmd/package --assets DIR --desktop-version VERSION --server-version VERSION --os OS --arch ARCH")
		flag.PrintDefaults()
	}
	var opts options
	flag.StringVar(&opts.desktopVersion, "desktop-version", "", "published shell version, such as v0.1.0")
	flag.StringVar(&opts.serverVersion, "server-version", "", "published backend version, such as v2.0.3-beta.1")
	flag.StringVar(&opts.targetOS, "os", "", "target OS: windows, darwin, or linux")
	flag.StringVar(&opts.arch, "arch", "", "target CPU: amd64 or arm64")
	flag.StringVar(&opts.assets, "assets", "", "directory containing the shell, backend archive and checksum files")
	flag.StringVar(&opts.output, "output", "dist/packages", "directory where installers are written")
	flag.StringVar(&opts.linuxFormat, "linux-format", "both", "Linux package format: deb, appimage, or both")
	flag.StringVar(&opts.appImageTool, "appimagetool", "appimagetool", "path to appimagetool")
	flag.StringVar(&opts.appImageRuntime, "appimage-runtime", os.Getenv("APPIMAGETOOL_RUNTIME_FILE"), "path to the verified target AppImage runtime")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := opts.assemble(); err != nil {
		fmt.Fprintln(os.Stderr, "package:", err)
		os.Exit(1)
	}
}

var versionPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)

func (o options) assemble() error {
	if o.assets == "" {
		return fmt.Errorf("provide -assets and use -help to see the required options")
	}
	if !versionPattern.MatchString(o.desktopVersion) || !versionPattern.MatchString(o.serverVersion) {
		return fmt.Errorf("both versions must look like v1.2.3 or v1.2.3-beta.1")
	}
	switch o.targetOS {
	case "windows", "darwin", "linux":
	default:
		return fmt.Errorf("unsupported target OS %q", o.targetOS)
	}
	if o.arch != "amd64" && o.arch != "arm64" {
		return fmt.Errorf("unsupported target CPU %q", o.arch)
	}
	if o.targetOS == "linux" {
		switch o.linuxFormat {
		case "appimage", "both":
			if o.appImageRuntime == "" {
				return fmt.Errorf("set -appimage-runtime to the verified runtime for %s", o.arch)
			}
			if err := verifyBinary(o.appImageRuntime, "linux", o.arch); err != nil {
				return err
			}
		case "deb":
		default:
			return fmt.Errorf("unsupported Linux package format %q", o.linuxFormat)
		}
	}

	target := o.targetOS + "_" + o.arch
	shell := filepath.Join(o.assets, appName+"_"+o.desktopVersion+"_"+target+o.exeSuffix())
	bundle, err := serverArchive(filepath.Join(o.assets, "sun-panel_"+o.serverVersion+"_"+target), o.targetOS)
	if err != nil {
		return err
	}
	if err := verifyChecksum(shell, shell+".sha256"); err != nil {
		return err
	}
	if err := verifyChecksum(bundle, filepath.Join(o.assets, "SHA256SUMS")); err != nil {
		return err
	}
	if err := verifyBinary(shell, o.targetOS, o.arch); err != nil {
		return err
	}

	output, err := filepath.Abs(o.output)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(output, 0755); err != nil {
		return err
	}
	work, err := os.MkdirTemp(output, ".sun-panel-package-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	packages := filepath.Join(work, "packages")
	if err := os.Mkdir(packages, 0755); err != nil {
		return err
	}
	name := filepath.Join(packages, appName+"_"+o.desktopVersion+"_server-"+o.serverVersion+"_"+target)
	switch o.targetOS {
	case "windows":
		err = o.windows(shell, bundle, work, name)
	case "darwin":
		err = o.darwin(shell, bundle, work, name)
	case "linux":
		err = o.linux(shell, bundle, work, name)
	}
	if err != nil {
		return err
	}
	files, err := os.ReadDir(packages)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("the packaging tool produced no installers")
	}
	for _, file := range files {
		destination := filepath.Join(output, file.Name())
		if err := os.Rename(filepath.Join(packages, file.Name()), destination); err != nil {
			return err
		}
		fmt.Println(destination)
	}
	return nil
}

func (o options) exeSuffix() string {
	if o.targetOS == "windows" {
		return ".exe"
	}
	return ""
}

func run(env []string, tool string, args ...string) error {
	cmd := exec.Command(tool, args...)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", tool, err)
	}
	return nil
}
