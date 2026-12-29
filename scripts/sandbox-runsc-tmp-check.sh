#!/usr/bin/env bash
# A sandbox's /tmp stays on its root filesystem, which a filesystem snapshot and
# a suspension commit, and holds nothing of bex's, as Render's does (w4/m819,
# w4/m1209, ADR104 D4). gVisor mounts its own tmpfs on an empty or missing /tmp
# (`mountTmp`, runsc/boot/vfs.go). That tmpfs lives in the sentry's memory, so
# the commit Job, which captures the container's rw layer (ADR042 D5), never
# sees it. bex's gVisor leaves /tmp alone under internal-tmpfs = "false", which
# the sandbox pool sets for both of its handlers.
#
# For each handler this runs a container under the runsc the pool installs,
# with that handler's own flags, three ways:
#   1. an image with an empty /tmp: nothing is mounted on it, it is empty, and
#      /tmp/a.txt is in the container's root filesystem on the host, where a
#      commit finds it;
#   2. the same without internal-tmpfs: gVisor's tmpfs is back and the file is
#      not on the host, so run 1 proves the key is what keeps /tmp;
#   3. an image without /tmp: there is none (the base entrypoint makes it,
#      TestBaseEntrypointMakesAMissingOrEmptyTmpWritableByAll).
#
# The pool's install item and both handlers' runsc_config are read from
# infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml
# (scripts/lib/sandbox-pool-runsc.sh). The root filesystem is busybox's.
#
# Needs Linux, wget, python3 with PyYAML, docker, and root or sudo (CI:
# .github/workflows/sandbox-runsc-tmp.yml on ubuntu-latest, x86_64, the pool's
# only architecture). Elsewhere, --runsc takes a runsc built from the same
# source for the host's architecture:
#
#   bash scripts/sandbox-runsc-tmp-check.sh [--runsc PATH] [--pool FILE]
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
pool="$repo_root/infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml"
image="busybox:1.37@sha256:9db7b59979c38555a39def84a31fb98b5296952f9e3afd4f6f11f05b07adfab0"
runsc=""
while [ $# -gt 0 ]; do
  case "$1" in
    --runsc) runsc="$2"; shift 2 ;;
    --pool) pool="$2"; shift 2 ;;
    *) echo "usage: $0 [--runsc PATH] [--pool FILE]" >&2; exit 2 ;;
  esac
done

sudo=""
[ "$(id -u)" = 0 ] || sudo=sudo
tmp="$(mktemp -d)"
# runsc bind-mounts an empty network namespace in its state directory
trap '$sudo umount -l "$tmp/state/null-netns" 2>/dev/null || true; $sudo rm -rf "$tmp"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

# shellcheck source=scripts/lib/sandbox-pool-runsc.sh
. "$repo_root/scripts/lib/sandbox-pool-runsc.sh"
if [ -z "$runsc" ]; then
  install_pool_runsc "$pool" "$tmp"
  runsc="$tmp/bin/runsc"
fi
"$runsc" --version

echo "==> root filesystem from $image"
cid="$(docker create "$image" /bin/true)"
docker export "$cid" >"$tmp/rootfs.tar"
docker rm "$cid" >/dev/null

# run NAME WITH_TMP FLAG...: runs the probe in a fresh bundle under those runsc
# flags; leaves its output in $tmp/NAME.out and its root filesystem in
# $tmp/NAME/rootfs.
run() {
  local name="$1" with_tmp="$2" bundle="$tmp/$1"
  shift 2
  mkdir -p "$bundle/rootfs"
  $sudo tar -C "$bundle/rootfs" -xf "$tmp/rootfs.tar"
  [ "$with_tmp" = 1 ] || $sudo rm -rf "$bundle/rootfs/tmp"
  python3 - "$bundle/config.json" <<'PY'
import json, sys
probe = (
    'awk \'$2 ~ "^/tmp(/|$)" { print "MOUNT", $2, $3 }\' /proc/mounts; '
    '[ -e /tmp ] || { echo MISSING; exit 0; }; '
    'echo BEFORE $(ls -A /tmp); '
    'echo hello >/tmp/a.txt; '
    'echo AFTER $(stat -c "%a %U" /tmp) $(ls -A /tmp)'
)
json.dump({
    "ociVersion": "1.0.0",
    "process": {"user": {"uid": 0, "gid": 0}, "args": ["/bin/sh", "-c", probe], "cwd": "/",
                "env": ["PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"]},
    "root": {"path": "rootfs", "readonly": False},
    "hostname": "sandbox",
    "mounts": [
        {"destination": "/proc", "type": "proc", "source": "proc"},
        {"destination": "/dev", "type": "tmpfs", "source": "tmpfs", "options": ["nosuid", "strictatime", "mode=755", "size=65536k"]},
        {"destination": "/sys", "type": "sysfs", "source": "sysfs", "options": ["nosuid", "noexec", "nodev", "ro"]},
    ],
    "linux": {"namespaces": [{"type": t} for t in ("pid", "network", "ipc", "uts", "mount")]},
}, open(sys.argv[1], "w"))
PY
  $sudo "$runsc" --root "$tmp/state" --network=none --ignore-cgroups "$@" \
    run --bundle "$bundle" "tmp-check-$name" >"$tmp/$name.out" 2>"$tmp/$name.err" ||
    { cat "$tmp/$name.err" >&2; fail "$name: runsc run failed"; }
  sed "s/^/    /" "$tmp/$name.out"
}

for handler in runsc runsc-docker; do
  flags="$(pool_runsc_flags "$pool" "$handler")"
  without_key="$(grep -v '^--internal-tmpfs=' <<<"$flags" || true)"
  [ "$flags" != "$without_key" ] || fail "the pool's $handler handler does not set internal-tmpfs"
  echo "==> $handler: $(tr '\n' ' ' <<<"$flags")"

  echo "==> $handler 1. an image with an empty /tmp"
  # shellcheck disable=SC2086 # one flag per word
  run "$handler-key" 1 $flags
  grep '^MOUNT ' "$tmp/$handler-key.out" && fail "$handler: something is mounted on or under /tmp"
  grep -qx 'BEFORE' "$tmp/$handler-key.out" || fail "$handler: a new container's /tmp is not empty"
  $sudo grep -qx hello "$tmp/$handler-key/rootfs/tmp/a.txt" 2>/dev/null ||
    fail "$handler: /tmp/a.txt is not in the container's root filesystem on the host"

  echo "==> $handler 2. without internal-tmpfs"
  # shellcheck disable=SC2086
  run "$handler-nokey" 1 $without_key
  grep -qx 'MOUNT /tmp tmpfs' "$tmp/$handler-nokey.out" ||
    fail "$handler: without internal-tmpfs gVisor did not put its tmpfs on /tmp, so run 1 proves nothing"
  $sudo test -e "$tmp/$handler-nokey/rootfs/tmp/a.txt" && fail "$handler: without internal-tmpfs, /tmp/a.txt reached the host anyway"

  echo "==> $handler 3. an image without /tmp"
  # shellcheck disable=SC2086
  run "$handler-notmp" 0 $flags
  grep -qx 'MISSING' "$tmp/$handler-notmp.out" || fail "$handler: gVisor made a /tmp the image does not have"
done

echo "PASS: under the pool's runsc, both handlers leave /tmp on the root filesystem, empty"
