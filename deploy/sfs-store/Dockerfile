# The shared-filesystems store's NFS server (w6/m888, docs/ADR104-sandbox-render-parity.md
# § Shared filesystems): the sfs-store StatefulSet's `nfs` container
# (lego/operator/config/sfs-store/statefulset.yaml).
#
# Only the kernel's NFS server userland: rpc.nfsd starts the kernel threads,
# rpc.mountd answers the kernel's export upcalls, exportfs loads the one export
# and nfsdcld keeps the NFSv4 client records on the store's volume, so clients
# reclaim their opens and locks after a restart. No xfsprogs: the store's
# agent (the operator image's /sfs-agent, the pod's other container) sets XFS
# project quotas by syscall. tini is PID 1 so the entrypoint gets SIGTERM and
# daemons that exit are reaped.
#
# Published by .github/workflows/sfs-store-image.yml; the digest is pinned in
# the StatefulSet by a reviewed commit.
FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e

RUN apt-get update \
  && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends nfs-kernel-server tini \
  && rm -rf /var/lib/apt/lists/*

COPY --chmod=0755 entrypoint.sh /usr/local/bin/sfs-store-nfs

LABEL org.opencontainers.image.source="https://github.com/bex-co/bex" \
      org.opencontainers.image.description="bex shared-filesystems store: the kernel NFS server, NFSv4.2 only"

ENTRYPOINT ["/usr/bin/tini", "--", "/usr/local/bin/sfs-store-nfs"]
