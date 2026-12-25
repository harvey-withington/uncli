package remote

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/store"
)

// The hub numbers every event the app emits and keeps the latest ones, so
// a client that loses its connection (a phone going to sleep) asks for
// what came after the last number it saw and gets exactly that, or, when
// the hub no longer holds them or restarted since, a reload marker that
// sends it back to fetching state afresh (decision 0021). One sequence
// covers all events: a session's events are in order within it, and one
// number is all a client has to remember.

// Event is one numbered event as it goes on the wire.
type Event struct {
	Seq  uint64          `json:"seq"`
	Name string          `json:"name"`
	Data json.RawMessage `json:"data"`
	page string          // a page event's page: its Data holds only the trace's tail
	to   string          // the one device it's for; "" is every client
}

// Limits on what the hub keeps for clients catching up.
const (
	keepEvents = 8192
	keepBytes  = 16 << 20
	subBuffer  = 512 // events queued for a slow client before it's dropped (it resumes from the backlog)
	keepTraces = 32  // pages whose trace the hub remembers, to send what changed
)

// A page is sent again each time its turn uses a tool, and a long turn's
// trace runs to thousands of items and megabytes: sent whole each time, a
// phone fell behind for good and its history never loaded. So a page
// event carries only the trace from the first item that changed since the
// page was last sent, and "traceFrom" says where that is; the hub keeps
// the trace last sent of the pages that changed lately to compare against.
// A page whose turn ends goes whole once: a client that fetched the pages
// partway through the turn may hold older copies of items not sent since.
// sentPage is a page as last sent: its status and each trace item's JSON.
type sentPage struct {
	status string
	items  []json.RawMessage
}

type pageTail struct {
	store.Page
	Trace     []json.RawMessage `json:"trace"`
	TraceFrom int               `json:"traceFrom"`
}

// localOnly are events only this machine's window acts on.
var localOnly = map[string]bool{"notify:open": true}

type Hub struct {
	epoch string // changes each time UNCLI starts: older numbers mean nothing

	mu     sync.Mutex
	seq    uint64
	ring   []Event
	bytes  int
	subs   map[*Subscription]bool
	traces map[string]sentPage // by page id
	recent []string            // those pages, least recently sent first
}

// Subscription is one client's live stream.
type Subscription struct {
	Device string
	C      chan Event
	done   chan struct{}
	once   sync.Once
}

// Done is closed when the subscription ends: the client was too slow, its
// device was revoked or the hub closed it.
func (s *Subscription) Done() <-chan struct{} { return s.done }

func (s *Subscription) end() { s.once.Do(func() { close(s.done) }) }

func NewHub() *Hub {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return &Hub{epoch: hex.EncodeToString(b[:]), subs: map[*Subscription]bool{}, traces: map[string]sentPage{}}
}

