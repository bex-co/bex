# OpenSandbox controller image with bex's carried controller patches.
#
# The upstream controller creates its snapshot commit/unpause Jobs — which
# hostPath-mount the node containerd socket — in the SandboxSnapshot's own
# tenant namespace, where PodSecurity "baseline" rejects them, so pause hangs.
# patches/controller-snapshot-job-namespace.patch adds a
# --snapshot-job-namespace flag confining those privileged Jobs to one platform
# namespace. patches/controller-terminal-pod-status.patch makes a failed child
# Pod terminalize its BatchSandbox (w5/m72). This build clones upstream at a
# pinned commit, applies both patches, and mirrors upstream's build flags. Drop
# each patch once its change lands in the pinned upstream release.
#
# Build (CI: deploy.yml step build_opensandbox_controller):
#   docker build -f deploy/opensandbox/controller.Dockerfile \
#     -t <registry>/opensandbox-controller:<ver> deploy/opensandbox

# Cross-compiles on the build host's platform (CGO_ENABLED=0, GOARCH below).
FROM --platform=$BUILDPLATFORM golang:1.26.9-alpine@sha256:3082400e369fa24d5fc60bca20edab3f6d604e0c5a690ec66b295eff4dd87ade AS builder
ARG TARGETOS
ARG TARGETARCH

# Pin the exact upstream commit the carried patch was authored against; bump the
# two together (the patch header records the same SHA).
ARG OPENSANDBOX_COMMIT=e95681e791b33b3893033940cbeaa5ab192bf21b

RUN apk add --no-cache git
WORKDIR /src
RUN git init -q opensandbox \
    && cd opensandbox \
    && git remote add origin https://github.com/alibaba/OpenSandbox \
    && git fetch -q --depth 1 origin "${OPENSANDBOX_COMMIT}" \
    && git checkout -q FETCH_HEAD

COPY patches/controller-snapshot-job-namespace.patch /tmp/snapshot-job-namespace.patch
COPY patches/controller-terminal-pod-status.patch /tmp/terminal-pod-status.patch
COPY patches/controller-fast-pause.patch /tmp/fast-pause.patch
COPY patches/controller-pause-generation-race.patch /tmp/pause-generation-race.patch
COPY patches/controller-save-failure.patch /tmp/save-failure.patch
COPY patches/controller-docker-data.patch /tmp/docker-data.patch
COPY patches/controller-snapshot-job-placement.patch /tmp/snapshot-job-placement.patch
COPY patches/controller-resume-digest.patch /tmp/resume-digest.patch
RUN cd opensandbox \
    && git apply --stat --apply /tmp/snapshot-job-namespace.patch \
    && git apply --stat --apply /tmp/terminal-pod-status.patch \
    && git apply --stat --apply /tmp/fast-pause.patch \
    && git apply --stat --apply /tmp/pause-generation-race.patch \
    && git apply --stat --apply /tmp/save-failure.patch \
    && git apply --stat --apply /tmp/docker-data.patch \
    && git apply --stat --apply /tmp/snapshot-job-placement.patch \
    && git apply --stat --apply /tmp/resume-digest.patch

WORKDIR /src/opensandbox/kubernetes
# go mod download retries (3 attempts, backoff): a single proxy.golang.org TLS
# handshake timeout failed a whole deploy build on 2026-10-04.
RUN n=0; until go mod download; do n=$((n+1)); [ "$n" -ge 3 ] && exit 1; sleep $((n*15)); done

# The pinned upstream requires grpc-gateway v2.27.2, which has CVE-2026-37236
# (CRITICAL, fixed in v2.29.0). The controller links it through Kubernetes'
# tracing, so deploy.yml's CRITICAL gate refuses the image. Drop this once the
# pinned upstream requires v2.29.0 or later.
RUN n=0; until go get github.com/grpc-ecosystem/grpc-gateway/v2@v2.29.0; do n=$((n+1)); [ "$n" -ge 3 ] && exit 1; sleep $((n*15)); done

# Match Go's parallelism to the CI runner's CPU cap; see lego/Dockerfile.
ARG GOMAXPROCS=4
ENV GOMAXPROCS=${GOMAXPROCS}

# Mirror upstream kubernetes/Dockerfile: static, trimmed, no VCS stamping.
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH}" \
    go build -trimpath -buildvcs=false \
    -ldflags "-buildid= -B none -X main.commitID=${OPENSANDBOX_COMMIT}-bex-snapshot-job-ns-terminal-pod-fast-pause-pause-gen-race-save-failure-docker-data-job-placement-resume-digest" \
    -o server ./cmd/controller

# Upstream ships the runtime on golang:alpine (nsenter via util-linux
# availability rationale); keep the same base so behavior matches.
FROM golang:1.26.9-alpine@sha256:3082400e369fa24d5fc60bca20edab3f6d604e0c5a690ec66b295eff4dd87ade
ARG USERID=65532
WORKDIR /workspace
COPY --from=builder /src/opensandbox/kubernetes/server .
USER $USERID
ENTRYPOINT ["/workspace/server"]
