package remote

import (
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// The phone app (decision 0021) is built into the binary (frontend/dist/m)
// and served at /m/. Its page gets a content security policy: its own
// scripts only (and WebAssembly, for the code highlighter), no plugins,
// connections only to this server, so markup that slipped into an answer
// couldn't send the device's token anywhere. The page and its service
// worker are always checked for a newer copy; built assets, whose names
// change with their content, are kept.

const pwaCSP = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; frame-src 'self' blob: data:; " +
	"worker-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// chosen is the icon's colour in Settings, "" for the PC's own.
func servePWA(files fs.FS, chosen func() string) http.Handler {
	fileServer := http.StripPrefix("/m/", http.FileServerFS(files))
	var icons iconCache
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		name := strings.TrimPrefix(r.URL.Path, "/m/")
		// No folder listings: a folder other than the app's own is not found.
		if name != "" && strings.HasSuffix(name, "/") {
			http.NotFound(w, r)
			return
		}
		switch {
		case name == "" || name == "index.html":
			h.Set("Cache-Control", "no-cache")
			h.Set("Content-Security-Policy", pwaCSP)
		case name == "sw.js":
			h.Set("Cache-Control", "no-cache")
			h.Set("Content-Type", "text/javascript; charset=utf-8")
		case path.Ext(name) == ".webmanifest":
			h.Set("Cache-Control", "no-cache")
			h.Set("Content-Type", "application/manifest+json")
			if data, err := fs.ReadFile(files, name); err == nil {
				if named, err := namedManifest(data, machineName(r.Host), chosen()); err == nil {
					_, _ = w.Write(named)
					return
				}
			}
		case strings.HasPrefix(name, "icon-") && path.Ext(name) == ".png":
			h.Set("Cache-Control", "no-cache")
			if machine := machineName(r.Host); machine != "" {
				if data, err := icons.get(files, name, machine, colourFor(machine, chosen())); err == nil {
					h.Set("Content-Type", "image/png")
					_, _ = w.Write(data)
					return
				}
			}
		case strings.HasPrefix(name, "assets/"):
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		fileServer.ServeHTTP(w, r)
	})
}

// The app installed from each PC is named for it, so a phone paired with
// two tells them apart on its home screen, and it reads as UNCLI's beside
// other apps installed from the same PC (BRUV's, say): "UNCLI - deviant",
// labelled "UNCLI deviant" under the icon, as BRUV labels its own. Its icon
// says which too (icons.go).

// machineName is the PC's name from the host a request was sent to: the
// first label of a DNS name (deviant.tail1234.ts.net → deviant), or empty
// for an IP address or localhost.
func machineName(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "" || net.ParseIP(host) != nil || strings.EqualFold(host, "localhost") {
		return ""
	}
	label, _, _ := strings.Cut(host, ".")
	return label
}

// namedManifest is the app's manifest named for machine, with its icons in
// the colour chosen or its own; unchanged when there's no name.
func namedManifest(data []byte, machine, chosen string) ([]byte, error) {
	if machine == "" {
		return data, nil
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	base, _ := m["name"].(string)
	if base == "" {
		base = "UNCLI"
	}
	m["name"] = base + " - " + machine
	m["short_name"] = base + " " + machine
	// Addresses of their own, so a phone with the app installed sees when
	// they've changed.
	icons, _ := m["icons"].([]any)
	for _, i := range icons {
		if icon, ok := i.(map[string]any); ok {
			if src, ok := icon["src"].(string); ok {
				icon["src"] = src + "?pc=" + url.QueryEscape(machine+"-"+colourFor(machine, chosen))
			}
		}
	}
	return json.Marshal(m)
}
