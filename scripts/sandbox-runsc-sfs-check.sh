#!/usr/bin/env bash
# A shared filesystem behaves under the sandbox pool's runsc as Render's does
# (w6/m888, ADR104 § Shared filesystems): sandboxes that mount one see each
# other's files, a file lock held in one blocks the others, the 100 GB cap
# answers ENOSPC, and the data outlives every sandbox.
#
# This builds production's path on one Linux host and runs two sandboxes
# under the runsc the sandbox pool installs, with the flags of the handler every
# new sandbox runs on (runsc-docker):
#   - the store: an XFS filesystem mounted with the options of
#     StorageClass/bex-sfs-store (project quotas), one directory per workspace
#     and one per shared filesystem below it, with a project quota on the
#     shared filesystem's directory (scaled to 64 MiB here);
#   - the export: the kernel's NFS server exports the store (NFSv4.2, fsid=0),
#     with the options deploy/sfs-store/entrypoint.sh serves, and the host
#     mounts it with the options of StorageClass/bex-sfs, as a sandbox node
#     mounts the workspace's volume;
#   - the mount: each sandbox bind-mounts the shared filesystem's directory
#     at /data, as the kubelet's subPath does.
# It checks, in order:
#   0. the export serves a mount from a reserved source port and refuses one
#      from an unprivileged port;
#   1. a file written in one sandbox is read in the other, both ways, and a
#      file created after both started is seen;
#   2. an exclusive flock(2) held in one sandbox makes a non-blocking flock in
#      the other fail, a blocking one waits for it, and the lock passes back
#      once released; the same for an fcntl(2) write lock (SQLite's
#      rollback journal and git use these), and two processes in one sandbox
#      still exclude each other;
#   3. a write past the quota fails with ENOSPC ("No space left on device"),
#      as XFS answers a full project quota;
#   4. after both sandboxes are deleted the files are on the store, and a new
#      sandbox reads them;
#   5. a sandbox whose mount is read-only reads the files and cannot write,
#      while the other one still writes.
# Stock gVisor keeps every file lock inside one sandbox's sentry ("File lock
# using gofer file handled internally"), so step 2 fails on it; bex's runsc
# from release-20260622.0-bex.4 on takes each lock on the host file as well.
#
# Needs Linux with xfs, nfsd and the NFS client, nfs-kernel-server,
# nfs-common, xfsprogs, wget, python3 with PyYAML, docker (or --rootfs), and root or sudo
# (CI: .github/workflows/sandbox-runsc-sfs.yml on ubuntu-latest, x86_64, the
# pool's only architecture). Elsewhere, --runsc takes a runsc built from the
# same source for the host's architecture:
#
#   bash scripts/sandbox-runsc-sfs-check.sh [--runsc PATH] [--rootfs TAR] [--pool FILE] [--skip-quota] [--no-nfs]
#
# --skip-quota and --no-nfs are for a host that lacks XFS quotas or cannot run
# an NFS server for itself, such as a privileged container on Docker Desktop: the store
# mounts without prjquota and step 3 is skipped, or the sandboxes share the
# store's directory without the NFS hop. CI passes neither.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
pool="$repo_root/infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml"
image="python:3.13-alpine@sha256:758d04216452bb905dc25d2c34792b88c111eb4306b754a4cabb655293fca8a5"
runsc=""
rootfs_tar=""
skip_quota=0
no_nfs=0
while [ $# -gt 0 ]; do
  case "$1" in
    --runsc) runsc="$2"; shift 2 ;;
    --rootfs) rootfs_tar="$2"; shift 2 ;;
    --pool) pool="$2"; shift 2 ;;
    --skip-quota) skip_quota=1; shift ;;
    --no-nfs) no_nfs=1; shift ;;
    *) echo "usage: $0 [--runsc PATH] [--rootfs TAR] [--pool FILE] [--skip-quota] [--no-nfs]" >&2; exit 2 ;;
  esac
done

entrypoint="$repo_root/deploy/sfs-store/entrypoint.sh"
export_options="$(sed -n 's/^exportfs -o \([^ ]*\) .*/\1/p' "$entrypoint")"
[ -n "$export_options" ] || { echo "no 'exportfs -o' line in $entrypoint" >&2; exit 2; }
# class_options FILE: the mountOptions of FILE's StorageClass, comma-separated.
class_options() {
  python3 - "$repo_root/deploy/gitops/base/$1" <<'PY'
import sys, yaml
classes = [d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d["kind"] == "StorageClass"]
if len(classes) != 1:
    sys.exit(f"{sys.argv[1]} has {len(classes)} StorageClasses, not one")
print(",".join(classes[0]["mountOptions"]))
PY
}
store_options="$(class_options sfs-store-storageclass.yaml)"
nfs_options="$(class_options sfs-csi-nfs.yaml)"

