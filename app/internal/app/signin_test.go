package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// signInService has the Antigravity CLI (a code pasted back) and a Grok
// plugin (a code approved), both played by fakeCLI and signed out.
func signInService(t *testing.T) (svc *Service, dir string, n *notes) {
	t.Helper()
	dir = t.TempDir()
	t.Setenv(fakeCLIEnv, dir)
	t.Setenv("UNCLI_AGY_BIN", os.Args[0])
	text, err := os.ReadFile("../../testdata/providers/grok/provider.yaml")
	if err != nil {
		t.Fatal(err)
	}
	svc = pluginService(t, t.TempDir(), map[string]string{"grok": string(text)})
	p, _ := providerNamed(svc, "grok")
	if p.Plugin == nil || p.Plugin.Error != "" {
		t.Fatalf("grok = %+v", p)
	}
	if err := svc.EnablePlugin("grok", p.Plugin.Hash); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store.SetSetting(cliPathKey("grok"), os.Args[0]); err != nil {
		t.Fatal(err)
	}
	n = &notes{}
	svc.notifier = n
	return svc, dir, n
}

func (n *notes) bodies() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []string
	for _, x := range n.shown {
		out = append(out, x.Body)
	}
	return out
}

// first waits for a notice: the one for a sign-in can come just after it's
// done, when the CLI's exit was noticed before its code's answer.
func (n *notes) first() []string {
	for deadline := time.Now().Add(5 * time.Second); len(n.bodies()) == 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	return n.bodies()
}

// ended waits for a sign-in to end by itself, as the page waiting for it does.
func ended(t *testing.T, svc *Service, id string) SignInState {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if st := svc.SignInProgress(context.Background(), id); !st.Waiting {
			return st
		}
	}
	t.Fatalf("%s's sign-in never ended", id)
	return SignInState{}
}

// A paired device signs a CLI in by pasting its code back, and this PC says
// who did (decision 0051).
func TestSignInWithACodeFromADevice(t *testing.T) {
	svc, _, n := signInService(t)
	ctx := context.Background()

	start, err := svc.StartSignIn(ctx, "antigravity", "TROPIX")
	if err != nil || start.Approve || start.URL != "https://accounts.google.com/o/oauth2/auth?client_id=test" {
		t.Fatalf("start = %+v, %v", start, err)
	}
	if st, err := svc.FinishSignIn(ctx, "antigravity", "bad"); err == nil || !strings.Contains(err.Error(), "invalid authorization code") || st.LoggedIn {
		t.Fatalf("a bad code: %+v, %v", st, err)
	}
	if got := n.bodies(); len(got) != 0 {
		t.Errorf("said %q for a sign-in that failed", got)
	}

	if _, err := svc.StartSignIn(ctx, "antigravity", "TROPIX"); err != nil {
		t.Fatal(err)
	}
	if st, err := svc.FinishSignIn(ctx, "antigravity", " good\n"); err != nil || !st.LoggedIn || len(st.Models) != 1 {
		t.Fatalf("a good code: %+v, %v", st, err)
	}
	if got := n.first(); len(got) != 1 || !strings.HasPrefix(got[0], "TROPIX signed Antigravity CLI in on this PC") {
		t.Errorf("notes = %q", got)
	}
}

// A CLI that asks for the code again, instead of ending, doesn't leave the
// user waiting.
func TestSignInCodeAskedForAgain(t *testing.T) {
	was := codeQuiet
	codeQuiet = 500 * time.Millisecond
	t.Cleanup(func() { codeQuiet = was })
	svc, _, _ := signInService(t)
	ctx := context.Background()
	if _, err := svc.StartSignIn(ctx, "antigravity", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.FinishSignIn(ctx, "antigravity", "part"); err == nil || !strings.Contains(err.Error(), "the full code") {
		t.Errorf("err = %v", err)
	}
	if svc.SignInProgress(ctx, "antigravity").Waiting {
		t.Error("still in progress")
	}
}

// One approved on its page ends by itself, whichever way it goes.
func TestSignInApprovedFromADevice(t *testing.T) {
	svc, dir, n := signInService(t)
	ctx := context.Background()
	answer := func(s string) {
		if err := os.WriteFile(filepath.Join(dir, "answer"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	start, err := svc.StartSignIn(ctx, "grok", "TROPIX")
	if err != nil || !start.Approve || start.Code != "ABCD-1234" || start.URL != "https://accounts.x.ai/device" {
		t.Fatalf("start = %+v, %v", start, err)
	}
	if !svc.SignInProgress(ctx, "grok").Waiting || svc.SignInProgress(ctx, "antigravity").Waiting {
		t.Error("only Grok's is waiting")
	}
	answer("refuse")
	if st := ended(t, svc, "grok"); st.Error == "" || st.Status.LoggedIn {
		t.Errorf("refused: %+v", st)
	}

	if err := os.Remove(filepath.Join(dir, "answer")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartSignIn(ctx, "grok", "TROPIX"); err != nil {
		t.Fatal(err)
	}
	answer("approve")
	if st := ended(t, svc, "grok"); st.Error != "" || !st.Status.LoggedIn {
		t.Errorf("approved: %+v", st)
	}
	if got := n.first(); len(got) != 1 || !strings.HasPrefix(got[0], "TROPIX signed Grok") {
		t.Errorf("notes = %q", got)
	}
}

// Stopped by the user, a sign-in leaves nothing running and no error; one on
// this PC isn't announced.
func TestStopSignIn(t *testing.T) {
	svc, dir, n := signInService(t)
	ctx := context.Background()
	if _, err := svc.StartSignIn(ctx, "grok", ""); err != nil {
		t.Fatal(err)
	}
	proc := svc.logins["grok"].proc
	svc.StopSignIn("grok")
	select {
	case <-proc.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("stopped, but its CLI still runs")
	}
	if st := svc.SignInProgress(ctx, "grok"); st.Waiting || st.Error != "" {
		t.Errorf("stopped: %+v", st)
	}

	if err := os.WriteFile(filepath.Join(dir, "answer"), []byte("approve"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartSignIn(ctx, "grok", ""); err != nil {
		t.Fatal(err)
	}
	if st := ended(t, svc, "grok"); !st.Status.LoggedIn {
		t.Errorf("approved here: %+v", st)
	}
	if got := n.bodies(); len(got) != 0 {
		t.Errorf("announced this PC's own sign-in: %q", got)
	}
}

// Signing in again fails when its CLI does, though the sign-in it had still
// works: Copilot's, when GitHub refused it a code.
func TestSignInAgainThatFails(t *testing.T) {
	svc, dir, n := signInService(t)
	for _, f := range []string{"signed-in", "down"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if start, err := svc.StartSignIn(context.Background(), "grok", "TROPIX"); err == nil {
		t.Errorf("start = %+v", start)
	}
	if got := n.bodies(); len(got) != 0 {
		t.Errorf("said %q for a sign-in that failed", got)
	}
}

// A CLI that signs in only in a terminal is refused before anything runs.
func TestStartSignInNeedsALink(t *testing.T) {
	svc, _, _ := signInService(t)
	for i := range svc.providers {
		svc.providers[i].SignIn = "elsewhere"
	}
	if _, err := svc.StartSignIn(context.Background(), "antigravity", "TROPIX"); err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Errorf("err = %v", err)
	}
}
