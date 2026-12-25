#!/usr/bin/env bash
# A sandbox's /tmp stays on its root filesystem, which a filesystem snapshot and
# a suspension commit (w4/m819, ADR104 D4). gVisor mounts its own tmpfs on an
# empty /tmp (`mountTmp`, runsc/boot/vfs.go). That tmpfs lives in the sentry's
# memory, so the commit Job, which captures the container's rw layer (ADR042
# D5), never sees it. gVisor skips the tmpfs when /tmp holds anything once the
# container's submounts are mounted, and a submount's mount point is such an
# entry, so the BatchSandbox template mounts an empty read-only volume under
# /tmp.
#
# This runs a container under the runsc the sandbox pool installs, with the
# pool's own runsc_config overlay2 (writes go through the gofer to the host's
# rw layer), three ways:
#   1. with the template's mount: no tmpfs at /tmp, and /tmp/a.txt is in the
#      container's root filesystem on the host, where a commit finds it; the
#      mount itself is read-only;
#   2. without it: gVisor's tmpfs is back and the file is not on the host, so
#      run 1 proves the mount is what keeps /tmp;
#   3. with it, on a root filesystem without /tmp: no tmpfs either. gVisor
#      creates /tmp for the mount point; its mode is printed (the base
#      entrypoint makes it 1777, as gVisor's tmpfs was).
#
# The pool's install item and runsc_config are read from
# infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml
# (scripts/lib/sandbox-pool-runsc.sh), the mount from
# deploy/opensandbox/batchsandbox-template.yaml (an emptyDir is a host
# directory the kubelet bind-mounts), and the root filesystem is busybox's.
#
# Needs Linux, wget, python3 with PyYAML, docker, and root or sudo (CI:
# .github/workflows/sandbox-runsc-tmp.yml on ubuntu-latest, x86_64, the pool's
# only architecture). Elsewhere, --runsc takes a runsc of the same release for
# the host's architecture, e.g. upstream's aarch64 build, whose mount code the
# bex fork does not change:
#
#   bash scripts/sandbox-runsc-tmp-check.sh [--runsc PATH] [--template FILE] [--pool FILE]
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
pool="$repo_root/infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml"
template="$repo_root/deploy/opensandbox/batchsandbox-template.yaml"
image="busybox:1.37@sha256:9db7b59979c38555a39def84a31fb98b5296952f9e3afd4f6f11f05b07adfab0"
runsc=""
while [ $# -gt 0 ]; do
  case "$1" in
    --runsc) runsc="$2"; shift 2 ;;
    --template) template="$2"; shift 2 ;;
    --pool) pool="$2"; shift 2 ;;
    *) echo "usage: $0 [--runsc PATH] [--template FILE] [--pool FILE]" >&2; exit 2 ;;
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
overlay2="$(pool_runsc_overlay2 "$pool")"

# The template's one mount under /tmp: where, and whether read-only.
read -r keep keep_ro < <(python3 - "$template" <<'PY'
import sys, yaml
spec = yaml.safe_load(open(sys.argv[1]))["spec"]["template"]["spec"]
containers = spec.get("containers") or []
sandbox = next((c for c in containers if c.get("name") == "sandbox"), containers[0] if containers else {})
mounts = [m for m in sandbox.get("volumeMounts") or [] if m.get("mountPath", "").startswith("/tmp/")]
if len(mounts) != 1:
    sys.exit(f"FAIL: the template's sandbox container mounts {len(mounts)} volumes under /tmp, not one")
volume = next((v for v in spec.get("volumes") or [] if v.get("name") == mounts[0]["name"]), {})
if "emptyDir" not in volume:
    sys.exit(f"FAIL: the volume mounted at {mounts[0]['mountPath']} is not an emptyDir")
print(mounts[0]["mountPath"], 1 if mounts[0].get("readOnly") else 0)
PY
)
[ -n "${keep:-}" ] || exit 1
echo "==> template mount $keep (read-only: $keep_ro); pool overlay2 = $overlay2"

if [ -z "$runsc" ]; then
  install_pool_runsc "$pool" "$tmp"
  runsc="$tmp/bin/runsc"
fi
"$runsc" --version

