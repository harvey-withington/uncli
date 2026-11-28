package session

import (
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/smartmark"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// Smart Bookmark bookmarks a finished page of a ticked kind as it closes,
// saying why, and leaves pages the user marked, failed pages and pages of
// other kinds alone.
func TestSmartBookmark(t *testing.T) {
	h := newHarness(t, "multi-turn-partial")
	v, _ := h.m.Create("chat", "", "")
	pages := h.send(v.ID, "Remember 42")
	s, _ := h.m.get(v.ID)
	settings := smartmark.Settings{On: true, Kinds: []string{smartmark.Steps, smartmark.Plan}}
	h.m.d.SmartBookmark = func() smartmark.Settings { return settings }
	steps := "1. Open it.\n2. Change it.\n3. Save it.\n\n" + strings.Repeat("word ", 50)

	closeAs := func(status, answer string, planned, userMarked bool) store.Page {
		t.Helper()
		_, _ = h.m.SetBookmark(v.ID, pages[0].ID, false)
		p := pages[0]
		p.Status, p.AnswerMD, p.Bookmarked, p.BookmarkReason = status, answer, false, ""
		s.mu.Lock()
		s.planned, s.userMarked = planned, userMarked
		s.smartBookmarkLocked(&p)
		s.mu.Unlock()
		saved, err := h.db.Page(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		if saved.Bookmarked != p.Bookmarked || saved.BookmarkReason != p.BookmarkReason {
			t.Errorf("stored %v %q, the open copy %v %q", saved.Bookmarked, saved.BookmarkReason, p.Bookmarked, p.BookmarkReason)
		}
		return saved
	}

	if p := closeAs("done", steps, false, false); !p.Bookmarked || p.BookmarkReason != "steps" {
		t.Errorf("steps: %v %q", p.Bookmarked, p.BookmarkReason)
	}
	if p := closeAs("done", "Here's the plan.", true, false); p.BookmarkReason != "plan" {
		t.Errorf("plan: %q", p.BookmarkReason)
	}
	if p := closeAs("done", steps, false, true); p.Bookmarked {
		t.Error("bookmarked a page the user unbookmarked while it was open")
	}
	if p := closeAs("error", steps, false, false); p.Bookmarked {
		t.Error("bookmarked a failed page")
	}
	if p := closeAs("done", "| a | b |\n|---|---|\n\n"+strings.Repeat("word ", 50), false, false); p.Bookmarked {
		t.Error("bookmarked a table with tables unticked")
	}
	// A turn that changed files and ends with a report after its progress
	// notes: judged on the last text block, it's left alone.
	report := "Done. I've changed three files:\n\n1. a.go\n2. b.go\n3. c.go\n\n" + strings.Repeat("word ", 50)
	_, _ = h.m.SetBookmark(v.ID, pages[0].ID, false)
	p := pages[0]
	p.Status, p.AnswerMD, p.Bookmarked = "done", "Checking the tests first.\n\n"+report, false
	p.TouchedFiles = []store.TouchedFile{{Path: "a.go", How: "edit"}}
	s.mu.Lock()
	s.planned, s.userMarked, s.finalAt = false, false, len("Checking the tests first.\n\n")
	s.smartBookmarkLocked(&p)
	s.mu.Unlock()
	if p.Bookmarked {
		t.Errorf("bookmarked a report of finished work as %q", p.BookmarkReason)
	}

	settings.On = false
	if p := closeAs("done", steps, false, false); p.Bookmarked {
		t.Error("bookmarked with Smart Bookmark off")
	}

	// The user's own bookmark carries no reason.
	settings.On = true
	closeAs("done", steps, false, false)
	if p, _ := h.m.SetBookmark(v.ID, pages[0].ID, true); !p.Bookmarked || p.BookmarkReason != "" {
		t.Errorf("the user's bookmark: %v %q", p.Bookmarked, p.BookmarkReason)
	}
}

// An answer that comes before the CLI's stream shows its tool use keeps
// its marks until the tool use is added to the trace.
func TestMarksBeforeTheToolUse(t *testing.T) {
	h := newHarness(t, "multi-turn-partial")
	v, _ := h.m.Create("chat", "", "")
	s, _ := h.m.get(v.ID)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.page = &store.Page{ID: "early-p", SessionID: v.ID, Seq: 99, Status: "open"}
	s.markApprovedLocked("tu-1", "you", nil)
	s.markDeviceLocked("tu-1", "phone")
	s.markDeniedLocked("tu-2", nil)
	s.page.Trace = append(s.page.Trace, store.TraceItem{ID: "tu-1", Name: "write_file"})
	s.applyMarksLocked()
	s.page.Trace = append(s.page.Trace, store.TraceItem{ID: "tu-3", Name: "read_file"})
	s.applyMarksLocked()
	if it := s.page.Trace[0]; it.Approved != "you" || it.Device != "phone" || it.Denied {
		t.Errorf("tu-1 = %+v", it)
	}
	if it := s.page.Trace[1]; it.Approved != "" || it.Denied {
		t.Errorf("a mark went to another tool use: %+v", it)
	}
	if len(s.earlyMarks) != 1 || len(s.earlyMarks["tu-2"]) != 1 {
		t.Errorf("waiting marks = %v", s.earlyMarks)
	}
	s.page = nil
}
