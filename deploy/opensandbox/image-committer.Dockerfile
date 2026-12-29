# OpenSandbox image-committer with bex's freeze-first pause patch (w3/m807).
#
# Upstream image-committer unpauses containers between commit and push and does
# not signal container freeze to the controller. patches/image-committer-freeze-first.patch
# adds SNAPSHOT_KEEP_PAUSED and SNAPSHOT_FROZEN_MARKER support (enabled only for
# internal BatchSandbox pause snapshots under --freeze-first-pause) while keeping
# live snapshot behavior unchanged. patches/image-committer-docker-data.patch
# and image-committer/ save Docker's data with the sandbox (w9-routine/m1196,
# ADR104 D6). patches/image-committer-manifest-digest.patch reports the pushed
# manifest's digest, which a resume starts from.
#
# Stage 1 cross-compiles the stdlib-only Go binary and verifies the pinned
# nerdctl release tarball for TARGETARCH on the build host; Stage 2 only copies
# those two binaries onto pinned alpine:3.23, so linux/amd64 and linux/arm64
# both build with no QEMU emulation.
#
# Build (CI: deploy.yml step build_opensandbox_image_committer):
#   docker build -f deploy/opensandbox/image-committer.Dockerfile \
#     -t <registry>/opensandbox-controller:image-committer-<ver> deploy/opensandbox

FROM --platform=$BUILDPLATFORM golang:1.26.9-alpine@sha256:3082400e369fa24d5fc60bca20edab3f6d604e0c5a690ec66b295eff4dd87ade AS builder
ARG TARGETOS
ARG TARGETARCH

# Pin the exact upstream commit the carried patch was authored against; bump
# together with controller.Dockerfile and the patch header.
ARG OPENSANDBOX_COMMIT=e95681e791b33b3893033940cbeaa5ab192bf21b
ARG NERDCTL_VERSION=2.4.3
ARG NERDCTL_SHA256_AMD64=d1a82bae6efc4f69bc00e891d958ff7b477b51d4b3c07ea257c00f35acfa1ddd
ARG NERDCTL_SHA256_ARM64=61380fec4fc6aeba88ce32137e15b6856cfaacdce1ffa3f55dc8efde3fe21336

RUN apk add --no-cache curl git
WORKDIR /src
RUN git init -q opensandbox \
    && cd opensandbox \
    && git remote add origin https://github.com/alibaba/OpenSandbox \
    && git fetch -q --depth 1 origin "${OPENSANDBOX_COMMIT}" \
    && git checkout -q FETCH_HEAD

COPY patches/image-committer-freeze-first.patch /tmp/image-committer-freeze-first.patch
COPY patches/image-committer-docker-data.patch /tmp/image-committer-docker-data.patch
COPY patches/image-committer-manifest-digest.patch /tmp/image-committer-manifest-digest.patch
RUN cd opensandbox \
    && git apply --stat --apply /tmp/image-committer-freeze-first.patch \
    && git apply --stat --apply /tmp/image-committer-docker-data.patch \
    && git apply --stat --apply /tmp/image-committer-manifest-digest.patch
COPY image-committer/ opensandbox/kubernetes/cmd/image-committer/

WORKDIR /src/opensandbox/kubernetes
RUN mkdir -p /out \
    && CGO_ENABLED=0 GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH}" GOPROXY=off \
       go build -trimpath -buildvcs=false -ldflags="-s -w -buildid= -B none" \
       -o /out/image-committer ./cmd/image-committer

RUN case "${TARGETARCH}" in \
      amd64) want="${NERDCTL_SHA256_AMD64}" ;; \
      arm64) want="${NERDCTL_SHA256_ARM64}" ;; \
      *) echo "unsupported TARGETARCH=${TARGETARCH}" >&2; exit 1 ;; \
    esac \
    && url="https://github.com/containerd/nerdctl/releases/download/v${NERDCTL_VERSION}/nerdctl-${NERDCTL_VERSION}-linux-${TARGETARCH}.tar.gz" \
    && n=0; until curl -fsSL --retry 3 --retry-delay 5 -o /tmp/nerdctl.tar.gz "$url"; do n=$((n+1)); [ "$n" -ge 3 ] && exit 1; sleep $((n*10)); done \
    && printf '%s  /tmp/nerdctl.tar.gz\n' "$want" | sha256sum -c - \
    && tar -xzf /tmp/nerdctl.tar.gz -C /out nerdctl \
    && rm -f /tmp/nerdctl.tar.gz

FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
COPY --from=builder --chmod=0755 /out/nerdctl /usr/local/bin/nerdctl
COPY --from=builder --chmod=0755 /out/image-committer /usr/local/bin/image-committer
WORKDIR /workspace
ENTRYPOINT ["/usr/local/bin/image-committer"]
