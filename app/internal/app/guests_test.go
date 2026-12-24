package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harvey-withington/uncli/app/internal/runtime/wsl"
)

// Every provider says which containers its CLI runs in, and one that can't
// run in one is refused by name.
func TestProvidersInContainers(t *testing.T) {
	svc := editService(t)
	agy, _ := providerNamed(svc, "antigravity")
	if c := agy.Containers; c == nil || !slices.Equal(c.Systems, []string{wsl.Ubuntu}) || c.SignIn != "once" {
		t.Errorf("antigravity = %+v", c)
	}
	claude, _ := providerNamed(svc, "claude")
	if c := claude.Containers; c == nil || !slices.Equal(c.Systems, []string{wsl.Ubuntu, wsl.Alpine}) || c.SignIn != "own" {
		t.Errorf("claude = %+v", c)
	}
	g := guests{svc}
	if err := g.Problem("antigravity", "sandbox-ubuntu"); err != nil {
		t.Error(err)
	}
	if err := g.Problem("antigravity", "sandbox"); err == nil || !strings.Contains(err.Error(), "Antigravity CLI can't run in Sandbox (Alpine)") {
		t.Errorf("on Alpine: %v", err)
	}
	if err := g.Problem("claude", "sandbox"); err != nil {
		t.Error(err)
	}
}

// A sign-in for containers is copied to each session as its CLI starts, and
// back if the CLI renewed it; signing out takes every copy.
func TestGuestSignInFiles(t *testing.T) {
	svc := editService(t)
	x, err := svc.guest("antigravity", "sandbox-ubuntu")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.FromSlash(x.adapter.GuestSignIn().Files[0])
	account := filepath.Join(svc.guestAccountDir("antigravity"), f)
	write := func(path, text string, at time.Time) {
		t.Helper()
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(path, at, at)
	}
	read := func(path string) string { b, _ := os.ReadFile(path); return string(b) }
	start := func(id string) *guestState {
		t.Helper()
		st, err := svc.guestState(x, id)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.giveSignIn(); err != nil {
			t.Fatal(err)
		}
		return st
	}

	if _, err := start("s0").signIn(); err != wsl.ErrNoToken {
		t.Errorf("signed out: %v", err)
	}
	then := time.Now().Add(-time.Hour).Truncate(time.Second)
	write(account, "one", then)
	if !svc.containersInfo().SignIns["antigravity"] {
		t.Error("not said to be signed in")
	}
	a, b := start("a"), start("b")
	if _, err := a.signIn(); err != nil {
		t.Error(err)
	}
	inA, inB := filepath.Join(a.dir, f), filepath.Join(b.dir, f)
	if read(inA) != "one" || read(inB) != "one" {
		t.Fatalf("given %q and %q", read(inA), read(inB))
	}
	// Unchanged, it's left; renewed, it's kept; and an older session's
	// doesn't replace a newer one's.
	a.ended()
	if read(account) != "one" {
		t.Error("an unchanged sign-in replaced it")
	}
	write(inA, "two", then.Add(time.Minute))
	a.ended()
	write(inB, "three", then.Add(30*time.Second))
	b.ended()
	if read(account) != "two" {
		t.Errorf("kept %q", read(account))
	}
	c := start("c")
	if err := svc.SignOutGuests("antigravity"); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(c.dir, f), "four", time.Now())
	c.ended()
	if read(account) != "" || read(inA) != "" || svc.containersInfo().SignIns["antigravity"] {
		t.Error("signing out left the sign-in")
	}
	if start("a"); read(inA) != "" {
		t.Error("a session was given a sign-in after signing out")
	}
}