sudo=""
[ "$(id -u)" = 0 ] || sudo=sudo
tmp="$(mktemp -d)"
state="$tmp/state"
store="$tmp/store"
nfs="$tmp/nfs"
nfs_ro="$tmp/nfs-ro"
sfs_rel="ws/sfs-probe"
quota_mib=64
ids=()

cleanup() {
  set +e
  for id in "${ids[@]}"; do $sudo timeout 20 "$runsc" --root "$state" delete -force "$id" >/dev/null 2>&1; done
  $sudo umount -l "$nfs_ro" 2>/dev/null
  $sudo umount -l "$nfs" 2>/dev/null
  [ "$no_nfs" = 1 ] || $sudo exportfs -u "127.0.0.1:$store" 2>/dev/null
  $sudo umount -l "$store" 2>/dev/null
  $sudo umount -l "$state/null-netns" 2>/dev/null # runsc's empty network namespace
  $sudo rm -rf "$tmp"
}
trap cleanup EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

# shellcheck source=scripts/lib/sandbox-pool-runsc.sh
. "$repo_root/scripts/lib/sandbox-pool-runsc.sh"
flags="$(pool_runsc_flags "$pool" runsc-docker | tr '\n' ' ')"
if [ -z "$runsc" ]; then
  install_pool_runsc "$pool" "$tmp"
  runsc="$tmp/bin/runsc"
fi
"$runsc" --version
echo "==> pool flags: $flags"

if [ -z "$rootfs_tar" ]; then
  echo "==> root filesystem from $image"
  cid="$(docker create "$image" /bin/true)"
  docker export "$cid" >"$tmp/rootfs.tar"
  docker rm "$cid" >/dev/null
  rootfs_tar="$tmp/rootfs.tar"
fi

echo "==> the store: XFS with project quotas, ${quota_mib} MiB on $sfs_rel"
mkdir -p "$store" "$nfs" "$nfs_ro"
truncate -s 512M "$tmp/store.img"
mkfs.xfs -q "$tmp/store.img"
if [ "$skip_quota" = 1 ]; then
  $sudo mount -o "loop,${store_options//prjquota/noquota}" "$tmp/store.img" "$store"
  $sudo mkdir -p "$store/$sfs_rel"
else
  $sudo mount -o "loop,$store_options" "$tmp/store.img" "$store"
  $sudo mkdir -p "$store/$sfs_rel"
  $sudo xfs_quota -x -c "project -s -p $store/$sfs_rel 4242" -c "limit -p bhard=${quota_mib}m 4242" "$store" >/dev/null
fi

# start_nfs_export: the kernel's NFS server exports the store as the NFSv4 root
# (fsid=0), as the sfs-store pod does, and the host mounts it as a sandbox
# node does. The grace period is cut to 10 s so that locks are granted soon
# after the server starts, and the mount is soft (the last of hard and soft
# counts), so a server that stops cannot hang the host. The unprivileged mount
# is tried first: with the store already mounted, the kernel would reuse that
# mount's connection for it. The read-only mount is the one a node makes for a
# sandbox that mounts its filesystems read-only.
start_nfs_export() {
  echo "==> the export: the kernel's NFS server, NFSv4.2, mounted on the host"
  $sudo mkdir -p /proc/fs/nfsd
  grep -q " /proc/fs/nfsd " /proc/mounts || $sudo mount -t nfsd nfsd /proc/fs/nfsd
  $sudo rpc.nfsd 0
  echo 10 | $sudo tee /proc/fs/nfsd/nfsv4gracetime /proc/fs/nfsd/nfsv4leasetime >/dev/null
  pgrep -x rpc.mountd >/dev/null || $sudo rpc.mountd --no-nfs-version 3 --no-udp
  $sudo rpc.nfsd --no-nfs-version 3 8
  $sudo exportfs -o "$export_options" "127.0.0.1:$store"
  echo "==> 0. the export serves reserved source ports only"
  local mount_options="$nfs_options,soft,timeo=30,retrans=2" refusal
  if refusal="$($sudo mount -t nfs -o "$mount_options,noresvport" 127.0.0.1:/ "$nfs" 2>&1)"; then
    fail "the export served a mount from an unprivileged source port"
  fi
  grep -qi "operation not permitted" <<<"$refusal" || fail "the unprivileged mount failed for another reason: $refusal"
  $sudo mount -t nfs -o "$mount_options" 127.0.0.1:/ "$nfs"
  grep -q " $nfs nfs4 " /proc/mounts || fail "the store is not NFS-mounted at $nfs"
  $sudo mount -t nfs -o "$mount_options,ro" 127.0.0.1:/ "$nfs_ro"
  sleep 11 # the grace period
}
if [ "$no_nfs" = 1 ]; then
  echo "==> SKIPPED (--no-nfs): the export; the sandboxes share the store's directory"
  $sudo mount --bind "$store" "$nfs"
  $sudo mount --bind -o ro "$store" "$nfs_ro"
