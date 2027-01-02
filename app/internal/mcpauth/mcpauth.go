// Package mcpauth signs UNCLI in to an MCP server over OAuth, for a CLI
// that can't do it itself while it runs headless (decision 0048). It
// follows the MCP authorization spec: the server's 401 names its
// protected-resource metadata (RFC 9728), that names the authorization
// server, whose metadata (RFC 8414) gives the endpoints; UNCLI registers
// itself there (RFC 7591), sends the browser to sign in with PKCE (S256)
// and the server's address as the resource (RFC 8707), and takes the code
// from the redirect to an address of its own: loopback (oauthcatch), or for
// a browser on another device the one it reached UNCLI on (decision 0064).
package mcpauth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Status is what a server says to a request: it answers, it wants a
// sign-in, or neither.
type Status string

const (
	Connected Status = "connected"
	NeedsAuth Status = "needs-auth"
	Failed    Status = "failed"
)

// Token is a sign-in to one server: what refreshes it, and the access
// token it gives now.
type Token struct {
	Resource     string `json:"resource"` // the server's address, as signed in to
	TokenURL     string `json:"tokenUrl"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret,omitempty"`
	Access       string `json:"access"`
	Refresh      string `json:"refresh,omitempty"`
	Expiry       int64  `json:"expiry,omitempty"` // Unix ms; 0 when the server gave none
}

// Expiring reports whether the access token ends within d (never, for one
// without an expiry).
func (t Token) Expiring(now time.Time, d time.Duration) bool {
	return t.Expiry != 0 && now.Add(d).UnixMilli() >= t.Expiry
}

// Client talks to servers and their authorization servers.
type Client struct {
	HTTP *http.Client
	Name string // the name it registers with ("UNCLI")
	Now  func() time.Time
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Probe asks a server to start a session, with the access token if there
// is one, and says how it answered. A 401 that asks for a bearer token is
// NeedsAuth; any other refusal is Failed, with why.
func (c *Client) Probe(ctx context.Context, server, access string) (Status, error) {
	resp, err := c.initialize(ctx, server, access)
	if err != nil {
		return Failed, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return Connected, nil
	case resp.StatusCode == http.StatusUnauthorized && bearerChallenge(resp.Header):
		return NeedsAuth, nil
	}
	return Failed, fmt.Errorf("the server answered %s", resp.Status)
}

func (c *Client) initialize(ctx context.Context, server, access string) (*http.Response, error) {
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"uncli","version":"1"}}}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	return c.http().Do(req)
}

// Flow is a sign-in waiting for the browser to come back.
type Flow struct {
	URL      string // where to send the browser
	resource string
	redirect string
	state    string
	verifier string
	tokenURL string
	clientID string
	secret   string
}

