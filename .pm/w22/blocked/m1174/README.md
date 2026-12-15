# w22 · m1174 — A build's image push starts when the image export ends, not after the layer-cache export

**Worker:** worker22 **Goal:** a build reports success and its deploy starts as soon as the image is pushed; exporting the layer cache for the next build no longer sits between the two. **Status:** blocked (t001, t002, t005, t006 done in `9e3d0fb1c7`; production has run it since 2026-12-15T10:05Z and t003's fixture builds hold definition of done 2; its 7-day reading for point 3 waits until 2026-12-22T10:18Z)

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

## Unblock record (2026-12-15, `/loopx w22`): production runs `9e3d0fb1c7`, and definition of done 2 holds

- **Affected:** t003 (step 1 done, step 2 waits), then t004 and t007. **Source:** verified evidence, no user decision.
- **The pin gate holds.** Pin `6891292baf61` (commit `196bbabe0e`) carries `9e3d0fb1c7`, and so did the pin before it, `e65ee82b85b8` (commit `02e4a6c9e7`, 10:00Z).
- **When it first ran.**
  - Pin `e65ee82b85b8` moved the operator to `bex-operator@sha256:f2672a87…`, built at 09:37Z by deploy run 49507234541 from a checkout carrying `9e3d0fb1c7`. Its pod was ready at 2026-12-15T10:05:15Z, and the old pod was gone by 10:06Z.
  - Pin `6891292baf61` replaced it with `sha256:3cd3a891…` at 16:40:41Z, with no gap.
  - kube-state-metrics: the last build pod with BuildKit among its init containers was created at 08:48:33Z, and the first with BuildKit beside its push at 10:17:09Z.
  - Production sets `BEX_REGISTRY_NS` and no `BEX_TENANT_SIGNING_KEY_SECRET`, so every build takes the path beside the push (`buildkitBesidePush`). All 17 builds from 10:05Z to 22:35Z did, the 4 below included: 16 succeeded, 1 was superseded, none failed.
- **Definition of done 2 holds.** The QA user worked in `bex-canary` with a key minted for the run (`qa-20261215-w22-m1174`, revoked). It created two free web services, built each one cold, then redeployed each to restore the cache:
  - `qa-20261215-w22-m1174-docker` (`srv-dcgrn80c8pis73drmhlg`, disposable): bex's `examples/hello-go`, Docker.
  - `qa-20261215-w22-m1174-node` (`srv-dcgrp1oc8pis73drmi00`, disposable): `render-examples/express-hello-world`, `node`.
  - Every build pod ran `buildkit`, `push` and `cache-save` as regular containers.
  - Every time in the table is from the node's clock: BuildKit's and the push's log timestamps, the mtimes of `/output/image.tar` and `/output/bex-image-ready`, and the moment a `skopeo` process appeared in the push container. A read-only `kubectl exec` loop read the last three.
  - The cache export ends at `bex-cache-ready` where the loop caught it. Elsewhere it ends at BuildKit's `finishedAt` and the end of cache-save's `waited`, which agree to the second.

| build | image archive written | push starts (after) | verdict line | cache export ends (verdict ahead by) |
| --- | --- | --- | --- | --- |
| Dockerfile, cold (miss) | 22:15:38.781 (`#12 DONE 1.1s` at .785) | `Pushing image to registry...` 22:15:38.938 (0.16 s) | `Upload succeeded` 22:15:41.627 | ≈22:15:51 (≈9 s) |
| Dockerfile, warm (hit, `RUN go build` `CACHED`) | 22:24:00.234 | `Pushing image to registry...` 22:24:00.365, `skopeo` .428 (0.13 s) | `Upload succeeded` 22:24:01.449 | ≈22:24:36 (≈34 s) |
| native, cold (miss) | 22:20:23.289 | `skopeo` 22:20:23.659 (0.37 s) | `Build successful` 22:21:17.424 | `bex-cache-ready` 22:21:41.313 (23.9 s) |
| native, warm (layer and `$XDG_CACHE_HOME` hits) | 22:25:42.613 | `skopeo` 22:25:42.766 (0.15 s) | `Build successful` 22:25:51.684 | ≈22:26:20 (≈28 s) |

- **The deploys did not wait for the cache.**
  - The cold Dockerfile deploy logged `==> Deploying...` at 22:15:46.35 and the app listened at 22:15:51.20. The cold native deploy logged `==> Deploying...` at 22:21:19.36 and went live at 22:21:37.44, 4 s before `bex-cache-ready`.
  - The two redeploys went live at 22:24:13 and 22:26:07, before BuildKit ended at 22:24:36 and 22:26:20.
  - cache-save then stored 366 MB and 970 MB of layer cache, and the warm builds restored them as hits.
- **For t004.** A Dockerfile build logs no `Build successful`: its verdict is `Upload succeeded`, after `Pushing image to registry...` and right after BuildKit's image export. The cache's solve no longer shows in the log. A native build reads `==> Uploading build...`, then `==> Uploaded in 77.8s. Compression took 10.6s` and `==> Build successful 🎉`. A cold native push itself took 54 s (`waited 139` of the push's 193 s), so most of `Uploaded in` is the upload, not the wait.
- **Fixtures:** both free, $0 at list price. The Docker service lived 22:13:52–22:27:40 (14 min) and the node service 22:17:43–22:27:40 (10 min). Each `DELETE` answered 204 and then `GET` 404. `bex-canary` lists only `hello-go`, no build pod or Job of theirs is left, and the QA session is logged out.
- **Before figures for definition of done 3, read from Loki and Prometheus now.** Loki keeps 720h, so the before window can still be read until about 2027-01-07. Over the 7 days to 2026-12-15T10:05Z:
  - Native builds (153): `==> Uploading build...` → `Build successful` took p50 64.6 s, p90 114.6 s, mean 74.0 s. This equals `Uploaded in` plus `Compression took`, which included the cache export until this change.
  - Dockerfile builds: 42 of the 135 could be read. The push has printed `Pushing image to registry...` and `Upload succeeded` only since 2026-12-11. For those 42, the first `#N exporting to` line → `Upload succeeded` took p50 63.7 s, p90 272.0 s, mean 101.1 s.
  - Layer cache restores: 78 hits and 197 misses (`bex_build_cache_phase_seconds_count{phase="cache-restore",kind="layer"}`).
  - So far after the change (10:05Z–22:35Z, the 4 fixture builds included): Dockerfile n=13, p50 3.8 s, p90 135.9 s; native n=4, p50 60.7 s. The layer cache had 5 hits and 10 misses, and all 15 saves stored a cache, none skipped. These are too few builds to compare yet.
- **Remaining gate:** `date gate: 2026-12-22T10:18Z`, 7 days after the first build on the new path. **Next:** t003 step 2 reads the 7 days from 2026-12-15T10:17Z the same way, by the same lines and the same metric, against the before figures above, for definition of done 3. Then t004, then t007.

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
