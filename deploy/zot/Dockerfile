# Zot, built from the release UPSTREAM names plus bex's reviewed patches
# (w37/m1146, docs/ADR060-build-worker-reliability-and-performance.md D4).
#
# patches/0001-reload-restart-background-tasks-only-when-their-settings-change.patch
# keeps a config reload from restarting GC and retention, the dedupe pass and
# scrub unless a setting they are built from moved. bex grants each new App
# its repositories by rewriting config.json, and the release restarts every
# task on every reload, which runs each of them at once under the store's
# lock: a new App's first push waited 32 s in Zot's handlers behind the pass
# its own grant started (w37/m1139). A storage or extension change still
# restarts them, so a retention change still applies at once. The patch comes
# out once an upstream release carries an equivalent change.
#
# The binary is the release's flavor: every extension the release image
# carries (UPSTREAM's ZOT_EXTENSIONS), the UI from the zui release the tag's
# Makefile pins, CGO off, PIE, and the release's buildinfo ldflags, with the
# commit gaining a `-bex.<revision>` suffix that `zot --version` shows. The
# runtime stage is the release image itself, so everything else in it
# (distroless Debian, CA certificates, the entrypoint and its arguments) is
# the release's own; only the binary its entrypoint names is replaced.
#
# The patched package's tests run on the build's own architecture, so each
# platform builds on a runner of its own (CI: .github/workflows/zot-image.yml):
#   docker buildx build --platform linux/arm64 deploy/zot

FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS builder
# The release's own build environment (its Makefile's `binary` target).
ENV GOTOOLCHAIN=local CGO_ENABLED=0 GOEXPERIMENT=jsonv2
COPY UPSTREAM /bex/UPSTREAM
COPY patches/ /bex/patches/
WORKDIR /src/zot
# The release tag must still name the reviewed commit.
RUN . /bex/UPSTREAM \
    && git init -q . \
    && git remote add origin https://github.com/project-zot/zot \
    && git fetch -q --depth 1 origin "refs/tags/v${ZOT_VERSION}:refs/tags/v${ZOT_VERSION}" \
    && tagged="$(git rev-parse "v${ZOT_VERSION}^{commit}")" \
    && { [ "$tagged" = "$ZOT_COMMIT" ] || { echo "v${ZOT_VERSION} is $tagged, UPSTREAM says $ZOT_COMMIT" >&2; exit 1; }; } \
    && git -c advice.detachedHead=false checkout -q "$ZOT_COMMIT"
# A patch that no longer applies fails the build.
RUN for patch in /bex/patches/*.patch; do \
      git apply --check "$patch" && git apply "$patch" || { echo "$patch does not apply" >&2; exit 1; }; \
    done
# The UI the release embeds: the zui release the tag's Makefile pins, by digest.
RUN . /bex/UPSTREAM \
    && { grep -Eq "^ZUI_VERSION := ${ZUI_VERSION}\$" Makefile || { echo "v${ZOT_VERSION}'s Makefile pins another zui than ${ZUI_VERSION}" >&2; exit 1; }; } \
    && curl -fsSL --retry 3 -o /tmp/zui.tgz "https://github.com/project-zot/zui/releases/download/${ZUI_VERSION}/zui.tgz" \
    && echo "${ZUI_SHA256}  /tmp/zui.tgz" | sha256sum -c - \
    && tar xzf /tmp/zui.tgz -C pkg/extensions/ \
    && rm /tmp/zui.tgz
# go mod download retries (3 attempts, backoff): one proxy.golang.org timeout
# must not fail the build (deploy/hydra/Dockerfile).
RUN n=0; until go mod download; do n=$((n+1)); [ "$n" -ge 3 ] && exit 1; sleep $((n*15)); done
# The patched package's reloader tests, upstream's and the patch's own, with
# the release's extensions compiled in.
RUN --mount=type=cache,target=/root/.cache/go-build . /bex/UPSTREAM \
    && go vet -tags "$ZOT_EXTENSIONS" ./pkg/cli/server/ \
    && go test -count=1 -tags "$ZOT_EXTENSIONS" \
      -run 'Reload|TestHotReloader|TestCancelPendingReload|TestFileChanged|TestStatOrNil|TestSamePath|TestWatchFailuresFallBackToPolling|TestPollingOnlyMode|TestBaselineTakenAtConstruction|TestFailedLoad|TestWarnsOnRotatedNonReloadableSecret' \
      ./pkg/cli/server/
RUN --mount=type=cache,target=/root/.cache/go-build . /bex/UPSTREAM \
    && buildinfo=zotregistry.dev/zot/v2/pkg/buildinfo \
    && go build -o /out/zot -buildmode=pie -tags "$ZOT_EXTENSIONS" -trimpath \
      -ldflags "-X $buildinfo.ReleaseTag=v${ZOT_VERSION} -X $buildinfo.Commit=v${ZOT_VERSION}-${ZOT_COMMIT}-bex.${BEX_REVISION} -X $buildinfo.BinaryType=-$(echo "$ZOT_EXTENSIONS" | tr , -) -X $buildinfo.GoVersion=$(go env GOVERSION) -s -w" \
      ./cmd/zot \
    && /out/zot --version

# The release image of UPSTREAM's ZOT_VERSION, by index digest. Its entrypoint
# is /usr/local/bin/zot-linux-<arch>.
FROM ghcr.io/project-zot/zot:v2.1.22@sha256:96cda11459ce6f8c60da3b03f03e9f67fd11b3ae2d82c4c04c92b3c608996080
ARG TARGETARCH
COPY --from=builder --chmod=0755 /out/zot /usr/local/bin/zot-linux-${TARGETARCH}
LABEL org.opencontainers.image.source="https://github.com/bex-co/bex" \
      org.opencontainers.image.base.name="ghcr.io/project-zot/zot:v2.1.22@sha256:96cda11459ce6f8c60da3b03f03e9f67fd11b3ae2d82c4c04c92b3c608996080"