else
  start_nfs_export
fi

# start NAME [MOUNT ACCESS]: a sandbox whose /data is the shared filesystem's
# directory on MOUNT (the NFS mount), with ACCESS rw or ro. Its init runs until
# stop NAME.
start() {
  local name="$1" mount="${2:-$nfs}" access="${3:-rw}" bundle="$tmp/$1"
  mkdir -p "$bundle/rootfs"
  $sudo tar -C "$bundle/rootfs" -xf "$rootfs_tar"
  python3 - "$bundle/config.json" "$mount/$sfs_rel" "$access" <<'PY'
import json, sys
path, source, access = sys.argv[1:]
json.dump({
    "ociVersion": "1.0.0",
    "process": {"user": {"uid": 0, "gid": 0}, "cwd": "/",
                "args": ["/bin/sh", "-c", "while [ ! -e /run/stop ]; do sleep 0.2; done"],
                "env": ["PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"]},
    "root": {"path": "rootfs", "readonly": False},
    "hostname": "sandbox",
    "mounts": [
        {"destination": "/proc", "type": "proc", "source": "proc"},
        {"destination": "/dev", "type": "tmpfs", "source": "tmpfs", "options": ["nosuid", "strictatime", "mode=755", "size=65536k"]},
        {"destination": "/sys", "type": "sysfs", "source": "sysfs", "options": ["nosuid", "noexec", "nodev", "ro"]},
        {"destination": "/data", "type": "bind", "source": source, "options": ["rbind", access]},
    ],
    "linux": {"namespaces": [{"type": t} for t in ("pid", "network", "ipc", "uts", "mount")]},
}, open(path, "w"))
PY
  # shellcheck disable=SC2086 # one flag per word
  $sudo "$runsc" --root "$state" --network=none --ignore-cgroups $flags \
    run --detach --bundle "$bundle" "m888-$name" >"$tmp/$name.err" 2>&1 ||
    { cat "$tmp/$name.err" >&2; fail "$name: runsc run failed"; }
  ids+=("m888-$name")
}
# run_in NAME CMD: runs CMD with sh in sandbox NAME; its status is the command's.
run_in() { $sudo "$runsc" --root "$state" exec "m888-$1" /bin/sh -c "$2"; }
run_bg() { $sudo "$runsc" --root "$state" exec --detach "m888-$1" /bin/sh -c "$2" >/dev/null; }
# stop NAME: ends sandbox NAME's init and waits until the sandbox is gone.
stop() {
  run_in "$1" 'touch /run/stop'
  for _ in $(seq 1 100); do
    $sudo "$runsc" --root "$state" ps "m888-$1" >/dev/null 2>&1 || return 0
    sleep 0.1
  done
  fail "$1 did not stop"
}
wait_for() { # wait_for NAME FILE: until FILE exists in the store (a holder's signal)
  for _ in $(seq 1 100); do $sudo test -e "$store/$sfs_rel/$2" && return 0; sleep 0.1; done
  fail "$1 never wrote $2"
}

echo "==> two sandboxes mount $sfs_rel at /data"
start a
start b

echo "==> 1. writes are seen both ways"
run_in a 'echo from-a >/data/a.txt'
[ "$(run_in b 'cat /data/a.txt')" = from-a ] || fail "b does not read a's file"
run_in b 'echo from-b >/data/b.txt'
[ "$(run_in a 'cat /data/b.txt')" = from-b ] || fail "a does not read b's file"
run_in b 'echo appended >>/data/a.txt'
[ "$(run_in a 'tail -n1 /data/a.txt')" = appended ] || fail "a does not see b's change to its own file"
run_in a 'ls /data' | grep -qx b.txt || fail "a's listing misses b's new file"

echo "==> 2. file locks cross sandboxes"
run_bg a 'flock -x /data/flock.lock -c "touch /data/flock.held; sleep 4; rm /data/flock.held"'
wait_for a flock.held
if run_in b 'flock -n -x /data/flock.lock -c true'; then
  fail "b took an exclusive flock that a holds: flock(2) stays inside one sandbox"