// Emit numbers an event and hands it to every client; the app's Emitter.
func (h *Hub) Emit(name string, data any) {
	if localOnly[name] {
		return
	}
	if p, ok := data.(store.Page); ok && name == app.EvtPage {
		h.emitPage(p)
		return
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.addLocked(Event{Name: name, Data: raw})
}

// EmitTo is Emit for one device only.
func (h *Hub) EmitTo(device, name string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.addLocked(Event{Name: name, Data: raw, to: device})
}

// emitPage sends a page with the tail of its trace that changed.
func (h *Hub) emitPage(p store.Page) {
	items := make([]json.RawMessage, len(p.Trace))
	for i, it := range p.Trace {
		raw, err := json.Marshal(it)
		if err != nil {
			return
		}
		items[i] = raw
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	from := 0
	if prev, ok := h.traces[p.ID]; ok && prev.status == p.Status {
		for from < len(prev.items) && from < len(items) && bytes.Equal(prev.items[from], items[from]) {
			from++
		}
	}
	raw, err := json.Marshal(pageTail{Page: p, Trace: items[from:], TraceFrom: from})
	if err != nil {
		return
	}
	h.rememberLocked(p.ID, sentPage{p.Status, items})
	h.addLocked(Event{Name: app.EvtPage, Data: raw, page: p.ID})
}

// rememberLocked keeps a page's trace as sent, forgetting the page sent
// longest ago past keepTraces (sent again, it goes whole).
func (h *Hub) rememberLocked(page string, sent sentPage) {
	if i := slices.Index(h.recent, page); i >= 0 {
		h.recent = slices.Delete(h.recent, i, i+1)
	} else if len(h.recent) >= keepTraces {
		delete(h.traces, h.recent[0])
		h.recent = h.recent[1:]
	}
	h.recent = append(h.recent, page)
	h.traces[page] = sent
}

// Wire is an event's data for a client: as kept for one that reads trace
// tails, and with the page's whole trace (as last sent) for one that
// doesn't, an older client. A page forgotten since goes as kept.
func (h *Hub) Wire(ev Event, tails bool) json.RawMessage {
	if tails || ev.page == "" {
		return ev.Data
	}
	h.mu.Lock()
	sent, ok := h.traces[ev.page]
	h.mu.Unlock()
	var m map[string]json.RawMessage
	if !ok || json.Unmarshal(ev.Data, &m) != nil {
		return ev.Data
	}
	delete(m, "traceFrom")
	m["trace"], _ = json.Marshal(sent.items)
	raw, err := json.Marshal(m)
	if err != nil {
		return ev.Data
	}
	return raw
}

// addLocked numbers an event, keeps it and hands it to every client.
func (h *Hub) addLocked(ev Event) {
	h.seq++
	ev.Seq = h.seq
	h.ring = append(h.ring, ev)
	h.bytes += len(ev.Data)
	for len(h.ring) > keepEvents || (h.bytes > keepBytes && len(h.ring) > 1) {
		h.bytes -= len(h.ring[0].Data)
		h.ring = h.ring[1:]
	}
	for s := range h.subs {
		if ev.to != "" && ev.to != s.Device {
			continue
		}
		select {
		case s.C <- ev:
		default: // too far behind: drop it, and it catches up from the ring
			delete(h.subs, s)
			s.end()
		}
	}
}

func (h *Hub) cursorLocked(seq uint64) string { return h.epoch + ":" + strconv.FormatUint(seq, 10) }

// Catchup is what a client gets on (re)connecting: the events it missed,
// or Reload when it must fetch state afresh (a new client, an unknown
// epoch, or missed events the hub no longer holds); and the cursor to
// resume from if no event follows. That is the client's own cursor while
// it still has missed events to read, so a connection that drops partway
// through them resumes where it stopped; after a reload, the latest.
type Catchup struct {
	Missed []Event
	Reload bool
	Cursor string
}

// Subscribe starts a stream for a device after cursor ("" for a new
// client).
func (h *Hub) Subscribe(device, cursor string) (*Subscription, Catchup) {
	h.mu.Lock()
	defer h.mu.Unlock()
	sub := &Subscription{Device: device, C: make(chan Event, subBuffer), done: make(chan struct{})}
	h.subs[sub] = true
	c := Catchup{Cursor: h.cursorLocked(h.seq)}
	after, ok := h.parseLocked(cursor)
	switch {
	case !ok:
		c.Reload = true
	case after == h.seq:
	case len(h.ring) == 0 || h.ring[0].Seq > after+1:
		c.Reload = true
	default:
		for _, ev := range h.ring[after+1-h.ring[0].Seq:] {
			if ev.to == "" || ev.to == device {
				c.Missed = append(c.Missed, ev)
			}
		}
		c.Cursor = h.cursorLocked(after)
	}
	return sub, c
}

// CursorOf is the cursor of an event.
func (h *Hub) CursorOf(ev Event) string { return h.epoch + ":" + strconv.FormatUint(ev.Seq, 10) }

func (h *Hub) parseLocked(cursor string) (uint64, bool) {
	epoch, n, ok := strings.Cut(cursor, ":")
	if !ok || epoch != h.epoch {
		return 0, false
	}
	seq, err := strconv.ParseUint(n, 10, 64)
	if err != nil || seq > h.seq {
		return 0, false
	}
	return seq, true
}

// Unsubscribe ends a stream.
func (h *Hub) Unsubscribe(s *Subscription) {
	h.mu.Lock()
	delete(h.subs, s)
	h.mu.Unlock()
	s.end()
}

// CloseDevice ends every stream of a device (it was revoked).
func (h *Hub) CloseDevice(device string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if s.Device == device {
			delete(h.subs, s)
			s.end()
		}
	}
}

// CloseAll ends every stream (remote access turned off).
func (h *Hub) CloseAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		delete(h.subs, s)
		s.end()
	}
}
