package app

import (
	"testing"
	"testing/synctest"

	"github.com/harvey-withington/uncli/app/internal/store"
)

// A page being summarised for one device isn't summarised again for
// another that asks meanwhile: both get the one summary.
func TestSummariesShared(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &Service{}
		finish := make(chan struct{})
		go s.summaries.Do("p", func() (any, error) {
			<-finish
			return store.Page{ID: "p", Question: "shared"}, nil
		})
		synctest.Wait()
		var got store.Page
		var err error
		go func() { got, err = s.SummarisePage(t.Context(), "s", "p", []string{"# Bread"}) }()
		synctest.Wait()
		close(finish)
		synctest.Wait()
		if err != nil || got.Question != "shared" {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
}
