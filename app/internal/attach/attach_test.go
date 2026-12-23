package attach

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDescribeKinds(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		path, kind, media string
	}{
		{write(t, dir, "shot.PNG", []byte("\x89PNG")), Image, "image/png"},
		{write(t, dir, "photo.jpeg", []byte{0xff, 0xd8}), Image, "image/jpeg"},
		{write(t, dir, "brief.pdf", []byte("%PDF-1.4")), PDF, "application/pdf"},
		{write(t, dir, "notes.md", []byte("# Notes\nCafé ✓\n")), Text, "text/plain"},
		{write(t, dir, "main.go", []byte("package main\n")), Text, "text/plain"},
		{write(t, dir, "Makefile", []byte("all:\n\tgo build\n")), Text, "text/plain"},
		{write(t, dir, "song.MP3", []byte("ID3\x04\x00")), Audio, "audio/mpeg"},
		{write(t, dir, "talk.m4a", []byte{0, 0, 0, 0x1c}), Audio, "audio/mp4"},
		{write(t, dir, "clip.webm", []byte{0x1a, 0x45, 0xdf, 0xa3, 0}), Video, "video/webm"},
		{write(t, dir, "app.ts", []byte("export {}\n")), Text, "text/plain"}, // not an MPEG stream
		{write(t, dir, "raw.aac", []byte{0xff, 0xf1, 0}), Unsupported, ""},
		{write(t, dir, "tool.exe", []byte("MZ\x90\x00\x03")), Unsupported, ""},
		{write(t, dir, "latin1.txt", []byte("caf\xe9 au lait")), Unsupported, ""},
		{dir, Folder, ""},
		{filepath.Join(dir, "gone.txt"), Unsupported, ""},
	}
	for _, c := range cases {
		got := Describe(c.path)
		if got.Kind != c.kind || got.MediaType != c.media {
			t.Errorf("%s: kind %q media %q, want %q %q (%s)", filepath.Base(c.path), got.Kind, got.MediaType, c.kind, c.media, got.Reason)
		}
		if got.Attachable() == (got.Reason != "") {
			t.Errorf("%s: attachable %v with reason %q", filepath.Base(c.path), got.Attachable(), got.Reason)
		}
	}
}

// The frontend judges a file by its name before sending it (lib/attachments
// TYPES), so its table has to be this one.
func TestFrontendKnowsTheSameTypes(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "frontend", "packages", "chat", "src", "lib", "attachments.ts"))
	if err != nil {
		t.Fatal(err)
	}
	_, table, _ := strings.Cut(string(b), "const TYPES")
	table, _, _ = strings.Cut(table, "\n}")
	got := map[string]string{}
	for _, m := range regexp.MustCompile(`'([a-z]+/[a-z0-9]+)': \[([^\]]+)\]`).FindAllStringSubmatch(table, -1) {
		for _, ext := range strings.Split(m[2], ",") {
			got["."+strings.Trim(ext, " '")] = m[1]
		}
	}
	want := map[string]string{".pdf": "application/pdf"}
	maps.Copy(want, imageTypes)
	maps.Copy(want, mediaTypes)
	if !maps.Equal(got, want) {
		t.Errorf("the frontend's types are %v, want %v", got, want)
	}
}

// A text sample may end part-way through a character; that's still text.
func TestDescribeTextCutMidRune(t *testing.T) {
	dir := t.TempDir()
	body := append(bytes.Repeat([]byte("a"), 8<<10-1), []byte("é")...) // é straddles the 8 KB sample
	if got := Describe(write(t, dir, "long.txt", body)); got.Kind != Text {
		t.Errorf("kind = %q (%s)", got.Kind, got.Reason)
	}
}

func TestDescribeLimits(t *testing.T) {
	dir := t.TempDir()
	big := write(t, dir, "huge.txt", bytes.Repeat([]byte("x"), MaxText+1))
	got := Describe(big)
	if got.Kind != Unsupported || !strings.Contains(got.Reason, "512 KB limit for text files") {
		t.Errorf("got %+v", got)
	}
	if got := Describe(write(t, dir, "ok.txt", bytes.Repeat([]byte("x"), MaxText))); got.Kind != Text {
		t.Errorf("at the limit: %+v", got)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "notes.txt", []byte("hello"))
	a, err := Load(p)
	if err != nil || a.Name != "notes.txt" || a.Path != p || a.MediaType != "text/plain" || string(a.Data) != "hello" {
		t.Errorf("load = %+v, %v", a, err)
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "folders can't be attached") {
		t.Errorf("folder: %v", err)
	}
}

// A file that went between attaching and sending says so, and one the OS
// won't open says what it said, not just "can't be read".
func TestUnreadableSaysWhy(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "notes.txt", []byte("hello"))
	if !Describe(p).Attachable() {
		t.Fatal("not attachable")
	}
	os.Remove(p)
	if _, err := Load(p); err == nil || err.Error() != "can't attach notes.txt: it isn't there any more (moved, renamed or deleted)" {
		t.Errorf("gone: %v", err)
	}
	locked := &fs.PathError{Op: "open", Path: p, Err: errors.New("The process cannot access the file because it is being used by another process.")}
	if got := unreadable(locked); got != "it can't be read: The process cannot access the file because it is being used by another process" {
		t.Errorf("locked: %q", got)
	}
}

func TestFromData(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n0000")
	a, err := FromData("", "", png)
	if err != nil || a.MediaType != "image/png" || a.Name != "Pasted image" || a.Path != "" {
		t.Errorf("png = %+v, %v", a, err)
	}
	// Pasted text goes as a document, within the text limit, if it's text.
	if a, err := FromData("", "text/plain", []byte("line one\nline two")); err != nil || a.Name != "Pasted text" || string(a.Data) != "line one\nline two" {
		t.Errorf("text = %+v, %v", a, err)
	}
	if _, err := FromData("x", "text/plain", []byte{0xff, 0xfe}); err == nil {
		t.Error("text that isn't UTF-8 must be refused")
	}
	if _, err := FromData("x", "text/plain", bytes.Repeat([]byte("a"), MaxText+1)); err == nil {
		t.Error("oversized text must be refused")
	}
	if _, err := FromData("x", "application/zip", []byte("PK\x03\x04")); err == nil {
		t.Error("only images and text can be pasted as data")
	}
	if _, err := FromData("x", "image/png", bytes.Repeat([]byte{1}, MaxImage+1)); err == nil {
		t.Error("an oversized image must be refused")
	}
}
