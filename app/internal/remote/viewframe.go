package remote

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

// The frame an MCP server's view runs in on a paired device (MCP Apps'
// sandbox proxy, decision 0044). The app's own page there runs under a
// policy with no inline scripts (pwaCSP), which a frame the page builds
// itself (srcdoc, data:, blob:) inherits, so a view's scripts wouldn't run.
// This page comes with a policy of its own instead, built from the domains
// the view's server declared (csp, as JSON: connectDomains, resourceDomains,
// frameDomains, baseUriDomains), and sandboxed to an opaque origin: it can't
// reach the app's storage or token. It says it's ready, takes the view's
// HTML from the app (ui/notifications/sandbox-resource-ready) and becomes
// the view. It serves nothing of the user's, so it needs no sign-in.

// viewFrameHTML is the proxy: once given the view's HTML it writes it in
// its own place, under its own policy.
const viewFrameHTML = `<!doctype html><html><head><meta charset="utf-8"></head><body><script>
addEventListener('message', function on(e) {
  var m = e.data
  if (e.source !== parent || !m || m.method !== 'ui/notifications/sandbox-resource-ready' || !m.params || typeof m.params.html !== 'string') return
  removeEventListener('message', on)
  document.open(); document.write(m.params.html); document.close()
})
parent.postMessage({ jsonrpc: '2.0', method: 'ui/notifications/sandbox-proxy-ready', params: {} }, '*')
</script></body></html>`

// viewDomains are the domains a view's server declared, by what for.
type viewDomains struct {
	Connect  []string `json:"connectDomains"`
	Resource []string `json:"resourceDomains"`
	Frame    []string `json:"frameDomains"`
	BaseURI  []string `json:"baseUriDomains"`
}

// viewSource is a source a server may declare: an https or wss origin,
// maybe with a wildcard subdomain. Anything else is dropped, so a declared
// value can't add keywords or directives to the policy.
var viewSource = regexp.MustCompile(`(?i)^(https|wss)://(\*\.)?[a-z0-9.-]+(:\d+)?$`)

func viewSources(list []string) []string {
	var out []string
	for _, s := range list {
		s = strings.TrimRight(strings.TrimSpace(s), "/")
		if viewSource.MatchString(s) {
			out = append(out, s)
		}
	}
	return out
}

// viewCSP is the policy a view runs under: MCP Apps' restrictive default
// (inline scripts and styles, data: media, no network) widened only by the
// domains its server declared, each to what it was declared for. The
// app's lib/mcpapps.ts builds the same policy for the desktop's frames.
func viewCSP(d viewDomains) string {
	res := viewSources(d.Resource)
	plus := func(base string, extra []string) string { return strings.Join(append([]string{base}, extra...), " ") }
	or := func(name string, list []string) string {
		if len(list) == 0 {
			return name + " 'none'"
		}
		return name + " " + strings.Join(list, " ")
	}
	return strings.Join([]string{
		"default-src 'none'",
		plus("script-src 'unsafe-inline'", res),
		plus("style-src 'unsafe-inline'", res),
		plus("img-src data: blob:", res),
		plus("font-src data:", res),
		plus("media-src data: blob:", res),
		or("connect-src", viewSources(d.Connect)),
		or("frame-src", viewSources(d.Frame)),
		or("base-uri", viewSources(d.BaseURI)),
		"form-action 'none'",
		"object-src 'none'",
	}, "; ")
}

// serveViewFrame serves GET /l/view-frame?csp=<the declared domains, as JSON>.
func serveViewFrame(w http.ResponseWriter, r *http.Request) {
	var d viewDomains
	if raw := r.URL.Query().Get("csp"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &d); err != nil {
			http.Error(w, "Bad view policy", http.StatusBadRequest)
			return
		}
	}
	h := w.Header()
	h.Set("Content-Security-Policy", "sandbox allow-scripts; "+viewCSP(d))
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write([]byte(viewFrameHTML))
}
