package session

import (
	"github.com/harvey-withington/uncli/app/internal/smartmark"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// smartBookmarkLocked bookmarks a page as it finishes when Smart Bookmark
// is on and the answer is the kind the user asked for (internal/smartmark),
// saying why. It runs once per page, as the turn closes, and never on a
// page the user bookmarked or unbookmarked while it was open, nor on one
// that failed or was stopped. Caller holds s.mu; the page is saved after.
func (s *Session) smartBookmarkLocked(p *store.Page) {
	get := s.m.d.SmartBookmark
	if get == nil || s.task != nil || p.Status != "done" || p.Bookmarked || s.userMarked {
		return
	}
	final := ""
	if s.finalAt > 0 && s.finalAt <= len(p.AnswerMD) {
		final = p.AnswerMD[s.finalAt:]
	}
	why := smartmark.Detect(smartmark.Page{
		Question: p.Question, Answer: p.AnswerMD, Final: final, ChangedFiles: len(p.TouchedFiles), Planned: s.planned,
	}, get())
	if why == "" {
		return
	}
	// A failed write only leaves the page unbookmarked, as it would be
	// without Smart Bookmark: nothing to tell the user.
	if ok, err := s.m.d.Store.SmartBookmark(p.ID, why); err == nil && ok {
		p.Bookmarked, p.BookmarkReason = true, why
	}
}
