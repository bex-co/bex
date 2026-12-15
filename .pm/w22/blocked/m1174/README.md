# w22 · m1174 — A build's image push starts when the image export ends, not after the layer-cache export

**Worker:** worker22 **Goal:** a build reports success and its deploy starts as soon as the image is pushed; exporting the layer cache for the next build no longer sits between the two. **Status:** blocked (t001, t002, t005, t006 done in `9e3d0fb1c7`; t003 waits for production's pin to carry it, then checks two fixture builds and 7 days of builds)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The build runs an image-only solve and writes an `image.ready` marker, then the cache-export and cache-archive solves on the same daemon — **DONE** | 2h30 | — |
| [t002](done/t002.md) | BuildKit runs as a regular container; push and cache-save wait on its markers, a failure marker included — **DONE** | 3h30 | t001 |
| [t003](t003.md) | Production: a Dockerfile and a native fixture in `bex-canary`, then 7 days of builds | 1h | t002 |
| [t004](t004.md) | Render parity | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~8h35m**.

## Definition of done

1. Build tests: the image solve carries no cache export, the push waits for the image marker or the failure marker, and a failed cache export leaves the build successful.
2. On production, a Dockerfile and a native fixture in `bex-canary` each start their push within 2 s of the image export ending, and log `Build successful` before the cache export ends.
3. Over 7 days of builds after the pin, command end → `Build successful` falls by at least 7 s at p50 and 60 s at p90 for Dockerfile builds, and by at least 10 s at p50 for native builds, with the cache hit rate unchanged.

## Progress (2026-12-14)

- **t001, t002, t005, t006 done.** [ADR060 § D3 amendment (w22/m1174)](../../../../docs/ADR060-build-worker-reliability-and-performance.md#d3-amendment-w22m1174--the-push-starts-when-the-image-is-whole) records the design.
  - **Solves (t001).** BuildKit's `$BUILDCTL` is a wrapper (`buildctlWrapper`, `lego/operator/internal/build/solves.go`). It runs the image's solve exactly as asked and writes `/output/bex-image-ready`. Once the push has ended, it runs the cache's solve, the same build with `--export-cache` in place of `--output`, and a native build's `$XDG_CACHE_HOME` archive, and writes `/output/bex-cache-ready`. The daemon's GC is off, so the cache's solve finds every step. A failed cache solve empties `/cache-out` and leaves the build successful. The Dockerfile log no longer shows the cache solve; a native build's display keeps its seconds.
  - **Containers (t002).** BuildKit is a regular container beside `push` and `cache-save`, which wait for its files. The markers are files, and "BuildKit ended" is a FIFO it holds open while it runs. That covers the item's failure marker, an OOM kill included, without BuildKit having to write anything. A push that sees BuildKit end without the image exits 92 and decides nothing; BuildKit's own exit fails the build with the reason and log it had before. `cache-save` without the cache stores nothing.
  - **No solve while the push runs.** The cache's solve waits for the push to end, which the push says through a FIFO of its own in a `push-state` volume. A solve can run tenant code again (a Dockerfile's `# syntax` frontend) in the pod's network, which the push's credential crosses to the plain-HTTP Zot. A signed build and one on the shared push credential (no per-App registry users) keep BuildKit as an init container ahead of the push, as before. ADR022 and ADR034 record the residual: BuildKit's idle container is up during the push.
  - **Pod.** BuildKit's request gives up the push's and `cache-save`'s, so the pod still asks for 2 CPU and 7Gi. The pod's ceilings are now the sums of the container limits: with the cache on, 4 CPU and 40G of ephemeral storage. `cache-save` follows the push instead of running beside it, so a build holds its slot about min(push, cache-save) longer after its verdict.
  - **Signals.** The push's and `cache-save`'s seconds leave out their wait for BuildKit. A native build's export parts arrive once the cache's solve ends: a Job still exporting at the verdict is marked and metered by the census (`PendingAfterImage`).
  - **t005, t006.** `/simplify` inlined a variable, moved the pod layout into `placeBuildkit` and fixed stale comments. `solves_test.go` covers the image's solve, the push's wait and its silent exit, a marker written just before BuildKit ended, a failed cache export, the cache-save wait, the requests and the verdict. Each test was checked by breaking its behavior: the push's re-check, the FIFO probe, the marker's order, the dropped `/cache-out`, the shared requests, the verdict skip, the wait for the push, busybox's 143, and the shared-credential layout.
- **Verified locally,** with the generated scripts on the pinned BuildKit `v0.30.0` (privileged), skopeo and aws-cli images in Docker:
  - the push started 0.07 s after the image's file;
  - the cache's solve started 1.3 s after the push ended, and a `RUN sleep 5` step did not run again;
  - a warm build importing that cache served both `RUN` steps `CACHED`;
  - a failing `RUN` ended BuildKit with 90 and the push with 92, and the push printed nothing.
- **For t003.** On a fixture build's pod, the push's termination message says how many whole seconds it waited for the image (`waited N`), and BuildKit's container ends after the push, once the cache is exported. `bex_build_push_seconds` no longer counts that wait. A native build's `bex_build_export_seconds{part="cache"}` is still reported, now once BuildKit ends; its `part="total"` now includes the push, so it does not compare with the before figures. DoD 3 compares command end → `Build successful` from the same sources as the before figures. Expect `bex_build_run_seconds` to fall, while the build Job's own duration rises by about min(push, cache-save).
- **Not run:** t002's `dev-N` check. `scripts/dev-env.sh` serves w1–w10, so w22 has no `dev-N`, and the shared local cluster's bex operator is not this checkout's. t003 checks DoD 2 on production.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnose where we need performance optimization`, 2026-12-14 (third run), item 3. From a read-only investigation of production the same day, filed by `/pm`.
- **Evidence (production, 7 days to 2026-12-15):**
  - All 374 build Jobs were service builds (agent repository-environment builds run in builder sandboxes), for 272 services. 263 of the Jobs belong to services since deleted, mostly test fixtures, so the figures lean towards first builds: 72 cache hits and 190 misses.
  - Dockerfile builds (135, from Loki): the cache export took p50 7.1 s, p90 66 s, p95 140 s, mean 23.5 s, 66% of the export after the build command; the image export itself took p50 2.0 s.
  - Native builds (129, from Prometheus): the cache export took p50 10.9 s and p95 28 s, and archiving the cache directory p50 2.4 s and p95 42 s.
  - Root cause: `--export-cache` runs in the same `buildctl` call as the image output, the archive solve runs after the image solve, and the BuildKit step is an init container, so the push (a regular container) starts only after all of it.
  - Checked and fine: the push container is throttled in 0.76% of periods, Zot peaks at 0.55 cores unthrottled, queue time is about 0, and tenant pod scheduling is 1 s at p90.
- **Goal linkage:** pillar 1, [ADR008](../../../../docs/ADR008-vision.md). Deploys are the core of a Render alternative, and every build pays this.
- **Expected outcome:** every deploy goes out sooner after its build: seconds at the median, about a minute at the tail of Dockerfile builds.
- **Why now:** it is the largest avoidable wait after a build command ends, and [w33/m569](../../../w33/done/m569/README.md) already took the cache save off the critical path, so this finishes that work.
- **Render parity included:** the build log's `Uploaded in` figure and the moment `Build successful` appears change.
