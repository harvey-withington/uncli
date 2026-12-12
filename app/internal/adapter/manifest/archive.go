package manifest

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Archives: a plugin's CLI downloaded as a zip or tar.gz is unpacked whole
// into its version's folder in UNCLI's cache (some ship files beside the
// program), and the program's place in it is kept in programFile, written
// last: a folder without it is an unpacking that didn't finish.

const (
	programFile   = ".uncli-program" // the program's path in the version's folder
	maxUnpacked   = 4 << 30          // what an archive may unpack to, in all
	maxEntryCount = 100_000
)

// archivePath: a relative path with forward slashes that stays inside.
func archivePath(p string) bool {
	if p == "" || strings.Contains(p, `\`) || path.IsAbs(p) || strings.Contains(p, ":") {
		return false
	}
	c := path.Clean(p)
	return c == p && c != "." && !strings.HasPrefix(c, "../") && c != ".."
}

// unpack unpacks archive (kind zip or tar.gz) into dir. Entries that would
// land outside dir, links and devices are refused or skipped.
func unpack(kind, archive, dir string) error {
	switch kind {
	case "zip":
		return unzip(archive, dir)
	case "tar.gz":
		return untargz(archive, dir)
	}
	return fmt.Errorf("can't unpack a %q archive", kind)
}

type unpacker struct {
	dir     string
	written int64
	entries int
}

// target is where an entry goes, or an error for one that would leave dir.
func (u *unpacker) target(name string) (string, error) {
	name = strings.ReplaceAll(name, `\`, "/")
	name = strings.TrimPrefix(name, "./")
	if name == "" || name == "." {
		return "", nil
	}
	if !archivePath(strings.TrimSuffix(path.Clean(name), "/")) {
		return "", fmt.Errorf("archive entry %q leaves its folder", name)
	}
	u.entries++
	if u.entries > maxEntryCount {
		return "", errors.New("archive has too many entries")
	}
	return filepath.Join(u.dir, filepath.FromSlash(path.Clean(name))), nil
}

func (u *unpacker) file(dst string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode|0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, maxUnpacked-u.written+1))
	u.written += n
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && u.written > maxUnpacked {
		err = errors.New("archive unpacks to more than 4 GB")
	}
	return err
}

func unzip(archive, dir string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	defer zr.Close()
	u := &unpacker{dir: dir}
	for _, f := range zr.File {
		dst, err := u.target(f.Name)
		if err != nil {
			return err
		}
		switch {
		case dst == "":
		case f.FileInfo().IsDir():
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
		case f.Mode().IsRegular():
			r, err := f.Open()
			if err != nil {
				return err
			}
			err = u.file(dst, r, 0o755)
			r.Close()
			if err != nil {
				return err
			}
		} // links and the like are skipped
	}
	return nil
}

func untargz(archive, dir string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	u := &unpacker{dir: dir}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("archive: %w", err)
		}
		dst, err := u.target(h.Name)
		if err != nil {
			return err
		}
		switch {
		case dst == "":
		case h.Typeflag == tar.TypeDir:
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
		case h.Typeflag == tar.TypeReg:
			if err := u.file(dst, tr, 0o755); err != nil {
				return err
			}
		} // links and devices are skipped
	}
}
