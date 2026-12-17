package session

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

// Text the agent writes between tool calls is on the page as soon as it
// comes, while the tools after it still run (an approval link the user must
// open while the agent waits), and stays there, once, after the turn ends,
// with the text before the first tool and after the last (fixture
// text-between-tools: echo, a sentence with a link, two sleeps, "Done.").
func TestTextBetweenToolCalls(t *testing.T) {
	h := newHarness(t, "text-between-tools")
	turn := h.rt.turns[0]
	lines := bytes.SplitAfter(turn, []byte("\n"))
	// Up to the first sleep, before its result (the model may start the
	// second with it or after it).
	cut := 0
	for i, l := range lines {
		if bytes.Contains(l, []byte(`"type":"tool_use"`)) && bytes.Contains(l, []byte(`"sleep `)) && bytes.HasPrefix(l, []byte(`{"type":"assistant"`)) {
			cut = i + 1
			break
		}
	}
	if cut == 0 {
		t.Fatal("the fixture has no sleep")
	}
	h.rt.turns[0] = bytes.Join(lines[:cut], nil)
	v, _ := h.m.Create("code", t.TempDir(), "haiku")
	if err := h.m.Send(context.Background(), v.ID, "go"); err != nil {
		t.Fatal(err)
	}
	const link = "https://example.com/approve/42"
	s, _ := h.m.get(v.ID)
	deadline := time.Now().Add(5 * time.Second)
	for {
		pages, _ := h.m.Pages(v.ID)
		if p := pages[len(pages)-1]; strings.Contains(p.AnswerMD, link) && len(p.Trace) == 2 {
			running := 0
			for _, it := range p.Trace {
				if !it.Done {
					running++
				}
			}
			if p.Status != "open" || running != 1 || s.View().State != RunningTools {
				t.Errorf("while the sleeps run: status %s, %d running, state %s", p.Status, running, s.View().State)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the text never reached the open page: %+v", pages[len(pages)-1])
		}
		time.Sleep(5 * time.Millisecond)
	}

	// The rest of the turn: the sleeps finish, the closing text, the result.
	s.mu.Lock()
	p := h.rt.procs[0]
	s.mu.Unlock()
	if _, err := p.outW.Write(bytes.Join(lines[cut:], nil)); err != nil {
		t.Fatal(err)
	}
	pages := h.waitIdle(v.ID)
	got := pages[len(pages)-1]
	want := "Please approve at " + link + " before I continue.\n\n" + recordedResults(t, "text-between-tools")[0].Text
	if got.Status != "done" || got.AnswerMD != want {
		t.Errorf("after the turn: status %s, answer %q, want %q", got.Status, got.AnswerMD, want)
	}
}
