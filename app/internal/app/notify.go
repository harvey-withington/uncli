package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/notify"
	"github.com/harvey-withington/uncli/app/internal/session"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// Desktop notifications: when a session the user isn't looking at (another
// session is shown, or UNCLI's window isn't focused) finishes a turn, stops
// with an error, or starts waiting on an approval card. Requests answered
// without the user never get that far, and a turn the user stopped says
// nothing. The Notifications preference picks all of them, only approvals,
// or none.

// Notification settings.
const (
	NotifyAll       = "all"
	NotifyApprovals = "approvals"
	NotifyOff       = "off"
)

func validNotify(v string) bool { return v == NotifyAll || v == NotifyApprovals || v == NotifyOff }

// EvtNotifyOpen asks the UI to show a session: the user clicked its notification.
const EvtNotifyOpen = "notify:open" // string: the session id ("" for the app's tray icon)

// attention watches what sessions do on their way to the UI and decides
// when that deserves a notification. It is the session Sink, passing
// everything on to the next one.
type attention struct {
	next session.Sink
	// focused says whether the user is looking at a session; setting is
	// the Notifications preference; show displays a note.
	focused func(id string) bool
	setting func() string
	show    func(notify.Note)
	// remote is told every note-worthy change, whatever the desktop's
	// setting and focus: paired devices decide for themselves (push).
	remote func() NoteSink

	// onApproval and onIdle tell an embedding host (Options.OnApproval,
	// OnIdle); asked is the cards it has been told of, by session.
	onApproval func(string, session.Approval)
	onIdle     func(string)
	// onTurnEnd tells it what each turn used (Options.OnTurnEnd).
	onTurnEnd func(TurnEnd)
	// hostCalls runs them one at a time, in the order they happened.
	hostCalls inOrder

	mu    sync.Mutex
	state map[string]session.State
	page  map[string]store.Page // each session's latest page, as it was last saved
	asked map[string]map[string]bool
	who   map[string]store.Session // each session as last seen, for its turns' ends
}

// TurnEnd is a turn that has ended: its page, with what it used, and the
// session it's in.
type TurnEnd struct {
	Session store.Session
	Page    store.Page
}

func newAttention(next session.Sink, focused func(string) bool, setting func() string, show func(notify.Note)) *attention {
	return &attention{next: next, focused: focused, setting: setting, show: show, remote: func() NoteSink { return nil },
		state: map[string]session.State{}, page: map[string]store.Page{}, asked: map[string]map[string]bool{}, who: map[string]store.Session{}}
}

func (a *attention) SessionEvent(id string, ev core.Event) { a.next.SessionEvent(id, ev) }

func (a *attention) PageChanged(p store.Page) {
	a.mu.Lock()
	cur, ok := a.page[p.SessionID]
	if a.onTurnEnd != nil && ok && cur.ID == p.ID && cur.Status == "open" && p.Status != "open" {
		end := TurnEnd{Session: a.who[p.SessionID], Page: p}
		a.hostCalls.do(func() { a.onTurnEnd(end) })
	}
	if !ok || p.Seq >= cur.Seq {
		a.page[p.SessionID] = p
	}
	a.mu.Unlock()
	a.next.PageChanged(p)
}

func (a *attention) SessionChanged(v session.View) {
	a.mu.Lock()
	prev, seen := a.state[v.ID]
	a.state[v.ID] = v.State
	a.who[v.ID] = v.Session
	page := a.page[v.ID]
	// The host hears of cards and turn ends in the order they happened,
	// so they're queued while a.mu holds the order still.
	for _, ap := range a.newCardsLocked(v) {
		a.hostCalls.do(func() { a.onApproval(v.ID, ap) })
	}
	if a.onIdle != nil && seen && busy(prev) && !busy(v.State) {
		a.hostCalls.do(func() { a.onIdle(v.ID) })
	}
	a.mu.Unlock()
	a.next.SessionChanged(v)
	if !seen || prev == v.State {
		return
	}
	if n, ok := noteFor(prev, v, page, a.setting()); ok && !a.focused(v.ID) {
		a.show(n)
	}
	if sink := a.remote(); sink != nil {
		if n, ok := noteFor(prev, v, page, NotifyAll); ok {
			sink(n, v.State == session.NeedsApproval)
		}
	}
}

