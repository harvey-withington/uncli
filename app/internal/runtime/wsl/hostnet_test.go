package wsl

import (
	"context"
	"encoding/pem"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The names Windows keeps on its loopback go to the distro, without
// localhost's own, comments or anything that isn't a host name.
func TestLoopbackNames(t *testing.T) {
	hosts := `# Copyright (c) Microsoft Corp.
127.0.0.1       localhost
::1             localhost ip6-localhost
127.0.0.1 arc.code.cubewisecloud.com pulse.code.cubewisecloud.com # Caddy
127.0.0.1	Arc.Code.CubewiseCloud.com.
::1 v6only.test
127.0.1.1 other-loopback.test
::ffff:127.0.0.1 mapped.test
192.168.1.5 nas.home
# 127.0.0.1 commented.test
127.0.0.1 bad;name $(id) a..b
127.0.0.1
`
	got := loopbackNames([]byte(hosts))
	want := []string{"arc.code.cubewisecloud.com", "mapped.test", "other-loopback.test", "pulse.code.cubewisecloud.com", "v6only.test"}
	if !slices.Equal(got, want) {
		t.Errorf("names = %q, want %q", got, want)
	}
	if got := loopbackNames([]byte("\xef\xbb\xbf127.0.0.1 first.test\r\n")); !slices.Equal(got, []string{"first.test"}) {
		t.Errorf("a file saved with a byte-order mark and CRLF gives %q", got)
	}
	if loopbackNames(nil) != nil {
		t.Error("no hosts file gives names")
	}
}

// The names and certificates go in as root, once while the keeper holds
// the distro up, and again once it has started again.
func TestHostNetOncePerStart(t *testing.T) {
	var calls [][]string
	var input string
	r := &Runtime{Distro: "uncli-dev", keeper: held{}, run: func(_ context.Context, stdin io.Reader, args ...string) ([]byte, error) {
		b, _ := io.ReadAll(stdin)
		input = string(b)
		calls = append(calls, args)
		return nil, nil
	}}
	for range 2 {
		if err := r.hostNet(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(calls) != 1 {
		t.Fatalf("ran %d times", len(calls))
	}
	line := strings.Join(calls[0], " ")
	for _, want := range []string{"--distribution uncli-dev --user root --exec sh -c", "update-ca-certificates", "/etc/hosts", "/etc/profile.d/uncli-ca.sh"} {
		if !strings.Contains(line, want) {
			t.Errorf("lacks %q: %s", want, line)
		}
	}
	// The names go in on the input, ended by --, before the certificates.
	names, certs, ok := strings.Cut(input, "--\n")
	if !ok || strings.Contains(names, "BEGIN") || runtime.GOOS == "windows" && !strings.HasPrefix(certs, "-----BEGIN CERTIFICATE-----") {
		t.Errorf("input = %.200q", input)
	}
	r.mu.Lock()
	r.netDone = false // as keepRunning leaves it for a new keeper
	r.mu.Unlock()
	if err := r.hostNet(context.Background()); err != nil || len(calls) != 2 {
		t.Errorf("after a restart: %d runs, %v", len(calls), err)
	}
}

// Windows' trusted authorities come out as PEM certificates, each once.
func TestWindowsRoots(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	b, err := windowsRoots()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for {
		var blk *pem.Block
		if blk, b = pem.Decode(b); blk == nil {
			break
		}
		if blk.Type != "CERTIFICATE" || seen[string(blk.Bytes)] {
			t.Fatalf("block %s, repeated %v", blk.Type, seen[string(blk.Bytes)])
		}
		seen[string(blk.Bytes)] = true
	}
	if len(seen) == 0 || len(strings.TrimSpace(string(b))) > 0 {
		t.Errorf("%d certificates, %d bytes left over", len(seen), len(b))
	}
}
