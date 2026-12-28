package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestServerArchives(t *testing.T) {
	o := options{targetOS: runtime.GOOS, arch: runtime.GOARCH}
	base := filepath.Join(t.TempDir(), "server")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exe, err := os.Executable()
	check(err)
	binary, err := os.ReadFile(exe)
	check(err)
	entries := map[string][]byte{"server/sun-panel" + o.exeSuffix(): binary, "server/web/index.html": []byte("ok")}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, data := range entries {
		check(tw.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(data))}))
		_, err = tw.Write(data)
		check(err)
	}
	check(tw.Close())
	check(gz.Close())
	check(os.WriteFile(base+".tar.gz", buf.Bytes(), 0600))
	check(o.extractServer(base+".tar.gz", t.TempDir()))
	selected, err := serverArchive(base, "windows")
	check(err)
	if selected != base+".tar.gz" {
		t.Fatal(selected)
	}
	writeZip := func(files map[string][]byte) {
		file, err := os.Create(base + ".zip")
		check(err)
		zw := zip.NewWriter(file)
		for name, data := range files {
			w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
			check(err)
			_, err = w.Write(data)
			check(err)
		}
		check(zw.Close())
		check(file.Close())
	}
	writeZip(entries)
	check(o.extractServer(base+".zip", t.TempDir()))
	for target, ext := range map[string]string{"linux": ".tar.gz", "darwin": ".tar.gz", "windows": ".zip"} {
		selected, err = serverArchive(base, target)
		check(err)
		if selected != base+ext {
			t.Fatal(selected)
		}
	}
	check(os.Remove(base + ".tar.gz"))
	writeZip(map[string][]byte{"server.tar.gz": buf.Bytes()})
	selected, err = serverArchive(base, "linux")
	check(err)
	check(o.extractServer(selected, t.TempDir()))
	writeZip(map[string][]byte{"wrong.tar.gz": buf.Bytes()})
	if o.extractServer(base+".zip", t.TempDir()) == nil {
		t.Fatal("accepted mismatched nested archive")
	}
}

func TestMacArchiveMetadata(t *testing.T) {
	o := options{targetOS: runtime.GOOS, arch: runtime.GOARCH}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	type archiveFile struct {
		name string
		data []byte
		mode os.FileMode
	}
	// Real BSD tar emits the root-level ._server before the server directory.
	entries := []archiveFile{
		{"._server", []byte{0, 5, 22, 7}, 0644},
		{"server/", nil, os.ModeDir | 0755},
		{"server/sun-panel" + o.exeSuffix(), binary, 0755},
		{"server/web/index.html", []byte("ok"), 0644},
		{"server/web/.DS_Store", []byte("metadata"), 0644},
		{"server/web/._index.html", []byte("metadata"), 0644},
		{"server/web/__MACOSX/._icon", []byte("metadata"), 0644},
		{"server/web/.keep", []byte("keep"), 0644},
		{"server/web/assets/normal.txt", []byte("normal"), 0644},
		{"__MACOSX/._server", []byte("metadata"), 0644},
	}
	writeArchive := func(t *testing.T, ext string, files []archiveFile) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "server"+ext)
		check := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		file, err := os.Create(path)
		check(err)
		if ext == ".tar.gz" {
			gz := gzip.NewWriter(file)
			tw := tar.NewWriter(gz)
			for _, entry := range files {
				header := &tar.Header{Name: entry.name, Mode: int64(entry.mode.Perm()), Typeflag: tar.TypeReg, Size: int64(len(entry.data))}
				switch entry.mode.Type() {
				case os.ModeDir:
					header.Typeflag = tar.TypeDir
				case os.ModeSymlink:
					header.Typeflag = tar.TypeSymlink
					header.Linkname = "../outside"
				}
				check(tw.WriteHeader(header))
				_, err = tw.Write(entry.data)
				check(err)
			}
			check(tw.Close())
			check(gz.Close())
		} else {
			zw := zip.NewWriter(file)
			for _, entry := range files {
				header := &zip.FileHeader{Name: entry.name, Method: zip.Store}
				header.SetMode(entry.mode)
				w, err := zw.CreateHeader(header)
				check(err)
				_, err = w.Write(entry.data)
				check(err)
			}
			check(zw.Close())
		}
		check(file.Close())
		return path
	}
	for _, ext := range []string{".tar.gz", ".zip"} {
		t.Run(ext, func(t *testing.T) {
			path := writeArchive(t, ext, entries)
			dest := t.TempDir()
			if err := o.extractServer(path, dest); err != nil {
				t.Fatal(err)
			}
			want := map[string][]byte{
				"sun-panel" + o.exeSuffix(): binary,
				"web/index.html":            []byte("ok"),
				"web/.keep":                 []byte("keep"),
				"web/assets/normal.txt":     []byte("normal"),
			}
			err := filepath.WalkDir(dest, func(path string, entry os.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				relative, err := filepath.Rel(dest, path)
				if err != nil {
					return err
				}
				expected, ok := want[filepath.ToSlash(relative)]
				if !ok {
					t.Fatalf("unexpected extracted file %s", relative)
				}
				actual, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				if !bytes.Equal(actual, expected) {
					t.Fatalf("incorrect extracted file %s", relative)
				}
				delete(want, filepath.ToSlash(relative))
				return nil
			})
			if err != nil || len(want) != 0 {
				t.Fatalf("missing extracted files: %v, %v", want, err)
			}
			for _, malicious := range []archiveFile{
				{"../._server", nil, 0644},
				{"/._server", nil, 0644},
				{"server/web/../._index.html", nil, 0644},
				{"__MACOSX/../outside/", nil, os.ModeDir | 0755},
				{"server/web/._link", nil, os.ModeSymlink | 0777},
				{"._server", nil, os.ModeSymlink | 0777},
				{"wrong/._file", nil, 0644},
				{"unexpected.txt", nil, 0644},
			} {
				t.Run(strings.ReplaceAll(malicious.name, "/", "_"), func(t *testing.T) {
					bad := writeArchive(t, ext, []archiveFile{malicious})
					err := o.extractServer(bad, t.TempDir())
					if err == nil || !strings.Contains(err.Error(), "unexpected archive") {
						t.Fatalf("expected invalid archive to be rejected, got %v", err)
					}
				})
			}
		})
	}
	// Cloud-format ZIPs wrap a tar.gz; metadata must not prevent detection.
	nested := writeArchive(t, ".tar.gz", entries)
	data, err := os.ReadFile(nested)
	if err != nil {
		t.Fatal(err)
	}
	wrapped := writeArchive(t, ".zip", []archiveFile{
		{"._server.tar.gz", []byte("metadata"), 0644},
		{"server.tar.gz", data, 0644},
	})
	if err := o.extractServer(wrapped, t.TempDir()); err != nil {
		t.Fatal(err)
	}
}