// Begin finds where to sign in to a server and registers UNCLI there,
// with the redirect given (an address UNCLI listens on).
func (c *Client) Begin(ctx context.Context, server, redirect string) (*Flow, error) {
	meta, scope, err := c.resourceMetadata(ctx, server)
	if err != nil {
		return nil, err
	}
	if len(meta.AuthorizationServers) == 0 {
		return nil, errors.New("the server doesn't say where to sign in")
	}
	as, err := c.serverMetadata(ctx, meta.AuthorizationServers[0])
	if err != nil {
		return nil, err
	}
	if as.AuthorizationEndpoint == "" || as.TokenEndpoint == "" {
		return nil, errors.New("the server's sign-in has no authorization or token endpoint")
	}
	if len(as.CodeChallengeMethods) > 0 && !slices.Contains(as.CodeChallengeMethods, "S256") {
		return nil, errors.New("the server's sign-in doesn't support PKCE with S256, which the MCP spec requires")
	}
	if as.RegistrationEndpoint == "" {
		return nil, errors.New("the server's sign-in doesn't let apps register themselves, so UNCLI can't sign in to it")
	}
	clientID, secret, err := c.register(ctx, as.RegistrationEndpoint, redirect)
	if err != nil {
		return nil, err
	}
	if scope == "" && len(meta.ScopesSupported) > 0 {
		scope = strings.Join(meta.ScopesSupported, " ")
	}
	f := &Flow{resource: server, redirect: redirect, state: random(), verifier: random(),
		tokenURL: as.TokenEndpoint, clientID: clientID, secret: secret}
	sum := sha256.Sum256([]byte(f.verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirect},
		"state":                 {f.state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
		"resource":              {server},
	}
	if scope != "" {
		q.Set("scope", scope)
	}
	sep := "?"
	if strings.Contains(as.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	f.URL = as.AuthorizationEndpoint + sep + q.Encode()
	return f, nil
}

// Finish takes the address the browser came back to and exchanges its
// code for a token.
func (c *Client) Finish(ctx context.Context, f *Flow, back string) (Token, error) {
	u, err := url.Parse(strings.TrimSpace(back))
	if err != nil {
		return Token{}, fmt.Errorf("that isn't an address: %w", err)
	}
	q := u.Query()
	if e := q.Get("error"); e != "" {
		return Token{}, fmt.Errorf("the sign-in was refused: %s", strings.TrimSpace(e+" "+q.Get("error_description")))
	}
	if q.Get("state") != f.state {
		return Token{}, errors.New("that address is from a different sign-in")
	}
	code := q.Get("code")
	if code == "" {
		return Token{}, errors.New("that address has no sign-in code")
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {f.redirect},
		"code_verifier": {f.verifier},
	}
	t := Token{Resource: f.resource, TokenURL: f.tokenURL, ClientID: f.clientID, ClientSecret: f.secret}
	return c.exchange(ctx, t, form)
}

// Refresh gets a new access token with the refresh token.
func (c *Client) Refresh(ctx context.Context, t Token) (Token, error) {
	if t.Refresh == "" {
		return Token{}, errors.New("the sign-in can't be renewed; sign in again")
	}
	return c.exchange(ctx, t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}})
}

func (c *Client) exchange(ctx context.Context, t Token, form url.Values) (Token, error) {
	form.Set("client_id", t.ClientID)
	form.Set("resource", t.Resource)
	if t.ClientSecret != "" {
		form.Set("client_secret", t.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var got struct {
		Access    string `json:"access_token"`
		Refresh   string `json:"refresh_token"`
		ExpiresIn int64  `json:"expires_in"`
		Error     string `json:"error"`
		Desc      string `json:"error_description"`
	}
	status, err := c.doJSON(req, &got)
	if err != nil {
		return Token{}, err
	}
	if status != http.StatusOK || got.Access == "" {
		if got.Error != "" {
			return Token{}, fmt.Errorf("the sign-in was refused: %s", strings.TrimSpace(got.Error+" "+got.Desc))
		}
		return Token{}, fmt.Errorf("the sign-in's token endpoint answered %d", status)
	}
	t.Access = got.Access
	if got.Refresh != "" {
		t.Refresh = got.Refresh // a server may rotate it, or keep the old one
	}
	t.Expiry = 0
	if got.ExpiresIn > 0 {
		t.Expiry = c.now().Add(time.Duration(got.ExpiresIn) * time.Second).UnixMilli()
	}
	return t, nil
}

type resourceMeta struct {
	Resource             string   `json:"resource"`
	AuthorizationServers []string `json:"authorization_servers"`
	ScopesSupported      []string `json:"scopes_supported"`
}

// resourceMetadata is the server's protected-resource metadata: from the
// address its 401 names, else the well-known one for its path, then its
// root. scope is what the 401 asks for, if anything.
func (c *Client) resourceMetadata(ctx context.Context, server string) (resourceMeta, string, error) {
	var tries []string
	scope := ""
	if resp, err := c.initialize(ctx, server, ""); err == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			return resourceMeta{}, "", fmt.Errorf("the server didn't ask for a sign-in (it answered %s)", resp.Status)
		}
		params := challenge(resp.Header)
		if m := params["resource_metadata"]; m != "" {
			tries = append(tries, m)
		}
		scope = params["scope"]
	} else {
		return resourceMeta{}, "", fmt.Errorf("couldn't reach the server: %w", err)
	}
	u, err := url.Parse(server)
	if err != nil {
		return resourceMeta{}, "", err
	}
	root := u.Scheme + "://" + u.Host
	if p := strings.TrimSuffix(u.Path, "/"); p != "" {
		tries = append(tries, root+"/.well-known/oauth-protected-resource"+p)
	}
	tries = append(tries, root+"/.well-known/oauth-protected-resource")
	for _, at := range tries {
		var m resourceMeta
		if ok := c.getJSON(ctx, at, &m); ok && len(m.AuthorizationServers) > 0 {
			return m, scope, nil
		}
	}
	return resourceMeta{}, "", errors.New("the server asked for a sign-in but doesn't say where (no protected-resource metadata)")
}

