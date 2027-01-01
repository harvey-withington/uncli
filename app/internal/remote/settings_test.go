package remote

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/store"
)

func TestPreferencesFromDevice(t *testing.T) {
	r := newRigWith(t, Config{})
	p := r.phone("Pixel", Device{})
	sub, _ := r.srv.hub.Subscribe(p.id, "")

	// An ordinary one needs no unlock, and what an older app doesn't send stays.
	var got app.Preferences
	if err := p.call(&got, "SetPreferences", map[string]any{"autoSummary": "long", "smartBookmark": map[string]any{"on": true}}); err != nil {
		t.Fatalf("%+v", err)
	}
	if !got.MCPApps || got.AutoSummary != app.SummaryLong || !got.SmartBookmark.On || got.QuickTaskModel.Model == "" {
		t.Errorf("saved = %+v", got)
	}
	timeout := time.After(5 * time.Second)
	for told := false; !told; {
		select {
		case ev := <-sub.C:
			told = ev.Name == app.EvtPreferences && strings.Contains(string(ev.Data), `"autoSummary":"long"`)
		case <-timeout:
			t.Fatal("the devices weren't told")
		}
	}

	// What runs a program on the PC, or moves the decision model, does.
	decider := map[string]any{"decisionModel": map[string]any{"provider": "systemone", "endpoint": "http://localhost:8009", "model": "kev", "localOnly": true}}
	editor := map[string]any{"editor": "custom", "editorCommand": "subl {file}"}
	for name, params := range map[string][]any{"decision model": {decider}, "editor command": {editor}} {
		if err := p.call(nil, "SetPreferences", params...); !isLocked(err) {
			t.Errorf("%s without an unlock = %+v", name, err)
		}
	}
	if err := p.call(nil, "SetDecisionKey", "secret"); !isLocked(err) {
		t.Errorf("key without an unlock = %+v", err)
	}
	if now := r.svc.Preferences(); now.EditorCommand != "" || now.DecisionModel.Endpoint != "" {
		t.Errorf("changed while locked: %+v", now)
	}
	p.mustUnlock()
	if err := p.call(&got, "SetPreferences", decider); err != nil || !got.DecisionModel.LocalOnly {
		t.Fatalf("unlocked = %+v, %+v", got.DecisionModel, err)
	}
	if err := p.call(nil, "SetPreferences", editor); err != nil {
		t.Errorf("unlocked = %+v", err)
	}
	// A part of the decision model left out was cleared.
	decider["decisionModel"] = map[string]any{"provider": "systemone", "endpoint": "http://localhost:8009", "model": "kev"}
	got = app.Preferences{}
	if err := p.call(&got, "SetPreferences", decider); err != nil || got.DecisionModel.LocalOnly {
		t.Errorf("cleared = %+v, %+v", got.DecisionModel, err)
	}
	if err := p.call(nil, "SetPreferences", map[string]any{"notifications": "loud"}); err == nil {
		t.Error("an unknown setting was saved")
	}
	if err := p.call(nil, "SetPreferences", "x"); err == nil {
		t.Error("saved what aren't preferences")
	}
}

// A phone pairs its PC with another server, once unlocked, and removes it.
func TestServersFromDevice(t *testing.T) {
	other := newPeerRig(t, true)
	r := newRigWith(t, Config{})
	p := r.phone("Pixel", Device{})
	var l []PeerState
	if err := p.call(&l, "RemoteServers"); err != nil || l == nil || len(l) != 0 {
		t.Errorf("with none = %+v, %+v", l, err)
	}
	r.srv.SetPeers(other.peers)
	link := other.link()
	if err := p.call(nil, "AddRemoteServer", link, "Home"); !isLocked(err) {
		t.Errorf("without an unlock = %+v", err)
	}
	p.mustUnlock()
	var st PeerState
	if err := p.call(&st, "AddRemoteServer", link, "Home"); err != nil || st.Key == "" {
		t.Fatalf("added = %+v, %+v", st, err)
	}
	if err := p.call(&l, "RemoteServers"); err != nil || len(l) != 1 || l[0].Key != st.Key {
		t.Errorf("servers = %+v, %+v", l, err)
	}
	if ds := other.srv.Devices(); len(ds) != 1 || ds[0].Name != "Home" {
		t.Errorf("there = %+v", ds)
	}
	if err := p.call(nil, "RemoveRemoteServer", st.Key); err != nil {
		t.Errorf("remove = %+v", err)
	}
	if got := other.peers.List(); len(got) != 0 {
		t.Errorf("still paired with %+v", got)
	}
}

