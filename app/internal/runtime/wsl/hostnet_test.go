package wsl

import (
	"context"
	"encoding/pem"
	"errors"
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

// The network mode, names and certificates go in as root before each CLI
// start, so a changed setting applies at the next one.
func TestHostNetEachStart(t *testing.T) {
	var calls [][]string
	var input string
	fail := false
	r := &Runtime{Distro: "uncli-dev", keeper: held{}, run: func(_ context.Context, stdin io.Reader, args ...string) ([]byte, error) {
		b, _ := io.ReadAll(stdin)
		input = string(b)
		calls = append(calls, args)
		if fail {
			return nil, errors.New("apk: no network")
		}
		return nil, nil
	}}
	if err := r.hostNet(context.Background()); err != nil {
		t.Fatal(err)
	}
	line := strings.Join(calls[0], " ")
	for _, want := range []string{"--distribution uncli-dev --user root --exec sh -c", "update-ca-certificates", "/etc/hosts", "/etc/profile.d/uncli-ca.sh", "--gid-owner"} {
		if !strings.Contains(line, want) {
			t.Errorf("lacks %q: %s", want, line)
		}
	}
	if c := calls[0]; c[len(c)-1] != NetFull {
		t.Errorf("mode = %s", c[len(c)-1])
	}
	// The names go in on the input, ended by --, before the certificates.
	names, certs, ok := strings.Cut(input, "--\n")
	if !ok || strings.Contains(names, "BEGIN") || runtime.GOOS == "windows" && !strings.HasPrefix(certs, "-----BEGIN CERTIFICATE-----") {
		t.Errorf("input = %.200q", input)
	}
	// Kept to the internet from the next start: no names (Windows is
	// refused), and a failure stops the start rather than run it open.
	internet := true
	r.InternetOnly = func() bool { return internet }
	if err := r.hostNet(context.Background()); err != nil || len(calls) != 2 {
		t.Fatalf("%d runs, %v", len(calls), err)
	}
	if c := calls[1]; c[len(c)-1] != NetInternet || !strings.HasPrefix(input, "--\n") {
		t.Errorf("mode %s, input %.40q", c[len(c)-1], input)
	}
	fail = true
	if err := r.hostNet(context.Background()); err == nil || !strings.Contains(err.Error(), "wasn't started") {
		t.Errorf("a failed restriction: %v", err)
	}
}

// The restriction's rules match UNCLI's group alone, refuse this PC, the
// local network and Tailscale, keep the loopback and DNS, and are in place
// before the user joins the group.
func TestNetworkScript(t *testing.T) {
	for _, want := range []string{"--gid-owner \"$gid\" --suppl-groups", "-o lo -j ACCEPT", "--dport 53", "172.16.0.0/12", "192.168.0.0/16", "10.0.0.0/8", "100.64.0.0/10", "fc00::/7", "iptables-restore -n", "ip6tables-restore -n"} {
		if !strings.Contains(networkScript, want) {
			t.Errorf("lacks %q", want)
		}
	}
	if strings.Index(networkScript, "-j UNCLI-NET || exit 1") > strings.Index(networkScript, `addgroup "$u" "$g"`) {
		t.Error("the user joins the group before the rules are in place")
	}
	if strings.Contains(networkScript, "-A OUTPUT -j") || strings.Contains(networkScript, "-F OUTPUT") {
		t.Error("a rule for every distro's traffic")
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
