#!/bin/sh
# Publication gate for the default sandbox image (ADR104 D2 "Image",
# w22/m447): run inside the pushed image, it fails unless every tool ADR104's
# contents list names answers, in the dialect Render's agent templates call
# it with. sandbox-base-image.yml runs it on each platform's digest before
# the image is signed; run it locally, from the image's own directory, with
#   docker run --rm -v "$PWD/deploy/sandbox-base/check.sh:/check.sh:ro" <image> /bin/sh /check.sh
set -u
failures=0
ok() { printf 'ok   %s\n' "$1"; }
bad() {
  printf 'FAIL %s\n' "$1" >&2
  failures=$((failures + 1))
}
check() {
  label=$1
  shift
  if "$@" >/dev/null 2>&1; then ok "$label"; else bad "$label"; fi
}

# glibc, at least the 2.34 Cursor's arm64 agent links against (x64: 2.28).
libc=$(getconf GNU_LIBC_VERSION 2>/dev/null)
case $libc in
  "glibc 2."*)
    minor=${libc#glibc 2.}
    minor=${minor%%.*}
    if [ "$minor" -ge 34 ]; then ok "$libc"; else bad "$libc is older than glibc 2.34"; fi
    ;;
  *) bad "no glibc (getconf GNU_LIBC_VERSION: '${libc}')" ;;
esac
# A dynamically linked glibc program starts: node is one.
check "node starts ($(node --version 2>/dev/null))" node --version

# Shells: exec runs `bash -c`; scripts start with #!/bin/bash or #!/usr/bin/env bash.
check "/bin/bash" test -x /bin/bash
check "/usr/bin/env bash" /usr/bin/env bash -c 'test "${BASH_VERSINFO[0]}" -ge 5'
check "/bin/sh" /bin/sh -c 'exit 0'

# What the three install scripts and their output collection run.
for tool in curl wget git npm tar gzip mktemp uname ln install grep chmod mkdir rm base64 find sha256sum getent awk stat wc tr date mount; do
  if command -v "$tool" >/dev/null 2>&1; then ok "$tool"; else bad "$tool is missing"; fi
done
check "curl speaks https" sh -c 'curl --version | grep -qw https'
check "GNU wget" sh -c 'wget --version | grep -q "GNU Wget"'
dir=$(mktemp -d)
printf 'sandbox\n' >"$dir/f"
check "sha256sum --check -" sh -c 'printf "%s  %s\n" "$(sha256sum "$1" | cut -d" " -f1)" "$1" | sha256sum --check -' sh "$dir/f"
check "find -printf" sh -c 'test "$(find -P "$1" -type f -printf "%P")" = f' sh "$dir"
check "find -print0 | base64 -w0" sh -c 'find "$1" -type f -print0 | base64 -w0 | grep -q .' sh "$dir"
check "tar -xzf --strip-components" sh -c 'cd "$1" && mkdir -p a/b && echo x >a/b/y && tar -czf t.tgz a && mkdir out && tar --strip-components=1 -xzf t.tgz -C out && test -f out/b/y' sh "$dir"
check "mv -T" sh -c 'mkdir "$1/m" && mv -T "$1/m" "$1/n" && test -d "$1/n"' sh "$dir"
rm -rf "$dir"

# A sandbox created with no image starts its commands in /root, Render's
# starting directory for its default image (w3/m761). The base template's
# entrypoint starts them in the image's WORKDIR when it defines one, so this
# image must define none (this script then runs in /), and root's home, which
# is HOME when nothing sets it, must be /root.
check "no WORKDIR (runs in /)" test "$(pwd)" = /
check "root's home is /root" sh -c 'test "$(getent passwd 0 | cut -d: -f6)" = /root'