// A device's browser opens a session's files, and no others.
func TestFileLinks(t *testing.T) {
	r := newRig(t)
	dir, extra, outside := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(p, s string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	code := write(filepath.Join(dir, "src", "main.ts"), "let a = '<script>'")
	write(filepath.Join(dir, "page.html"), "<h1>Hi</h1>")
	write(filepath.Join(dir, "doc.pdf"), "%PDF-1.7")
	write(filepath.Join(dir, "app", "build", "app.apk"), "PK\x03\x04")
	listed := write(filepath.Join(outside, "listed.txt"), "0123456789")
	secret := write(filepath.Join(outside, "secret.txt"), "no")

	v, _, err := r.svc.CreateSession("code", dir, "haiku")
	if err != nil {
		t.Fatal(err)
	}
	pg := store.Page{ID: "p1", SessionID: v.ID, Seq: 1, Status: "done"}
	if err := r.svc.Store.SavePage(&pg); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.Store.SetPageFiles("p1", []store.TouchedFile{{Path: listed, How: "write"}}, nil, nil); err != nil {
		t.Fatal(err)
	}
	get := func(link string, header ...string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", r.base()+link, nil)
		if len(header) == 2 {
			req.Header.Set(header[0], header[1])
		}
		resp, err := r.https.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}
	link := func(path string) string {
		t.Helper()
		var l string
		if err := r.call(&l, "FileLink", v.ID, path); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return l
	}

	// Code is text, whatever this PC takes .ts for.
	resp, body := get(link(code))
	if resp.StatusCode != 200 || body != "let a = '<script>'" || resp.Header.Get("Content-Type") != "text/plain; charset=utf-8" ||
		resp.Header.Get("Content-Security-Policy") != "sandbox" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("code = %d %q %v", resp.StatusCode, body, resp.Header)
	}
	if resp, _ := get(link("src/main.ts") + "&dl=1"); !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") || !strings.Contains(resp.Header.Get("Content-Disposition"), "main.ts") {
		t.Errorf("download = %v", resp.Header)
	}
	if resp, _ := get(link("page.html")); !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") || resp.Header.Get("Content-Security-Policy") != "sandbox" {
		t.Errorf("html = %v", resp.Header)
	}
	if resp, _ := get(link("doc.pdf")); resp.Header.Get("Content-Type") != "application/pdf" || resp.Header.Get("Content-Security-Policy") != "" {
		t.Errorf("pdf = %v", resp.Header)
	}
	// An app for a phone is one the phone can install.
	if resp, _ := get(link("app/build/app.apk") + "&dl=1"); resp.Header.Get("Content-Type") != "application/vnd.android.package-archive" ||
		!strings.Contains(resp.Header.Get("Content-Disposition"), "app.apk") {
		t.Errorf("apk = %v", resp.Header)
	}
	// One a page lists, outside the folder; and a part of it.
	if resp, body := get(link(listed), "Range", "bytes=2-4"); resp.StatusCode != http.StatusPartialContent || body != "234" {
		t.Errorf("part = %d %q", resp.StatusCode, body)
	}

	for name, path := range map[string]string{
		"outside": secret, "up and out": "../" + filepath.Base(outside) + "/secret.txt", "inside, then out": filepath.Join(dir, "..", filepath.Base(outside), "secret.txt"),
		"none": "", "the folder": dir, "a folder": "src", "gone": "nope.txt", "network": `\\server\share\x.txt`, "another folder": filepath.Join(extra, "x"),
	} {
		if err := r.call(nil, "FileLink", v.ID, path); err == nil {
			t.Errorf("%s: a link was made", name)
		}
	}
	// A link in the folder to a file outside it, made after the link was.
	l := link("src/main.ts")
	if err := os.Remove(code); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, code); err != nil {
		t.Logf("no symbolic links here: %v", err)
	} else if resp, _ := get(l); resp.StatusCode != http.StatusNotFound {
		t.Errorf("a link out of the folder = %d", resp.StatusCode)
	}

	// The link opens that file only, for that device, and not once revoked.
	l = link("page.html")
	for name, bad := range map[string]string{
		"another file": strings.Replace(l, "page.html", "doc.pdf", 1), "another device": strings.Replace(l, "d=dev1", "d=dev2", 1),
		"another route": strings.Replace(l, "/l/file", "/l/artifact", 1),
	} {
		if resp, _ := get(bad); resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s = %d", name, resp.StatusCode)
		}
	}
	_ = r.srv.RevokeDevice("dev1", false)
	if resp, _ := get(l); resp.StatusCode != http.StatusForbidden {
		t.Errorf("revoked = %d", resp.StatusCode)
	}
}

