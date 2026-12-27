package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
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