// newCardsLocked is the session's approval cards not seen before, each
// once a decision model has had its say (one it settles never waits on
// the user); cards gone are forgotten. Caller holds a.mu.
func (a *attention) newCardsLocked(v session.View) []session.Approval {
	if a.onApproval == nil {
		return nil
	}
	was := a.asked[v.ID]
	now := map[string]bool{}
	var fresh []session.Approval
	for _, ap := range v.Approvals {
		if ap.Judging {
			continue
		}
		now[ap.RequestID] = true
		if !was[ap.RequestID] {
			fresh = append(fresh, ap)
		}
	}
	a.asked[v.ID] = now
	return fresh
}

// ApprovalPrompt is what an approval card asks, in words for an alert: an
// embedding host's own when it asked (HostToolPolicy), the question or the
// plan for those, else what the CLI said it would do, and the command or
// file it touches.
func ApprovalPrompt(a session.Approval) (title, detail string) {
	switch {
	case a.Host != nil:
		return a.Host.Title, a.Host.Detail
	case a.Ask == "question":
		var in struct {
			Questions []struct {
				Question string `json:"question"`
			} `json:"questions"`
		}
		_ = json.Unmarshal(a.Input, &in)
		if len(in.Questions) > 0 && in.Questions[0].Question != "" {
			return "A question for you", oneLine(in.Questions[0].Question)
		}
		return "A question for you", ""
	case a.Ask == "plan":
		return "A plan to approve", ""
	}
	title = oneLine(a.Description)
	if title == "" {
		title = a.Tool
	}
	switch {
	case a.Action.Command != "":
		detail = oneLine(a.Action.Command)
	case a.Action.Path != "":
		detail = a.Action.Path
	}
	return title, detail
}

// NoteSink takes a note about a session for paired devices; approval says
// it's a session waiting for approval.
type NoteSink func(n notify.Note, approval bool)

// SetRemoteNotes gives the notes to paired devices too (push, decision
// 0021); nil stops them.
func (s *Service) SetRemoteNotes(f NoteSink) {
	s.remoteMu.Lock()
	s.remoteNotes = f
	s.remoteMu.Unlock()
}

func (s *Service) remoteSink() NoteSink {
	s.remoteMu.Lock()
	defer s.remoteMu.Unlock()
	return s.remoteNotes
}

// busy states are those of a turn in flight.
func busy(s session.State) bool {
	switch s {
	case session.Starting, session.Thinking, session.Writing, session.RunningTools, session.NeedsApproval:
		return true
	}
	return false
}

// noteFor says what, if anything, a session's change of state from prev
// deserves under the setting. page is its latest page.
func noteFor(prev session.State, v session.View, page store.Page, setting string) (notify.Note, bool) {
	if setting == NotifyOff || !validNotify(setting) {
		return notify.Note{}, false
	}
	n := notify.Note{Key: v.ID, Title: v.Title}
	if n.Title == "" {
		n.Title = "Untitled session"
	}
	switch {
	case v.State == session.NeedsApproval:
		n.Body = "Needs your approval"
		if len(v.Approvals) > 0 {
			ap := v.Approvals[len(v.Approvals)-1]
			what := ap.Description
			if what == "" {
				what = ap.Tool
			}
			if what = oneLine(what); what != "" {
				n.Body += ": " + what
			}
		}
		return n, true
	case setting != NotifyAll || !busy(prev):
		return notify.Note{}, false
	case v.State == session.Unread && page.SessionID == v.ID && page.Status == "done":
		n.Body = "Finished"
		if a := oneLine(plainStart(page.AnswerMD)); a != "" {
			n.Body += ": " + a
		}
		return n, true
	case v.State == session.Errored:
		n.Body = "Stopped with an error"
		if e := oneLine(v.Error); e != "" {
			n.Body += ": " + e
		}
		return n, true
	}
	return notify.Note{}, false
}

// plainStart is the start of an answer without the markdown that would
// read as clutter in a notification: heading and list marks, emphasis,
// code fences.
func plainStart(md string) string {
	var out []string
	fenced := false
	for _, line := range strings.Split(md, "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "```") || strings.HasPrefix(l, "~~~") {
			fenced = !fenced
			continue
		}
		if l == "" || fenced {
			continue
		}
		l = strings.TrimLeft(l, "#>-*+ ")
		l = strings.NewReplacer("**", "", "__", "", "`", "").Replace(l)
		if l != "" {
			out = append(out, l)
		}
		if len(out) == 3 {
			break
		}
	}
	return strings.Join(out, " ")
}

func oneLine(s string) string { return clip(strings.Join(strings.Fields(s), " "), 200) }