echo "==> root filesystem from $image"
cid="$(docker create "$image" /bin/true)"
docker export "$cid" >"$tmp/rootfs.tar"
docker rm "$cid" >/dev/null

# run NAME WITH_MOUNT WITH_TMP: runs the probe in a fresh bundle; leaves its
# output in $tmp/NAME.out and its root filesystem in $tmp/NAME/rootfs.
run() {
  local name="$1" with_mount="$2" with_tmp="$3" bundle="$tmp/$1"
  mkdir -p "$bundle/rootfs" "$tmp/vol-$name"
  $sudo tar -C "$bundle/rootfs" -xf "$tmp/rootfs.tar"
  [ "$with_tmp" = 1 ] || $sudo rm -rf "$bundle/rootfs/tmp"
  python3 - "$bundle/config.json" "$with_mount" "$keep" "$keep_ro" "$tmp/vol-$name" <<'PY'
import json, sys
path, with_mount, keep, ro, source = sys.argv[1:]
probe = (
    'awk \'$2 == "/tmp" { print "MOUNT", $3 }\' /proc/mounts; '
    'echo hello >/tmp/a.txt; '
    f'touch {keep}/x 2>/dev/null && echo KEEP writable; '
    'echo MODE $(stat -c "%a %U" /tmp); '
    'echo LIST $(ls -A /tmp)'
)
mounts = [
    {"destination": "/proc", "type": "proc", "source": "proc"},
    {"destination": "/dev", "type": "tmpfs", "source": "tmpfs", "options": ["nosuid", "strictatime", "mode=755", "size=65536k"]},
    {"destination": "/sys", "type": "sysfs", "source": "sysfs", "options": ["nosuid", "noexec", "nodev", "ro"]},
]
if with_mount == "1":
    mounts.append({"destination": keep, "type": "bind", "source": source, "options": ["rbind"] + (["ro"] if ro == "1" else [])})
json.dump({
    "ociVersion": "1.0.0",
    "process": {"user": {"uid": 0, "gid": 0}, "args": ["/bin/sh", "-c", probe], "cwd": "/",
                "env": ["PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"]},
    "root": {"path": "rootfs", "readonly": False},
    "hostname": "sandbox",
    "mounts": mounts,
    "linux": {"namespaces": [{"type": t} for t in ("pid", "network", "ipc", "uts", "mount")]},
}, open(path, "w"))
PY
  $sudo "$runsc" --root "$tmp/state" --network=none --ignore-cgroups --overlay2="$overlay2" \
    run --bundle "$bundle" "m819-$name" >"$tmp/$name.out" 2>"$tmp/$name.err" ||
    { cat "$tmp/$name.err" >&2; fail "$name: runsc run failed"; }
  sed "s/^/    $name: /" "$tmp/$name.out"
}

echo "==> 1. with the template's mount"
run with 1 1
grep -q '^MOUNT ' "$tmp/with.out" && fail "with the mount, gVisor still put $(grep '^MOUNT ' "$tmp/with.out") on /tmp"
$sudo grep -qx hello "$tmp/with/rootfs/tmp/a.txt" 2>/dev/null ||
  fail "with the mount, /tmp/a.txt is not in the container's root filesystem on the host"
grep -q '^KEEP writable' "$tmp/with.out" && [ "$keep_ro" = 1 ] && fail "$keep is writable"

echo "==> 2. without it"
run without 0 1
grep -qx 'MOUNT tmpfs' "$tmp/without.out" ||
  fail "without the mount gVisor did not put its tmpfs on /tmp, so run 1 proves nothing"
$sudo test -e "$tmp/without/rootfs/tmp/a.txt" && fail "without the mount, /tmp/a.txt reached the host anyway"

echo "==> 3. with the mount, on a root filesystem without /tmp"
run notmp 1 0
grep -q '^MOUNT ' "$tmp/notmp.out" && fail "without /tmp in the image, gVisor put $(grep '^MOUNT ' "$tmp/notmp.out") on it"
$sudo grep -qx hello "$tmp/notmp/rootfs/tmp/a.txt" 2>/dev/null ||
  fail "without /tmp in the image, /tmp/a.txt is not in the root filesystem on the host"

echo "PASS: the template's mount at $keep keeps /tmp on the root filesystem under runsc (overlay2 = $overlay2)"
