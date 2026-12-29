#!/bin/sh
# Checks a built execd image (execd.Dockerfile, w22/m790) from the inside:
# execd and bootstrap.sh are where the installer copies them from, bex-exec
# beside them runs a command as the exec wrapper does and copies a file and a
# directory with no program of the image's (w3-routine/312, w3-routine/315),
# execd exits at once without listening on any port (w22/m957), bootstrap.sh starts the
# entrypoint whatever the caller's env holds and forwards TERM (w22/m1088), and
# bex-docker-restore puts Docker's data back before it (w9-routine/m1196). An
# image with Docker in it, or installed in it later, gets a dockerd that needs no
# option (w9-routine/169, w9-routine/179). bex-ca-roots.crt holds the public CAs
# for an image without any (w3-routine/310).
# sandbox-execd-image.yml runs it in the pushed digest on each platform:
#
#   docker run --rm -i --entrypoint /bin/sh <ref> -s < deploy/opensandbox/execd-check.sh
set -eu

fail() {
  echo "execd image check: $*" >&2
  exit 1
}

cd /
[ -x ./execd ] && [ -x ./bootstrap.sh ] || fail "execd or bootstrap.sh is not in the working directory, executable"
[ -x ./bex-exec ] || fail "bex-exec is not in the working directory, executable"
size=$(wc -c <./bex-exec)
[ "$size" -lt 3145728 ] || fail "bex-exec is $size bytes, want under 3 MiB"

# The installer copies the file as it is, and the broker's CA script puts it in
# the bundle the TLS variables name. Debian's held 148 on 2026-12-29.
roots=$(grep -c -e '-----BEGIN CERTIFICATE-----' ./bex-ca-roots.crt) || :
[ "${roots:-0}" -ge 100 ] || fail "bex-ca-roots.crt holds ${roots:-no} certificates, want 100 or more"

# The v1 contract: the command runs under /bin/sh here (no bash), in $HOME
# for want of a starting-directory record, with its own exit code.
rc=0
out=$(HOME=/tmp ./bex-exec v1 'echo fallback' '' '' /dev/null /nonexistent 'echo "$0 in $PWD"; exit 3') || rc=$?
[ "$rc" = 3 ] && [ "$out" = "/bin/sh in /tmp" ] || fail "v1 without a registry: exit $rc, output '$out'"

# A registered command: the registry entry goes, the exit is logged, the
# output reaches the stream and, marked, the log.
reg=/tmp/bex-exec-check/exe-check
log=/tmp/bex-exec-check.log
rc=0
out=$(./bex-exec v1 'echo fallback' "$reg" '' "$log" /nonexistent 'echo out; echo err >&2; exit 4' 2>/dev/null) || rc=$?
[ "$rc" = 4 ] && [ "$out" = out ] || fail "v1 with a registry: exit $rc, output '$out'"
[ ! -e "$reg.run" ] || fail "the registry entry was left behind"
grep -q '^exe-check 4 [0-9][0-9]*$' /tmp/bex-exec-check/exits || fail "the exit was not logged"
[ "$(sort "$log" | tr '\036' '|')" = "$(printf '|eerr\n|oout')" ] || fail "the log holds '$(tr '\036' '|' <"$log")'"

# A contract it does not know hands back to the fallback script.
out=$(./bex-exec v0 'echo "fallback $1"' arg)
[ "$out" = "fallback arg" ] || fail "an unknown contract ran '$out', want the fallback"

# A copy, in the steps the file gateway asks for. PATH names no program.
up=/tmp/bex-upload-check
mkdir "$up"
copy() {
  step="$1"
  shift
  rc=0
  PATH=/nonexistent ./bex-exec "$step" 'exit 99' /nonexistent "$up" "$@" || rc=$?
}
copy upload-check f file '' ''
[ "$rc" = 0 ] || fail "upload-check exited $rc"
printf abc >"$up.in"
copy upload-stage f .stage file '' <"$up.in"
[ "$rc" = 0 ] || fail "upload-stage exited $rc"
copy upload-publish f .stage file 644 4 ''
[ "$rc" = 65 ] && [ ! -e "$up/f" ] || fail "upload-publish of a file cut short exited $rc, want 65"
copy upload-publish f .stage file 644 3 ''
[ "$rc" = 0 ] && [ "$(cat "$up/f")" = abc ] && [ "$(ls -A "$up")" = f ] || fail "upload-publish exited $rc and left '$(ls -A "$up")'"
ln -s f "$up/link"
copy upload-check link file '' ''
[ "$rc" = 73 ] || fail "upload-check of a symlink exited $rc, want 73"
copy upload-stage g .stage file '' <"$up.in"
copy upload-remove .stage
[ "$rc" = 0 ] && [ ! -e "$up/.stage" ] || fail "upload-remove exited $rc"
rm "$up/f" "$up/link"

