# OpenSandbox lifecycle server image (pillar 5, ADR042 D1 / w3/m32 t001).
#
# No official opensandbox-server image exists upstream, so this packages the
# PyPI `opensandbox-server` (the FastAPI lifecycle API the host start scripts run
# via `uvx --from opensandbox-server opensandbox-server`) into a cluster-runnable
# image. The in-cluster Deployment (t002) mounts the cluster TOML
# (sandbox-cluster.toml) and the BatchSandbox template ConfigMap, and runs with
# an in-cluster ServiceAccount (no kubeconfig_path).
#
# Build (pushed to the in-cluster Zot by CI, not the host):
#   docker build -f deploy/opensandbox/server.Dockerfile \
#     -t <registry>/opensandbox-server:<ver> deploy/opensandbox
#
# NOTE (m32 t007): this image's sandbox path is validated on a real
# containerd-CRI + gVisor node, NOT the OrbStack mock — see ADR042 D6.
FROM python:3.12.15-slim-trixie@sha256:cb33f7f771ecec2ef1225cf39b159591a040391bd73e4c01f00fdfc4c47611d2

# Apply trixie's fixes while pinned Python images lag Debian security updates:
# perl's critical CVEs plus gzip, PCRE2, SQLite and OpenSSL findings from the
# image scan. Refresh system CA trust alongside certifi's compromised-CA fix.
RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install --yes --no-install-recommends --only-upgrade \
        ca-certificates gzip libpcre2-8-0 libsqlite3-0 libssl3t64 openssl openssl-provider-legacy perl-base \
    && rm -rf /var/lib/apt/lists/*

# Pin the server version; bump deliberately with a re-validation on k3s.
ARG OPENSANDBOX_SERVER_VERSION=0.2.2

# kubectl is not needed (in-cluster SA + the Python k8s client the server already
# depends on). Pin the entire resolved dependency graph, not only the top-level
# package: otherwise a rebuild can silently ingest a new FastAPI/Kubernetes/etc.
# release. The build arg is retained as an explicit release gate and must match
# the reviewed lock.
COPY requirements.lock /tmp/opensandbox-requirements.lock
RUN grep -qx "opensandbox-server==${OPENSANDBOX_SERVER_VERSION}" /tmp/opensandbox-requirements.lock \
    && pip install --no-cache-dir --requirement /tmp/opensandbox-requirements.lock \
    && pip check \
    && rm /tmp/opensandbox-requirements.lock

# bex's carried server patches (each checks itself and fails the build when it
# stops applying):
# - w22/m790: execd-installer also copies bex-exec out of the execd image.
# - w3-routine/m833: the sandbox main container starts in working_dir="/" so a
#   file WORKDIR boots, missing WORKDIRs are not created by the runtime, and
#   removing WORKDIR at runtime never breaks pods/exec.
# - w22/m1088: the sandbox container's env is exactly the create's: no
#   OPENSANDBOX_EGRESS_* split without a network policy, no EXECD of the
#   server's own after the caller's, and no `$$` or `$(NAME)` the kubelet
#   rewrites, in the entrypoint either (w9-routine/180).
# - status.lastTransitionAt is the BatchSandbox phase condition's
#   lastTransitionTime, not the creation time, so a suspend or resume event is
#   dated when it completed.
# - w9/m1116: [kubernetes.sandbox_docker] adds Docker's capabilities and a
#   /var/lib/docker emptyDir to the sandbox container; absent or empty, the pod
#   is unchanged.
# - w8-routine/m986: one sandbox mounts shared filesystems read-only and
#   read-write together: the claim's pod volume is read-only only when every
#   mount of it is, and each mount keeps its own readOnly.
# - w8-routine/m989: a resume carries the BatchSandbox's bex.co/sandbox-https
#   label into the Pod template, so the resumed Pod's TCP 443 reaches the
#   credential broker exactly when bex-api's stamp ahead of the resume says so.
# - w6/536: a create answers for a sandbox that was suspended before the create
#   saw it running, instead of deleting it with its disk 5 minutes later.
COPY patches/server-execd-installer-bex-exec.py /tmp/server-execd-installer-bex-exec.py
RUN python3 /tmp/server-execd-installer-bex-exec.py \
    && rm /tmp/server-execd-installer-bex-exec.py
COPY patches/server-main-container-workdir.py /tmp/server-main-container-workdir.py
RUN python3 /tmp/server-main-container-workdir.py \
    && rm /tmp/server-main-container-workdir.py
COPY patches/server-caller-env.py /tmp/server-caller-env.py
RUN python3 /tmp/server-caller-env.py \
    && rm /tmp/server-caller-env.py
COPY patches/server-status-last-transition.py /tmp/server-status-last-transition.py
RUN python3 /tmp/server-status-last-transition.py \
    && rm /tmp/server-status-last-transition.py
COPY patches/server-sandbox-docker.py /tmp/server-sandbox-docker.py
RUN python3 /tmp/server-sandbox-docker.py \
    && rm /tmp/server-sandbox-docker.py
COPY patches/server-shared-claim-read-only.py /tmp/server-shared-claim-read-only.py
RUN python3 /tmp/server-shared-claim-read-only.py \
    && rm /tmp/server-shared-claim-read-only.py
COPY patches/server-resume-template-labels.py /tmp/server-resume-template-labels.py
RUN python3 /tmp/server-resume-template-labels.py \
    && rm /tmp/server-resume-template-labels.py
COPY patches/server-create-suspended.py /tmp/server-create-suspended.py
RUN python3 /tmp/server-create-suspended.py \
    && rm /tmp/server-create-suspended.py

# Run as non-root; the server binds a high port and needs no privileges.
RUN useradd --create-home --uid 10001 opensandbox
USER 10001

# The config path is provided at runtime via SANDBOX_CONFIG_PATH (mounted
# ConfigMap); the cluster TOML sets [runtime] type=kubernetes and the in-cluster
# ServiceAccount handles auth. Multi-tenant mode comes from the rendered config
# and deliberately has no shared server api_key. The listen port is set in the
# TOML ([server].port).
ENTRYPOINT ["opensandbox-server"]
CMD ["--config", "/etc/opensandbox/sandbox-cluster.toml"]
