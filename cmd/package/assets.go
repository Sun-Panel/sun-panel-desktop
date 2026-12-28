package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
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
	if _, err := io.CopyBuffer(digest, file, make([]byte, 1024*1024)); err != nil {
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
	return writeFileWithMkdir(source, destination, mode, os.MkdirAll)
}

func writeFileWithMkdir(source io.Reader, destination string, mode fs.FileMode, mkdir func(string, fs.FileMode) error) error {
	if err := mkdir(filepath.Dir(destination), 0755); err != nil {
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

func serverArchive(base, targetOS string) (string, error) {
	preferred, fallback := ".tar.gz", ".zip"
	if targetOS == "windows" {
		preferred, fallback = fallback, preferred
	}
	for _, ext := range []string{preferred, fallback} {
		if _, err := os.Stat(base + ext); err == nil {
			return base + ext, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return "", fmt.Errorf("missing backend archive %s (.zip or .tar.gz)", base)
}

type archiveEntry func(string, fs.FileMode, io.Reader) error

func readTarGz(src io.Reader, visit archiveEntry) error {
	gz, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			// Read through the gzip trailer to verify its checksum.
			_, err = io.Copy(io.Discard, gz)
			return err
		}
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir, tar.TypeReg, tar.TypeRegA:
			if err := visit(h.Name, h.FileInfo().Mode(), tr); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unexpected archive entry type %q", h.Name)
		}
	}
}

// Validate paths and entry types before ignoring macOS metadata, even for
// directory entries that are never written to disk.
func validateArchiveEntry(name string, mode fs.FileMode) (string, error) {
	name = strings.TrimSuffix(name, "/")
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:") {
		return "", fmt.Errorf("unexpected archive path %q", name)
	}
	if mode.Type() != 0 && mode.Type() != fs.ModeDir {
		return "", fmt.Errorf("unexpected archive entry type %q", name)
	}
	return name, nil
}

func isMacArchiveMetadata(name, root string) bool {
	prefix, relative, _ := strings.Cut(name, "/")
	// BSD tar can emit AppleDouble for the package directory itself before
	// the directory, and Finder ZIP archives may include __MACOSX.
	if name == "._"+root || name == "._"+root+".tar.gz" || name == ".DS_Store" || prefix == "__MACOSX" {
		return true
	}
	if prefix != root {
		return false
	}
	for _, component := range strings.Split(relative, "/") {
		if component == ".DS_Store" || component == "__MACOSX" || strings.HasPrefix(component, "._") {
			return true
		}
	}
	return false
}

func readServerArchive(archive, root string, visit archiveEntry) error {
	if strings.HasSuffix(archive, ".tar.gz") {
		file, err := os.Open(archive)
		if err != nil {
			return err
		}
		defer file.Close()
		return readTarGz(file, visit)
	}
	bundle, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer bundle.Close()
	files := make([]*zip.File, 0, len(bundle.File))
	for _, entry := range bundle.File {
		name, err := validateArchiveEntry(entry.Name, entry.Mode())
		if err != nil {
			return err
		}
		if !isMacArchiveMetadata(name, root) {
			files = append(files, entry)
		}
	}
	for _, entry := range files {
		if entry.Mode().IsDir() {
			if err := visit(entry.Name, entry.Mode(), nil); err != nil {
				return err
			}
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			return err
		}
		if len(files) == 1 && entry.Name == root+".tar.gz" && entry.Mode().IsRegular() {
			return errors.Join(readTarGz(reader, visit), reader.Close())
		}
		if err := errors.Join(visit(entry.Name, entry.Mode(), reader), reader.Close()); err != nil {
			return err
		}
	}
	return nil
}

func (o options) extractServer(archive, destination string) error {
	root := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(archive), ".zip"), ".tar.gz")
	executable := "sun-panel" + o.exeSuffix()
	seen := make(map[string]bool)
	createdDirs := make(map[string]bool)
	mkdir := func(dir string, perm fs.FileMode) error {
		if createdDirs[dir] {
			return nil
		}
		if err := os.MkdirAll(dir, perm); err != nil {
			return err
		}
		createdDirs[dir] = true
		return nil
	}
	err := readServerArchive(archive, root, func(name string, fileMode fs.FileMode, reader io.Reader) error {
		name, err := validateArchiveEntry(name, fileMode)
		if err != nil {
			return err
		}
		if isMacArchiveMetadata(name, root) {
			return nil
		}
		prefix, relative, _ := strings.Cut(name, "/")
		if prefix != root {
			return fmt.Errorf("unexpected archive path %q", name)
		}
		if fileMode.IsDir() || (relative != executable && !strings.HasPrefix(relative, "web/")) {
			return nil
		}
		local, err := filepath.Localize(relative)
		if err != nil {
			return fmt.Errorf("unexpected archive path %q: %w", name, err)
		}
		key := strings.ToLower(relative)
		if seen[key] {
			return fmt.Errorf("duplicate archive path %q", name)
		}
		seen[key] = true
		mode := fs.FileMode(0644)
		if relative == executable {
			mode = 0755
		}
		return writeFileWithMkdir(reader, filepath.Join(destination, local), mode, mkdir)
	})
	if err != nil {
		return err
	}
	if entry, err := os.Stat(filepath.Join(destination, "web", "index.html")); err != nil || !entry.Mode().IsRegular() {
		return fmt.Errorf("%s is missing web/index.html", archive)
	}
	return verifyBinary(filepath.Join(destination, executable), o.targetOS, o.arch)
}