# busybox: /bin/busybox (the isolation matrix's probes) and its applets on
# PATH where Debian has no command of that name.
check "/bin/busybox" /bin/busybox true
check "busybox httpd on PATH" sh -c 'test "$(command -v httpd)" = /opt/busybox/bin/httpd'
check "GNU tools first on PATH" sh -c 'test "$(command -v sha256sum)" = /usr/bin/sha256sum && test "$(command -v wget)" = /usr/bin/wget'
# Docker (w9-routine/m1116): both package families' daemons land beside the
# wrapper, which says how to install one until then.
for dir in /usr/bin /usr/sbin; do
  check "$dir/dockerd is diverted" test "$(dpkg-divert --truename "$dir/dockerd")" = "$dir/dockerd.distrib"
done
check "dockerd says how to install Docker" sh -c 'dockerd 2>&1 | grep -q "https://get.docker.com"'
# How the wrapper starts a daemon, with a stand-in that prints its arguments and
# refuses --refused. $1 is what the daemon's --help lists, $2 its daemon.json
# ("" for none), the rest the caller's own arguments.
started() {
  printf '#!/bin/sh\ncase "$*" in --help) echo " %s " ;; --validate*--refused*) exit 1 ;; *) echo "$*" ;; esac\n' "$1" >/usr/bin/dockerd.distrib
  chmod 0755 /usr/bin/dockerd.distrib
  rm -rf /etc/docker
  if [ -n "$2" ]; then mkdir /etc/docker && printf '%s\n' "$2" >/etc/docker/daemon.json; fi
  shift 2
  dockerd "$@" 2>/dev/null
}
flags='--feature --default-network-opt'
check "dockerd starts with what gVisor needs, the caller's flags last" sh -c 'case "$1" in
  "--dns-search . --iptables=false --ip6tables=false --default-network-opt bridge=com.docker.network.driver.mtu="[0-9]*" --mtu "[0-9]*" --feature containerd-snapshotter=false --debug") ;; *) exit 1 ;; esac' \
  sh "$(started "$flags" '' --debug)"
check "a Docker without a flag is not given it" sh -c 'case "$1" in
  *--feature* | *--default-network-opt*) exit 1 ;; "--dns-search . --iptables=false --ip6tables=false --mtu "[0-9]*) ;; *) exit 1 ;; esac' \
  sh "$(started '' '')"
check "a setting in daemon.json is not repeated as a flag, which dockerd refuses" test \
  "$(started "$flags" '{"iptables": true, "ip6tables": true, "mtu": 1400, "default-network-opts": {}, "features": {}, "dns-search": []}' --debug)" = --debug
check "the caller's search domain, in either form, is not added to" sh -c 'test "$1" = "$2 corp.example" && test "$3" = "$2=corp.example"' \
  sh "$(started '' '' --dns-search corp.example | grep -o -e '--dns-search.*')" --dns-search "$(started '' '' --dns-search=corp.example | grep -o -e '--dns-search.*')"
# The same commands give the same process ids after a resume.
check "dockerd drops a saved pid file that names its own process" sh -c \
  'sh -c "echo \$\$ >/run/docker.pid; exec dockerd" >/dev/null 2>&1; test ! -e /run/docker.pid'
check "dockerd --version asks the daemon alone" test "$(started "$flags" '' --version)" = --version
# A container's way out (w9-routine/182): one rule for every range but the
# sandbox's own address, which comes from ip, and from /etc/hosts in an image
# without it. A stand-in for iptables writes down the rule it is to add.
nat_rule() {
  : >/tmp/nat
  started '' '' >/dev/null
  cat /tmp/nat
}
printf '#!/bin/sh\n[ "$3" = -A ] && echo "$*" >>/tmp/nat\n' >/usr/local/sbin/iptables-legacy
chmod 0755 /usr/local/sbin/iptables-legacy
rule="-t nat -A POSTROUTING ! -s $(hostname -i) -o eth0 -j MASQUERADE"
check "dockerd gives every container network a way out" test "$(nat_rule)" = "$rule"
for tool in ip busybox; do printf '#!/bin/sh\nexit 1\n' >"/usr/local/sbin/$tool" && chmod 0755 "/usr/local/sbin/$tool"; done
check "dockerd does so with no ip command too" test "$(nat_rule)" = "$rule"
rm /usr/local/sbin/iptables-legacy /usr/local/sbin/ip /usr/local/sbin/busybox /tmp/nat
# After a resume the wrapper puts Docker's data back first (w9-routine/m1196),
# with bex-docker-restore, which every sandbox's pod brings: a stand-in here.
restoring() {
  mkdir -p /opt/opensandbox
  printf '#!/bin/sh\necho "restore $*" >>/tmp/restored\nexit %s\n' "$1" >/opt/opensandbox/bex-docker-restore
  chmod 0755 /opt/opensandbox/bex-docker-restore
  : >/tmp/restored
}
check "a sandbox can tell that dockerd restores" test "$(readlink /usr/bin/dockerd) $(readlink /usr/sbin/dockerd)" = \
  "/usr/local/libexec/bex-dockerd /usr/local/libexec/bex-dockerd"
