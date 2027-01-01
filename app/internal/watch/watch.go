// Package watch finds and reads the files of a session's folder that the
// side panel's File tab shows: a live view of one file (a TODO the agent
// keeps, a log, a picture or song it made). Only files inside the folder are listed or
// read, and nothing goes to the model.
package watch

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Entry is a file in the folder, by its path relative to it (slashes).
type Entry struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"` // Unix milliseconds
}

// File is a file as read: its text, or why there is none.
type File struct {
	Path     string `json:"path"`
	Text     string `json:"text"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Missing  bool   `json:"missing,omitempty"` // not there (deleted, or not yet written)
	Media    bool   `json:"media,omitempty"`   // a picture, sound or video: played from a link, however big
	Binary   bool   `json:"binary,omitempty"`  // neither text nor media
	TooBig   bool   `json:"tooBig,omitempty"`  // over the cap
}

// MaxSize is the most text the panel shows.
const MaxSize = 1 << 20

// maxWalk stops a listing of a huge folder.
const maxWalk = 50000

// skipDirs are folders whose files nobody looks for: version control,
// dependencies, caches.
var skipDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true, "node_modules": true, "bower_components": true, "vendor": true,
	".next": true, ".svelte-kit": true, ".venv": true, "venv": true, "__pycache__": true, ".mypy_cache": true,
	".pytest_cache": true, ".cache": true, "coverage": true, ".idea": true, ".vs": true, ".gradle": true,
}

// buildDirs hold build output: mostly in the way, so only a search looks
// in them.
var buildDirs = map[string]bool{"dist": true, "build": true, "out": true, "bin": true, "obj": true, "target": true}

// mediaExt are the pictures, sound and video the panel shows (kept in step
// with mediaKind in the frontend's lib/files.ts).
var mediaExt = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".avif": true, ".bmp": true, ".ico": true,
	".mp3": true, ".wav": true, ".m4a": true, ".aac": true, ".ogg": true, ".oga": true, ".opus": true, ".flac": true,
	".mp4": true, ".m4v": true, ".webm": true, ".mov": true,
}

func isMedia(name string) bool { return mediaExt[strings.ToLower(filepath.Ext(name))] }

// List finds the folder's files whose path contains query (any case; all of
// them when it's empty), most recently changed first, at most limit. Files
// of every kind are listed: one the panel can't show can still be
// downloaded. A search also looks in build output, after everything else,
// for what was built (an installer, an app for a phone).
func List(root, query string, limit int) ([]Entry, error) {
	q := strings.ToLower(strings.TrimSpace(filepath.ToSlash(query)))
	w := walk{root: root, query: q, left: maxWalk}
	out, err := w.files(root)
	if q != "" {
		w.left = maxWalk // its own allowance
		built := []Entry{}
		for i := 0; i < len(w.built); i++ { // grows as build folders are found within them
			more, _ := w.files(w.built[i]) // an unreadable one is skipped
			built = append(built, more...)
		}
		newestFirst(built)
		out = append(out, built...)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, err
}

// walk is one listing of a folder.
type walk struct {
	root, query string
	left        int      // files and folders still to look at
	built       []string // build output folders passed by
}

// files lists the files under dir that match, newest first.
func (w *walk) files(dir string) ([]Entry, error) {
	out := []Entry{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			return nil // an unreadable folder is skipped
		}
		if w.left--; w.left < 0 {
			return fs.SkipAll
		}
		if d.IsDir() {
			switch {
			case p == dir:
				return nil
			case skipDirs[d.Name()]:
				return fs.SkipDir
			case buildDirs[d.Name()]:
				w.built = append(w.built, p)
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(w.root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if w.query != "" && !strings.Contains(strings.ToLower(rel), w.query) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		out = append(out, Entry{Path: rel, Size: info.Size(), Modified: info.ModTime().UnixMilli()})
		return nil
	})
	newestFirst(out)
	return out, err
}

func newestFirst(es []Entry) {
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].Modified != es[j].Modified {
			return es[i].Modified > es[j].Modified
		}
		return es[i].Path < es[j].Path
	})
}

// ErrOutside is a path that leads out of the folder.
var ErrOutside = errors.New("only files in the session's folder can be watched")

// resolve turns a path relative to root into a file inside it, refusing
// anything that leads out of it (.., an absolute path, or a link).
func resolve(root, rel string) (string, error) {
	rel = filepath.FromSlash(rel)
	if rel == "" || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", ErrOutside
	}
	p := filepath.Join(root, rel)
	if r, err := filepath.Rel(root, p); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", ErrOutside
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	realP, err := filepath.EvalSymlinks(p)
	if err != nil {
		return p, nil // not there (yet): Read says so
	}
	if r, err := filepath.Rel(realRoot, realP); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", ErrOutside
	}
	return realP, nil
}

// Read reads a file in the folder, unless it's unchanged since modified
// (then ok is false and File is empty): the panel asks every second or so.
func Read(root, rel string, since int64) (f File, ok bool, err error) {
	p, err := resolve(root, rel)
	if err != nil {
		return File{}, false, err
	}
	f = File{Path: filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))}
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		f.Missing = true
		return f, since != -1, nil
	}
	f.Size, f.Modified = st.Size(), st.ModTime().UnixMilli()
	if since == f.Modified {
		return File{}, false, nil
	}
	if isMedia(rel) {
		f.Media = true
		return f, true, nil
	}
	if f.Size > MaxSize {
		f.TooBig = true
		return f, true, nil
	}
	h, err := os.Open(p)
	if err != nil {
		return File{}, false, err
	}
	defer h.Close()
	b, err := io.ReadAll(io.LimitReader(h, MaxSize))
	if err != nil {
		return File{}, false, err
	}
	head := b
	if len(head) > 8000 {
		head = head[:8000]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		f.Binary = true
		return f, true, nil
	}
	f.Text = string(b)
	return f, true, nil
}
