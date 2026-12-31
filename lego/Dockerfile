# Build the bex binaries from the multi-module workspace (build context is
# lego/). One image, several entrypoints — the manager (operator module,
# mechanism), the wake activator, the static-site origin server, the Postgres
# SNI proxy (operator module too), bex-api, the isolated SSH gateway, and the
# read-only public object-storage gateway, the S3 API and the sandbox ports edge
# (backend module, business logic), all sharing the types module (the CRD
# contract). Each non-default Deployment overrides command (/api, /activator,
# /staticserver, /pg-sni-proxy, /ssh-gateway, /objectgw, /s3gw, /log-forwarder, /sandbox-ports), and the Key Value backup CronJob's encrypt stage runs
# /backup-encrypt out of this same image (w7/m85 — it used to download the age
# release into an alpine container standing next to the plaintext RDB). The
# shared-filesystem store's agent sidecar runs /sfs-agent (w6/m888).
# The builder runs on the build host's own platform and cross-compiles: every
# binary below is CGO_ENABLED=0 with GOARCH=${TARGETARCH}, so an ARM64 runner
# no longer compiles amd64 under emulation (w6/m158). Go cross-builds are
# byte-identical to native ones.
FROM --platform=$BUILDPLATFORM golang:1.26.12@sha256:2c0eaf6743e8e92dbd002be17345b4abe0579a4c76cb393d2bd7cf1c6d23f8bb AS builder
ARG TARGETOS
ARG TARGETARCH

WORKDIR /workspace
# Module graph first for layer caching. types/ is a local `replace` target of the
# other two modules, so its (tiny) source must be present before `go mod download`.
COPY operator/go.mod operator/go.sum ./operator/
COPY backend/go.mod  backend/go.sum  ./backend/
COPY types/ ./types/
# go mod download retries (3 attempts, backoff): a single proxy.golang.org TLS
# handshake timeout failed a whole deploy build on 2026-10-04.
RUN cd operator && n=0; until go mod download; do n=$((n+1)); [ "$n" -ge 3 ] && exit 1; sleep $((n*15)); done
RUN cd backend  && n=0; until go mod download; do n=$((n+1)); [ "$n" -ge 3 ] && exit 1; sleep $((n*15)); done

# Source (relies on .dockerignore to filter to *.go + go.mod/go.sum)
COPY operator/ ./operator/
COPY backend/  ./backend/

# Go sizes build parallelism (-p) and per-process threads from every host CPU,
# and its cgroup-aware default cannot see a CI runner's CPU limit from inside a
# BuildKit step: uncapped, `go build` once exhausted a 512-PID runner ("failed
# to create new OS thread", run 41987595478). deploy.yml passes the runner's
# CPU count; 4 suits a laptop or a 4-CPU runner.
ARG GOMAXPROCS=4
ENV GOMAXPROCS=${GOMAXPROCS}
# Build for TARGETARCH (amd64 in deploy.yml).
# Each module builds in its own dir; the `replace …/lego/types => ../types` in
# each go.mod resolves the shared contract without a workspace file.
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/manager ./cmd/manager
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/activator ./cmd/activator
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/staticserver ./cmd/staticserver
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/pg-sni-proxy ./cmd/pg-sni-proxy
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/kv-sni-proxy ./cmd/kv-sni-proxy
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/kv-internal-proxy ./cmd/kv-internal-proxy
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/egress-meter ./cmd/egress-meter
# The Managed OIDC CSI node driver: each pod's own token files (w41/m9).
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/oidc-csi ./cmd/oidc-csi
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/listener-reader ./cmd/listener-reader
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/edge-cache ./cmd/edge-cache
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/backup-encrypt ./cmd/backup-encrypt
# The no-redirect health probe a service's init container installs into its pod (w8/m133).
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath -ldflags='-s -w' -o /workspace/health-probe ./cmd/health-probe
# The SFTP server the SSH gateway execs in a service's app container for scp and sftp (w6/m996).
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath -ldflags='-s -w' -o /workspace/ssh-helper ./cmd/ssh-helper
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/native-resolve ./cmd/native-resolve
# native-init ships inside every native tenant service image (w8/m88, w8/290): stripped
# and path-free so each release adds one small, reproducible layer.
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath -ldflags='-s -w' -o /workspace/native-init ./cmd/native-init
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/disk-snapshot ./cmd/disk-snapshot
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath -ldflags='-s -w' -o /workspace/disk-chown ./cmd/disk-chown
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/drain-guard ./cmd/drain-guard
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath -ldflags='-s -w' -o /workspace/apiserver-handoff ./cmd/apiserver-handoff
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/node-fence ./cmd/node-fence
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/image-pull-proxy ./cmd/image-pull-proxy
# The static-site publish Job's compression step (w6/m744). It decodes images a
# customer published (w8-routine/m1002), so its codecs are built without their
# assembly: every read and write of a pixel is bounds-checked Go.
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -tags noasm -o /workspace/static-variants ./cmd/static-variants
# The static-site publish Job's store step: the site's upload and a rollback's copy in the store (w37/m1138).
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath -ldflags='-s -w' -o /workspace/static-publish ./cmd/static-publish
# A build's S3 cache-save phase, which runs beside BuildKit (docs/ADR060 D3).
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath -ldflags='-s -w' -o /workspace/cache-save ./cmd/cache-save
# The shared-filesystem store's agent: SFS directories, XFS project limits, the usage gauge (w6/m888).
RUN --mount=type=cache,target=/root/.cache/go-build cd operator && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/sfs-agent ./cmd/sfs-agent
# Output name must not be "api" — that collides with the cmd/api source dir, so
# go build would write the binary INTO that directory.
RUN --mount=type=cache,target=/root/.cache/go-build cd backend  && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/bexapi ./cmd/api
RUN --mount=type=cache,target=/root/.cache/go-build cd backend  && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/ssh-gateway ./cmd/ssh-gateway
RUN --mount=type=cache,target=/root/.cache/go-build cd backend  && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/objectgw ./cmd/objectgw
RUN --mount=type=cache,target=/root/.cache/go-build cd backend  && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/s3gw ./cmd/s3gw
RUN --mount=type=cache,target=/root/.cache/go-build cd backend  && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/log-forwarder ./cmd/log-forwarder
RUN --mount=type=cache,target=/root/.cache/go-build cd backend  && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o /workspace/sandbox-ports ./cmd/sandbox-ports

