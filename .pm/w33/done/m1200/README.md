# w33 · m1200 — A cached native build downloads its service's own cache, not the platform layers its node already holds

**Worker:** worker33 **Goal:** a cached native build stops fetching about 1 GB of base, runtime and tool layers that the [ready copy](../../../../docs/ADR060-build-worker-reliability-and-performance.md#d3-amendment-w33m984--a-native-build-starts-from-a-ready-copy) on its node holds unpacked. That is 7 to 8 s of every cached native build, between the checkout and the build command. **Status:** done (2026-12-29)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Choose by measurement: the three directions against today's build, in the operator's own pod; a go or a no-go, recorded in ADR060 D3 — **DONE** | 2h | — |
| [t002](done/t002.md) | What a build that starts from the copy stores: the chosen direction's save half — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | What the next build fetches, and every short or lost cache builds clean: the restore half — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Build test: a cached build in pod order, against a store that takes time per byte, held to the budget — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t008](done/t008.md) | Closeout: production walk with the bex CLI — **DONE** | 45m | t007 |

Total: **8 tasks, about 8h05m**. Estimates are not measured.

## Definition of done

1. **The choice is measured.** t001 records one table: today's build and each direction, for a cached Node build, a cached Python build, a runtime the copy does not hold, and the first build after the copy changed. It ends in a go or a no-go. On a no-go, t002 to t008 are not started and the milestone ends as t001 says.
2. **It is faster on production.** In `bex-canary`, with the bex CLI and the QA user, the second deploy (source changed) of a disposable free native Node service from `examples/hello-node` reaches `Running build command` within 20 s of `Checking out commit`, and so does the second deploy of one from `render-examples/flask-hello-world`. Neither log's `Downloaded` line says more than 300 MB (it says 1.1 GB and 1.0 GB today). The services are then deleted and answer `404`.
3. **A lost or partial cache never fails a build.** A build test runs the cache phases and the buildkit phase in pod order for each way a cache can be short, and each build exits 0 and runs its command:
   - the store is empty, or cannot be listed;
   - the index names a blob that neither the store nor the copy holds;
   - the copy changed since the last build, so a blob that build left out is not in the new one;
   - this build has no copy, and the last one did;
   - whatever the last build left for this one to read (a marker, a list) is missing or garbage.

   Each case fails with its guard taken out.
4. **A tenant's cache key and files are read only where they are today.**
   - The store's credential is in `cache-check`, `cache-restore`, `cache-purge`, `cache-save` and the purge Job alone, never in the clone or `buildkit`.
   - Each phase reaches its own App lifetime's prefix alone.
   - `cache-save` still opens tenant files only through an `os.Root`, as the regular files it listed, and makes every object key itself.
   - The copy is mounted read-only in `buildkit` alone, and nothing a tenant wrote reaches it.

   The tests that hold this today pass with no assertion loosened: `TestS3BuildCacheKeepsEveryCredentialOutOfBuildKit`, `TestXDGCacheKeepsEveryCredentialOutOfBuildKit`, `TestS3BuildCacheTargetsOnlyThisAppLifetime`, `TestS3CacheSaveStoresNothingTheTenantPointedElsewhere`, `TestCacheSaveRefusesSymlinkSwappedMidUpload`, `TestTheReadyCopyIsMountedInANativeBuildsBuildkitAlone` and the `bex-build-job-shape` admission tests.
5. **A build without the ready copy behaves as now.** A Dockerfile build, a registry-backend build and a native build given no copy get the Job they get today, and they restore, import, export and store a whole layout as today (a test compares them). The one difference allowed is what an earlier build that had the copy left in the store: a native build with no copy that finds such a cache builds clean, like a first build, and t001 says how often that happens.
6. ADR060 D3 says what is stored, what is fetched and what happens when either is short, and [`live-deploy-following.md`](../../../../docs/render-artifacts/live-deploy-following.md) gives the new cached timing.

## Ordered with w22/m1174

[w22/m1174](../../../w22/blocked/m1174/README.md) covers the same stretch of code: the layer cache's export and upload, after the image's solve. **Neither waits for the other, and this one goes first.**

- **Why first.** w22/m1174's code is shipped. What is left is a Wasabi root key only the user can make, then `BEX_BUILD_CACHE_KEYS=workspace` on production and a walk. It has no date, and nothing here needs it.
- **Both orders have to work.** The switch can come at any time, so t002 to t004 hold in both of `buildkitBesidePush`'s orders:
  - Today's: BuildKit runs whole, its cache export included, before the push and `cache-save`.
  - w22/m1174's: the push comes right after the image, and the cache's export after the push.
- **What w22/m1174 needs from here stays true.** `cacheReadyFile` is written last, once what `cache-save` stores is final. No solve runs while the push does. A failed export leaves the build successful.
- **The switch cools no cache made here.** `identity.BuildCacheRoot` gives the same root under either key.
- **w22/m1174's last walk may need another fixture.** It reads that `Build successful` comes before the cache's export ends. t001 picked direction 2, so a native build whose toolchain the copy holds exports no layer cache, and `Build successful` has nothing to come before. That walk needs a runtime the copy does not hold: Ruby, or Node with `NODE_VERSION=20`.

[w33/m867](../../blocked/m867/README.md) (the `$XDG_CACHE_HOME` archive's compression) is a separate object and is not touched here.

## Triage (2026-12-29, `/loopx w33`, `main` at `59d18cdcd0`)

The premise of [w33/047](../047.md) holds, and none of its directions has been tried.

- **The whole layout is fetched.** `cache-restore` runs `aws s3 sync` over the App's `layer-cache/` prefix (`s3CacheRestoreLayer`, `lego/operator/internal/build/s3cache.go`), and the export is `mode=max` (`cacheExport`, `solves.go`), so it carries every toolchain layer.
- **What the layer cache is still good for is small** when the build starts from the copy. Every release runs its build command (`nativeReleaseRevision`, `native.go`), so the layer cache serves the toolchain steps and an unchanged source copy, and nothing after them.
- **The step that fetches cannot see the copy.** Only `buildkit` may mount it (`withNativeReady`, and the `bex-build-job-shape` policy). `cache-restore` runs before the resolver has written the Dockerfile, so it does not know the toolchain either.
- **About each direction,** from the code:
  1. _Do not store what the copy holds._ `s3CacheRestoreLayer` drops a layout with a missing blob as `incomplete`, so that check has to move to, or be repeated in, the phase that sees the copy. `/cache-in` is mounted read-only there. `cache-save` needs no change to store less: it stores the blobs it finds and removes the ones the layout no longer has.
  2. _No layer cache for a toolchain the copy holds._ The hash exists: `BEX_DEPS_KEY` is the Dockerfile up to its source copy (`xdgSeed`), and `TestTheReadyCopyHoldsTheToolchainARealBuildRuns` holds the copy's shapes to what builds run, byte for byte. But a build that exports nothing leaves the stored layout where it is (`saveLayer` answers `skipped`), so the old gigabyte would be fetched again on every build until something removes it. If the service has no archive either, the log loses its `Downloading cache...` line.
  3. _Download beside the clone._ It fetches the same gigabyte, so on its own it cannot meet definition of done 2. It is an addition at most. `cache-check` holds back the download so that a bad ref fails without paying for it, and keeps the store's credential away from `git`.
- **More than an hour, over more than one task:** a measured choice, a change to the save, one to the restore, the lost-cache cases, a budget test and a production walk.

## Production walk (2026-12-29): closed

**Every point of the definition of done holds.** All on pin `d5e57e0cee5b`, in `bex-canary`, with the bex CLI built from `main` and the QA user. Two walks share the work: [w33/m984's second](../m984/README.md#second-production-walk-2026-12-29-every-budget-met) (07:14Z to 07:27Z) had already run both services of definition of done 2 on this pin, so this milestone's own (07:33Z to 07:38Z) ran only what was missing, a runtime the copy does not hold.

| second deploy | from | checkout to command | the log's cache line | layer cache exported |
| --- | --- | --- | --- | --- |
| Node, source changed, `dep-dcplsc3l746c738q4010` | w33/m984's walk | **16.2 s** (20 s allowed) | `Downloaded 4.3KB in 1s. Extraction took 0s.` | none |
| Python, same source, `dep-dcpluh4i8drs73an9150` | w33/m984's walk | **11.4 s** (20 s allowed) | `Downloaded 8.0MB in 1s. Extraction took 2s.` | none |
| Node 20, source changed, `dep-dcpm5fki8drs73an9250` | this walk | 26.1 s (no budget) | `Downloaded 1.1GB in 6s. Extraction took 0s.` | 7.5 s, 1.1 GB stored |

- **Node, a third time.** The same service's next cached deploy (`dep-dcplvi3l746c738q40m0`, w33/m984's walk) took 18.2 s and downloaded 4.3 KB too.
- **Where and how they ran.** All on `bex-tenant-lg`'s node. BuildKit ended before the push began in each, the order production has while its builds hold the bucket-wide cache key. In seconds after the pod's creation: Node 27 to 49, then 49 to 54; Python 11 to 24, then 25 to 28; Node 20 35 to 68, then 69 to 74.
- **The operator's `build prepare seconds` lines.** The Node and Python builds: `"ready": true`, 0 s pulled, 0 s unpacked. Node 20: `"ready": true` as well, since the copy still serves the base and the tools, with 26.1 s pulling and 24.2 s unpacking (the two overlap) on the first deploy, and 0.2 s and 2.5 s on the second.
- **No layer cache, seen from the operator too.** Its `build export seconds` line carries no `cacheSeconds` for any of w33/m984's nine builds, and 5.3 and 7.5 s for the two Node 20 ones.
- **Node 20 is as it was before this milestone.** Its first deploy (`dep-dcpm4ejl746c738q41ig`) took 45.9 s, stored the whole layout, 1.1 GB, and went live. The second fetched it all and went live, and the service answered `200`.
- **The two losses were not seen on production.** All 27 native builds from 2026-12-28 23:33Z, when the operator first used the copy, to 07:37Z started from it, 18 of them the three walks' fixtures. No copy has replaced another since the pin that carries this change. Both losses stay as [t007](done/t007.md) tested them.
- **Fixtures,** all free, so $0 at list price. This walk's: `qa-20261229-m1200-node20` (`srv-dcpm4ejl746c738q41i0`, (disposable), 5 minutes), deleted, answers `404`. w33/m984's three answer `404` too, read again at 07:38Z. The control `hello-go` answers `200`.

| definition of done | evidence |
| --- | --- |
| 1 | [t001's table and its go](#t001-a-go-on-direction-2-2026-12-29) |
| 2 | the first two rows above, from w33/m984's walk |
| 3 | `TestAnyLostLayerCacheBuildsClean` and the others in [t007](done/t007.md)'s table, each seen to fail with its guard out |
| 4 | the tests that point names, `TestBuildJobShape` and `TestPurgeJobSatisfiesBuildJobShapePolicy` pass on `main` at `39618bca55` |
| 5 | `TestEveryOtherBuildRefusesAnIndexWithoutItsLayers` passes there too; t001 has how often the loss happens |
| 6 | ADR060 D3 and `live-deploy-following.md`, now with production's figures |

**The fixture [w22/m1174](#ordered-with-w22m1174)'s walk needs:** Node with `NODE_VERSION=20`, as above. It is recorded there.

## Unblock record (2026-12-29)

Recorded by `/loopx w33` from verified evidence; no user decision was taken. It affects t008 alone.

- **The gate cleared.** Production's pin `d5e57e0cee5b` (`20f7753815`, 06:43Z) carries `dafa907a9f` (`git merge-base --is-ancestor`), and the operator's pod started after it.
- **Every build node holds the copy with its list.** Read at 07:32Z: `native-ready` is 3 of 3 ready on its current template, with the copy `native-ready-image.yml` made from the push of `dafa907a9f` (`684b18cd1e`). `/native-ready/bex-toolchains` names the same five toolchains on each node, and they are the five, and the key, that `go run ./cmd/native-ready` makes from `main`. The seven shapes it is made for come to five, because `>=20` and Node 24 resolve to the default's toolchain today.
- **Next:** t008.

## Parked (2026-12-29)

`dafa907a9f` ships t002 to t007. Definition of done 1 and 3 to 6 hold, each with its evidence in [t001](done/t001.md) to [t007](done/t007.md). Point 2 is production's, which t008 walks.

- **Gate:** pin must carry `dafa907a9f`. Before that, the same push makes `native-ready-image.yml` build the copy again, with the list of its toolchains, and pin it for the build nodes. Until they hold that one, builds export their layer cache as before, so t008 checks the list first.

## t001: a go, on direction 2 (2026-12-29)

**The mechanism.** A native build whose whole toolchain the ready copy holds exports no layer cache. It stores an index without layers in its place, and the next build fetches that index and the service's own archive alone. Every other build keeps today's cache. [ADR060 D3](../../../../docs/ADR060-build-worker-reliability-and-performance.md#d3-amendment-w33m1200--a-build-the-ready-copy-serves-keeps-no-layer-cache) has the decision, its fallbacks and why the other two lost.

**Where it was measured.** The operator's own `BuildJob` with all its phases, in a disposable one-node kind cluster on this host (kernel 7.0, containerd 2.3.1, Kubernetes 1.36.1), with production's own ready copy, MinIO behind a proxy that sends and takes 140 MB/s in all, and Zot. The two prototypes were build overlays; none of their code is in the repository. The host is arm64 and the images amd64, so `RUN` steps ran under QEMU. Nothing ran on production.

Seconds from `Checking out commit` to `Running build command`, with cache-restore's own in brackets, then what was fetched of the layer cache and what the store held after the build:

| build | today | 1: the copy's layers left out | 2: no layer cache |
| --- | --- | --- | --- |
| Node, cached, source changed | 20.7 (8.5); 1,127 MB, 1,127 MB | 16.0 (2); 159 to 218 MB, the same | 12.8 (0); nothing |
| Python, cached, source changed | 19.9 (8); 1,037 MB, 1,037 MB | 15.3 (1); 3 MB, 3 MB | 14.3 (0); nothing |
| Node, cached, every CPU limit at 0.6 | 22.5 (8.5) | 17.3 (1.5) | 12.3 (1) |
| Python, cached, every CPU limit at 0.6 | 25.4 (8) | 16.6 (1) | 15.0 (0) |
| Node 20, which the copy does not hold, cached | 20.2 (9); 1,113 MB, 1,113 MB | 20.0 (2); 209 MB, 209 MB | 24.2 (9), as today; 1,113 MB, 1,113 MB |
| Node, first build after the copy changed | 23.1 (9); 1,127 MB, 1,185 MB | 21.6 (8); 1,017 MB, 218 MB | 13.3 (0); nothing |
| Node 20, first build after the copy changed | 24.0 (9); 1,113 MB | 23.1 (8); 1,003 MB | 24.4 (8), as today; 1,113 MB |
| Node, a build with no copy after one that had it | 39.7 (9); 1,127 MB | 58.9 (2), clean; 159 MB | 61.9 (0), clean; nothing |
| Python, a build with no copy after one that had it | 49.9 (8); 1,037 MB | not run: clean, as 2 | 284 (1), clean, its toolchain under QEMU |

- The first two rows are means of four runs each (three for Python under 2), half of them with the three taking turns, because other work on the host moved single runs by up to 5 s: 19.1 to 21.8, 14.4 to 18.5 and 10.8 to 15.6 s for Node. The slow rows are means of two, the others one run each.
- **The layer cache's export** took 2.5 to 4 s under "today" and 1, and does not run under 2. On production it is p50 8.7 s, and all of it lies between the image and its push while `cache-save` holds the bucket-wide key, so 2 also brings the push forward by that.
- **"The copy changed"** is the copy of 2026-12-28 20:52Z followed by the one pinned now. The older one held neither toolchain whole, which is why 1 still fetched 1.0 GB there.
- **The Node saving is 7.9 s** under 2 and 4.7 s under 1, and at 0.6 of each CPU limit, w33/m984's estimate of production, 10.2 and 5.2 s. There both bring both cached builds within 20 s.

**What each direction rests on:**

1. **How much of the layout the copy holds.** Of a Node build's 1,127 MB, 967 MB (86%) by digest after a build that started from the copy. The other 159 MB is the service's source, 158 MB of it. After a build with no copy 58 MB more is not the copy's: the toolchain steps it ran itself.
   - **BuildKit does not run a step again when its layer is missing. It fails the build** (`failed to compute cache key: content sha256:…: not found`, v0.30.0), unless every layer of a one-step chain is gone. A missing or garbage manifest, and a garbage index, cost the cache alone.
   - With the copy in place it never reads them: a cached Node and a cached Python build, each given the layout with the copy's layers missing and nothing standing in for them, ran through.
2. **What a build loses with no layer cache:** nothing. Since w33/m984/t009 the source is an archive that carries the checkout's times, so `ADD source.tar .` misses even for the same commit cloned twice. After the source every step belongs to one release.
   - **What removes the stored layout:** `cache-save` itself, once the build leaves it an index. It stores the index and prunes the layers no layout names, with no change to it.
   - **A service with no archive** (113 of production's 338 native builds that saved in the week to 2026-12-28) keeps Render's two lines, because the index is there to fetch. They name a few KB.
3. **What the download adds after the clone,** from the phases' own times and not a run of its own: nothing for bex's repository, whose clone takes 15 s against the download's 8, and about 7 of the 8 s for a small one, whose clone takes 1 s.

**How often the loss happens.** On production no build has had it: all seven native builds since the operator uses the copy (pin `84d77a001cb5`, 2026-12-28 23:33Z) started from it. A build has no copy while a new one reaches the build nodes, up to 1m40s, or while a node joins them. The pins the copy follows moved on five days of the month before, and production ran 342 native builds in the week to 2026-12-28, one every half hour. So it is less than one build a month, and it costs that build about 20 s.

**Why 2 and not 1.** Both work in both of `buildkitBesidePush`'s orders and keep definition of done 3, 4 and 5. Under 2 the last build leaves nothing that has to be put together again with a copy that may have changed, so there is less to go wrong when it does, and nothing that can fail a build. Under 1 the check that the layout is whole would decide whether the build fails. 2 is also the faster on both builds, and ends the export.

**What this leaves as it is.** A service on a runtime the copy does not hold still fetches its whole layout. 471 of the 480 Node.js and Python version lines w33/m984 counted are on one it holds.

## Source + Goal linkage

- **Source:** promoted from [w33/047](../047.md), found by [w33/m984](../m984/README.md) (w33/m984/t008's production walk, 2026-12-29).
- **Goal linkage:** Render parity ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Nine public Render logs reach the build command 0.7 to 16.7 s after the checkout. bex's cached Node build took 34.7 s, and 7 to 8 s of that was this download.
- **Expected outcome:** every cached native build that starts from the copy reaches its command about 7 s sooner, and stores and fetches about 1 GB less.
- **Why now:** a cached deploy is what a customer sees every day, and it is the shape w33/m984 is expected to miss still: its next walk is expected to read about 25 s against 20 s until this ships.
- **Render parity included:** the build log's `Downloading cache...` and `Downloaded … in …s.` lines change what they say, and may change when they appear.
