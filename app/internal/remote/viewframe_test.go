package remote

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// A view's frame on a paired device runs sandboxed, under MCP Apps'
// restrictive default widened only by what its server declared, and only
// by well-formed https and wss origins.
func TestViewFrame(t *testing.T) {
	get := func(csp string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		serveViewFrame(w, httptest.NewRequest(http.MethodGet, "/l/view-frame?csp="+url.QueryEscape(csp), nil))
		return w
	}
	w := get("")
	p := w.Header().Get("Content-Security-Policy")
	for _, want := range []string{"sandbox allow-scripts;", "default-src 'none'", "script-src 'unsafe-inline';", "connect-src 'none'", "frame-src 'none'"} {
		if !strings.Contains(p, want) {
			t.Errorf("policy %q lacks %q", p, want)
		}
	}
	if strings.Contains(p, "allow-same-origin") || !strings.Contains(w.Body.String(), "sandbox-proxy-ready") {
		t.Errorf("policy %q, body %q", p, w.Body.String())
	}

	p = get(`{"connectDomains":["https://api.example.com","'unsafe-eval'","https://x.com; script-src *"],"resourceDomains":["https://*.cdn.example.com/"],"frameDomains":["http://insecure.example.com"]}`).Header().Get("Content-Security-Policy")
	for _, want := range []string{"connect-src https://api.example.com;", "script-src 'unsafe-inline' https://*.cdn.example.com;", "frame-src 'none'"} {
		if !strings.Contains(p, want) {
			t.Errorf("policy %q lacks %q", p, want)
		}
	}
	if strings.Contains(p, "unsafe-eval") || strings.Count(p, "script-src") != 1 {
		t.Errorf("declared values escaped: %q", p)
	}
	if get("{nope").Code != http.StatusBadRequest {
		t.Error("a malformed policy was served")
	}
}
