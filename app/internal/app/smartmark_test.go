package app

import (
	"context"
	"slices"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/smartmark"
)

// Smart Bookmark is off to start with, the default kinds ticked; a paired
// device sets it and summaries through calls of their own, which change
// nothing else and refuse what isn't a setting.
func TestReadingPreferences(t *testing.T) {
	s := newTestService(t)
	if got := s.Preferences().SmartBookmark; got.On || !slices.Equal(got.Kinds, smartmark.DefaultKinds) {
		t.Errorf("default = %+v", got)
	}
	a := NewAPI(s, context.Background)
	p, err := a.SetSmartBookmark(smartmark.Settings{On: true, Kinds: []string{"tables", "steps"}})
	if err != nil || !p.SmartBookmark.On || !slices.Equal(p.SmartBookmark.Kinds, []string{"steps", "tables"}) {
		t.Errorf("SetSmartBookmark = %+v, %v", p.SmartBookmark, err)
	}
	if _, err := a.SetSmartBookmark(smartmark.Settings{On: true, Kinds: []string{"nope"}}); err == nil {
		t.Error("took an unknown kind")
	}
	if p, err := a.SetAutoSummary(SummaryLong); err != nil || p.AutoSummary != SummaryLong || !p.SmartBookmark.On {
		t.Errorf("SetAutoSummary = %q %+v, %v", p.AutoSummary, p.SmartBookmark, err)
	}
	if _, err := a.SetAutoSummary("sometimes"); err == nil {
		t.Error("took an unknown summary setting")
	}
	if got := s.Preferences(); got.AutoSummary != SummaryLong || !slices.Equal(got.SmartBookmark.Kinds, []string{"steps", "tables"}) {
		t.Errorf("saved = %q %+v", got.AutoSummary, got.SmartBookmark)
	}
}