# A directory's. The archive has the names the gateway gives its entries.
from=/tmp/bex-upload-check.src
mkdir -p "$from/sub"
echo kept >"$from/sub/f"
chmod 0750 "$from/sub/f"
ln "$from/sub/f" "$from/hard"
ln -s /nowhere "$from/link"
tar -cf "$up.in" -C "$from" hard link sub
copy upload-check-directory d directory '' ''
[ "$rc" = 0 ] || fail "upload-check-directory exited $rc"
copy upload-stage-directory d .stage directory '' <"$up.in"
[ "$rc" = 0 ] || fail "upload-stage-directory exited $rc"
copy upload-publish-directory d .stage directory 755 0 ''
[ "$rc" = 0 ] && [ "$(ls -A "$up")" = d ] || fail "upload-publish-directory exited $rc and left '$(ls -A "$up")'"
[ "$(cat "$up/d/sub/f")" = kept ] && [ "$(readlink "$up/d/link")" = /nowhere ] && [ "$up/d/hard" -ef "$up/d/sub/f" ] &&
  [ "$(ls -l "$up/d/hard" | cut -c 1-10)" = -rwxr-x--- ] || fail "the copied directory holds $(ls -lR "$up/d")"
copy upload-check-directory d directory '' ''
[ "$rc" = 73 ] || fail "upload-check-directory of what is there exited $rc, want 73"
copy download d >"$up.in"
[ "$rc" = 0 ] && [ "$(head -n 1 "$up.in")" = directory ] || fail "download of a directory exited $rc"
got=$(tail -n +2 "$up.in" | tar -tf - | sort | tr '\n' ' ')
[ "$got" = "./ ./hard ./link ./sub/ ./sub/f " ] || fail "download of a directory holds '$got'"
# An upload that replaces a directory, the platform's own, brings the mounts and
# is the fallback script's.
copy upload-check-directory d directory /proc/self/mountinfo ''
[ "$rc" = 99 ] || fail "upload-check-directory of a replacing upload exited $rc, want the fallback's 99"
rm -r "$up" "$up.in" "$from"

# No command runner (w22/m957): execd exits at once and never listens, so
# every port of a sandbox is the user's, 44772 included. bootstrap.sh starts
# it as `$EXECD &`, so it is started here the same way.
listeners() { # each listening TCP socket of this network namespace, as hex address:port
  cat /proc/net/tcp /proc/net/tcp6 2>/dev/null | while read -r _ local _ state _; do
    [ "$state" != 0A ] || printf '%s ' "$local"
  done
}
[ -z "$(listeners)" ] || fail "something listens before execd starts: $(listeners)"
./execd >/dev/null 2>&1 &
pid=$!
for _ in 1 2 3; do
  sleep 1
  [ -z "$(listeners)" ] || fail "execd listens on $(listeners)(hex address:port)"
done
if kill -0 "$pid" 2>/dev/null; then
  kill "$pid"
  fail "execd is still running after 3 s"
fi
rc=0
wait "$pid" || rc=$?
[ "$rc" = 0 ] || fail "execd exited $rc"

# bex's bootstrap.sh (w22/m1088) acts on none of the names OpenSandbox's
# read, as Render reserves none: with each set, the entrypoint starts at once
# with every value unchanged and its exit status is the script's, and nothing
# else runs or is created (OpenSandbox's ran BOOTSTRAP_CMD in the
# entrypoint's place, started $EXECD, touched $EXECD_ENVS and waited 30 s for
# a CA file).
work=/tmp/bex-bootstrap-check
mkdir -p "$work"
start=$(date +%s)
rc=0
env BOOTSTRAP_CMD="touch $work/bootstrap-cmd-ran" BOOTSTRAP_SHELL=/bin/false EXECD="touch $work/execd-ran" \
  EXECD_ENVS="$work/execd-envs" OPENSANDBOX_EGRESS_MITMPROXY_TRANSPARENT=1 \
  ./bootstrap.sh /bin/sh -c 'env >"$1"; exit 3' entrypoint "$work/env" || rc=$?
elapsed=$(($(date +%s) - start))
[ "$rc" = 3 ] || fail "bootstrap.sh exited $rc, want the entrypoint's 3"
[ "$elapsed" -lt 5 ] || fail "the entrypoint ended $elapsed s after the start, want at once"
for made in bootstrap-cmd-ran execd-ran execd-envs; do
  [ ! -e "$work/$made" ] || fail "bootstrap.sh acted on the caller's env: $work/$made exists"
