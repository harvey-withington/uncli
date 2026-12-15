package wsl

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strings"
)

// A container reaches the HTTPS services Windows runs for itself the way
// Windows does. Windows reaches such a service through a name its hosts
// file points at its own loopback, and trusts it through a local authority
// in its certificate stores. In the distro, WSL's DNS answers that name
// with 127.0.0.1 too, which is the distro's own loopback, and the
// authority is unknown. So before each CLI start, the names Windows
// keeps on its loopback point at Windows (the distro's default gateway,
// which changes when WSL restarts) in /etc/hosts, and the authorities
// Windows trusts are added to the distro's own (CABundle). Nothing on
// Windows is changed, and localhost stays the distro's own.

// CABundle is the distro's certificate bundle, which also holds the
// authorities Windows trusts once the distro has started (hostNet). Node
// (and the CLIs built on it) read it through NODE_EXTRA_CA_CERTS.
const CABundle = "/etc/ssl/certs/ca-certificates.crt"

// CAEnv names the extra certificates Node trusts.
const CAEnv = "NODE_EXTRA_CA_CERTS"

// hostNetScript reads the names (one a line, up to a line "--"), then the
// certificates, from its input: a hosts file can hold thousands of names,
// more than a command line takes. It rewrites UNCLI's block of /etc/hosts
// (the names, at the gateway; none when there's no gateway) and installs
// the certificates, one file each, updating the bundle only when they
// changed. WSL writes /etc/hosts as the distro starts, so the block is
// written after, on each start. Login shells (wsl -d by hand) are told of
// the bundle too, as the CLI is (CAEnv).
const hostNetScript = `gw=$(ip route 2>/dev/null | awk '$1 == "default" {print $3; exit}')
t=$(mktemp) && names=$(mktemp) || exit 1
while IFS= read -r n && [ "$n" != -- ]; do echo "$n"; done > "$names"
sed '/^# uncli: Windows names begin/,/^# uncli: Windows names end/d' /etc/hosts > "$t" || exit 1
if [ -n "$gw" ] && [ -s "$names" ]; then
  { echo "# uncli: Windows names begin"; awk -v gw="$gw" '{print gw, $0}' "$names"; echo "# uncli: Windows names end"; } >> "$t"
fi
cat "$t" > /etc/hosts && rm -f "$t" "$names" || exit 1
mkdir -p /etc/profile.d && echo 'export ` + CAEnv + `=` + CABundle + `' > /etc/profile.d/uncli-ca.sh || exit 1
d=/usr/local/share/ca-certificates
mkdir -p "$d" && cat > "$d/.uncli-windows.new" || exit 1
if cmp -s "$d/.uncli-windows.new" "$d/.uncli-windows"; then rm -f "$d/.uncli-windows.new"; exit 0; fi
rm -f "$d"/uncli-windows-*.crt
awk -v d="$d" '/-----BEGIN CERTIFICATE-----/ {n++; f = sprintf("%s/uncli-windows-%03d.crt", d, n)} f {print > f} /-----END CERTIFICATE-----/ {close(f); f = ""}' "$d/.uncli-windows.new" || exit 1
update-ca-certificates >/dev/null 2>&1 && mv "$d/.uncli-windows.new" "$d/.uncli-windows"`

// hostNet sets up the distro's network before each CLI start: its mode
// (networkScript), and the names Windows keeps on its loopback, pointed at
// Windows, and the authorities it trusts. Each start, not each distro
// start: a changed setting, a moved gateway or another tool's flushed
// firewall is put right at the next one. A container kept to the internet
// gets no names, since Windows is refused to it.
func (r *Runtime) hostNet(ctx context.Context) error {
	if err := r.keepRunning(ctx); err != nil {
		return err
	}
	mode, names := NetFull, loopbackNames(readHosts())
	if r.InternetOnly != nil && r.InternetOnly() {
		mode, names = NetInternet, nil
	}
	certs, err := windowsRoots()
	if err != nil {
		return fmt.Errorf("could not read the certificates Windows trusts: %w", err)
	}
	in := strings.Join(append(names, "--", ""), "\n") + string(certs)
	if _, err := r.run(ctx, strings.NewReader(in), "--distribution", r.Distro, "--user", "root", "--exec", "sh", "-c", networkScript+hostNetScript, "sh", mode); err != nil {
		if mode == NetInternet {
			return fmt.Errorf("could not keep %s to the internet, so the session wasn't started: %w", r.Distro, err)
		}
		return fmt.Errorf("could not give %s Windows' host names and certificates: %w", r.Distro, err)
	}
	return nil
}

// readHosts is Windows' hosts file; a missing one is empty.
func readHosts() []byte {
	b, _ := os.ReadFile(hostsFile())
	return b
}

var hostNameRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)

// loopbackNames is the names a hosts file points at the loopback (127.x or
// ::1), sorted, without localhost's own names, which stay the distro's.
// Anything that isn't a plain host name is left out.
func loopbackNames(hosts []byte) []string {
	var names []string
	s := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(hosts, []byte("\xef\xbb\xbf"))))
	for s.Scan() {
		line, _, _ := strings.Cut(s.Text(), "#")
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		ip, err := netip.ParseAddr(f[0])
		if err != nil || !ip.Unmap().IsLoopback() {
			continue
		}
		for _, n := range f[1:] {
			n = strings.ToLower(strings.TrimSuffix(n, "."))
			if len(n) > 253 || !hostNameRE.MatchString(n) || localName(n) {
				continue
			}
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// localName reports whether a name is one of localhost's own.
func localName(n string) bool {
	return n == "localhost" || strings.HasSuffix(n, ".localhost") || n == "localhost.localdomain" ||
		strings.HasPrefix(n, "ip6-")
}