fi
run_in b 'flock -n -s /data/flock.lock -c true' && fail "b took a shared flock while a holds an exclusive one"
start_wait=$(date +%s)
run_in b 'flock -x /data/flock.lock -c "test ! -e /data/flock.held"' || fail "b's blocking flock returned while a still held it"
[ $(($(date +%s) - start_wait)) -ge 1 ] || fail "b's blocking flock did not wait for a"
run_in a 'flock -n -x /data/flock.lock -c true' || fail "a cannot take the flock back once b released it"
run_bg a 'flock -s /data/flock.lock -c "touch /data/shared.held; sleep 3; rm /data/shared.held"'
wait_for a shared.held
run_in b 'flock -n -s /data/flock.lock -c true' || fail "b cannot share a shared flock a holds"
run_in b 'flock -n -x /data/flock.lock -c true' && fail "b took an exclusive flock while a holds a shared one"
run_in a 'flock -x /data/flock.lock -c true' # wait the holder out
run_bg a 'flock -x /data/flock.lock -c "touch /data/inner.held; sleep 3; rm /data/inner.held"'
wait_for a inner.held
run_in a 'flock -n -x /data/flock.lock -c true' && fail "two processes in one sandbox both took an exclusive flock"
run_in a 'flock -x /data/flock.lock -c true'

fcntl_probe='
import errno, fcntl, os, sys, time
f = open("/data/fcntl.lock", "a+")
mode = sys.argv[1]
if mode == "hold":
    fcntl.lockf(f, fcntl.LOCK_EX, 100, 10)  # bytes 10-109, a byte range as SQLite locks
    open("/data/fcntl.held", "w").close()
    time.sleep(4)
    os.unlink("/data/fcntl.held")
    sys.exit(0)
try:
    fcntl.lockf(f, fcntl.LOCK_EX | fcntl.LOCK_NB, 1, int(sys.argv[2]))  # one byte
except OSError as e:
    sys.exit(3 if e.errno in (errno.EAGAIN, errno.EACCES) else 4)
'
run_in a "printf '%s' '$fcntl_probe' >/data/fcntl_probe.py"
run_bg a 'python3 /data/fcntl_probe.py hold'
wait_for a fcntl.held
status=0; run_in b 'python3 /data/fcntl_probe.py try 50' || status=$?
[ "$status" = 3 ] || fail "b took an fcntl write lock on a byte a holds (status $status)"
run_in b 'python3 /data/fcntl_probe.py try 200' || fail "b cannot lock a byte outside a's range"
for _ in $(seq 1 60); do $sudo test -e "$store/$sfs_rel/fcntl.held" || break; sleep 0.1; done
run_in b 'python3 /data/fcntl_probe.py try 50' || fail "b cannot take the fcntl lock once a released it"

if [ "$skip_quota" = 1 ]; then
  echo "==> 3. SKIPPED (--skip-quota): a write past the quota"
else
# XFS answers a full project quota with ENOSPC, as if the directory's own
# filesystem were full (user and group quotas answer EDQUOT).
echo "==> 3. a write past the ${quota_mib} MiB quota fails with ENOSPC"
out="$(run_in a "dd if=/dev/zero of=/data/big bs=1M count=$((quota_mib * 2)) conv=fsync 2>&1; echo status=\$?")"
grep -q 'status=0' <<<"$out" && fail "a wrote $((quota_mib * 2)) MiB past a ${quota_mib} MiB quota"
grep -qi 'no space left on device' <<<"$out" || fail "the write past the quota failed without ENOSPC: $out"
run_in a 'rm /data/big'
fi

echo "==> 4. the data outlives both sandboxes"
stop a
stop b
ids=()
$sudo grep -qx from-a "$store/$sfs_rel/a.txt" || fail "a's file is not on the store after both sandboxes were deleted"
start c
[ "$(run_in c 'cat /data/b.txt')" = from-b ] || fail "a new sandbox does not read the files the deleted ones wrote"

echo "==> 5. a read-only mount reads and cannot write"
start d "$nfs_ro" ro
[ "$(run_in d 'cat /data/b.txt')" = from-b ] || fail "a read-only mount does not read the shared filesystem"
out="$(run_in d 'echo from-d >/data/d.txt; echo status=$?' 2>&1)"
grep -q 'status=0' <<<"$out" && fail "a sandbox wrote through its read-only mount"
grep -qi 'read-only file system' <<<"$out" || fail "the write through a read-only mount failed without EROFS: $out"
run_in c 'echo from-c >/data/c.txt' || fail "a read-only mount in one sandbox stopped another's writes"
[ "$(run_in d 'cat /data/c.txt')" = from-c ] || fail "a read-only mount does not see another sandbox's new file"

via="over NFS"; [ "$no_nfs" = 1 ] && via="(no NFS: --no-nfs)"
quota="an ENOSPC quota"; [ "$skip_quota" = 1 ] && quota="no quota check (--skip-quota)"
echo "PASS: two sandboxes under runsc share $sfs_rel $via with cross-sandbox flock and fcntl locks, $quota, data that outlives them, and a read-only mount (${flags% })"
