#!/bin/bash
# The sfs-store pod's NFS server (w6/m888, docs/ADR104-sandbox-render-parity.md
# § Shared filesystems). The kernel's nfsd serves $SFS_ROOT/data as the NFSv4
# root (fsid=0), NFSv4.2 over TCP only, to the sandbox nodes' NFS client. The
# sequence is scripts/sandbox-runsc-sfs-check.sh's start_nfs_export, which CI
# runs under the pool's runsc.
#
# nfsd runs per network namespace, in the kernel, so it outlives this process:
# on SIGTERM the export is removed and the threads are stopped (`rpc.nfsd 0`),
# or the pod's network namespace stays alive with a server in it. A container
# restart inside the same pod starts from `rpc.nfsd 0` for the same reason.
#
# nfsdcld keeps the NFSv4 client records under $SFS_ROOT/nfsdcld, outside the
# export, so after a restart the nodes reclaim their opens and locks during the
# grace period instead of their processes getting EIO. Grace and lease are 10 s,
# so a restart holds new opens and locks for 10 s.
set -euo pipefail

root="${SFS_ROOT:-/srv/sfs}"
data="$root/data"
clients="$root/nfsdcld"
pipefs=/run/rpc_pipefs
threads="${SFS_NFSD_THREADS:-16}"
grace="${SFS_NFSD_GRACE_SECONDS:-10}"

log() { printf 'sfs-store-nfs: %s\n' "$*" >&2; }
# rpc.nfsd 0 fails when no threads run, so it runs only when some do.
stop_nfsd() { [ "$(cat /proc/fs/nfsd/threads)" = 0 ] || rpc.nfsd 0; }

mountd_pid=""
cld_pid=""
stopping=0

stop() {
  stopping=1
  log "stopping: removing the export"
  exportfs -ua || log "exportfs -ua failed"
  log "stopping: nfsd threads"
  stop_nfsd || log "rpc.nfsd 0 failed"
  local pid
  for pid in "$mountd_pid" "$cld_pid"; do
    [ -n "$pid" ] || continue
    kill -TERM "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  done
  umount "$pipefs" 2>/dev/null || true
  umount /proc/fs/nfsd 2>/dev/null || true
  log "stopped: no export, no nfsd threads, mountd and nfsdcld exited"
}
trap 'stop; exit 0' TERM INT

mkdir -p "$data" "$clients" "$pipefs"
grep -q " /proc/fs/nfsd " /proc/mounts || mount -t nfsd nfsd /proc/fs/nfsd
grep -q " $pipefs " /proc/mounts || mount -t rpc_pipefs sunrpc "$pipefs"
# A server a previous container left running in this network namespace.
stop_nfsd
exportfs -ua
# Writable only while nfsd is stopped.
echo "$grace" >/proc/fs/nfsd/nfsv4gracetime
echo "$grace" >/proc/fs/nfsd/nfsv4leasetime

# nfsd waits about a second for nfsdcld when it starts, so it starts first.
nfsdcld -F -p "$pipefs" -s "$clients" &
cld_pid=$!
# No MOUNT protocol, so no rpcbind: mountd only answers the kernel's export
# upcalls.
rpc.mountd -F --no-nfs-version 2 --no-nfs-version 3 --no-udp &
mountd_pid=$!

# `secure` (exportfs's default, spelled out): only a reserved source port is
# served, which the nodes' kernel client uses. no_root_squash because sandboxes
# run as root. sandbox-runsc-sfs-check.sh reads these options from this line.
exportfs -o rw,sync,fsid=0,no_subtree_check,no_root_squash,secure "*:$data"
# NFSv2 is not in the kernel at all (rpc.nfsd refuses to name it).
rpc.nfsd --no-nfs-version 3 --no-nfs-version 4.0 --no-nfs-version 4.1 --nfs-version 4.2 \
  --no-udp "$threads"
log "serving $data as the NFSv4 root: versions $(cat /proc/fs/nfsd/versions), $(cat /proc/fs/nfsd/threads) threads, grace $(cat /proc/fs/nfsd/nfsv4gracetime) s"
exportfs -v >&2

# Either daemon exiting ends the container, so the kubelet restarts it.
status=0
wait -n "$mountd_pid" "$cld_pid" || status=$?
[ "$stopping" = 1 ] && exit 0
log "a daemon exited ($status); stopping"
stop
exit 1
