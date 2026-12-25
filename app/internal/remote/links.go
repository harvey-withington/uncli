package remote

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/harvey-withington/uncli/app/internal/app"
)

// Signed links let a device's browser open an artifact or an upload
// directly (a new tab, a download), where it can't send the Authorization
// header. Each link names one file, expires after linkLife, and its
// signature covers its route, so it opens that file and nothing else
// (decision 0022). A link names the device it was made for, and stops
// working when that device is revoked. The key is made when UNCLI starts;
// a restart ends every link.

const linkLife = 15 * time.Minute

type links struct {
	key []byte
	now func() time.Time

	mu      sync.Mutex
	revoked map[string]bool // devices revoked since UNCLI started: their links stop
}

func newLinks() *links {
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	return &links{key: k, now: time.Now, revoked: map[string]bool{}}
}

// sign signs the parts, each prefixed with its length, so no two lists of
// parts sign alike.
func (l *links) sign(parts ...string) string {
	m := hmac.New(sha256.New, l.key)
	for _, p := range parts {
		m.Write([]byte(strconv.Itoa(len(p)) + ":" + p))
	}
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// revoke ends the links made for a device.
func (l *links) revoke(device string) {
	l.mu.Lock()
	l.revoked[device] = true
	l.mu.Unlock()
}

func (l *links) isRevoked(device string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.revoked[device]
}

func (l *links) expiry() string { return strconv.FormatInt(l.now().Add(linkLife).Unix(), 10) }

// artifact is the link to an artifact: a version by hash or a file in the
// session's artifacts folder by path.
func (l *links) artifact(device, sessionID string, ref app.ArtifactRef) string {
	e := l.expiry()
	q := url.Values{"d": {device}, "s": {sessionID}, "h": {ref.Hash}, "p": {ref.Path}, "e": {e}}
	q.Set("sig", l.sign("artifact", device, sessionID, ref.Hash, ref.Path, e))
	return "/l/artifact?" + q.Encode()
}

// file is the link to a file of a session's (app.SharedFile).
func (l *links) file(device, sessionID, path string) string {
	e := l.expiry()
	q := url.Values{"d": {device}, "s": {sessionID}, "p": {path}, "e": {e}}
	q.Set("sig", l.sign("file", device, sessionID, path, e))
	return "/l/file?" + q.Encode()
}

func (l *links) upload(device, id string) string {
	e := l.expiry()
	q := url.Values{"d": {device}, "id": {id}, "e": {e}}
	q.Set("sig", l.sign("upload", device, id, e))
	return "/l/upload?" + q.Encode()
}

// valid checks a link's expiry, its device (parts[1]) and its signature
// over parts (which end with the expiry).
func (l *links) valid(sig string, parts ...string) bool {
	e, err := strconv.ParseInt(parts[len(parts)-1], 10, 64)
	if err != nil || l.now().Unix() > e {
		return false
	}
	return !l.isRevoked(parts[1]) && hmac.Equal([]byte(sig), []byte(l.sign(parts...)))
}

// serveArtifact serves GET /l/artifact.
func (s *Server) serveArtifact(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sess, hash, rel, e := q.Get("s"), q.Get("h"), q.Get("p"), q.Get("e")
	if !s.links.valid(q.Get("sig"), "artifact", q.Get("d"), sess, hash, rel, e) {
		http.Error(w, "This link has expired. Open it again from UNCLI.", http.StatusForbidden)
		return
	}
	content, err := s.svc.ReadArtifact(sess, app.ArtifactRef{Hash: hash, Path: rel})
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	data, err := base64.StdEncoding.DecodeString(content.Data)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	name := path.Base(strings.ReplaceAll(rel, `\`, "/"))
	if rel == "" {
		name = "artifact"
	}
	showFile(w, r, name, data)
	_, _ = w.Write(data)
}

// serveUpload serves GET /l/upload.
func (s *Server) serveUpload(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id, e := q.Get("id"), q.Get("e")
	if !s.links.valid(q.Get("sig"), "upload", q.Get("d"), id, e) {
		http.Error(w, "This link has expired. Open it again from UNCLI.", http.StatusForbidden)
		return
	}
	p, err := s.svc.UploadPath(id)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	serveDisk(w, r, p, filepath.Base(p))
}

// FileLink is a link to a file of a session's for this device's browser,
// refused here rather than in the new tab when it can't have it.
func (c *client) FileLink(sessionID, path string) (string, error) {
	if _, err := c.svc.SharedFile(sessionID, path); err != nil {
		return "", err
	}
	return c.server.links.file(c.device.ID, sessionID, path), nil
}

// serveSessionFile serves GET /l/file. What the session shares is asked
// again: a link in its folder may lead somewhere else by now.
func (s *Server) serveSessionFile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sess, p, e := q.Get("s"), q.Get("p"), q.Get("e")
	if !s.links.valid(q.Get("sig"), "file", q.Get("d"), sess, p, e) {
		http.Error(w, "This link has expired. Open it again from UNCLI.", http.StatusForbidden)
		return
	}
	real, err := s.svc.SharedFile(sess, p)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	serveDisk(w, r, real, path.Base(strings.ReplaceAll(p, `\`, "/")))
}

// serveDisk sends a file from the disk as it's read, a part at a time when
// asked (a video being watched).
func serveDisk(w http.ResponseWriter, r *http.Request, p, name string) {
	f, err := os.Open(p)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	showFile(w, r, name, head[:n])
	http.ServeContent(w, r, name, st.ModTime(), f)
}

// showFile sets a file's headers for the browser to show it, or, asked with
// dl=1, to save it. It runs sandboxed, in an origin of its own, so an HTML
// file's scripts can't reach UNCLI's page or the device's token. A PDF isn't:
// browsers won't show one that is, and it has no origin to reach from.
func showFile(w http.ResponseWriter, r *http.Request, name string, head []byte) {
	h := w.Header()
	ct := contentType(name, head)
	h.Set("Content-Type", ct)
	h.Set("X-Content-Type-Options", "nosniff")
	if ct != "application/pdf" {
		h.Set("Content-Security-Policy", "sandbox")
	}
	how := "inline"
	if r.URL.Query().Get("dl") == "1" {
		how = "attachment"
	}
	h.Set("Content-Disposition", mime.FormatMediaType(how, map[string]string{"filename": name}))
	h.Set("Cache-Control", "private, no-store")
}

// shownTypes are the files a browser shows better than as text or by
// guessing. The system's own list isn't used: on Windows any program
// changes it (.ts is a video there).
var shownTypes = map[string]string{
	".html": "text/html; charset=utf-8", ".htm": "text/html; charset=utf-8", ".svg": "image/svg+xml", ".pdf": "application/pdf",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif",
	".bmp": "image/bmp", ".ico": "image/x-icon", ".mp3": "audio/mpeg", ".wav": "audio/wav", ".m4a": "audio/mp4", ".ogg": "audio/ogg",
	".opus": "audio/ogg", ".flac": "audio/flac", ".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime",
}

func contentType(name string, head []byte) string {
	if ct := shownTypes[strings.ToLower(filepath.Ext(name))]; ct != "" {
		return ct
	}
	if ct := http.DetectContentType(head); !strings.HasPrefix(ct, "text/") {
		return ct
	}
	return "text/plain; charset=utf-8" // code, Markdown, a log: read, never run
}