// newNotifier is the platform's notifier and tray icon, except in test
// binaries, where a finished fake session mustn't pop up on the
// developer's desktop. The tray menu is in English, like the notes.
func newNotifier(h notify.Handlers) notify.Notifier {
	if testing.Testing() {
		return notify.None{}
	}
	return notify.New("UNCLI", notify.Menu{Open: "Open UNCLI", Quit: "Quit UNCLI"}, h)
}

// KeepInTray puts UNCLI's icon in the tray for good: the window can close
// and UNCLI keeps running, serving its sessions (decision 0021). The
// icon's Open shows the window and Quit calls Quit.
func (s *Service) KeepInTray() error { return s.notifier.Keep() }

// quitClicked is the tray's Quit. While a container is being built, it asks
// first: quitting stops the build, and past its downloads that leaves the
// container unbuilt. (An update's --quit and Windows shutting down can't
// ask; markInterruptedBuilds records those.)
func (s *Service) quitClicked() {
	if s.Quit == nil {
		return
	}
	if names := s.buildingLabels(); len(names) > 0 && s.AskQuit != nil {
		if s.ShowWindow != nil {
			s.ShowWindow() // the question's window is UNCLI's, which may be hidden
		}
		if !s.AskQuit(quitDuringBuild(names)) {
			return
		}
	}
	s.Quit()
}

func quitDuringBuild(names []string) string {
	what := names[0] + " is"
	if len(names) > 1 {
		what = strings.Join(names, ", ") + " are"
	}
	return what + " being built. Quitting now stops the build and leaves it unbuilt until you build it again. Quit anyway?"
}

// notifyClicked shows the session a notification was about.
func (s *Service) notifyClicked(sessionID string) {
	if s.ShowWindow != nil {
		s.ShowWindow()
	}
	s.emit.Emit(EvtNotifyOpen, sessionID)
}

// SignedInFrom says, on this PC, that a paired device signed a provider's
// CLI in, and as which account (decision 0034).
func (s *Service) SignedInFrom(device string, st CLIStatus) {
	provider, contained := inContainers(st.Provider)
	name, where := s.ProviderName(provider), "on this PC"
	if contained {
		where = "for this PC's containers"
	}
	as := ""
	if st.Email != "" {
		as = ", as " + st.Email
	}
	s.showNote(notify.Note{Key: "signin-" + st.Provider, Title: name + " signed in",
		Body: fmt.Sprintf("%s signed %s in %s%s.", device, name, where, as)})
}

// SetUpFrom says, on this PC, what a paired device changed in how its CLIs
// are set up (decision 0054): did is the change ("installed Codex 1.2").
// Nothing for a host's own page, which has no device name.
func (s *Service) SetUpFrom(device, provider, did string) {
	if device == "" {
		return
	}
	s.showNote(notify.Note{Key: "setup-" + provider, Title: "AI providers",
		Body: fmt.Sprintf("%s %s on this PC.", device, did)})
}

// SettingsFrom says, on this PC, that a paired device changed its settings
// (decision 0058).
func (s *Service) SettingsFrom(device, did string) {
	if device == "" {
		return
	}
	s.showNote(notify.Note{Key: "settings", Title: "Settings", Body: fmt.Sprintf("%s %s.", device, did)})
}

// RemoteAccessNote says, on this PC, what a paired device changed about who
// can reach it (decision 0057).
func (s *Service) RemoteAccessNote(n notify.Note) { s.showNote(n) }

func (s *Service) showNote(n notify.Note) {
	if s.notifier != nil {
		_ = s.notifier.Show(n) // a notification that can't be shown isn't worth an error
	}
}

// TestNotification shows a sample notification, so the user can see what
// they look like and that their system lets them through.
func (s *Service) TestNotification() error {
	if s.notifier == nil {
		return nil
	}
	return s.notifier.Show(notify.Note{Title: "UNCLI", Body: "Notifications are on. You'll see one like this when a session needs you."})
}

// inOrder runs calls one at a time, in the order they were given, on a
// goroutine of its own: a host's callback that's slow doesn't hold up the
// sessions, and the host hears of things in the order they happened.
type inOrder struct {
	mu      sync.Mutex
	queue   []func()
	running bool
}

func (o *inOrder) do(f func()) {
	o.mu.Lock()
	o.queue = append(o.queue, f)
	if o.running {
		o.mu.Unlock()
		return
	}
	o.running = true
	o.mu.Unlock()
	go o.drain()
}

func (o *inOrder) drain() {
	for {
		o.mu.Lock()
		if len(o.queue) == 0 {
			o.running = false
			o.mu.Unlock()
			return
		}
		f := o.queue[0]
		o.queue = o.queue[1:]
		o.mu.Unlock()
		f()
	}
}
