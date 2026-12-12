package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// grokManifest is the Grok plugin UNCLI's tests carry.
func grokManifest(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "providers", "grok", "provider.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestStatus(t *testing.T) {
	h, old := strings.Repeat("a", 64), strings.Repeat("b", 64)
	cases := []struct {
		reports []Report
		want    string
	}{
		{nil, "untested"},
		{[]Report{{Works: true, Hash: old, Date: "2026-12-01"}}, "untested"}, // about another manifest
		{[]Report{{Works: true, Hash: h, Date: "2026-12-01"}}, "tested"},
		{[]Report{{Works: true, Hash: h, Date: "2026-12-01"}, {Works: false, Hash: h, Date: "2026-12-05"}}, "broken"},
		{[]Report{{Works: false, Hash: h, Date: "2026-12-01"}, {Works: true, Hash: h, Date: "2026-12-05"}}, "tested"},
	}
	for i, c := range cases {
		if got := Status(c.reports, h); got != c.want {
			t.Errorf("%d: %s, want %s", i, got, c.want)
		}
	}
}

const submissionBody = "### Manifest\n\n```yaml\n%s\n```\n\n### What it is\n\nxAI's coding agent.\n\n### Homepage\n\nhttps://x.ai/cli\n\n### How it was tried\n\n_No response_\n"

func TestSubmitThenIndex(t *testing.T) {
	plugins := t.TempDir()
	src := strings.TrimSpace(string(grokManifest(t)))
	f := Fields(strings.ReplaceAll(strings.Replace(submissionBody, "%s", src, 1), "\n", "\r\n"))
	if f[FieldManifest] != src || f[FieldDescription] != "xAI's coding agent." || f[FieldContext] != "" {
		t.Fatalf("fields = %q", f)
	}
	id, isNew, err := ApplySubmission(plugins, Submission{Manifest: []byte(f[FieldManifest] + "\n"), Description: f[FieldDescription], Homepage: f[FieldHomepage], By: "someone"})
	if err != nil || id != "grok" || !isNew {
		t.Fatalf("submission: %s, %v, %v", id, isNew, err)
	}
	// Submitted again by its maintainer: an update, its description kept.
	if _, isNew, err := ApplySubmission(plugins, Submission{Manifest: []byte(src + "\n"), By: "Someone"}); err != nil || isNew {
		t.Fatalf("update: %v, %v", isNew, err)
	}
	idx, err := BuildIndex(plugins, Builtin)
	if err != nil || len(idx.Plugins) != 1 {
		t.Fatalf("index: %+v, %v", idx, err)
	}
	e := idx.Plugins[0]
	if e.Status != "untested" || e.Install != "download" || e.Protocol != "acp" || e.Description != "xAI's coding agent." ||
		len(e.Maintainers) != 1 || e.Hash != Hash([]byte(src+"\n")) || e.Files["provider.yaml"] != src+"\n" {
		t.Errorf("entry = %+v", e)
	}

	// A report for the manifest as it is makes it tested.
	report := "### Plugin\n\ngrok\n\n### Did it work?\n\nYes\n\n### Manifest hash\n\n" + e.Hash +
		"\n\n### CLI version\n\n1.0.50\n\n### UNCLI version\n\n0.21.0-alpha\n\n### Platform\n\nwindows/amd64\n\n### What happened\n\nA turn with a tool call.\n"
	if _, r, err := ApplyReport(plugins, Fields(report), "tester", 7, time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)); err != nil || !r.Works || r.Issue != 7 || r.Date != "2026-12-12" {
		t.Fatalf("report: %+v, %v", r, err)
	}
	idx, _ = BuildIndex(plugins, Builtin)
	if idx.Plugins[0].Status != "tested" {
		t.Errorf("after a report: %s", idx.Plugins[0].Status)
	}
	// What a report or submission can't do.
	bad := map[string]string{
		"no answer":   strings.Replace(report, "Yes", "Maybe", 1),
		"a bad hash":  strings.Replace(report, e.Hash, "abc", 1),
		"no plugin":   strings.Replace(report, "\ngrok\n", "\nnothing-here\n", 1),
		"a path's id": strings.Replace(report, "\ngrok\n", "\n../grok\n", 1),
	}
	for name, body := range bad {
		if _, _, err := ApplyReport(plugins, Fields(body), "x", 1, time.Now()); err == nil {
			t.Errorf("report with %s was taken", name)
		}
	}
	builtin := strings.Replace(src, "id: grok", "id: claude", 1)
	if _, _, err := ApplySubmission(plugins, Submission{Manifest: []byte(builtin), Description: "x"}); err == nil {
		t.Error("a built-in's id was taken")
	}
	if _, _, err := ApplySubmission(plugins, Submission{Manifest: []byte("id: nope\n"), Description: "x"}); err == nil {
		t.Error("an unsound manifest was taken")
	}
}

func TestClient(t *testing.T) {
	idx := Index{Format: 1, Plugins: []Entry{{ID: "grok", Name: "Grok Build"}}}
	body, _ := json.Marshal(idx)
	hits, broken := 0, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if broken {
			_, _ = w.Write([]byte("not json"))
			return
		}
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	c := NewClient(t.TempDir())
	c.URL = srv.URL
	// Before any fetch: the shipped copy.
	if cur := c.Current(); !cur.Fetched.IsZero() || cur.Index.Format != Format {
		t.Errorf("shipped = %+v", cur)
	}
	got := c.Refresh(context.Background())
	if got.Error != "" || len(got.Index.Plugins) != 1 || got.Fetched.IsZero() {
		t.Fatalf("refresh = %+v", got)
	}
	if got := c.Refresh(context.Background()); got.Error != "" || len(got.Index.Plugins) != 1 {
		t.Errorf("unchanged = %+v", got)
	}
	// A broken index never replaces the good copy.
	broken = true
	_ = os.Remove(c.metaPath()) // no ETag: the server sends the broken body
	if got := c.Refresh(context.Background()); got.Error == "" || len(got.Index.Plugins) != 1 {
		t.Errorf("broken = %+v", got)
	}
	// Offline: the copy kept.
	srv.Close()
	if got := c.Refresh(context.Background()); got.Error == "" || len(got.Index.Plugins) != 1 {
		t.Errorf("offline = %+v", got)
	}
	if hits != 3 {
		t.Errorf("hits = %d", hits)
	}
}