type serverMeta struct {
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RegistrationEndpoint  string   `json:"registration_endpoint"`
	CodeChallengeMethods  []string `json:"code_challenge_methods_supported"`
}

// serverMetadata is the authorization server's metadata, at the addresses
// the MCP spec has a client try in turn (OAuth's, then OpenID's).
func (c *Client) serverMetadata(ctx context.Context, issuer string) (serverMeta, error) {
	u, err := url.Parse(issuer)
	if err != nil {
		return serverMeta{}, err
	}
	root := u.Scheme + "://" + u.Host
	p := strings.TrimSuffix(u.Path, "/")
	tries := []string{root + "/.well-known/oauth-authorization-server" + p, root + "/.well-known/openid-configuration" + p}
	if p != "" {
		tries = append(tries, root+p+"/.well-known/openid-configuration")
	}
	for _, at := range tries {
		var m serverMeta
		if c.getJSON(ctx, at, &m) && m.AuthorizationEndpoint != "" {
			return m, nil
		}
	}
	return serverMeta{}, fmt.Errorf("couldn't find the sign-in server's metadata at %s", issuer)
}

func (c *Client) register(ctx context.Context, endpoint, redirect string) (string, string, error) {
	name := c.Name
	if name == "" {
		name = "UNCLI"
	}
	body, _ := json.Marshal(map[string]any{
		"client_name":                name,
		"redirect_uris":              []string{redirect},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	var got struct {
		ClientID string `json:"client_id"`
		Secret   string `json:"client_secret"`
		Error    string `json:"error"`
		Desc     string `json:"error_description"`
	}
	status, err := c.doJSON(req, &got)
	if err != nil {
		return "", "", err
	}
	if status/100 != 2 || got.ClientID == "" {
		if got.Error != "" {
			return "", "", fmt.Errorf("the server refused to register UNCLI: %s", strings.TrimSpace(got.Error+" "+got.Desc))
		}
		return "", "", fmt.Errorf("registering UNCLI with the server's sign-in failed (%d)", status)
	}
	return got.ClientID, got.Secret, nil
}

func (c *Client) getJSON(ctx context.Context, at string, out any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Accept", "application/json")
	status, err := c.doJSON(req, out)
	return err == nil && status == http.StatusOK
}

func (c *Client) doJSON(req *http.Request, out any) (int, error) {
	resp, err := c.http().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	_ = json.Unmarshal(b, out) // an error body may not be JSON; the status says enough
	return resp.StatusCode, nil
}

// bearerChallenge reports whether a 401 asks for a bearer token.
func bearerChallenge(h http.Header) bool {
	for _, v := range h.Values("WWW-Authenticate") {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(v)), "bearer") {
			return true
		}
	}
	return false
}

// challenge is the Bearer challenge's parameters (resource_metadata,
// scope, error…).
func challenge(h http.Header) map[string]string {
	out := map[string]string{}
	for _, v := range h.Values("WWW-Authenticate") {
		v = strings.TrimSpace(v)
		if !strings.HasPrefix(strings.ToLower(v), "bearer") {
			continue
		}
		rest := strings.TrimSpace(v[len("bearer"):])
		for rest != "" {
			eq := strings.IndexByte(rest, '=')
			if eq < 0 {
				break
			}
			key := strings.ToLower(strings.TrimSpace(strings.TrimLeft(rest[:eq], ", ")))
			rest = strings.TrimSpace(rest[eq+1:])
			val := ""
			if strings.HasPrefix(rest, `"`) {
				end := strings.IndexByte(rest[1:], '"')
				if end < 0 {
					val, rest = rest[1:], ""
				} else {
					val, rest = rest[1:end+1], rest[end+2:]
				}
			} else {
				end := strings.IndexByte(rest, ',')
				if end < 0 {
					val, rest = rest, ""
				} else {
					val, rest = rest[:end], rest[end+1:]
				}
			}
			out[key] = strings.TrimSpace(val)
			rest = strings.TrimLeft(rest, ", ")
		}
	}
	return out
}

func random() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
