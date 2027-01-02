package remote

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/oauthcatch"
	"github.com/harvey-withington/uncli/app/internal/session"
)

// Signing in to an MCP server from a paired device (decision 0064): the
// device's browser comes back here, at the address the device reached this
// PC on, and the code is handed to the session that waits for it.

const mcpReturnPath = "/mcp/callback"

// MCPSignIn is the API's, saying where the browser is.
func (c *client) MCPSignIn(sessionID, server string) (session.MCPSignIn, error) {
	return c.svc.Sessions.MCPSignInFrom(context.Background(), sessionID, server, c.from)
}

// signInFrom is where a request's browser is. Only UNCLI's own listener
// (own) offers a way back: a host's server mounts UNCLI where it likes,
// behind its own sign-in, so a page of its can't be sent straight here.
func signInFrom(r *http.Request, own bool) session.MCPFrom {
	from := session.MCPFrom{Away: !loopbackName(r.Host)}
	// A host's server may forward from loopback; its page says where it is.
	if o, err := url.Parse(r.Header.Get("Origin")); err == nil && (o.Scheme == "http" || o.Scheme == "https") && !loopbackName(o.Host) {
		from.Away = true
	}
	if own && from.Away && r.TLS != nil {
		from.Back = "https://" + r.Host + mcpReturnPath // r.Host passed guard
	}
	return from
}

// loopbackName: a host, with or without a port, that is the machine itself.
func loopbackName(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	ip := net.ParseIP(host)
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || (ip != nil && ip.IsLoopback())
}

// serveMCPReturn serves GET /mcp/callback. It needs no token (a browser
// sent here has none to give): the OAuth state, known only to the sign-in's
// own pages, says which sign-in it is, and works once.
func (s *Server) serveMCPReturn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet { // a HEAD would use the code up
		http.Error(w, "use GET", http.StatusMethodNotAllowed)
		return
	}
	connected, err := s.svc.Sessions.MCPReturn("https://" + r.Host + r.URL.RequestURI())
	switch {
	case err != nil:
		oauthcatch.WritePage(w, http.StatusBadRequest, "Sign-in failed", strings.TrimSuffix(err.Error(), ".")+". Go back to UNCLI to see how the server is, or to try again.")
	case connected:
		oauthcatch.WritePage(w, http.StatusOK, "Signed in", "You can close this tab and go back to UNCLI.")
	default:
		oauthcatch.WritePage(w, http.StatusOK, "Nearly there", "UNCLI has your sign-in and is still connecting. You can close this tab and go back to UNCLI.")
	}
}
