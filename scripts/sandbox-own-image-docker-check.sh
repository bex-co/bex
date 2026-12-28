#!/usr/bin/env bash
# Docker in a customer's own image (ADR104 D6 § How a customer uses Docker,
# w9-routine/169): plain `dockerd` starts, and scripts/sandbox-docker-spike.sh's
# functional matrix passes, in a sandbox started as the OpenSandbox server
# starts one, through the bootstrap.sh of the execd image this checkout builds.
# The images are docker:<version>-dind, the same with a daemon.json that sets only
# a label (w9-routine/177), a Debian with Docker's own packages, and a Debian
# without Docker, where Docker's own script installs it in the sandbox
# (w9-routine/179). It also checks what must stay as it is: an image's own
# daemon.json and what it sets, a flag the customer passes to dockerd, and a
# sandbox restored from a snapshot. A container gets a way out from an address
# range of the customer's own too, given either way (w9-routine/182), and when it
# is another one than at Docker's first start (w9-routine/183), also as
# `fixed-cidr` alone and after a kill -9 of the daemon (w9-routine/187).
#
# Each sandbox has a Pod's search domains and a resolver that refuses every name
# under them, as the DNS filter of an allow-list and of an agent session's
# default network setting does (w9-routine/173).
#
# sandbox-runsc-docker-check.sh runs it under the sandbox pool's gVisor. By hand
# it needs a Docker daemon with the runtime runsc-docker (sandbox-docker-spike.sh
# says how to set it up):
#
#   bash scripts/sandbox-own-image-docker-check.sh ["29 28 27"]
#
# Everything it makes is named bex-own-image*, and it removes it at the end.
set -euo pipefail

versions="${1:-29}"
cd "$(dirname "${BASH_SOURCE[0]}")/.."
name="bex-own-image-$$" boxes=() images=() resolver=''

cleanup() {
  [ "${#boxes[@]}" = 0 ] || docker rm -f -v "${boxes[@]}" >/dev/null 2>&1 || :
  [ "${#images[@]}" = 0 ] || docker rmi -f "${images[@]}" >/dev/null 2>&1 || :
}
trap cleanup EXIT

say() { printf '\n==> %s\n' "$*"; }
ok() { printf 'ok   %s\n' "$*"; }
fail() { printf 'FAIL %s\n' "$*" >&2; exit 1; }
image() { # image TAG ARGS...: a build of its own, its Dockerfile on stdin
  docker build -q -t "$name:$1" "${@:2}" >/dev/null || fail "build $1"
  images+=("$name:$1")
}
# box NAME IMAGE: a sandbox. Its two volumes are the Pod's own, so they start
# empty, and the first gets what the execd-installer copies.
box() {
  boxes+=("$name-$1-installer" "$name-$1")
  docker run --name "$name-$1-installer" -v /opt/opensandbox --entrypoint /bin/sh "$name:execd" \
    -c 'cp ./bootstrap.sh ./bex-exec ./bex-docker-restore ./bex-dockerd /opt/opensandbox/'
  docker run -d --name "$name-$1" --runtime runsc-docker --cap-add SYS_ADMIN --cap-add NET_ADMIN -w / \
    --dns "$resolver" --dns-search check-sandbox.svc.cluster.local --dns-search svc.cluster.local \
    --dns-search cluster.local --dns-opt ndots:1 \
    --volumes-from "$name-$1-installer" -v /var/lib/docker --entrypoint /opt/opensandbox/bootstrap.sh \
    "$2" /bin/sh -c 'touch /tmp/started; exec sleep 2147483647' >/dev/null
  in_box "$1" 'i=0; until [ -e /tmp/started ]; do i=$((i + 1)); [ $i -lt 100 ] || exit 1; sleep 0.1; done' || fail "$1: the entrypoint did not start"
}
address() { docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$1"; }
in_box() { docker exec "$name-$1" /bin/sh -c "$2"; }
# dockerd NAME [FLAGS]: what the customer types
dockerd() {
  docker exec -d "$name-$1" /bin/sh -c "exec dockerd ${2:-} >/var/log/dockerd.log 2>&1"
  in_box "$1" 'i=0; until docker info >/dev/null 2>&1; do i=$((i + 1)); [ $i -lt 90 ] || { tail -20 /var/log/dockerd.log; exit 1; }; sleep 1; done' \
    || fail "$1: dockerd ${2:-} did not start"
}
stop() {
  in_box "$1" 'pid=$(cat /var/run/docker.pid) && kill "$pid" && i=0; while [ -e "/proc/$pid" ]; do i=$((i + 1)); [ $i -lt 60 ] || exit 1; sleep 0.5; done' || fail "$1: dockerd does not stop"
}
# crash NAME: a kill -9 of the daemon, which leaves a container running
crash() {
  in_box "$1" 'docker run -d alpine:3.22 sleep 1000 >/dev/null; pid=$(cat /var/run/docker.pid) && kill -9 "$pid" && while [ -e "/proc/$pid" ]; do sleep 0.1; done; for exe in /proc/[0-9]*/exe; do case "$(readlink "$exe")" in */containerd-shim*) exit ;; esac; done; exit 1' \
    || fail "$1: no container runs after the kill -9 of its daemon"
}
changed() { docker diff "$name-$1" | grep -v -e ' /opt' -e ' /tmp' -e ' /run' -e ' /var/lib/docker$' -e '^C ' || :; }
mtu() { in_box "$1" 'docker network inspect -f "{{index .Options \"com.docker.network.driver.mtu\"}}" bridge'; }
# own_file NAME: the image's daemon.json, which has the label, is as it was, and dockerd read it
own_file() {
  ! docker diff "$name-$1" | grep ' /etc/docker/daemon.json' || fail "$1: its daemon.json was changed"
  [ "$(in_box "$1" 'docker info -f "{{.Labels}}"')" = "[own=1]" ] || fail "$1: dockerd did not read the image's daemon.json"
}
hello() { in_box "$1" 'docker run --rm hello-world' | grep -q 'Hello from Docker!' || fail "$1: hello-world"; }
# way_out NAME NETWORK RANGE: a container on NETWORK has an address that starts with RANGE and fetches a page
way_out() {
  out="$(in_box "$1" "docker run --rm --network $2 alpine:3.22 sh -c 'hostname -i && wget -q -T 20 -O /dev/null https://example.com && echo fetched' 2>&1")" || :
  case "$out" in *"$3"*fetched) ;; *) fail "$1: a container on the network $2, which should be in $3, has no way out: $out" ;; esac
}

