package app

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"maps"
	"sync"
	"time"

	"github.com/harvey-withington/uncli/app/internal/runtime/local"
)

// A CLI that signs in only in a terminal, away from this PC's screen: it
// runs in a terminal with no window (local.StartTerminal), and the device
// that started it draws it and types in it (decision 0056). What it shows
// can hold codes, so only that device can read it, by asking for what's
// new, never as an event every device gets.

const (
	// screenKeep is how much of what a terminal drew is kept for a device
	// that was away; a sign-in draws far less.
	screenKeep = 512 << 10
	// screenWait is how long a read waits for something new.
	screenWait = 20 * time.Second
	maxTyped   = 64 << 10
)

// screenIdle is how long a terminal nobody reads is kept: a phone in its
// browser, approving the sign-in, isn't reading.
var screenIdle = 15 * time.Minute

// TerminalOutput is what a sign-in's terminal drew since a read's from.
type TerminalOutput struct {
	Data  []byte `json:"data"`  // as drawn: text and escape codes
	Next  int    `json:"next"`  // the next read's from
	Reset bool   `json:"reset"` // some was dropped: draw afresh from Data
	Ended bool   `json:"ended"` // the CLI has ended, and this is the last
}

type signInScreen struct {
	provider, owner string // owner: the device's id, "" for the window
	term            local.Terminal

	mu    sync.Mutex
	out   []byte
	base  int // where out starts in all that was drawn
	ended bool
	more  chan struct{} // closed when there's more, or it ended
	read  time.Time     // when it was last read
}

// StartSignInTerminal runs a provider's sign-in in a terminal its caller
// shows, and returns the terminal's id. One is open per caller: a new one
// ends the last. device is the paired device's name, "" for the window.
func (s *Service) StartSignInTerminal(ctx context.Context, id, owner, device string, cols, rows int) (string, error) {
	if c, err := s.cli(id); err == nil { // "": the first
		id = c.adapter.ID()
	}
	s.endScreens(func(x *signInScreen) bool { return x.owner == owner })
	cmd, done, err := s.loginCommand(ctx, id)
	if err != nil {
		return "", err
	}
	env := map[string]string{"TERM": "xterm-256color", "COLORTERM": "truecolor"}
	if device != "" {
		// The usual way to ask a CLI for its link, rather than a browser on
		// a screen nobody is at.
		env["NO_BROWSER"] = "true"
	}
	maps.Copy(env, cmd.Env)
	cmd.Env = env
	cols, rows = screenSize(cols, rows)
	term, err := local.StartTerminal(cmd, cols, rows)
	if err != nil {
		done()
		return "", err
	}
	x := &signInScreen{provider: id, owner: owner, term: term, more: make(chan struct{}), read: time.Now()}
	key := rand.Text()
	s.screenMu.Lock()
	if s.screens == nil {
		s.screens = map[string]*signInScreen{}
	}
	s.screens[key] = x
	s.screenMu.Unlock()
	if device != "" {
		provider, contained := inContainers(id)
		what := "opened " + s.ProviderName(provider) + "'s sign-in"
		if contained {
			what += " for containers"
		}
		s.SetUpFrom(device, provider, what)
	}
	go func() {
		x.draw()
		<-term.Done()
		done()
		x.end()
		s.tellSignIn(s.signInStatus(context.Background(), id, true))
	}()
	go s.watchProviderSignIn(id)
	go s.dropIdleScreen(key, x)
	return key, nil
}

func screenSize(cols, rows int) (int, int) {
	return min(max(cols, 20), 300), min(max(rows, 5), 120)
}

// draw keeps what the terminal draws until it ends.
func (x *signInScreen) draw() {
	buf := make([]byte, 16<<10)
	for {
		n, err := x.term.Read(buf)
		if n > 0 {
			x.mu.Lock()
			x.out = append(x.out, buf[:n]...)
			if over := len(x.out) - screenKeep; over > 0 {
				x.out = append([]byte(nil), x.out[over:]...)
				x.base += over
			}
			x.wake()
			x.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

func (x *signInScreen) end() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.ended = true
	x.wake()
}

// wake tells the reads that are waiting; x.mu is held.
func (x *signInScreen) wake() {
	close(x.more)
	x.more = make(chan struct{})
}

// since is what was drawn after from, and what to wait on when nothing was.
func (x *signInScreen) since(from int) (TerminalOutput, <-chan struct{}) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.read = time.Now()
	next := x.base + len(x.out)
	o := TerminalOutput{Data: []byte{}, Next: next, Ended: x.ended}
	if from < x.base || from > next {
		o.Reset, from = true, x.base
	}
	o.Data = append(o.Data, x.out[from-x.base:]...)
	return o, x.more
}

// screen is a terminal its owner asks for.
func (s *Service) screen(key, owner string) (*signInScreen, error) {
	s.screenMu.Lock()
	defer s.screenMu.Unlock()
	if x := s.screens[key]; x != nil && x.owner == owner {
		return x, nil
	}
	return nil, errors.New("this sign-in has ended: start it again")
}

// ReadSignInTerminal is what the terminal drew after from, waiting a while
// for something new. It can be asked again from the same place, so nothing
// is lost when a phone drops off.
func (s *Service) ReadSignInTerminal(ctx context.Context, key, owner string, from int) (TerminalOutput, error) {
	x, err := s.screen(key, owner)
	if err != nil {
		return TerminalOutput{}, err
	}
	timeout := time.After(screenWait)
	for {
		o, more := x.since(from)
		if len(o.Data) > 0 || o.Ended || o.Reset {
			return o, nil
		}
		select {
		case <-more:
		case <-timeout:
			return o, nil
		case <-ctx.Done():
			return o, ctx.Err()
		}
	}
}

// WriteSignInTerminal types into the terminal.
func (s *Service) WriteSignInTerminal(key, owner, text string) error {
	if len(text) > maxTyped {
		return errors.New("that's too much to paste into a sign-in")
	}
	x, err := s.screen(key, owner)
	if err != nil {
		return err
	}
	_, err = io.WriteString(x.term, text)
	return err
}

// ResizeSignInTerminal fits the terminal to the screen showing it.
func (s *Service) ResizeSignInTerminal(key, owner string, cols, rows int) error {
	x, err := s.screen(key, owner)
	if err != nil {
		return err
	}
	return x.term.Resize(screenSize(cols, rows))
}

// CloseSignInTerminal ends the CLI and forgets the terminal.
func (s *Service) CloseSignInTerminal(key, owner string) {
	if x, err := s.screen(key, owner); err == nil {
		s.endScreens(func(y *signInScreen) bool { return y == x })
	}
}

// endScreens ends the terminals that match.
func (s *Service) endScreens(which func(*signInScreen) bool) {
	s.screenMu.Lock()
	var gone []*signInScreen
	for k, x := range s.screens {
		if which(x) {
			gone = append(gone, x)
			delete(s.screens, k)
		}
	}
	s.screenMu.Unlock()
	for _, x := range gone {
		x.term.Close()
	}
}

// dropIdleScreen ends a terminal nobody has read for a while.
func (s *Service) dropIdleScreen(key string, x *signInScreen) {
	for {
		x.mu.Lock()
		left := time.Until(x.read.Add(screenIdle))
		x.mu.Unlock()
		if left <= 0 {
			s.CloseSignInTerminal(key, x.owner)
			return
		}
		select {
		case <-time.After(left):
		case <-s.life.Done():
			return
		}
		if y, err := s.screen(key, x.owner); err != nil || y != x {
			return
		}
	}
}
