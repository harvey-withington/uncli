package manifest

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func tarGzOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(body))
	}
	_ = tw.WriteHeader(&tar.Header{Name: "link", Linkname: "/etc/passwd", Typeflag: tar.TypeSymlink})
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func TestArchiveInstalls(t *testing.T) {
	files := map[string]string{"goose-package/goose.exe": "the cli", "goose-package/lib/helper.dll": "a helper"}
	served := map[string][]byte{"/a.zip": zipOf(t, files), "/a.tar.gz": tarGzOf(t, files), "/bad.zip": zipOf(t, map[string]string{"../../escape.exe": "x"})}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b, ok := served[r.URL.Path]; ok {
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	sum := func(p string) string { s := sha256.Sum256(served[p]); return hex.EncodeToString(s[:]) }
	build := func(p, program string) map[string]Build {
		return map[string]Build{"windows/amd64": {URL: srv.URL + p, SHA256: sum(p), Path: program}}
	}
	m := &Manifest{Name: "Goose", Install: Install{Pinned: "1.0.0", Binary: "goose", Builds: map[string]map[string]Build{
		"1.0.0": build("/a.zip", "goose-package/goose.exe"),
		"1.1.0": build("/a.tar.gz", "goose-package/goose.exe"),
		"1.2.0": build("/a.zip", "goose-package/missing.exe"),
		"1.3.0": build("/bad.zip", "escape.exe"),
	}}}
	dir := t.TempDir()
	i := NewInstaller(m, dir)
	i.GOOS, i.GOARCH, i.Client = "windows", "amd64", srv.Client()

	for _, v := range []string{"1.0.0", "1.1.0"} {
		p, err := i.Ensure(context.Background(), v, nil)
		if err != nil {
			t.Fatalf("%s: %v", v, err)
		}
		if want := filepath.Join(dir, v, "goose-package", "goose.exe"); p != want {
			t.Errorf("%s: program at %s, want %s", v, p, want)
		}
		// Unpacked whole, and found again without the network.
		if b, _ := os.ReadFile(filepath.Join(dir, v, "goose-package", "lib", "helper.dll")); string(b) != "a helper" {
			t.Errorf("%s: helper = %q", v, b)
		}
		if got, ok := i.Path(v); !ok || got != p {
			t.Errorf("%s: Path = %s, %v", v, got, ok)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, "1.1.0", "link")); !os.IsNotExist(err) {
		t.Error("a link in the archive was made")
	}
	if _, err := i.Ensure(context.Background(), "1.2.0", nil); err == nil || !strings.Contains(err.Error(), "has no goose-package/missing.exe") {
		t.Errorf("a missing program: %v", err)
	}
	if _, err := i.Ensure(context.Background(), "1.3.0", nil); err == nil || !strings.Contains(err.Error(), "leaves its folder") {
		t.Errorf("an entry outside: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "escape.exe")); err == nil {
		t.Error("an entry was written outside")
	}
	if _, ok := i.Path("1.2.0"); ok {
		t.Error("a failed unpacking counts as installed")
	}
}

func TestArchiveChecks(t *testing.T) {
	src := agyText(t)
	url := "url: https://storage"
	cases := map[string]string{
		"an archive without its program": "path, the program in the archive, is needed",
		"a path that leaves the archive": "path, the program in the archive, is needed",
		"a path for a bare program":      "path is only for an archive",
		"an archive kind UNCLI can't":    "archive is zip or tar.gz",
	}
	edits := map[string]func(string) string{
		"an archive without its program": func(s string) string { return strings.Replace(s, url, "archive: zip\n        "+url, 1) },
		"a path that leaves the archive": func(s string) string {
			return strings.Replace(s, url, "archive: zip\n        path: ../agy.exe\n        "+url, 1)
		},
		"a path for a bare program": func(s string) string { return strings.Replace(s, url, "path: agy.exe\n        "+url, 1) },
		"an archive kind UNCLI can't": func(s string) string {
			return strings.Replace(s, url, "archive: rar\n        path: a.exe\n        "+url, 1)
		},
	}
	for name, want := range cases {
		if _, err := Parse([]byte(edits[name](src))); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	ok := strings.Replace(src, url, "archive: zip\n        path: bin/agy.exe\n        "+url, 1)
	if _, err := Parse([]byte(ok)); err != nil {
		t.Errorf("an archive with its program: %v", err)
	}
}