restoring 0
check "dockerd --version and --help restore nothing" test "$(started '' '' --version)$(started '' '' --help)$(cat /tmp/restored)" = "--version  "
check "dockerd restores, then starts" test "$(started '' '' --debug | sed 's/.* //') $(cat /tmp/restored)" = "--debug restore "
# docker0's new address (w9-routine/183), from the command line or the file.
# bridges WANT DAEMON.JSON ARGS...: what the wrapper has done to docker0
bridges() {
  want="$1"
  shift
  : >/tmp/restored
  started '' "$@" >/dev/null
  test "$(tail -n +2 /tmp/restored)" = "${want:+restore $want}"
}
off=--live-restore=false
check "dockerd gives docker0 the address in bip before it starts" bridges "--bridge 10.212.0.1/24 $off" '' --bip 10.212.0.1/24
check "the same with --bip=" bridges "--bridge 10.212.0.1/24 $off" '' --bip=10.212.0.1/24
check "the same with bip in daemon.json" bridges "--bridge 10.212.0.1/24 $off" '{"mtu": 1400, "bip" : "10.212.0.1/24", "fixed-cidr": "10.212.0.0/25"}'
check "dockerd gives docker0 an address in fixed-cidr" bridges "--fixed-cidr 10.212.0.0/24 $off" '' --fixed-cidr 10.212.0.0/24
check "the same with fixed-cidr in daemon.json" bridges "--fixed-cidr 10.212.0.0/24 $off" '{"fixed-cidr": "10.212.0.0/24", "fixed-cidr-v6": "fd00::/64"}'
for own in '-b br0' --bridge=br0 '--bridge br0'; do
  check "docker0 stays as it is with $own" bridges '' '' $own --fixed-cidr 10.212.0.0/24
done
check "docker0 stays as it is with a bridge in daemon.json" bridges '' '{"bridge": "br0", "fixed-cidr": "10.212.0.0/24"}'
# Containers that still run keep docker0 (w9-routine/187), but for a daemon that
# is sure to stop them.
for live in --live-restore --live-restore=true --live-restore=1; do
  check "containers keep their network with $live" bridges "--bridge 10.212.0.1/24" '' --bip 10.212.0.1/24 "$live"
done
check "containers keep their network with live-restore in daemon.json" bridges "--fixed-cidr 10.212.0.0/24" '{"live-restore" : true, "fixed-cidr": "10.212.0.0/24"}'
check "live-restore can be off by name" bridges "--bridge 10.212.0.1/24 $off" '{"live-restore": false}' --bip 10.212.0.1/24
check "containers keep their network when dockerd refuses its settings" bridges "--bridge 10.212.0.1/24" '' --bip 10.212.0.1/24 --refused
restoring 1
check "dockerd does not start when a restore fails" test "$(started '' '' --debug; echo "$?") $(cat /tmp/restored)" = "1 restore "
restoring 0
check "dockerd --bex-empty gives the data up and ends" test "$(started '' '' --bex-empty)$(cat /tmp/restored)" = "restore --empty"
rm -rf /usr/bin/dockerd.distrib /etc/docker /opt/opensandbox /tmp/restored
check "TLS roots" test -s /etc/ssl/certs/ca-certificates.crt

if [ "$failures" -ne 0 ]; then
  printf '%s check(s) failed\n' "$failures" >&2
  exit 1
fi
echo "all checks passed"