image execd -f deploy/opensandbox/execd.Dockerfile lego
image resolver - <<'DOCKERFILE'
FROM coredns/coredns:1.12.0@sha256:40384aa1f5ea6bfdc77997d243aec73da05f27aed0c5e9d65bfa98933c519d97
COPY <<'COREFILE' /Corefile
cluster.local {
  acl {
    block
  }
}
. {
  forward . /etc/resolv.conf
}
COREFILE
DOCKERFILE
boxes+=("$name-resolver")
docker run -d --name "$name-resolver" "$name:resolver" >/dev/null
resolver="$(address "$name-resolver")"
i=0
refuses() { case "$(docker run --rm busybox:1.36 nslookup web.check-sandbox.svc.cluster.local "$resolver" 2>&1)" in *REFUSED*) ;; *) return 1 ;; esac; }
until refuses; do
  i=$((i + 1))
  [ "$i" -lt 10 ] || fail "the resolver does not refuse a name under the search domains, so no check below would notice one that asks for it"
  sleep 1
done

for v in $versions; do
  install="apt-get update -qq && apt-get install -qq -y --no-install-recommends ca-certificates curl wget >/dev/null \
  && curl -fsSL https://get.docker.com | VERSION=$v sh >/dev/null 2>&1 && docker --version"
  image "debian-$v" - <<DOCKERFILE
FROM debian:12-slim
RUN $install
DOCKERFILE
  # The settings a customer had to find before w9-routine/169, and one more.
  image "configured-$v" - <<DOCKERFILE
FROM docker:$v-dind
RUN mkdir -p /etc/docker && echo '{"iptables": false, "ip6tables": false, "mtu": 1400, "features": {"containerd-snapshotter": false}, "default-address-pools": [{"base": "10.210.0.0/16", "size": 24}], "labels": ["own=1"]}' >/etc/docker/daemon.json
DOCKERFILE
  image "labelled-$v" - <<DOCKERFILE
