package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/runtime/local"
	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
)

// Containers sign in with a long-lived token from `claude setup-token`, run
// in a built distro (decision 0011). There it can't open a browser, so it
// prints a link; the user approves it on any device and pastes back the
// code the page shows. The token goes straight into the credential store
// and reaches the CLI through WSLENV; it is never shown or written to a
// file.
//
// setup-token draws a full-screen interface, so it runs in a
// pseudo-terminal (script), 1000 columns wide so nothing wraps.

const setupTokenCmd = "stty cols 1000 rows 50; %s setup-token"

var (
	// claude.com/cai up to 2.1.325; claude.ai from 2.1.332.
	signInURLRE = regexp.MustCompile(`https://(?:claude\.com/cai|claude\.ai)/oauth/authorize\?[^\x07\x1b\s]+`)
	oscRE       = regexp.MustCompile("\x1b\\][^\x07\x1b]*(\x07|\x1b\\\\)")
	csiRE       = regexp.MustCompile("\x1b\\[[0-9;?<>=]*[A-Za-z]")
	charsetRE   = regexp.MustCompile("\x1b[()][A-Za-z0-9]")
	// A token is whole once something that can't be part of it follows,
	// or the CLI has exited.
	tokenRE    = regexp.MustCompile(`(sk-ant-oat01-[A-Za-z0-9_-]{20,})[^A-Za-z0-9_-]`)
	tokenEndRE = regexp.MustCompile(`(sk-ant-oat01-[A-Za-z0-9_-]{20,})$`)
)

// signInURL finds the sign-in link in setup-token's raw output; the OSC 8
// hyperlink carries it whole even where the text wraps.
func signInURL(raw string) string { return signInURLRE.FindString(raw) }

// screenText is the output as text. The CLI moves the cursor instead of
// printing spaces, so escape sequences become spaces: removing them would
// glue the next words onto the token.
func screenText(raw string) string {
	s := oscRE.ReplaceAllString(raw, " ")
	s = csiRE.ReplaceAllString(s, " ")
	return charsetRE.ReplaceAllString(s, " ")
}

// tokenIn finds a whole token in the output.
func tokenIn(raw string, exited bool) (string, bool) {
	s := screenText(raw)
	if m := tokenRE.FindStringSubmatch(s); m != nil {
		return m[1], true
	}
	if exited {
		if m := tokenEndRE.FindStringSubmatch(strings.TrimRight(s, " \r\n")); m != nil {
			return m[1], true
		}
	}
	return "", false
}

// containerSignIn is a setup-token run waiting for its code.
type containerSignIn struct {
	proc core.Proc
	mu   sync.Mutex
	out  strings.Builder
	done chan struct{}
}

func (c *containerSignIn) text() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case <-c.done:
		return c.out.String(), true
	default:
		return c.out.String(), false
	}
}

// closeContainerGUI closes WSL's GUI bridge in a container before a
// sign-in runs there (tests replace it): the CLI tries to open a browser to
// sign in, and in a container that has one, built before its boot command
// closed the bridge, the browser's window would appear on the desktop.
var closeContainerGUI = wsl.CloseGUI

// signInContainer picks the container a sign-in runs in: a built one that
// isn't being built now, one that shares connectors first (shared says
// whether it does), whose Linux the provider's CLI runs on. While a container
// is rebuilt its distro exists before it's ready, so one being built isn't
// used; with none ready, the error says to wait for the build, or to build
// one.
func (s *Service) signInContainer(ctx context.Context, provider string) (id string, shared bool, err error) {
	st, err := checkWSL(ctx)
	if err != nil {
		return "", false, err
	}
	s.reloadContainers()
	systems := s.guestSystems(provider)
	c := &s.containers
	c.mu.Lock()
	defer c.mu.Unlock()
	building := ""
	for _, p := range c.cfg.Containers {
		if !slices.ContainsFunc(c.cfg.Bases, func(b Base) bool { return b.ID == p.Base && slices.Contains(systems, b.System) }) {
			continue
		}
		if c.building[p.ID] != "" {
			if building == "" {
				building = p.Label
			}
			continue
		}
		if slices.Contains(st.Distros, wsl.DistroName(p.ID)) && (id == "" || p.Connectors == ConnectorsShared && !shared) {
			id, shared = p.ID, p.Connectors == ConnectorsShared
		}
	}
	switch {
	case id != "":
		return id, shared, nil
	case building != "":
		return "", false, fmt.Errorf("%s is being built: sign in once Settings → Containers says it's built", building)
	}
	return "", false, fmt.Errorf("build a container first (%s): sign-in runs inside one", strings.Join(systemNames(systems), " or "))
}

