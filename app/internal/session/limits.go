package session

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// Limits on a CLI's own tools (decision 0062): an embedding host can take
// the web, the shell, writing files, reading outside the session's folders
// or starting agents away from a session or a task. A limit holds twice:
// the CLI is started without the tools where it can be, and whatever it
// asks about is refused before anything that could let it run (the host's
// own policy, the safe list, the session type's allowlist, the prompt
// level). A limit only takes away: nothing here lets a tool run.

// ToolLimits are the limits a host puts on a session or a task.
type ToolLimits struct {
	No []string // core.LimitWeb and the others
	// BestEffort runs it on a CLI that isn't known to keep them all, which
	// may then use such a tool without asking. Without it, it doesn't start.
	BestEffort bool
}

// limitLocked puts the session's limits, as they are now, into what its CLI
// is started with. Caller holds s.mu.
func (s *Session) limitLocked(spec *core.LaunchSpec) error {
	var l ToolLimits
	if s.m.d.ToolLimits != nil {
		l = s.m.d.ToolLimits(s.rec.ID)
	}
	no, err := cleanLimits(l.No)
	if err != nil {
		return err
	}
	if err := keeps(s.ad(), no, l.BestEffort); err != nil {
		return err
	}
	if s.task != nil { // on top of the host's for every session
		own, err := cleanLimits(s.task.Limits.No)
		if err != nil {
			return err
		}
		if err := keeps(s.ad(), own, s.task.Limits.BestEffort); err != nil {
			return err
		}
		no, _ = cleanLimits(append(no, own...))
	}
	s.limits, spec.Limits = no, no
	return nil
}

// cleanLimits sorts out repeats; one UNCLI doesn't know fails, rather than
// being passed over.
func cleanLimits(no []string) ([]string, error) {
	out := slices.Clone(no)
	slices.Sort(out)
	out = slices.Compact(out)
	for _, l := range out {
		if !slices.Contains(core.Limits(), l) {
			return nil, fmt.Errorf("unknown limit on tools %q (there are %s)", l, strings.Join(core.Limits(), ", "))
		}
	}
	return out, nil
}

// keeps fails when a CLI isn't known to keep the limits, unless the host
// said to go ahead all the same.
func keeps(ad core.Adapter, no []string, bestEffort bool) error {
	if unkept := core.UnkeptLimits(ad, no); len(unkept) > 0 && !bestEffort {
		return fmt.Errorf("this app limits its AI tools (%s), and %s isn't known to keep to that", strings.Join(unkept, ", "), ad.ID())
	}
	return nil
}

// limitWords is what each limit rules out, for the model.
var limitWords = map[string]string{
	core.LimitWeb:         "The web isn't available here.",
	core.LimitShell:       "Running commands isn't available here.",
	core.LimitWrite:       "Changing files isn't available here.",
	core.LimitReadOutside: "Only files in this session's folder can be read here.",
	core.LimitAgents:      "Starting agents isn't available here.",
}

const (
	limitedTool = " The app this chat runs in has turned it off, and the user can't turn it on from here. Carry on without it, and say so if the task needs it."
	unknownTool = "This tool isn't available here: the app this chat runs in limits tools, and UNCLI can't tell what this one does. Carry on without it."
)

// limitVerdict refuses a tool use that a limit on the session rules out; ok
// is false when none does. Caller holds s.mu.
func (s *Session) limitVerdict(a core.ToolAction) (verdict, bool) {
	refuse := func(reason string) (verdict, bool) {
		return verdict{action: actionBlock, reason: reason, why: []store.TraceReason{{By: "limit"}}}, true
	}
	if s.task.stopping() {
		return refuse("The task has reached its limit and is ending.")
	}
	if len(s.limits) == 0 {
		return verdict{}, false
	}
	limit := ""
	switch a.Kind {
	case core.ActWeb:
		limit = core.LimitWeb
	case core.ActShell:
		limit = core.LimitShell
	case core.ActWrite, core.ActEdit:
		limit = core.LimitWrite
	case core.ActAgent:
		limit = core.LimitAgents
	case core.ActRead, core.ActSearch:
		if !s.readsInside(a) {
			limit = core.LimitReadOutside
		}
	case core.ActOther: // it could be any of them
		return refuse(unknownTool)
	}
	if limit == "" || !slices.Contains(s.limits, limit) {
		return verdict{}, false
	}
	return refuse(limitWords[limit] + limitedTool)
}

// readsInside: what a tool reads is in the session's folders, or is the
// CLI's own to read (core.OwnReader). A link is followed to where it leads.
// A search that names no folder is in the session's; a read that names no
// file could be of anything.
func (s *Session) readsInside(a core.ToolAction) bool {
	if a.Path == "" {
		return a.Kind == core.ActSearch
	}
	p := absPath(a.Path, s.rec.Workdir)
	if o, ok := s.ad().(core.OwnReader); ok && o.OwnRead(p) {
		return true
	}
	folders := []string{s.rec.Workdir}
	for _, f := range s.rec.Folders {
		folders = append(folders, f.Path)
	}
	// By its name first: only opening a path tells where it leads, and one on
	// another computer would be sent this account's sign-in.
	named := slices.ContainsFunc(folders, func(f string) bool { return inside(p, f) || inside(p, followed(f)) })
	if !named {
		return false
	}
	to := followed(p)
	return slices.ContainsFunc(folders, func(f string) bool { return inside(to, followed(f)) })
}

// followed is a path with its links followed, as far as it exists. What's
// there but can't be opened counts as being elsewhere.
func followed(p string) string {
	p = filepath.Clean(p)
	r, err := realPath(p)
	switch dir := filepath.Dir(p); {
	case err == nil:
		return filepath.ToSlash(r)
	case !errors.Is(err, fs.ErrNotExist):
		return ""
	case dir == p:
		return filepath.ToSlash(p)
	default:
		return strings.TrimSuffix(followed(dir), "/") + "/" + filepath.Base(p)
	}
}
