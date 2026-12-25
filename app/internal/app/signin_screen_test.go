package app

import (
	"context"
	"strings"
	"testing"
	"time"
)

// readUntil reads a sign-in's terminal until it has drawn want, or ended.
func readUntil(t *testing.T, svc *Service, key, owner, want string) (string, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	seen, from := "", 0
	for {
		o, err := svc.ReadSignInTerminal(ctx, key, owner, from)
		if err != nil {
			t.Fatalf("read: %v, after %q", err, seen)
		}
		seen, from = seen+string(o.Data), o.Next
		if o.Ended || (want != "" && strings.Contains(seen, want)) {
			return seen, o.Ended
		}
	}
}

// A paired phone signs a CLI in in a terminal it shows: what the CLI draws
// is that phone's alone, what's typed reaches it, and this PC says who
// opened it (decision 0056).
func TestSignInTerminalFromADevice(t *testing.T) {
	svc, _, n := signInService(t)
	ctx := context.Background()
	key, err := svc.StartSignInTerminal(ctx, "antigravity", "phone", "Pixel", 50, 20)
	if err != nil {
		t.Fatal(err)
	}
	if seen, _ := readUntil(t, svc, key, "phone", "https://accounts.google.com"); !strings.Contains(seen, "https://accounts.google.com") {
		t.Fatalf("drew %q", seen)
	}
	if _, err := svc.ReadSignInTerminal(ctx, key, "tablet", 0); err == nil {
		t.Error("another device read it")
	}
	if err := svc.WriteSignInTerminal(key, "tablet", "x"); err == nil {
		t.Error("another device typed in it")
	}
	svc.CloseSignInTerminal(key, "tablet") // nor can it close it
	if err := svc.ResizeSignInTerminal(key, "phone", 60, 24); err != nil {
		t.Error(err)
	}
	if err := svc.WriteSignInTerminal(key, "phone", "good\r"); err != nil {
		t.Fatal(err)
	}
	if _, ended := readUntil(t, svc, key, "phone", ""); !ended {
		t.Error("didn't end")
	}
	if st := svc.ProviderStatus(ctx, "antigravity", true); !st.LoggedIn {
		t.Errorf("not signed in: %+v", st)
	}
	if got := n.first(); len(got) == 0 || got[0] != "Pixel opened Antigravity CLI's sign-in on this PC." {
		t.Errorf("notes = %q", got)
	}
	svc.CloseSignInTerminal(key, "phone")
	if _, err := svc.ReadSignInTerminal(ctx, key, "phone", 0); err == nil {
		t.Error("still there once closed")
	}
}

// One nobody reads any more is ended, and so is one its device replaces.
func TestSignInTerminalLeft(t *testing.T) {
	was := screenIdle
	screenIdle = 1500 * time.Millisecond
	t.Cleanup(func() { screenIdle = was })
	svc, _, _ := signInService(t)
	ctx := context.Background()
	first, err := svc.StartSignInTerminal(ctx, "antigravity", "phone", "Pixel", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.StartSignInTerminal(ctx, "antigravity", "phone", "Pixel", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.WriteSignInTerminal(first, "phone", "x"); err == nil {
		t.Error("the replaced one is still there")
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if _, err := svc.screen(second, "phone"); err != nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("still there with nobody reading")
		}
	}
}

// What was dropped is said, so the screen is drawn afresh; reading again
// from the same place gives the same again.
func TestSignInTerminalSince(t *testing.T) {
	x := &signInScreen{out: []byte("cdef"), base: 2, more: make(chan struct{})}
	for _, c := range []struct {
		from  int
		data  string
		reset bool
	}{{0, "cdef", true}, {2, "cdef", false}, {4, "ef", false}, {4, "ef", false}, {6, "", false}, {9, "cdef", true}, {-1, "cdef", true}} {
		if o, _ := x.since(c.from); string(o.Data) != c.data || o.Reset != c.reset || o.Next != 6 {
			t.Errorf("since(%d) = %q, %+v", c.from, o.Data, o)
		}
	}
}
