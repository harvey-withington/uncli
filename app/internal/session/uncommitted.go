package session

import (
	"context"
	"slices"
	"time"

	"github.com/harvey-withington/uncli/app/internal/gitinfo"
	"github.com/harvey-withington/uncli/app/internal/worktree"
)

// The header shows, beside the branch, how many of the repository's files
// have changes that aren't committed. Counting them runs git, so it's done
// only for sessions someone is looking at (the window, a paired device):
// when one is opened, every few seconds while it answers, and now and then
// otherwise, less often in a repository git takes long over.
const (
	uncommittedBusy = 3 * time.Second
	uncommittedIdle = 15 * time.Second
	uncommittedMax  = 20 * time.Second // git gets this long
	// uncommittedListed is how many of them the header's list names.
	uncommittedListed = 20
)

// uncommitted is one session's count, under its lock.
type uncommitted struct {
	n     int
	files []gitinfo.ChangedFile // the first of them
	next  time.Time             // when to count again; zero: now
	busy  bool                  // it was answering at the last count
}

// watchUncommitted counts for the sessions being looked at until there are
// none. One loop runs at a time.
func (m *Manager) watchUncommitted() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.counting || len(m.shownLocked()) == 0 {
		return
	}
	m.counting = true
	go func() {
		for {
			m.mu.Lock()
			shown := m.shownLocked()
			m.counting = len(shown) > 0
			m.mu.Unlock()
			if len(shown) == 0 {
				return
			}
			for _, s := range shown {
				s.countUncommitted()
			}
			time.Sleep(time.Second)
		}
	}()
}

// shownLocked are the sessions shown in the window or on a paired device.
func (m *Manager) shownLocked() []*Session {
	var out []*Session
	have := map[string]bool{}
	add := func(id string) {
		if s := m.sessions[id]; s != nil && !have[id] {
			have[id] = true
			out = append(out, s)
		}
	}
	add(m.focused)
	for _, id := range m.viewing {
		add(id)
	}
	return out
}

// recount has the next look count afresh: the session was just opened.
func (s *Session) recount() {
	s.mu.Lock()
	s.uncommitted.next = time.Time{}
	s.mu.Unlock()
	s.m.watchUncommitted()
}

func (s *Session) countUncommitted() {
	s.mu.Lock()
	dir, busy := s.rec.Workdir, s.page != nil
	_, repo := s.m.git.Head(dir)
	due := time.Now().After(s.uncommitted.next) || busy != s.uncommitted.busy
	s.mu.Unlock()
	if !repo || !due {
		return
	}
	began := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), uncommittedMax)
	defer cancel()
	files, err := worktree.Uncommitted(ctx, dir)
	if err != nil {
		files = nil // no git, or it can't say: the branch shows by itself
	}
	n := len(files)
	files = slices.Clone(files[:min(n, uncommittedListed)])
	wait := uncommittedIdle
	if busy {
		wait = uncommittedBusy
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.uncommitted.busy = busy
	s.uncommitted.next = time.Now().Add(max(wait, 10*time.Since(began)))
	if _, err := s.m.get(s.rec.ID); err != nil {
		return // deleted meanwhile: saying it changed would list it again
	}
	if n != s.uncommitted.n || !slices.Equal(files, s.uncommitted.files) {
		s.uncommitted.n, s.uncommitted.files = n, files
		s.changed()
	}
}