FROM docker:$v-dind
RUN mkdir -p /etc/docker && echo '{"labels": ["own=1"]}' >/etc/docker/daemon.json
DOCKERFILE

  for kind in "dind-$v docker:$v-dind" "debian-$v $name:debian-$v" "labelled-$v $name:labelled-$v" "installed-$v debian:12-slim"; do
    own="${kind% *}"
    say "$own: plain dockerd"
    box "$own" "${kind#* }"
    [ "$(changed "$own")" = "A /usr/local/sbin/dockerd" ] || fail "$own: the start changed $(changed "$own")"
    if [ "$own" = "installed-$v" ]; then
      out="$(in_box "$own" 'dockerd 2>&1')" || :
      case "$out" in "dockerd: Docker is not installed."*) ;; *) fail "$own: before the installation dockerd says '$out'" ;; esac
      in_box "$own" "$install" || fail "$own: Docker's own script did not install it"
    fi
    dockerd "$own"
    ! in_box "$own" 'grep "^dockerd: " /var/log/dockerd.log' || fail "$own: the start warns"
    # Debian has no ip command, and then it is the MTU of a sandbox's network.
    want="$(in_box "$own" 'ip link show eth0 2>/dev/null || :' | sed -n 's/.* mtu \([0-9]*\).*/\1/p')"
    [ "$(mtu "$own")" = "${want:-1450}" ] || fail "$own: Docker's bridge has MTU $(mtu "$own"), not ${want:-1450}"
    # For every range, and not for the sandbox's own packets.
    rules="$(in_box "$own" 'iptables-legacy -t nat -S POSTROUTING' | grep '^-A')" || :
    address="$(address "$name-$own")"
    [ "$rules" = "-A POSTROUTING ! -s $address/32 -o eth0 -j MASQUERADE" ] || fail "$own: the sandbox at $address has the NAT rules '$rules'"
    [ "$own" != "labelled-$v" ] || own_file "$own"
    bash scripts/sandbox-docker-spike.sh --no-kubectl --container "$name-$own"
  done

  say "debian-$v, which has no ip command: another range than the first start's"
  stop "debian-$v"
  dockerd "debian-$v" "--bip 10.212.0.1/24"
  way_out "debian-$v" bridge 10.212.0.
  ok "it starts with --bip, and a container has a way out"
  stop "debian-$v"
  dockerd "debian-$v" "--fixed-cidr 10.213.0.0/24"
  way_out "debian-$v" bridge 10.213.0.
  ok "the same with --fixed-cidr alone"
  crash "debian-$v"
  dockerd "debian-$v" "--bip 10.214.0.1/24"
  way_out "debian-$v" bridge 10.214.0.
  ok "the same with --bip after a kill -9 of a daemon with a container"

  say "dind-$v, restored from a snapshot, with the customer's own flags"
  docker commit "$name-dind-$v" "$name:snapshot-$v" >/dev/null
  images+=("$name:snapshot-$v")
  docker rm -f -v "$name-dind-$v" "$name-debian-$v" "$name-labelled-$v" "$name-installed-$v" >/dev/null
  box "restored-$v" "$name:snapshot-$v"
  dockerd "restored-$v" "--mtu 1400 --iptables=false --dns-search corp.example --bip 10.211.0.1/24"
  [ "$(mtu "restored-$v")" = 1400 ] || fail "Docker's bridge has MTU $(mtu "restored-$v"), not the 1400 on the command line"
  search="$(in_box "restored-$v" 'docker run --rm alpine:3.22 grep "^search" /etc/resolv.conf')" || :
  [ "$search" = "search corp.example" ] || fail "a container has '$search', not the search domain on the command line alone"
  hello "restored-$v"
  way_out "restored-$v" bridge 10.211.0.
  ok "it starts, --mtu 1400 and --dns-search win, and a container on --bip 10.211.0.1/24 has a way out"
  # After a resume docker0 is gone, and Docker's data still has the old address.
  stop "restored-$v"
  in_box "restored-$v" 'ip link del docker0'
  dockerd "restored-$v" "--live-restore --bip 10.212.0.1/24"
  way_out "restored-$v" bridge 10.212.0.
  ok "it starts with another --bip after a resume"
  in_box "restored-$v" 'docker run -d --name stays alpine:3.22 sleep 1000 >/dev/null'
  stop "restored-$v"
  for range in "--bip 10.213.0.1/24" "--fixed-cidr 10.213.0.0/24"; do
    dockerd "restored-$v" "--live-restore $range"
    in_box "restored-$v" 'docker exec stays wget -q -T 20 -O /dev/null https://example.com' || fail "a container that --live-restore kept has no way out after another $range"
    crash "restored-$v"
  done
  ok "a container that --live-restore keeps has its way out"
  dockerd "restored-$v"
  stop "restored-$v"
  in_box "restored-$v" 'ip link del docker0'
  dockerd "restored-$v" "--fixed-cidr 10.213.0.0/24"
  way_out "restored-$v" bridge 10.213.0.
  ok "it starts with another --fixed-cidr after a resume"

  say "docker:$v-dind with every setting in a daemon.json of its own"
  box "configured-$v" "$name:configured-$v"
  dockerd "configured-$v"
  own_file "configured-$v"
  [ "$(mtu "configured-$v")" = 1400 ] || fail "Docker's bridge has MTU $(mtu "configured-$v"), not the 1400 in the image's daemon.json"
  hello "configured-$v"
  in_box "configured-$v" 'docker network create own >/dev/null'
  for network in bridge own; do way_out "configured-$v" "$network" 10.210.; done
  ok "the file is as it was, what it sets wins, and containers in its address pool have a way out"
done
echo
echo "all checks passed"
