# w22 · m1174 — A build's image push starts when the image export ends, not after the layer-cache export

**Worker:** worker22 **Goal:** a build reports success and its deploy starts as soon as the image is pushed; exporting the layer cache for the next build no longer sits between the two. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The build runs an image-only solve and writes an `image.ready` marker, then the cache-export and cache-archive solves on the same daemon | 2h30 | — |
| [t002](t002.md) | BuildKit runs as a regular container; push and cache-save wait on its markers, a failure marker included | 3h30 | t001 |
| [t003](t003.md) | Production: a Dockerfile and a native fixture in `bex-canary`, then 7 days of builds | 1h | t002 |
| [t004](t004.md) | Render parity | 30m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~8h35m**.

## Definition of done

1. Build tests: the image solve carries no cache export, the push waits for the image marker or the failure marker, and a failed cache export leaves the build successful.
2. On production, a Dockerfile and a native fixture in `bex-canary` each start their push within 2 s of the image export ending, and log `Build successful` before the cache export ends.
3. Over 7 days of builds after the pin, command end → `Build successful` falls by at least 7 s at p50 and 60 s at p90 for Dockerfile builds, and by at least 10 s at p50 for native builds, with the cache hit rate unchanged.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnose where we need performance optimization`, 2026-12-14 (third run), item 3. From a read-only investigation of production the same day, filed by `/pm`.
- **Evidence (production, 7 days to 2026-12-15):**
  - All 374 build Jobs were service builds (agent repository-environment builds run in builder sandboxes), for 272 services. 263 of the Jobs belong to services since deleted, mostly test fixtures, so the figures lean towards first builds: 72 cache hits and 190 misses.
  - Dockerfile builds (135, from Loki): the cache export took p50 7.1 s, p90 66 s, p95 140 s, mean 23.5 s, 66% of the export after the build command; the image export itself took p50 2.0 s.
  - Native builds (129, from Prometheus): the cache export took p50 10.9 s and p95 28 s, and archiving the cache directory p50 2.4 s and p95 42 s.
  - Root cause: `--export-cache` runs in the same `buildctl` call as the image output, the archive solve runs after the image solve, and the BuildKit step is an init container, so the push (a regular container) starts only after all of it.
  - Checked and fine: the push container is throttled in 0.76% of periods, Zot peaks at 0.55 cores unthrottled, queue time is about 0, and tenant pod scheduling is 1 s at p90.
- **Goal linkage:** pillar 1, [ADR008](../../../docs/ADR008-vision.md). Deploys are the core of a Render alternative, and every build pays this.
- **Expected outcome:** every deploy goes out sooner after its build: seconds at the median, about a minute at the tail of Dockerfile builds.
- **Why now:** it is the largest avoidable wait after a build command ends, and [w33/m569](../../w33/done/m569/README.md) already took the cache save off the critical path, so this finishes that work.
- **Render parity included:** the build log's `Uploaded in` figure and the moment `Build successful` appears change.
