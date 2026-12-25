package remote

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/app"
)

// The desktop's own window plays a session's pictures, sound and video from
// the same signed links (links.go) as a paired device. It's not on the
// network: Wails asks for them in the app itself, so they work with Remote
// access off. They're signed so that a page shown in the window (an
// artifact, a tool's view) can't make one.

// windowDevice names the window in its links; paired devices' ids are random.
const windowDevice = "window"

// windowPart is the most of a file the window gets at once: Wails holds each
// answer in memory whole, and a player asks for the rest as it plays.
const windowPart = 4 << 20

// WindowFileLink is a link to a file of a session's, for the window.
func (s *Server) WindowFileLink(sessionID, path string) (string, error) {
	if _, err := s.svc.SharedFile(sessionID, path); err != nil {
		return "", err
	}
	return s.links.file(windowDevice, sessionID, path), nil
}

// WindowArtifactLink is a link to an artifact, for the window.
func (s *Server) WindowArtifactLink(sessionID string, ref app.ArtifactRef) string {
	return s.links.artifact(windowDevice, sessionID, ref)
}

// WindowFiles answers the window's links, and leaves the rest to next (the
// window's own page).
func (s *Server) WindowFiles(next http.Handler) http.Handler {
	files := http.NewServeMux()
	files.HandleFunc("GET /l/artifact", s.serveArtifact)
	files.HandleFunc("GET /l/file", s.serveSessionFile)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/l/") {
			next.ServeHTTP(w, r)
			return
		}
		r = r.Clone(r.Context())
		// A "not modified" answer hangs WebView2.
		r.Header.Del("If-Modified-Since")
		r.Header.Del("If-None-Match")
		if h := r.Header.Get("Range"); h != "" {
			r.Header.Set("Range", capRange(h, windowPart))
		}
		files.ServeHTTP(w, r)
	})
}

// capRange shortens a request for one part of a file to at most size bytes.
// Anything else (several parts, the end of the file) is left as it is.
func capRange(h string, size int64) string {
	from, to, ok := strings.Cut(strings.TrimPrefix(h, "bytes="), "-")
	start, err := strconv.ParseInt(strings.TrimSpace(from), 10, 64)
	if !ok || err != nil || start < 0 {
		return h
	}
	last := start + size - 1
	if to = strings.TrimSpace(to); to != "" {
		end, err := strconv.ParseInt(to, 10, 64)
		if err != nil || end <= last {
			return h
		}
	}
	return "bytes=" + strconv.FormatInt(start, 10) + "-" + strconv.FormatInt(last, 10)
}
