package wsl

import "strconv"

// A container can be kept to the internet (decision 0042): this PC and the
// local network (home, office, Tailscale), and every other private
// address, are refused to the CLI and whatever it runs.
//
// WSL's distros all share one network stack, so a firewall rule set in one
// applies in every distro, other tools' included. The rules therefore
// match only processes in UNCLI's own group (NetGroupID), which the
// container's user joins when the container is kept to the internet. The
// CLI runs as that user, isn't root and can't leave the group (a user
// namespace keeps it too), and everything it starts inherits it. Other
// distros, and containers that aren't restricted, have no member, so
// nothing else is touched. Root in the container, which sets the rules
// up, isn't restricted.

// NetGroup is the group whose processes are kept to the internet.
const NetGroup = "uncli-net"

// NetGroupID is NetGroup's id, the same in every container, and one no
// distro is likely to have for anything else.
const NetGroupID = 61190

// NetInternet and NetFull are the network modes networkScript takes.
const (
	NetInternet = "internet"
	NetFull     = "full"
)

// privateV4 and privateV6 are what a restricted process can't reach: this
// network, private, shared (CGNAT, as Tailscale uses), link-local,
// benchmark, multicast and reserved addresses. The distro's own loopback
// stays open (its own servers), as does DNS to its name servers.
const (
	privateV4 = "0.0.0.0/8 10.0.0.0/8 100.64.0.0/10 169.254.0.0/16 172.16.0.0/12 192.0.0.0/24 192.168.0.0/16 198.18.0.0/15 224.0.0.0/3"
	privateV6 = "::/128 fc00::/7 fe80::/10 ff00::/8"
)

// networkScript sets the container's network mode ($1), as root. For
// internet it installs iptables when it isn't there, replaces UNCLI's
// chain in one step (the rules are never missing while it does), makes
// sure OUTPUT sends the group's traffic through it, and only then puts
// the user in the group. For full it takes the user out of the group. Any
// failure fails the start, so a container meant to be restricted never
// runs unrestricted.
var networkScript = `g=` + NetGroup + ` gid=` + strconv.Itoa(NetGroupID) + ` u=` + User + `
member() { id -nG "$u" 2>/dev/null | tr ' ' '\n' | grep -qx "$g"; }
if [ "$1" = ` + NetInternet + ` ]; then
  { command -v iptables-restore && command -v ip6tables-restore; } >/dev/null ||
    { command -v apk >/dev/null && apk add --no-cache -q iptables ip6tables >/dev/null 2>&1; } ||
    { command -v apt-get >/dev/null && apt-get update -qq >/dev/null 2>&1 && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends iptables >/dev/null 2>&1; } ||
    { echo "could not install iptables to keep the container to the internet" >&2; exit 1; }
  chain() {
    echo '*filter'; echo ':UNCLI-NET - [0:0]'; echo '-A UNCLI-NET -o lo -j ACCEPT'
    for n in $(awk -v six="$1" '$1 == "nameserver" && (($2 ~ /:/) == (six == 6)) {print $2}' /etc/resolv.conf); do
      echo "-A UNCLI-NET -d $n -p udp --dport 53 -j ACCEPT"; echo "-A UNCLI-NET -d $n -p tcp --dport 53 -j ACCEPT"
    done
    for n in $2; do echo "-A UNCLI-NET -d $n -j REJECT"; done
    echo COMMIT
  }
  chain 4 "` + privateV4 + `" | iptables-restore -n || exit 1
  chain 6 "` + privateV6 + `" | ip6tables-restore -n || exit 1
  for t in iptables ip6tables; do
    $t -C OUTPUT -m owner --gid-owner "$gid" --suppl-groups -j UNCLI-NET 2>/dev/null ||
      $t -I OUTPUT 1 -m owner --gid-owner "$gid" --suppl-groups -j UNCLI-NET || exit 1
  done
  grep -q "^$g:" /etc/group || addgroup -g "$gid" "$g" 2>/dev/null || groupadd -g "$gid" "$g" || exit 1
  member || addgroup "$u" "$g" 2>/dev/null || usermod -aG "$g" "$u" || exit 1
  member || exit 1
elif member; then
  delgroup "$u" "$g" 2>/dev/null || gpasswd -d "$u" "$g" >/dev/null || exit 1
fi
`
