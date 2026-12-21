package main

import (
	"archive/zip"
	"bufio"
	"crypto/sha256"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func verifyChecksum(asset, manifest string) error {
	file, err := os.Open(asset)
	if err != nil {
		return err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return err
	}
	actual := hex.EncodeToString(digest.Sum(nil))
	list, err := os.Open(manifest)
	if err != nil {
		return err
	}
	defer list.Close()

	matches := 0
	scanner := bufio.NewScanner(list)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != filepath.Base(asset) {
			continue
		}
		if !strings.EqualFold(fields[0], actual) {
			return fmt.Errorf("checksum mismatch for %s", asset)
		}
		matches++
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if matches != 1 {
		return fmt.Errorf("%s must contain exactly one checksum for %s", manifest, filepath.Base(asset))
	}
	return nil
}

func verifyBinary(path, targetOS, arch string) error {
	amd64 := arch == "amd64"
	switch targetOS {
	case "windows":
		if file, err := pe.Open(path); err == nil {
			defer file.Close()
			if (amd64 && file.Machine == pe.IMAGE_FILE_MACHINE_AMD64) || (!amd64 && file.Machine == pe.IMAGE_FILE_MACHINE_ARM64) {
				return nil
			}
		}
	case "darwin":
		if file, err := macho.Open(path); err == nil {
			defer file.Close()
			if (amd64 && file.Cpu == macho.CpuAmd64) || (!amd64 && file.Cpu == macho.CpuArm64) {
				return nil
			}
		}
	case "linux":
		if file, err := elf.Open(path); err == nil {
			defer file.Close()
			if file.Class == elf.ELFCLASS64 && file.Data == elf.ELFDATA2LSB &&
				((amd64 && file.Machine == elf.EM_X86_64) || (!amd64 && file.Machine == elf.EM_AARCH64)) {
				return nil
			}
		}
	}
	return fmt.Errorf("%s is not a native %s/%s binary", path, targetOS, arch)
}

func copyFile(source, destination string, mode fs.FileMode) error {
	file, err := os.Open(source)
	if err != nil {
		return err
	}
	defer file.Close()
	return writeFile(file, destination, mode)
}

func writeFile(source io.Reader, destination string, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return err
	}
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, source)
	return errors.Join(err, file.Close())
}

func (o options) stage(shell, archive, shellDir, resources string) error {
	if err := copyFile(shell, filepath.Join(shellDir, appName+o.exeSuffix()), 0755); err != nil {
		return err
	}
	if err := o.extractServer(archive, filepath.Join(resources, "server")); err != nil {
		return err
	}
	versions, err := json.Marshal(map[string]string{
		"desktop_version": o.desktopVersion,
		"server_version":  o.serverVersion,
	})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(resources, "versions.json"), append(versions, '\n'), 0644)
}

func (o options) extractServer(archive, destination string) error {
	bundle, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer bundle.Close()

	root := strings.TrimSuffix(filepath.Base(archive), ".zip")
	executable := "sun-panel" + o.exeSuffix()
	seen := make(map[string]bool)
	for _, entry := range bundle.File {
		name := strings.TrimSuffix(entry.Name, "/")
		prefix, relative, _ := strings.Cut(name, "/")
		if prefix != root || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
			return fmt.Errorf("unexpected archive path %q", entry.Name)
		}
		if entry.Mode().IsDir() {
			continue
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("unexpected archive entry type %q", entry.Name)
		}
		if relative != executable && relative != "desktop-protocol" && !strings.HasPrefix(relative, "web/") {
			continue
		}
		if strings.Contains("/"+relative+"/", "/.DS_Store/") || strings.Contains("/"+relative+"/", "/__MACOSX/") {
			continue
		}
		local, err := filepath.Localize(relative)
		if err != nil {
			return fmt.Errorf("unexpected archive path %q: %w", entry.Name, err)
		}
		key := strings.ToLower(relative)
		if seen[key] {
			return fmt.Errorf("duplicate archive path %q", entry.Name)
		}
		seen[key] = true
		mode := fs.FileMode(0644)
		if relative == executable {
			mode = 0755
		}
		reader, err := entry.Open()
		if err != nil {
			return err
		}
		err = errors.Join(writeFile(reader, filepath.Join(destination, local), mode), reader.Close())
		if err != nil {
			return err
		}
	}
	marker, err := os.ReadFile(filepath.Join(destination, "desktop-protocol"))
	if err != nil || strings.TrimSpace(string(marker)) != "1" {
		return fmt.Errorf("%s does not declare desktop protocol 1", archive)
	}
	if entry, err := os.Stat(filepath.Join(destination, "web", "index.html")); err != nil || !entry.Mode().IsRegular() {
		return fmt.Errorf("%s is missing web/index.html", archive)
	}
	return verifyBinary(filepath.Join(destination, executable), o.targetOS, o.arch)
}