done
for want in "BOOTSTRAP_CMD=touch $work/bootstrap-cmd-ran" BOOTSTRAP_SHELL=/bin/false "EXECD=touch $work/execd-ran" \
  "EXECD_ENVS=$work/execd-envs" OPENSANDBOX_EGRESS_MITMPROXY_TRANSPARENT=1; do
  [ "$(grep -c -x -F "$want" "$work/env")" = 1 ] || fail "the entrypoint's env does not hold $want once"
done
# Nothing is added to the env either: the entrypoint sees what it sees when
# any shell starts it (a shell keeps SHLVL and PWD itself; OpenSandbox's
# script also exported EXECD_ENVS).
want=$(env -i A=1 /bin/sh -c '"$@"' sh env | sort)
got=$(env -i A=1 ./bootstrap.sh env | sort)
[ "$got" = "$want" ] || fail "bootstrap.sh changed the entrypoint's env to '$(echo $got)', want '$(echo $want)'"

# A TERM reaches the entrypoint, which a sleep as PID 1 would ignore, and the
# script then exits 0 at once.
./bootstrap.sh /bin/sh -c 'echo $$ >"$1"; exec sleep 30' entrypoint "$work/pid" &
boot=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do
  [ -s "$work/pid" ] && break
  sleep 1
done
[ -s "$work/pid" ] || fail "the entrypoint did not start"
start=$(date +%s)
kill -TERM "$boot"
rc=0
wait "$boot" || rc=$?
elapsed=$(($(date +%s) - start))
[ "$rc" = 0 ] || fail "bootstrap.sh exited $rc after TERM, want 0"
[ "$elapsed" -lt 5 ] || fail "bootstrap.sh took $elapsed s to end after TERM"
! kill -0 "$(cat "$work/pid")" 2>/dev/null || fail "the entrypoint outlived TERM"

rc=0
./bootstrap.sh 2>/dev/null || rc=$?
[ "$rc" = 64 ] || fail "bootstrap.sh without an entrypoint exited $rc, want 64"

# Docker's data (w9-routine/m1196). A sandbox with none gets the volume marked,
# and one with some gets it before the entrypoint, unless bex's dockerd wrapper
# is there to do it. The archive is deploy/opensandbox/image-committer's: a tar
# with records of its own, here with one file, v holding "kept".
[ -x ./bex-docker-restore ] || fail "bex-docker-restore is not in the working directory, executable"
docker_size=$(wc -c <./bex-docker-restore)
[ "$docker_size" -lt 3145728 ] || fail "bex-docker-restore is $docker_size bytes, want under 3 MiB"
mkdir -p /opt/opensandbox /var/lib/docker /.bex /usr/local/libexec
cp ./bex-docker-restore /opt/opensandbox/
marker=/var/lib/docker/.bex-restored
seen='cat /var/lib/docker/v /var/lib/docker/.bex-restored 2>/dev/null || :'
started() { ./bootstrap.sh /bin/sh -c "$seen" | tr '\n' ' '; }
[ "$(started)" = "none " ] || fail "a volume with nothing to restore is not marked before the entrypoint"
rm "$marker"
base64 -d >/.bex/docker.tar.gz <<'ARCHIVE'
H4sIAAAAAAAC/+zWsQrCMBAG4Jt9ijxBvGtNM3UR+g5dFQ4pQpUkFh9f0EGw2K2Bkv9benQLx3/8
Z33S2vjj35e5ku/8/t84YTIXyuAR0ykQM5VJvDl2vZ00xOE2trIjKIndU5b8e1nI/2z2dS1k3Jby
//u4jZgoz/6bpfvPh9n+nSfD2P/qrnpPuILlQv9D/+t6q2MKg8a2Qv8DACjDKwAA//+KEfbQABIA
AA==
ARCHIVE
touch /usr/local/libexec/bex-dockerd
[ -z "$(started)" ] || fail "bootstrap.sh restored in an image whose dockerd wrapper does"
rm /usr/local/libexec/bex-dockerd
[ "$(started)" = "keptdone " ] || fail "Docker's data was not there before the entrypoint"
out=$(/opt/opensandbox/bex-docker-restore --command 2>&1) && [ -z "$out" ] || fail "a second restore said '$out'"
rm -r /.bex

