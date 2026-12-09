# Grafana Alloy v1.11.3 with four carried patches, w4/m199, w3/m758, w32/128
# and w6/243.
#
# v1.11.3, not the chart-default v1.11.2 (w4/m174): v1.11.2's loki.source.file
# re-applies its readers on every target change through a temporary drain
# goroutine that it then cancels, and an entry that goroutine had taken from a
# reader but not yet forwarded is dropped. Every short-lived pod churns the
# targets: scripts/log-shipper-kind-replay.py lost 4 of 800 lines from fast
# cron runs, a different line each time, each one read from its file
# (loki_source_file_read_lines_total counts it) and never sent
# (loki_write_sent_entries_total doesn't). v1.11.3 forwards from one
# dedicated consumer and applies tasks separately, so nothing is cancelled
# mid-handoff; it lost 0 of 800. Upstream lists the change only as "Schedule
# new path targets faster in loki.source.file".
#
# Upstream stage.cri stamps a record reassembled from CRI partial ("P") chunks
# with its LAST chunk's time; the kubelet's pod-log API (bex's live tail) uses
# the FIRST chunk's. History and live then disagree by the write delay and the
# dashboard renders one record twice. patches/cri-first-chunk-timestamp.patch
# keeps the first chunk's time on both merge branches (repeated P and the
# completing F) and adds a regression test; message assembly, buffer keys and
# the partial count/size bounds are untouched. Still unfixed upstream as of
# v1.19.2 — drop the patch once a release carries the fix and the
# scripts/test_log_shipper.py replay passes on it.
#
# Upstream stage.limit is a token bucket filled by the wall clock when the
# file tailer hands the pipeline a batch. Render caps an instance at 6,000
# application lines "in any rolling 60-second window" (render.com/docs/logging),
# which a bucket does not hold: after a quiet spell it passes one burst and a
# minute's refill. And bex-api's live tail, which counts each line at its own
# timestamp, must keep the lines history keeps: with the wall-clock bucket
# 37.7% of a tail's lines were missing from history on production although
# the counts matched (w8/341). patches/limit-entry-timestamp.patch adds an
# opt-in `entry_window`: at most `burst` entries in any window of the entries'
# own (CRI write) timestamps, rebuilt every `entry_window_reseed` on a grid
# fixed to the Unix epoch from the window's last entries alone, so a reader
# that starts late holds the same window (w3/m758). It is the rule in
# lego/backend/internal/logs/linecap.go. Its test reads the table
# linecap_test.go reads, copied in from the `linecap` build context; unset,
# the stage is upstream's (sandbox_pods keeps it so). It replaces w8/m525's
# `refill_by_entry_timestamp` bucket, which images up to
# sha256:284932149951 carry.
#
# Upstream batches every discovery component's updates for 5 s
# (discovery.MaxUpdateFrequency). A new pod is a target only once it has an
# IP, which reaches the API with its first container's start, and when that
# container's command exits at once the kubelet removes its log file 1 to 2 s
# later, once the second run dies. So local.file_match learned of a failing
# deploy's pod after its first run's file was gone, and the crash Render shows
# before `==> Exited with status N` never reached history.
# patches/discovery-update-frequency.patch batches for 250 ms, with a test
# that a reported pod is exported within 400 ms. Measured on a kind kubelet:
# the IP reaches the API 0.02-0.05 s after the file appears, and the file
# lives 1.2-2.0 s after that. This shipper's one discovery block is
# node-scoped, so its updates stay cheap; a sweep of the file pipelines costs
# what their 250 ms sync_period already does (deploy/gitops/base/log-shipper.yaml,
# DISCOVERY SWEEP).
#
# Upstream's controller caches a component's exports for its dependants to read
# with CacheExports(n.ID(), n.Exports()): the exports are read before the cache
# lock is taken, and every evaluation copies the whole cache under that lock.
# An evaluation that read a component's old exports could then store them after
# the controller had cached the new ones and queued the dependants, and nothing
# corrected it: the component's later exports equalled the new ones, so it never
# queued them again. A local.file_match swept a file every 250 ms while its
# loki.source.file kept the old target list until the pipeline's files changed
# again. At startup, when every component evaluates at once, CI caught one
# pipeline of six never tailing a file in 90 s (scripts/test_log_shipper.py
# FileDiscoveryTest, 7 runs in 3 days); on a node whose Postgres or Key Value
# pods do not change, that pipeline would ship nothing until one did.
# patches/controller-exports-cache-order.patch reads the exports under the
# lock, with a test that an evaluation held at the lock stores the exports
# current when it gets it. Upstream main still reads them first (2026-12-09).
#
# Mirrors upstream's Dockerfile (same build image, UI build, GO_TAGS and
# release flags) and swaps only /bin/alloy inside the official v1.11.3 image,
# so the runtime filesystem, user and entrypoint are unchanged.
#
# Build (CI: log-shipper-image.yml), from the repository root:
#   docker buildx build --platform linux/amd64,linux/arm64 \
#     --build-context linecap=lego/backend/internal/logs/testdata \
#     -t ghcr.io/bex-co/bex-alloy:<tag> deploy/log-shipper