# Use distroless as minimal base image to package the binaries
# Refer to https://github.com/GoogleContainerTools/distroless for more details
FROM gcr.io/distroless/static:nonroot@sha256:d62067879de890a1def9da0e7766b7d20810a5e5555cef8506b752437d7a3e88
WORKDIR /
COPY --from=builder /workspace/manager .
COPY --from=builder /workspace/bexapi /api
COPY --from=builder /workspace/activator /activator
COPY --from=builder /workspace/staticserver /staticserver
COPY --from=builder /workspace/pg-sni-proxy /pg-sni-proxy
COPY --from=builder /workspace/kv-sni-proxy /kv-sni-proxy
COPY --from=builder /workspace/kv-internal-proxy /kv-internal-proxy
COPY --from=builder /workspace/egress-meter /egress-meter
COPY --from=builder /workspace/oidc-csi /oidc-csi
COPY --from=builder /workspace/listener-reader /listener-reader
COPY --from=builder /workspace/edge-cache /edge-cache
COPY --from=builder /workspace/backup-encrypt /backup-encrypt
COPY --from=builder /workspace/health-probe /health-probe
# The same helper in a directory of its own: where the cluster serves image
# volumes, a tenant pod mounts this directory of bex's image read-only at
# /bex-health (subPath bex-health), so it sees the helper and nothing else of
# the image (w6/m624). containerd mounts only a directory subPath from an image
# volume. /health-probe stays for the bex-health-probe-install init container,
# whose own volume shadows /bex-health.
COPY --from=builder /workspace/health-probe /bex-health/health-probe
# The SSH gateway's file-transfer helper sits beside it, so the same mount gives
# a service /bex-health/ssh-helper (w6/m996): from the image volume directly,
# or copied by the installer from /ssh-helper, which sits beside /health-probe.
COPY --from=builder /workspace/ssh-helper /ssh-helper
COPY --from=builder /workspace/ssh-helper /bex-health/ssh-helper
COPY --from=builder /workspace/native-resolve /native-resolve
COPY --from=builder /workspace/native-init /native-init
COPY --from=builder /workspace/disk-snapshot /disk-snapshot
COPY --from=builder /workspace/disk-chown /disk-chown
COPY --from=builder /workspace/drain-guard /drain-guard
COPY --from=builder /workspace/apiserver-handoff /apiserver-handoff
COPY --from=builder /workspace/node-fence /node-fence
COPY --from=builder /workspace/image-pull-proxy /image-pull-proxy
COPY --from=builder /workspace/static-variants /static-variants
COPY --from=builder /workspace/static-publish /static-publish
COPY --from=builder /workspace/cache-save /cache-save
COPY --from=builder /workspace/sfs-agent /sfs-agent
COPY --from=builder /workspace/ssh-gateway /ssh-gateway
COPY --from=builder /workspace/objectgw /objectgw
COPY --from=builder /workspace/s3gw /s3gw
COPY --from=builder /workspace/log-forwarder /log-forwarder
COPY --from=builder /workspace/sandbox-ports /sandbox-ports
USER 65532:65532

# Default entrypoint is the operator; the api Deployment sets command: ["/api"].
ENTRYPOINT ["/manager"]
