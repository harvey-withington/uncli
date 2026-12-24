package app

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeCLIEnv makes this test binary stand in for any provider's CLI, as far
// as signing in goes; its value is the folder it keeps its sign-in in.
const fakeCLIEnv = "UNCLI_TEST_FAKE_CLI"

// Tests never touch the user's credential store.
func TestMain(m *testing.M) {
	if dir := os.Getenv(fakeCLIEnv); dir != "" && len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-test.") {
		os.Exit(fakeCLI(dir, os.Args[1:]))
	}
	keyring = &memSecrets{}
	os.Exit(m.Run())
}

// fakeCLI signs in the ways the real ones do: a code pasted back (the
// Antigravity CLI's login --no-browser), or a code approved on a page
// (Grok's login --device-auth), which the test does by writing a file.
func fakeCLI(dir string, args []string) int {
	signed := filepath.Join(dir, "signed-in")
	signIn := func() int {
		if err := os.WriteFile(signed, nil, 0o600); err != nil {
			return 1
		}
		return 0
	}
	switch {
	case slices.Contains(args, "models"):
		if _, err := os.Stat(signed); err != nil {
			fmt.Println("You are not authenticated.")
			return 1
		}
		fmt.Println("large-1\tLarge 1")
		return 0
	case slices.Contains(args, "--no-browser"):
		fmt.Println("https://accounts.google.com/o/oauth2/auth?client_id=test")
		fmt.Println("Paste the authorization code (or full callback URL) and press Enter:")
		in := bufio.NewReader(os.Stdin)
		code, _ := in.ReadString('\n')
		if strings.TrimSpace(code) == "part" { // asks again, as Claude Code does
			fmt.Println("That doesn't look like the full code.")
			code, _ = in.ReadString('\n')
		}
		if strings.TrimSpace(code) == "good" {
			return signIn()
		}
		fmt.Println("invalid authorization code")
		return 1
	case slices.Contains(args, "--device-auth"):
		if _, err := os.Stat(filepath.Join(dir, "down")); err == nil {
			fmt.Println("Login failed: Bad Request")
			return 1
		}
		fmt.Println("Open https://accounts.x.ai/device and approve ABCD-1234")
		for range 600 {
			if b, err := os.ReadFile(filepath.Join(dir, "answer")); err == nil && len(b) > 0 {
				if string(b) == "approve" {
					return signIn()
				}
				return 1
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	return 1
}
