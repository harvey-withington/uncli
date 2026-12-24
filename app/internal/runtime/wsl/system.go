package wsl

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The Linux systems a container can be built on (decision 0052). They
// differ in how packages go in and the user is made; the lockdown, mounts
// and network rules are the same on each.
const (
	Alpine = "alpine" // small, on musl: only CLIs with a musl build run there
	Ubuntu = "ubuntu" // glibc: what every CLI's Linux build is made for
)

// ValidSystem reports whether UNCLI can set a system up.
func ValidSystem(s string) bool { return s == Alpine || s == Ubuntu }

// basePackages are what every distro needs, whatever its containers add:
// bash (a CLI's shell tool refuses to run without it: "No suitable shell
// found", so every command fails), git, script for the sign-in's
// pseudo-terminal, and certificates. On Alpine, the libraries the musl
// builds link too; on Ubuntu, what its bare image leaves out that the
// network setup uses (ip, iptables).
var basePackages = map[string][]string{
	Alpine: {"libgcc", "libstdc++", "bash", "git", "util-linux-misc", "ca-certificates"},
	Ubuntu: {"bash", "git", "bsdutils", "ca-certificates", "iproute2", "iptables"},
}

// installPackages is the shell that installs packages, as root, in a new distro.
//
// Ubuntu's package lists and downloads are kept in memory while it's built:
// a distro's disk file never shrinks, so what is written and deleted would
// cost its size for good (about 400 MB). They go when the build ends, and
// setup steps can still use apt-get until then. Manuals and translations
// are left out for size.
func installPackages(system string, packages []string) string {
	list := strings.Join(packages, " ")
	if system != Ubuntu {
		return fmt.Sprintf("apk add --no-cache %s >/dev/null\n", list)
	}
	return `export DEBIAN_FRONTEND=noninteractive
for d in /var/lib/apt/lists /var/cache/apt; do mount -t tmpfs none $d; done
mkdir -p /var/lib/apt/lists/partial /var/cache/apt/archives/partial
printf '%s\n' 'path-exclude=/usr/share/doc/*' 'path-exclude=/usr/share/man/*' 'path-exclude=/usr/share/info/*' 'path-exclude=/usr/share/locale/*' force-unsafe-io > /etc/dpkg/dpkg.cfg.d/uncli
apt-get update -qq >/dev/null
apt-get install -y -qq --no-install-recommends ` + list + ` >/dev/null
`
}

// addUser makes the CLI's user, who can't become root. Ubuntu's su, passwd
// and the like run as root for anyone, so there they lose that.
func addUser(system string) string {
	if system != Ubuntu {
		return fmt.Sprintf("id -u %[1]s >/dev/null 2>&1 || adduser -D -h /home/%[1]s -s /bin/bash %[1]s\n", User)
	}
	return fmt.Sprintf(`id -u %[1]s >/dev/null 2>&1 || useradd -m -d /home/%[1]s -s /bin/bash %[1]s
find / -xdev -type f -perm -4000 -exec chmod u-s {} +
`, User)
}

// stepEnv goes before each of a container's own setup steps.
func stepEnv(system string) string {
	if system == Ubuntu {
		return "export DEBIAN_FRONTEND=noninteractive\n"
	}
	return ""
}

// What apt-get and apk say of a package they don't have.
var noPackage = regexp.MustCompile(`Unable to locate package (\S+)|Package '?([^\s']+)'? has no installation candidate|(?m:^\s*(\S+) \(no such package\))`)

// unknownPackages are the packages a failed install says don't exist.
func unknownPackages(said string) []string {
	var out []string
	for _, m := range noPackage.FindAllStringSubmatch(said, -1) {
		if name := m[1] + m[2] + m[3]; !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}