// The window's links work with Remote access off, a part at a time, for what
// was signed only; everything else is the window's own page.
func TestWindowFiles(t *testing.T) {
	r := newRig(t)
	dir := t.TempDir()
	film := bytes.Repeat([]byte("0123456789"), windowPart/5) // twice what the window gets at once
	if err := os.WriteFile(filepath.Join(dir, "film.mp4"), film, 0o600); err != nil {
		t.Fatal(err)
	}
	v, _, err := r.svc.CreateSession("code", dir, "haiku")
	if err != nil {
		t.Fatal(err)
	}
	h := r.srv.WindowFiles(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	get := func(url, part string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.Header.Set("If-Modified-Since", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat))
		if part != "" {
			req.Header.Set("Range", part)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	l, err := r.srv.WindowFileLink(v.ID, "film.mp4")
	if err != nil {
		t.Fatal(err)
	}
	total := strconv.Itoa(len(film))
	w := get(l+"&v=1", "bytes=0-")
	if w.Code != http.StatusPartialContent || w.Body.Len() != windowPart || w.Header().Get("Content-Type") != "video/mp4" ||
		w.Header().Get("Content-Range") != "bytes 0-"+strconv.Itoa(windowPart-1)+"/"+total {
		t.Errorf("first part = %d, %d bytes, %v", w.Code, w.Body.Len(), w.Header())
	}
	if w := get(l, "bytes="+strconv.Itoa(len(film)-3)+"-"); w.Code != http.StatusPartialContent || w.Body.String() != "789" {
		t.Errorf("the end = %d, %d bytes", w.Code, w.Body.Len())
	}
	if w := get(l, ""); w.Code != http.StatusOK || w.Body.Len() != len(film) {
		t.Errorf("whole = %d, %d bytes", w.Code, w.Body.Len())
	}
	if w := get(strings.Replace(l, "film", "other", 1), ""); w.Code != http.StatusForbidden {
		t.Errorf("unsigned = %d", w.Code)
	}
	if _, err := r.srv.WindowFileLink(v.ID, "../x.mp4"); err == nil {
		t.Error("a link out of the folder was made")
	}
	if w := get("/index.html", ""); w.Code != http.StatusTeapot {
		t.Errorf("the page = %d", w.Code)
	}
	if w := get("/l/upload?id=1", ""); w.Code != http.StatusNotFound {
		t.Errorf("another route = %d", w.Code)
	}
}

func TestCapRange(t *testing.T) {
	for in, want := range map[string]string{
		"bytes=0-": "bytes=0-9", "bytes=5-": "bytes=5-14", "bytes=5-7": "bytes=5-7", "bytes=5-900": "bytes=5-14",
		"bytes=-20": "bytes=-20", "bytes=0-1,5-6": "bytes=0-1,5-6", "nonsense": "nonsense",
	} {
		if got := capRange(in, 10); got != want {
			t.Errorf("%s = %s, want %s", in, got, want)
		}
	}
}

func TestContentType(t *testing.T) {
	for name, want := range map[string]string{
		"a.go": "text/plain; charset=utf-8", "README": "text/plain; charset=utf-8", "a.PNG": "image/png", "a.svg": "image/svg+xml", "a.md": "text/plain; charset=utf-8",
	} {
		if got := contentType(name, []byte("<html><script>")); got != want {
			t.Errorf("%s = %s", name, got)
		}
	}
	if got := contentType("a.bin", bytes.Repeat([]byte{0, 1}, 20)); got != "application/octet-stream" {
		t.Errorf("binary = %s", got)
	}
}