// StartContainerSignIn runs setup-token in a built container and returns
// the link to approve.
func (s *Service) StartContainerSignIn(ctx context.Context) (string, error) {
	s.CancelContainerSignIn()
	provider := s.Adapter.ID() // the one that signs in this way
	id, _, err := s.signInContainer(ctx, provider)
	if err != nil {
		return "", err
	}
	g, err := s.guestToSignIn(ctx, provider, id)
	if err != nil {
		return "", err
	}
	run, err := g.Command(ctx, core.Command{Path: "script", Args: []string{"-qfc", fmt.Sprintf(setupTokenCmd, g.CLI.Path()), "/dev/null"}})
	if err != nil {
		return "", err
	}
	p, err := local.New().Start(context.Background(), run, "")
	if err != nil {
		return "", err
	}
	c := &containerSignIn{proc: p, done: make(chan struct{})}
	go func() { _, _ = io.Copy(io.Discard, p.Stderr()) }()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := p.Stdout().Read(buf)
			c.mu.Lock()
			c.out.Write(buf[:n])
			c.mu.Unlock()
			if err != nil {
				break
			}
		}
		_ = p.Wait()
		close(c.done)
	}()
	s.signInMu.Lock()
	s.containerSignIn = c
	s.signInMu.Unlock()
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		raw, exited := c.text()
		if u := signInURL(raw); u != "" {
			return u, nil
		}
		if exited {
			s.CancelContainerSignIn()
			return "", errors.New("the CLI stopped without offering a sign-in link" + lastScreenLine(screenText(raw)))
		}
		time.Sleep(200 * time.Millisecond)
	}
	s.CancelContainerSignIn()
	return "", errors.New("the CLI didn't offer a sign-in link")
}

// lastScreenLine is the last thing a screen says, as ": …" for an error; "" when
// it says nothing.
func lastScreenLine(screen string) string {
	lines := strings.FieldsFunc(screen, func(r rune) bool { return r == 10 || r == 13 })
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.Join(strings.Fields(lines[i]), " "); l != "" {
			if r := []rune(l); len(r) > 200 {
				l = string(r[:199]) + "…"
			}
			return ": " + l
		}
	}
	return ""
}

// FinishContainerSignIn sends the code from the sign-in page and saves the
// token the CLI then prints.
func (s *Service) FinishContainerSignIn(code string) error {
	code = strings.TrimSpace(code)
	if code == "" || strings.ContainsAny(code, "\r\n") {
		return errors.New("paste the code the sign-in page shows")
	}
	s.signInMu.Lock()
	c := s.containerSignIn
	s.signInMu.Unlock()
	if c == nil {
		return errors.New("start the sign-in again")
	}
	defer s.CancelContainerSignIn()
	// Typed and submitted apart: sent together, the paste never submits.
	if _, err := io.WriteString(c.proc.Stdin(), code); err != nil {
		return err
	}
	time.Sleep(800 * time.Millisecond)
	if _, err := io.WriteString(c.proc.Stdin(), "\r"); err != nil {
		return err
	}
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		raw, exited := c.text()
		if t, ok := tokenIn(raw, exited); ok {
			if err := s.setSecret(secretContainerToken, "", t); err != nil {
				return err
			}
			s.emitContainers()
			return nil
		}
		if exited {
			return errors.New("sign-in didn't finish: check the code and try again")
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("sign-in timed out")
}

// CancelContainerSignIn stops a sign-in waiting for its code.
func (s *Service) CancelContainerSignIn() {
	s.signInMu.Lock()
	c := s.containerSignIn
	s.containerSignIn = nil
	s.signInMu.Unlock()
	if c != nil {
		_ = c.proc.Kill()
	}
}

// SignOutContainers forgets the containers' token.
func (s *Service) SignOutContainers() error {
	err := s.setSecret(secretContainerToken, "", "")
	s.emitContainers()
	return err
}

// homeSignIn is the environment that signs in the CLI that keeps its state in
// the container's home: none with the whole account there (prepareHome), else
// the token.
func (s *Service) homeSignIn(p ContainerProfile, tokenEnv string) (map[string]string, error) {
	if p.Connectors == ConnectorsShared && s.containerAccount() != "" {
		return nil, nil
	}
	if t := s.containerToken(); t != "" {
		return map[string]string{tokenEnv: t}, nil
	}
	return nil, wsl.ErrNoToken
}
