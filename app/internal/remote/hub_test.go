package remote

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/store"
)

func seqs(evs []Event) []uint64 {
	out := []uint64{}
	for _, e := range evs {
		out = append(out, e.Seq)
	}
	return out
}

func TestHubResumes(t *testing.T) {
	h := NewHub()
	first, c := h.Subscribe("d1", "")
	if !c.Reload {
		t.Error("a new client should load state first")
	}
	h.Unsubscribe(first)
	h.Emit("session:changed", map[string]string{"id": "a"})
	h.Emit("page:changed", map[string]string{"id": "p"})
	h.Emit("notify:open", "a") // the window's own: never sent
	h.Emit("session:event", map[string]int{"n": 3})

	// Caught up after the first event: gets the next two, in order.
	sub, c := h.Subscribe("d1", c.Cursor[:len(c.Cursor)-1]+"1")
	if c.Reload || len(c.Missed) != 2 || c.Missed[0].Name != "page:changed" || c.Missed[1].Seq != 3 {
		t.Fatalf("catch-up = %+v", c)
	}
	// The cursor stays the client's own until it has read the missed events
	// (each carries its own), so a drop partway through them loses none.
	if c.Cursor != h.epoch+":1" {
		t.Errorf("cursor = %q", c.Cursor)
	}
	h.Emit("cli:status", map[string]bool{"ok": true})
	if ev := <-sub.C; ev.Seq != 4 || ev.Name != "cli:status" || string(ev.Data) != `{"ok":true}` {
		t.Errorf("live event = %+v", ev)
	}
	h.Unsubscribe(sub)

	// Up to date: nothing missed, no reload.
	if _, c := h.Subscribe("d1", h.epoch+":4"); c.Reload || len(c.Missed) != 0 || c.Cursor != h.epoch+":4" {
		t.Errorf("up to date = %+v", c)
	}
	// Reloading: it resumes from the latest, its state fetched afresh.
	if _, c := h.Subscribe("d1", ""); !c.Reload || c.Cursor != h.epoch+":4" {
		t.Errorf("reload = %+v", c)
	}
	// Another run of UNCLI, or a number from the future: reload.
	for _, cur := range []string{"other:2", h.epoch + ":99", "garbage"} {
		if _, c := h.Subscribe("d1", cur); !c.Reload {
			t.Errorf("%q didn't reload", cur)
		}
	}
}

func TestHubReloadsWhenEventsAreGone(t *testing.T) {
	h := NewHub()
	for i := 0; i < keepEvents+10; i++ {
		h.Emit("session:event", i)
	}
	if _, c := h.Subscribe("d", h.epoch+":5"); !c.Reload {
		t.Error("events no longer held should mean a reload")
	}
	last := strconv.Itoa(keepEvents + 5)
	if _, c := h.Subscribe("d", h.epoch+":"+last); c.Reload || len(c.Missed) != 5 {
		t.Errorf("recent catch-up = reload %v, %v", c.Reload, seqs(c.Missed))
	}
}

func TestHubDropsSlowAndRevokedClients(t *testing.T) {
	h := NewHub()
	slow, _ := h.Subscribe("slow", "")
	other, _ := h.Subscribe("other", "")
	for i := 0; i < subBuffer+1; i++ {
		h.Emit("session:event", i)
		if i < subBuffer {
			<-other.C
		}
	}
	select {
	case <-slow.Done():
	default:
		t.Error("a client that fell behind wasn't dropped")
	}
	select {
	case <-other.Done():
		t.Error("a client keeping up was dropped")
	default:
	}
	h.CloseDevice("other")
	select {
	case <-other.Done():
	default:
		t.Error("revoking didn't end the device's stream")
	}
}

// A page goes with the tail of its trace that changed since it was last
// sent; a client that doesn't read tails gets the whole trace.
func TestHubSendsTraceTails(t *testing.T) {
	h := NewHub()
	sub, _ := h.Subscribe("d1", "")
	defer h.Unsubscribe(sub)
	item := func(id string, done bool) store.TraceItem { return store.TraceItem{ID: id, Name: "Bash", Done: done} }
	type wire struct {
		Trace     []store.TraceItem `json:"trace"`
		TraceFrom *int              `json:"traceFrom"`
		Answer    string            `json:"answerMd"`
	}
	send := func(status string, items ...store.TraceItem) (Event, wire) {
		h.Emit(app.EvtPage, store.Page{ID: "p1", SessionID: "s1", Status: status, AnswerMD: "hi", Trace: items})
		ev := <-sub.C
		var w wire
		if err := json.Unmarshal(ev.Data, &w); err != nil {
			t.Fatal(err)
		}
		return ev, w
	}
	ids := func(w wire) []string {
		out := []string{}
		for _, it := range w.Trace {
			out = append(out, it.ID)
		}
		return out
	}

	if _, w := send("open", item("a", false)); *w.TraceFrom != 0 || !slices.Equal(ids(w), []string{"a"}) || w.Answer != "hi" {
		t.Errorf("first = %+v", w)
	}
	// a finishes and b starts: from a on.
	if _, w := send("open", item("a", true), item("b", false)); *w.TraceFrom != 0 || len(w.Trace) != 2 {
		t.Errorf("a done = %+v", w)
	}
	// c starts: only c.
	ev, w := send("open", item("a", true), item("b", false), item("c", false))
	if *w.TraceFrom != 2 || !slices.Equal(ids(w), []string{"c"}) {
		t.Errorf("c started = %+v", w)
	}
	// An older client gets the whole trace, without traceFrom.
	var old wire
	_ = json.Unmarshal(h.Wire(ev, false), &old)
	if old.TraceFrom != nil || !slices.Equal(ids(old), []string{"a", "b", "c"}) || old.Answer != "hi" {
		t.Errorf("whole = %+v", old)
	}
	if string(h.Wire(ev, true)) != string(ev.Data) {
		t.Error("a client reading tails gets the event as kept")
	}
	// Nothing changed in the trace: an empty tail.
	if _, w := send("open", item("a", true), item("b", false), item("c", false)); *w.TraceFrom != 3 || len(w.Trace) != 0 {
		t.Errorf("unchanged = %+v", w)
	}
	// The turn ends: the whole trace once, then tails again.
	if _, w := send("done", item("a", true), item("b", true), item("c", true)); *w.TraceFrom != 0 || len(w.Trace) != 3 {
		t.Errorf("done = %+v", w)
	}
	if _, w := send("done", item("a", true), item("b", true), item("c", true)); *w.TraceFrom != 3 {
		t.Errorf("bookmarked after = %+v", w)
	}
	// Other events go as they are.
	h.Emit("session:changed", map[string]string{"id": "s1"})
	if ev := <-sub.C; string(h.Wire(ev, false)) != `{"id":"s1"}` {
		t.Errorf("other = %s", h.Wire(ev, false))
	}
}

// The hub remembers the traces of the pages sent lately, not every page.
func TestHubForgetsOldTraces(t *testing.T) {
	h := NewHub()
	for i := range keepTraces + 5 {
		h.Emit(app.EvtPage, store.Page{ID: "p" + strconv.Itoa(i), Status: "open"})
	}
	if len(h.traces) != keepTraces || len(h.recent) != keepTraces || h.recent[0] != "p5" {
		t.Errorf("remembered %d, %d, first %q", len(h.traces), len(h.recent), h.recent[0])
	}
}
