# Ory Hydra, built from the release UPSTREAM names plus bex's reviewed patches
# (w4/m743, docs/ADR012-auth.md §7).
#
# patches/0001-fosite-match-a-localhost-loopback-redirect-on-any-port.patch
# lets a client registered with http://localhost/<path> redirect to
# http://localhost:<any port>/<path>, as the release already allows for
# 127.0.0.1 and ::1 (RFC 8252 §7.3). Claude Code sends
# http://localhost:<random port>/callback, so without it `claude mcp add
# --client-id claude` never matches a registered redirect. The registered
# hostname must still equal the requested one, and the path and query rules
# are unchanged. The patch comes out once an upstream release carries an
# equivalent fix.
#
# The build mirrors the release's own: CGO with the `sqlite` tag (the e2e
# harnesses run Hydra on DSN=memory) and the same version ldflags, with the
# commit gaining a `-bex.<revision>` suffix that `hydra version` shows. The
# binary is linked statically, so it does not depend on the runtime image's
# musl. The runtime stage is the release image itself, so everything else in
# it (Alpine, CA certificates, the nonroot user, the entrypoint) is the
# release's own; only /usr/bin/hydra is replaced.
#
# CGO does not cross-compile here, so each platform builds on a runner of its
# own architecture (CI: .github/workflows/hydra-image.yml):
#   docker buildx build --platform linux/arm64 deploy/hydra

FROM golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab AS builder
ENV GOTOOLCHAIN=local CGO_ENABLED=1
RUN apk add --no-cache build-base git
COPY UPSTREAM /bex/UPSTREAM
COPY patches/ /bex/patches/
WORKDIR /src/hydra
# The release tag must still name the reviewed commit.
RUN . /bex/UPSTREAM \
    && git init -q . \
    && git remote add origin https://github.com/ory/hydra \
    && git fetch -q --depth 1 origin "refs/tags/v${HYDRA_VERSION}:refs/tags/v${HYDRA_VERSION}" \
    && tagged="$(git rev-parse "v${HYDRA_VERSION}^{commit}")" \
    && { [ "$tagged" = "$HYDRA_COMMIT" ] || { echo "v${HYDRA_VERSION} is $tagged, UPSTREAM says $HYDRA_COMMIT" >&2; exit 1; }; } \
    && git -c advice.detachedHead=false checkout -q "$HYDRA_COMMIT"
# A patch that no longer applies fails the build.
RUN for patch in /bex/patches/*.patch; do \
      git apply --check "$patch" && git apply "$patch" || { echo "$patch does not apply" >&2; exit 1; }; \
    done
# go mod download retries (3 attempts, backoff): one proxy.golang.org timeout
# must not fail the build (deploy/opensandbox/controller.Dockerfile).
RUN n=0; until go mod download; do n=$((n+1)); [ "$n" -ge 3 ] && exit 1; sleep $((n*15)); done
# The patched package's tests, upstream's and the patch's own.
RUN --mount=type=cache,target=/root/.cache/go-build \
    go vet ./fosite/ && go test ./fosite/
RUN --mount=type=cache,target=/root/.cache/go-build . /bex/UPSTREAM \
    && commit="${HYDRA_COMMIT}-bex.${BEX_REVISION}" \
    && date="$(TZ=UTC git log -1 --format=%cd --date=format-local:%Y-%m-%dT%H:%M:%SZ "$HYDRA_COMMIT")" \
    && config=github.com/ory/hydra/v2/driver/config \
    && go build -trimpath -tags sqlite -o /out/hydra \
      -ldflags "-s -w -linkmode external -extldflags -static -X $config.Version=v${HYDRA_VERSION} -X $config.Commit=${commit} -X $config.Date=${date}" \
      . \
    && /out/hydra version

# The release image of UPSTREAM's HYDRA_VERSION, by index digest.
FROM oryd/hydra:v26.2.0@sha256:ff67c7fb5f95074fa53374d41151713554960504b340cd3f95b09e65deaea2a9
COPY --from=builder --chmod=0755 /out/hydra /usr/bin/hydra
LABEL org.opencontainers.image.source="https://github.com/bex-co/bex" \
      org.opencontainers.image.base.name="docker.io/oryd/hydra:v26.2.0@sha256:ff67c7fb5f95074fa53374d41151713554960504b340cd3f95b09e65deaea2a9"
