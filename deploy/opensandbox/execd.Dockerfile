# OpenSandbox's execd image with bex's exec helper beside execd (w22/m790,
# ADR104 D7).
#
# Every sandbox pod's execd-installer init container copies execd and
# bootstrap.sh out of `execd_image` into /opt/opensandbox, and with bex's
# server patch (patches/server-execd-installer-bex-exec.py) bex-exec too,
# whatever image the sandbox itself runs. The exec wrapper hands each command
# to /opt/opensandbox/bex-exec when it is there (internal/sandbox
# execDispatch), so a command costs the sandbox about a quarter of the CPU the
# shell wrapper does under gVisor. The helper stays out of the user's image
# and out of every snapshot of it.
#
# Build (CI: sandbox-execd-image.yml, on main, for linux/amd64 and arm64; the
# context is lego/):
#   docker build -f deploy/opensandbox/execd.Dockerfile -t <ref> lego
#
# The upstream image is the one sandbox-cluster.toml pinned before; bump the
# two together, and pin this image's published digest as `execd_image`.

# The helper is a static, standard-library-only binary: it builds from its own
# source and go.mod with no module download, cross-compiled on the build host.
FROM --platform=$BUILDPLATFORM golang:1.26.11@sha256:957952ae74dc010608717144399a59a2c6e82ea03d63be1c7ff6577c5a135f93 AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /workspace/backend
COPY backend/go.mod backend/go.sum ./
COPY backend/cmd/bex-exec/main.go ./cmd/bex-exec/
RUN CGO_ENABLED=0 GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH}" GOPROXY=off \
    go build -trimpath -ldflags='-s -w' -o /workspace/bex-exec ./cmd/bex-exec

FROM opensandbox/execd:v1.0.16@sha256:af7b55c861926c1304371c4578007fbaa424538219154a6a49a5d636217d2a3a
# execd's working directory, where the installer copies from.
COPY --from=builder --chmod=0755 /workspace/bex-exec /bex-exec