# Docker in a customer's own image (w9-routine/169). The image's dockerd is a
# stand-in that prints what it was started with.
[ -x ./bex-dockerd ] || fail "bex-dockerd is not in the working directory, executable"
cp ./bex-dockerd /opt/opensandbox/
front=/usr/local/sbin/dockerd
own() {
  printf '#!/bin/sh\ncase "$1" in --help) echo " --feature --default-network-opt " ;; *) echo "$0 $*" ;; esac\n' >"$1"
  chmod 0755 "$1"
}
boot() { ./bootstrap.sh "$@" 2>/dev/null; }
adds_all() { # KIND of image: `dockerd --debug`, or the entrypoint given, starts its own daemon with everything the wrapper adds
  kind="$1"
  shift
  [ "$#" -gt 0 ] || set -- dockerd --debug
  out="$(boot "$@")" || :
  case "$out" in
  "/usr/bin/dockerd --dns-search . --iptables=false --ip6tables=false --default-network-opt bridge=com.docker.network.driver.mtu="[0-9]*" --mtu "[0-9]*" --feature containerd-snapshotter=false --debug") ;;
  *) fail "dockerd in $kind starts as '$out'" ;;
  esac
}
# An image without Docker (w9-routine/179): dockerd says so, and once Docker is
# installed, here by the same shell, it starts it.
rm -f "$front"
rc=0
out="$(./bootstrap.sh dockerd --debug 2>&1)" || rc=$?
case "$rc $out" in "127 dockerd: Docker is not installed."*) ;; *) fail "dockerd in an image without Docker exits $rc with '$out'" ;; esac
rm "$front"
own "$work/dockerd"
adds_all "a sandbox where Docker was installed" /bin/sh -c 'dockerd 2>/dev/null; mv "$1" /usr/bin/dockerd && dockerd --debug' entrypoint "$work/dockerd"
rm "$front"
adds_all "a customer's image"
[ "$(boot dockerd --version)" = "/usr/bin/dockerd --version" ] || fail "dockerd --version is not the image's own"
for option in "--dns-search corp.example" --dns-search=corp.example; do
  # shellcheck disable=SC2086 # two arguments, the first time
  case "$(boot dockerd $option)" in *"--dns-search ."*) fail "dockerd $option gets a search domain of bex's too" ;; esac
done
echo '{"mtu": 1400, "features": {}, "dns-search": []}' >"$work/daemon.json"
for option in "--config-file=$work/daemon.json" "--config-file $work/daemon.json"; do
  # shellcheck disable=SC2086 # two arguments, the second time
  case "$(boot dockerd $option)" in *--mtu* | *--feature* | *--dns-search*) fail "dockerd $option repeats what the file sets, which dockerd refuses" ;; esac
done
mv /opt/opensandbox/bex-dockerd "$work/"
[ "$(boot dockerd --debug)" = "/usr/bin/dockerd --debug" ] || fail "without bex-dockerd, as in an older sandbox, dockerd is not the image's own"
mv "$work/bex-dockerd" /opt/opensandbox/
rm "$front"
# The image's own daemon.json (w9-routine/177) stays as it is, and what it sets
# is not set again.
mkdir -p /etc/docker
labels='{"labels": ["own=1"]}'
echo "$labels" >/etc/docker/daemon.json
adds_all "an image whose daemon.json sets something else"
[ "$(cat /etc/docker/daemon.json)" = "$labels" ] || fail "the start changed the image's daemon.json"
echo '{"iptables": false, "ip6tables": false, "mtu": 1400, "default-network-opts": {}, "features": {}, "dns-search": []}' >/etc/docker/daemon.json
[ "$(boot dockerd --debug)" = "/usr/bin/dockerd --debug" ] || fail "dockerd repeats what the image's daemon.json sets: $(boot dockerd --debug)"
rm -r /etc/docker "$front"
own "$front"
[ "$(boot dockerd --debug)" = "$front --debug" ] || fail "bootstrap.sh replaced the image's own $front"
rm "$front"
mv /usr/local/sbin "$work/sbin" && : >/usr/local/sbin
[ "$(boot dockerd --debug)" = "/usr/bin/dockerd --debug" ] || fail "a dockerd that cannot be written stops the entrypoint"
rm /usr/local/sbin && mv "$work/sbin" /usr/local/sbin
rm -r /opt/opensandbox /var/lib/docker /usr/bin/dockerd "$work"

echo "execd image OK: execd listens on nothing, bootstrap.sh reads no env and forwards TERM, bex-exec ($size bytes) copies files and directories, bex-docker-restore ($docker_size bytes), dockerd in a customer's image starts with no option, $roots public CAs"
