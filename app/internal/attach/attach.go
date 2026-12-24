// Package attach turns files the user drops or pastes into turn
// attachments: images, PDFs, text, audio and video, read from disk and checked
// against size limits. Anything else (folders, other binaries, files too
// big) is reported with a reason, so the UI can fall back to the path.
package attach

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// Kinds of attachment, and what can't be attached.
const (
	Image       = "image"
	PDF         = "pdf"
	Text        = "text"
	Audio       = "audio"
	Video       = "video"
	Folder      = "folder"
	Unsupported = "unsupported"
)

// Limits per file: the API's image limit, its PDF limit, enough text for a
// long document without filling the context, and the same for audio and
// video as a PDF (a 29 MB mp3 was read whole by the Antigravity CLI).
const (
	MaxImage = 5 << 20
	MaxPDF   = 32 << 20
	MaxText  = 512 << 10
	MaxMedia = 32 << 20
)

var imageTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
}

// mediaTypes are the recordings UNCLI attaches, each tried with the
// Antigravity CLI. Raw .aac isn't here: it refuses that.
var mediaTypes = map[string]string{
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".m4a": "audio/mp4", ".ogg": "audio/ogg", ".opus": "audio/ogg", ".flac": "audio/flac",
	".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm",
}

// ImageTypes, DocumentTypes and MediaTypes are the media types UNCLI
// attaches, for an adapter to say which its CLI takes
// (core.Capabilities.Attachments).
func ImageTypes() []string    { return typesIn(imageTypes) }
func DocumentTypes() []string { return []string{"application/pdf", "text/plain"} }
func MediaTypes() []string    { return typesIn(mediaTypes) }

// Types are all of them.
func Types() []string { return slices.Concat(ImageTypes(), DocumentTypes(), MediaTypes()) }

func typesIn(byExt map[string]string) []string {
	return slices.Compact(slices.Sorted(maps.Values(byExt)))
}

// Info describes a dropped or pasted path: what it would attach as, or why
// it can't be.
type Info struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Kind      string `json:"kind"` // image | pdf | text | audio | video | folder | unsupported
	MediaType string `json:"mediaType,omitempty"`
	Reason    string `json:"reason,omitempty"` // why it can't be attached
	// Upload is the copy taken as the file was attached (the app's uploads),
	// sent in its place: the file itself may be gone by Send (a screenshot
	// tool's temporary file, replaced by the next screenshot).
	Upload string `json:"upload,omitempty"`
}

// Attachable reports whether the path can be sent as an attachment.
func (i Info) Attachable() bool {
	switch i.Kind {
	case Image, PDF, Text, Audio, Video:
		return true
	}
	return false
}

// Describe looks at a path without reading more than its first bytes.
func Describe(path string) Info {
	info := Info{Path: path, Name: filepath.Base(path)}
	st, err := os.Stat(path)
	if err != nil {
		info.Kind, info.Reason = Unsupported, unreadable(err)
		return info
	}
	if st.IsDir() {
		info.Kind, info.Reason = Folder, "folders can't be attached"
		return info
	}
	info.Size = st.Size()
	ext := strings.ToLower(filepath.Ext(path))
	switch {
	case imageTypes[ext] != "":
		info.Kind, info.MediaType = Image, imageTypes[ext]
	case ext == ".pdf":
		info.Kind, info.MediaType = PDF, "application/pdf"
	case mediaTypes[ext] != "":
		info.Kind, info.MediaType = Audio, mediaTypes[ext]
		if strings.HasPrefix(info.MediaType, "video/") {
			info.Kind = Video
		}
	default:
		head, err := readHead(path, 8<<10)
		if err != nil {
			info.Kind, info.Reason = Unsupported, unreadable(err)
			return info
		}
		if !isText(head) {
			info.Kind, info.Reason = Unsupported, "only images, PDFs, text, audio and video files can be attached"
			return info
		}
		info.Kind, info.MediaType = Text, "text/plain"
	}
	if limit := maxFor(info.Kind); info.Size > limit {
		info.Reason = fmt.Sprintf("it's larger than the %s limit for %s", size(limit), kindLabel(info.Kind))
		info.Kind = Unsupported
	}
	return info
}

// Load reads an attachable file.
func Load(path string) (core.Attachment, error) {
	info := Describe(path)
	if !info.Attachable() {
		return core.Attachment{}, fmt.Errorf("can't attach %s: %s", info.Name, info.Reason)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return core.Attachment{}, fmt.Errorf("can't attach %s: %w", info.Name, err)
	}
	if info.Kind == Text && !utf8.Valid(data) {
		return core.Attachment{}, fmt.Errorf("can't attach %s: it isn't UTF-8 text", info.Name)
	}
	return core.Attachment{Name: info.Name, Path: path, MediaType: info.MediaType, Data: data}, nil
}

// FromData makes an attachment from bytes with no file behind them: a
// pasted screenshot, or a large block of pasted text (text/plain), which
// goes as a document as Claude Desktop sends one.
func FromData(name, mediaType string, data []byte) (core.Attachment, error) {
	if mediaType == "text/plain" {
		if !utf8.Valid(data) {
			return core.Attachment{}, errors.New("the pasted text isn't valid text")
		}
		if len(data) > MaxText {
			return core.Attachment{}, fmt.Errorf("the pasted text is larger than the %s limit", size(MaxText))
		}
		if name == "" {
			name = "Pasted text"
		}
		return core.Attachment{Name: name, MediaType: mediaType, Data: data}, nil
	}
	if !strings.HasPrefix(mediaType, "image/") {
		mediaType = http.DetectContentType(data)
	}
	switch mediaType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return core.Attachment{}, errors.New("only images and text can be pasted as attachments")
	}
	if len(data) > MaxImage {
		return core.Attachment{}, fmt.Errorf("the pasted image is larger than the %s limit", size(MaxImage))
	}
	if name == "" {
		name = "Pasted image"
	}
	return core.Attachment{Name: name, MediaType: mediaType, Data: data}, nil
}

// unreadable says why a file can't be read: gone, or what the OS said (in
// use by another program, access denied…), without repeating its path.
func unreadable(err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return "it isn't there any more (moved, renamed or deleted)"
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return "it can't be read: " + strings.TrimSuffix(err.Error(), ".")
}

func readHead(path string, n int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, n)
	k, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return buf[:k], nil
}

// isText: no NUL bytes, and valid UTF-8 once a rune cut off at the end of
// the sample is dropped.
func isText(b []byte) bool {
	if bytes.IndexByte(b, 0) >= 0 {
		return false
	}
	for i := 0; i < 3 && len(b) > 0 && !utf8.Valid(b); i++ {
		b = b[:len(b)-1]
	}
	return utf8.Valid(b)
}

func maxFor(kind string) int64 {
	switch kind {
	case Image:
		return MaxImage
	case PDF:
		return MaxPDF
	case Audio, Video:
		return MaxMedia
	default:
		return MaxText
	}
}

func kindLabel(kind string) string {
	switch kind {
	case Image:
		return "images"
	case PDF:
		return "PDFs"
	case Audio:
		return "audio files"
	case Video:
		return "videos"
	default:
		return "text files"
	}
}

func size(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%d MB", n>>20)
	}
	return fmt.Sprintf("%d KB", n>>10)
}