# Replaced by the `linecap` build context above; left empty, the COPY of the
# shared table below fails the build.
FROM scratch AS linecap

FROM --platform=$BUILDPLATFORM grafana/alloy-build-image:v0.1.21@sha256:36b1e621f32f46aa1de58843b885f0885faabe7b29468462d36a60bea1245e33 AS source
# Pin the exact upstream commit the patches apply to (tag v1.11.3; the CRI
# patch was authored against v1.11.2 and applies unchanged); bump them together.
ARG ALLOY_COMMIT=091a20eb3eb50a968f129d6094455962e9dd328e
WORKDIR /src
RUN git init -q alloy \
    && cd alloy \
    && git remote add origin https://github.com/grafana/alloy \
    && git fetch -q --depth 1 origin "${ALLOY_COMMIT}" \
    && git checkout -q FETCH_HEAD
COPY patches/cri-first-chunk-timestamp.patch patches/limit-entry-timestamp.patch \
     patches/discovery-update-frequency.patch patches/controller-exports-cache-order.patch /tmp/
RUN cd alloy && git apply --stat --apply /tmp/cri-first-chunk-timestamp.patch \
    && git apply --stat --apply /tmp/limit-entry-timestamp.patch \
    && git apply --stat --apply /tmp/discovery-update-frequency.patch \
    && git apply --stat --apply /tmp/controller-exports-cache-order.patch
COPY --from=linecap linewindow-shared.json /src/alloy/internal/component/loki/process/stages/testdata/

FROM --platform=$BUILDPLATFORM grafana/alloy-build-image:v0.1.21@sha256:36b1e621f32f46aa1de58843b885f0885faabe7b29468462d36a60bea1245e33 AS ui-build
COPY --from=source /src/alloy/internal/web/ui /ui
WORKDIR /ui
RUN yarn --frozen-lockfile --network-timeout=1200000 && yarn run build

FROM --platform=$BUILDPLATFORM grafana/alloy-build-image:v0.1.21@sha256:36b1e621f32f46aa1de58843b885f0885faabe7b29468462d36a60bea1245e33 AS build
COPY --from=source /src/alloy /src/alloy
COPY --from=ui-build /ui/build /src/alloy/internal/web/ui/build
WORKDIR /src/alloy
# The carried behavior must hold before a binary is produced, and upstream's
# own limit, discovery and controller tests with the new argument unset, the
# new batch and the new cache order.
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    go test ./internal/component/loki/process/stages/ -run 'TestCRI|TestNewCri|TestLimit' -count=1 \
    && go test ./internal/component/discovery/ -count=1 \
    && go test ./internal/runtime/internal/controller/ -count=1
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    RELEASE_BUILD=1 VERSION=v1.11.3-bex-cri-first-ts-limit-entry-window-discovery-250ms-exports-cache \
    GO_TAGS="netgo builtinassets promtail_journal_enabled" \
    make alloy

FROM grafana/alloy:v1.11.3@sha256:8c7256f412feb9f5f48f9f6f9394dc97ca887f63dea9304f347970ecc1787669
COPY --from=build --chown=473:473 /src/alloy/build/alloy /bin/alloy
