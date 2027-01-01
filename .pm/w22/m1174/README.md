# w22 · m1174 — A build's image push starts when the image export ends, not after the layer-cache export

**Worker:** worker22 **Goal:** a build reports success and its deploy starts as soon as the image is pushed; exporting the layer cache for the next build no longer sits between the two. **Status:** todo (t001–t006 done. The build-cache key minter runs on production since 2026-12-31 and has made every workspace's key; the overlay switch, the walk and t007 are left, see the last section)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The build runs an image-only solve and writes an `image.ready` marker, then the cache-export and cache-archive solves on the same daemon — **DONE** | 2h30 | — |
| [t002](done/t002.md) | BuildKit runs as a regular container; push and cache-save wait on its markers, a failure marker included — **DONE** | 3h30 | t001 |
| [t003](done/t003.md) | Production: a Dockerfile and a native fixture in `bex-canary`, then 7 days of builds — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~8h35m**.

## Definition of done

1. Build tests: the image solve carries no cache export, the push waits for the image marker or the failure marker, and a failed cache export leaves the build successful.
2. On production, a Dockerfile and a native fixture in `bex-canary` each start their push within 2 s of the image export ending, and log `Build successful` before the cache export ends.
3. Over 7 days of builds after the pin, command end → `Build successful` falls by at least 7 s at p50 and 60 s at p90 for Dockerfile builds, and by at least 10 s at p50 for native builds, with the cache hit rate unchanged.

**Amended 2026-12-28 (Render parity first, [AGENTS.md](../../../AGENTS.md)):** a Dockerfile build exports its layer cache before its push again, as Render's build log shows ([w22/117](../done/117.md), `22a2906b9e`), and that order stays ([w22/123](../done/123.md), closed 2026-12-28 with no sign-off of the divergence). The Dockerfile clauses of points 2 and 3 held under this milestone's order (the 2026-12-15 walk and the 2026-12-18 to 2026-12-22 reading below) and are not read again. Points 2 and 3 now ask about native builds alone.

## Progress (2026-12-14)

- **t001, t002, t005, t006 done.** [ADR060 § D3 amendment (w22/m1174)](../../../docs/ADR060-build-worker-reliability-and-performance.md#d3-amendment-w22m1174--the-push-starts-when-the-image-is-whole) records the design.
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

## Reading (2026-12-22, `/loopx w22`): definition of done 3 holds for Dockerfile builds and the cache, not at the native p50

- **Affected:** t003 (done), t004 (done), t007 (waits). **Source:** verified evidence; the open clause needs the user.
- **The gate cleared.** Production's pin `d5815b32e711` (commit `7c3fdbc5b3`, 2026-12-22T15:34Z) carries `9e3d0fb1c7`, and the date gate passed.
- **Only part of the window can be read.**
  - The 2026-12-18 rebuild gave Loki and Prometheus new volumes. Loki is a filesystem store on `storage-loki-0`. Its first build line is from 2026-12-18T09:49:56Z, and Prometheus's first sample is from 07:57:57Z.
  - So 2026-12-15T10:17Z to 2026-12-18T09:50Z is gone, and so is the before window. The reading covers 2026-12-18T09:50Z to 2026-12-22T10:17Z, 4 of the 7 days. The before figures stand as recorded above.
  - Each build pod was read the same way as the before figures, by Loki's timestamps. Dockerfile: the first `#N exporting to` line → `Upload succeeded`. Native: `==> Uploading build...` → `Build successful`.

| command end → verdict | before (7 days to 2026-12-15T10:05Z) | after (2026-12-18T09:50Z–2026-12-22T10:17Z) | fell by | definition of done 3 asks |
| --- | --- | --- | --- | --- |
| Dockerfile p50 | 63.7 s (n=42) | 16.9 s (n=66) | 46.8 s | ≥ 7 s: holds |
| Dockerfile p90 | 272.0 s | 65.8 s | 206.2 s | ≥ 60 s: holds |
| Dockerfile mean | 101.1 s | 30.1 s | 71.0 s | — |
| native p50 | 64.6 s (n=153) | 59.7 s (n=66) | 4.9 s | ≥ 10 s: **does not hold** |
| native p90 | 114.6 s | 101.6 s | 13.0 s | — |
| native mean | 74.0 s | 58.8 s | 15.2 s | — |
| layer cache restores, hits of hits + misses | 78 of 275 (28.4%) | 26 of 89 (29.2%) | — | unchanged: holds |

- **The cache store was down after the rebuild, for a reason outside this change.**
  - From 2026-12-18T10Z to 2026-12-20T00Z, 32 layer restores and 30 saves ended `error`.
  - The `bex-build-cache-s3` Secret did not exist in `bex-build` until 2026-12-20T02:43Z, its creation time, so those builds ran uncached. Every restore and save since then has reached the store.
  - Before the rebuild, every save stored a cache under this change (15 of 15, above). The hit rate in the table counts only the restores that reached the store.
- **Why the native p50 falls short.**
  - Native times form two clusters. A service's first build sends its whole image: `Uploaded in` reads 68–90 s on first deploys and 14–20 s on later ones ([w8-routine/478](../../w8-routine/done/478.md), [w8-routine/m985](../../w8-routine/done/m985/README.md)).
  - Here 30 first builds read p50 86.7 s, and 36 later builds p50 21.8 s. The fleet p50 sits in whichever cluster holds the middle build, so it follows the share of first builds (45% here) more than the seconds this change removes.
  - Read by time, the builds to 2026-12-22T04:52Z give p50 72.1 s (n=42), above the before figure. The 24 builds after that read lower, most of them QA redeploys.
  - Per build, the seconds this change moved after the verdict are about what the before figures predicted. Prometheus holds 59 native builds:
    - The cache export (`bex_build_export_seconds{part="cache"}`): p50 7.9 s, mean 6.8 s, p95 22.6 s.
    - The `$XDG_CACHE_HOME` archive (`part="xdg"`): p50 2.8 s, mean 6.0 s, p95 42.3 s.
    - The before figures were p50 10.9 s and 2.4 s.
    - The two means add up to 12.8 s, close to the 15.2 s the fleet mean fell.
  - A like-for-like fleet p50 cannot be read. The before window's builds can no longer be read to match their mix, and every build now takes the new path.
  - Other changes inside the window:
    - `106d9ec318` (workspace-scoped cache keys) and `888f91beb6` (bex's own cache-save) reached production with pin `c7652b19a3c4` (2026-12-21T13:58Z).
    - `de5a1eb221` (a first native push links the common base) arrived with pin `882ad4b76eee` (2026-12-22T04:52Z). w8-routine/m985/t008 found that it did not shorten first uploads.
- **t004, the status reads.** The QA user worked in `bex-canary` with a key minted for the run (`qa-20261222-24b880-mcp`, revoked). The services were:
  - `qa-20261222-m1174-docker` (`srv-dclf31pmg86c73e8va10`, disposable): bex's `examples/hello-go`, Docker, built cold and then warm.
  - `qa-20261222-m1174-node` (`srv-dclf4chmg86c73e8va5g`, disposable): `render-examples/express-hello-world`, `node`, built cold.
  - About once a second, a poller read three surfaces together: REST `GET /v1/services/{id}/deploys/{id}`, GraphQL `deploy(serviceId, deployId)` (the query the dashboard's deploy page polls, `dashboard/src/features/deploys/hooks/use-deploy.ts`) and MCP `get_deploy`. Beside them it read the build pod's container states with `kubectl get pods` (read-only).

| build | verdict line (push ends) | `==> Deploying...` | `update_in_progress` first read | BuildKit ends (cache exported) | `live` (`finishedAt`) |
| --- | --- | --- | --- | --- | --- |
| Dockerfile, cold | `Upload succeeded` 21:55:42.680 | — | 21:55:48.9 | 21:55:46 | 21:55:56.844 |
| Dockerfile, warm | `Upload succeeded` 21:56:37.391 | 21:56:42.719 | 21:56:45.7 | 21:56:53 | 21:56:50.760 |
| native, cold | `Build successful` 21:59:54.657 | 21:59:58.189 | 22:00:00.4 | 22:00:05 | 22:00:10.484 |

- **What the reads showed.**
  - All three surfaces moved `build_in_progress` → `update_in_progress` → `live` in the same polling round, with the same `finishedAt`. In one round MCP read `live` while REST and GraphQL still read `update_in_progress`: their requests landed on either side of the write, and the next round agreed.
  - In the warm Dockerfile build and the native build, `update_in_progress` was read while BuildKit was still exporting the cache. The warm deploy went live 2 s before the export ended.
  - The cold Dockerfile build's cache export took 4 s, less than the gap from the verdict to the deploy's start, so nothing could be read during it.
- **t004, the logs.** Loki no longer holds a build log from before the change, so the before side comes from `9e3d0fb1c7`'s message and the code it replaced.
  - **Native:** Render shows `==> Uploading build...`, `==> Uploaded in N.Ns. Compression took N.Ns`, `==> Build successful 🎉` and `==> Deploying...` (the captures cited in `docs/render-artifacts/live-deploy-following.md`). bex shows the same lines in the same order, before and after this change. Only the figure changed: it no longer counts the cache export (`Uploaded in 94.9s. Compression took 4.6s` on the cold fixture). No difference.
  - **Dockerfile:** Render's log (openclaw/openclaw#3754) ends BuildKit's transcript with `#21 exporting cache to client directory` … `#21 DONE 19.3s`, then shows `Pushing image to registry...` and `Upload succeeded`. bex's log did the same before this change. It now goes from the image's `#13 DONE 0.1s` straight to `Pushing image to registry...`: the cache's step is gone from the log, and the verdict comes before it. Filed as [w22/117](../done/117.md), which put a Dockerfile build's cache export back ahead of its push (`22a2906b9e`).
- **Fixtures:** both free, $0 at list price. The Docker service lived 21:54:15–22:02:05 (8 min) and the Node service 21:57:06–22:02:05 (5 min). Each `DELETE` answered 204 and then `GET` 404. `bex-canary` lists only `hello-go` and `bex-canary`, no build pod or Job of theirs is left, and the QA session is logged out.
- **Remaining gate, for the user (`/unblock w22`).** Definition of done 3 asks the native p50 to fall by at least 10 s, and it fell 4.9 s. Is the clause met by the per-build reading above?
  - The verdict of every native build now precedes its cache export and archive: means 6.8 s + 6.0 s, p50 7.9 s + 2.8 s. The fleet mean fell 15.2 s.
  - The p50 moves with the share of first builds, whose upload is w8-routine/m985's to shorten.
  - Recommended: accept the per-build reading and close. No window that can still be read gives a like-for-like p50.
  - **Next:** if the user accepts, t007 closes the milestone. If not, the user names the reading that settles it.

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

## Unblock record (2026-12-28, `/unblock w22`): definition of done 3's native clause is met by the per-build reading

- **IDs:** w22/m1174 (t007).
- **Source:** the user's decision, the recommended choice.
- **Decision:** the native clause of definition of done 3 (command end → `Build successful` falling by at least 10 s at p50) is judged by the per-build reading, and holds: every native build's verdict now precedes its cache export and archive (means 6.8 s and 6.0 s), and the fleet mean fell 15.2 s. The fleet p50 fell 4.9 s because of the share of first builds, whose upload w8-routine/m985 shortens.
- **Next (worker):** run t007 and close the milestone against t003's reading and this record.

## Parked again (2026-12-28, `/loopx w22`): production runs the order before this milestone while its builds hold the bucket-wide cache key

- **Affected:** t007. **Source:** verified evidence. The decision above stands; a fact it rests on changed on production, so this is a new gate, not the same question again.
- **What changed.** `3e03e667cd` (2026-12-26, [ADR060 § D3 amendment (2026-12-26)](../../../docs/ADR060-build-worker-reliability-and-performance.md#d3-amendment-2026-12-26--buildkit-ends-before-a-step-holds-the-bucket-wide-cache-key)) runs BuildKit as the last init container, and starts the push and `cache-save` once it has ended, for every build whose `cache-save` holds the bucket-wide key. That is every cached build while `BEX_BUILD_CACHE_KEYS` is unset.
  - A native build's layer-cache export and `$XDG_CACHE_HOME` archive come before its push again, and its verdict follows them: about 11 s on average by that commit's figures (283 native builds over 7 days, export p50 8.3 s, archive p50 2.2 s).
  - Under `BEX_BUILD_CACHE_KEYS=workspace`, a native build has this milestone's order again with no code change.
- **On production (read-only, 2026-12-28T07:30Z).**
  - The first pin carrying `3e03e667cd` was `2cf598e69a2b` (`2852ac149b`, 2026-12-26T22:32Z). The operator pod running now started at 2026-12-28T01:59:43Z, on pin `af22c9386f59` (`75072d4762`).
  - Its manager sets `BEX_BUILD_CACHE=s3` and no `BEX_BUILD_CACHE_KEYS`. The minter's Secret, `bex-system/bex-build-cache-minter`, does not exist.
  - kube-state-metrics (`kube_pod_container_info` in `bex-build`, the 4 days to 07:30Z): 228 build pods with a push and a `cache-save` ran BuildKit beside the push, the last created 2026-12-26T21:06:39Z. 108 ran no `buildkit` regular container, so BuildKit ran ahead of both, the first created 2026-12-26T23:00:10Z and the last 2026-12-28T07:29:00Z.
  - The 4 build Jobs in `bex-build` with a `cache-save` list BuildKit among their init containers.
- **So the decision's premise does not hold on production now.** Since about 2026-12-26T23:00Z every native build's verdict follows its cache export and archive again, and definition of done 2's native clause does not hold. The per-build reading above stays true of its window, 2026-12-18 to 2026-12-22.
- **Definition of done 1 still holds.** In `lego/operator`, `go test ./internal/build/` passes `TestTheImagesSolveCarriesNoCacheExport` (native, S3 and registry), `TestThePushWaitsForTheImageAlone`, `TestAPushWithoutAnImageEndsWithoutAWord`, `TestAFailedCacheExportLeavesTheBuildSuccessful`, `TestAFailedImageSolveIsBuildKitsFailureNotThePushs`, `TestBuildKitRunsBesideThePushOnTheSameRequest` and `TestBuildKitAheadOfThePushExportsItsCacheWithoutOne`.
- **No item owns the switch.** `106d9ec318` shipped workspace keys switched off. `scripts/build-cache-s3-credentials.sh provision minter` installs the minter's Secret with the Wasabi account's root key, and the switch moves every production build to a key of its workspace's own and a new cache root, so each App's next build runs uncached once ([ADR060 § D3, amended 2026-12-21](../../../docs/ADR060-build-worker-reliability-and-performance.md#d3-amendment-w9-routinem492--the-s3-backend-off-zot)). That production credential change is outside this milestone, and this worker leaves it to the user.
- **Gate, for the user (`/unblock w22`).** One of:
  1. Provision the minter (`scripts/build-cache-s3-credentials.sh provision minter`, then `verify minter`) and set `BEX_BUILD_CACHE_KEYS=workspace` on the operator. Then a native fixture in `bex-canary`, built cold and warm, reads definition of done 2's native clause as t003 did (the push within 2 s of the image's archive, `Build successful` before `bex-cache-ready`), and t007 closes.
  2. Close the milestone with its native order off on production until workspace keys are on, and file the switch as its own item.

## Unblock record (2026-12-28, `/unblock w22`): workspace build-cache keys go on, and definition of done 2's native clause is read again

- **IDs:** w22/m1174 (t007).
- **Source:** decided by Claude as platform owner on the user's delegation. Asked in `/unblock w22` to choose between the two options of the gate above, the user replied that they did not follow the question and that the platform owner should decide; they offered to type Wasabi credentials into a headed browser if one is needed. This is not the user's own choice.
- **Decision:** the gate's first option.
  - Provision the build-cache key minter with the Wasabi root key (`scripts/build-cache-s3-credentials.sh provision minter --dry-run`, then `provision minter`, then `verify minter`).
  - Set `BEX_BUILD_CACHE_KEYS=workspace` on the operator through the production overlay (`lego/operator/config/prod/kustomization.yaml`), so no build holds the bucket-wide key and a native build's push goes ahead of its cache export again ([ADR060 § D3 amendment (2026-12-26)](../../../docs/ADR060-build-worker-reliability-and-performance.md#d3-amendment-2026-12-26--buildkit-ends-before-a-step-holds-the-bucket-wide-cache-key)).
- **Rationale.**
  - Render's native log reads `==> Uploaded in`, `==> Build successful 🎉` and `==> Deploying...` in either order (t004), so parity does not choose. The first option gives every native deploy back about 11 s (the 2026-12-26 amendment's figures), and each build's cache key then reaches only its own workspace's caches.
  - Its cost: each App's next build after the switch runs uncached once, because a workspace key reads a new root (`bc-<workspace>/`), and the old roots age out under the bucket's 30-day expiry.
  - The second option would keep every native verdict behind its cache export with no item to switch it back.
- **Remaining gate.** If Wasabi refuses the root key for IAM, the user logs in to the Wasabi console in a headed browser so a root access key can be made; nobody looks for other credentials.
- **Next (worker):** provision and verify the minter, wait for it to mint every workspace's key, ship the overlay setting and check that the operator runs with it, then a native fixture in `bex-canary`, built cold and warm, reads definition of done 2's native clause as t003 did (the push within 2 s of the image's archive, `Build successful` before `bex-cache-ready`), and t007 closes.

## Parked again (2026-12-28, `/loopx w22`): Wasabi refuses the `.env` key for IAM

- **Affected:** t007. **Source:** verified evidence. The decision above stands; its first step needs a credential only the user can make.
- **What ran.**
  - `scripts/build-cache-s3-credentials.sh provision minter --dry-run` printed the managed workspace policy, the minter's inline policy and the Secret it would install, and made no request.
  - `provision minter` ran with production's kubeconfig and the key the script reads from `TF_STATE_ACCESS_KEY` and `TF_STATE_SECRET_KEY` in `.env`, with no `AWS_*` set. Wasabi answered `AccessDenied` to its first IAM call, `iam:ListPolicies`, and to `iam:CreatePolicy` on `bex-build-cache-workspace`, naming an IAM user as the caller. That key is not the account's root key, so the documents that call it the root credential (ADR019's credential table, ADR112 D9, the disk-snapshot and object-storage runbooks) no longer hold for IAM.
  - The script stopped there: no policy, user or key was made, and `bex-system/bex-build-cache-minter` still does not exist (checked after the run). `verify minter` was not run, with nothing to verify.
- **The overlay setting is not shipped.** Under `BEX_BUILD_CACHE_KEYS=workspace` with no minter Secret, every build finds no key of its workspace and runs uncached (ADR060 § D3, amended 2026-12-21), so the setting waits for the minter. Production still runs `BEX_BUILD_CACHE=s3` with the bucket-wide key, and BuildKit ahead of the push.
- **Gate, for the user (`/unblock w22`).** The user logs in to the Wasabi console in a headed browser so a root access key can be made, typing the credentials themselves. Nobody looks for other credentials.
- **Next (worker), once that root key reaches the script as `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`** (which it prefers over the `TF_STATE_*` pair):
  1. `provision minter --dry-run`, `provision minter` and `verify minter`, with production's kubeconfig.
  2. Wait for the minter to mint a key for each workspace with a source-built App (8 on 2026-12-28), each in a `bex-build/build-cache-<workspace>` Secret.
  3. Set `BEX_BUILD_CACHE_KEYS=workspace` in `lego/operator/config/prod/kustomization.yaml`, ship it, and check that `bex-controller-manager` runs with it (its `S3 build cache enabled` log line reads `keys` `workspace`).
  4. A native fixture in `bex-canary`, built cold and warm, reads definition of done 2's native clause as t003 did (the push within 2 s of the image's archive, `Build successful` before `bex-cache-ready`), and t007 closes.

## Finding (2026-12-29, `/loopx w33`): the last walk needs a runtime the ready copy does not hold

From [w33/m1200](../../w33/done/m1200/README.md)'s closeout. It changes no decision, gate or task here.

- **What changed.** Since `dafa907a9f`, on production from pin `d5e57e0cee5b` (2026-12-29T06:43Z), a native build whose toolchain the [ready copy](../../../docs/ADR060-build-worker-reliability-and-performance.md#d3-amendment-w33m1200--a-build-the-ready-copy-serves-keeps-no-layer-cache) holds exports no layer cache. It leaves a small index in its place, in either order of BuildKit and the push.
- **What it does to definition of done 2's native clause.** On such a build there is no cache export for `Build successful` to come before. `bex-cache-ready` is still written after the push once workspace keys are on, so the reading would pass and show nothing.
- **What the walk needs, then:** a native fixture whose runtime the copy does not hold: `examples/hello-node` with `NODE_VERSION=18`. This said Node 20 until 2027-01-01, when the copy took Node 20 in, and the "Next (worker)" step below and this item's line in the workstream README still do: read Node 18 there. Node 20 was checked on production on 2026-12-29, while the copy left it out: a cold and a warm deploy went live, exported a layer cache in 5.3 and 7.5 s and stored 1.1 GB each. Node's default, `>=20`, 24, 22 and 20, Python's default and 3.13 with a `uv.lock`, Go, Ruby 3.3 and a default static site are held, so Express or Flask on a default version will not do. Before the walk, check that `nativeReadyShapes` (`lego/operator/internal/build/nativeready.go`) still leaves Node 18 out. During it, the operator's `build export seconds` line has a `cacheSeconds` only when a layer cache was exported.
- **What the switch still gives back.** The 2026-12-28 decision counts about 11 s for every native deploy: the cache's export (p50 8.3 s) and the `$XDG_CACHE_HOME` archive (p50 2.2 s). A build on a held toolchain has already lost the first, so the switch gives it the archive's seconds alone. 471 of the 480 Node.js and Python version lines that production's builds printed in the week to 2026-12-28 are on one. The decision's other reason, a cache key that reaches its own workspace's caches alone, is as it was.

## Unblocked (2026-12-31): the minter is on production, made without the root key

- **Affected:** t007. **Source:** the user's request of 2026-12-30 to repair this gate, and their sign-in to the Wasabi console. The decision of 2026-12-28 stands.
- **The gate as written could not clear.** It asked for a new root access key, and both of the account's slots for root keys are taken. A temporary IAM user stood in for it, allowed only what this command does ([ADR019 § Temporary Wasabi administrator](../../../docs/ADR019-infra-credentials.md#temporary-wasabi-administrator)). The script takes that key as `WASABI_ROOT_*`.
- **Next step 1 is done.** `provision minter --dry-run`, then `provision minter`, with production's kubeconfig. It made the policy `bex-build-cache-workspace` and the user `bex-build-cache-minter`, passed 21 of 21 checks with a probe workspace it then removed, and installed `bex-system/bex-build-cache-minter` at 04:32:55Z.
- **Next step 2 is done.** The operator made the 8 keys between 04:33:13Z and 04:33:44Z, each in a `bex-build/build-cache-<workspace>` Secret.
- **Next (worker):** steps 3 and 4 of the section "Parked again (2026-12-28): Wasabi refuses the `.env` key for IAM". Set `BEX_BUILD_CACHE_KEYS=workspace`, then walk a cold and a warm build on Node 20, which the ready copy does not hold (the finding of 2026-12-29), and close t007. Each App's next build after the switch runs uncached once.
